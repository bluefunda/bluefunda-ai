package cmd

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/session"
)

func TestSanitizeSessionID(t *testing.T) {
	for in, want := range map[string]string{
		"3f2a9c1e-1111-2222-3333-444455556666": "3f2a9c1e-1111-2222-3333-444455556666",
		"teleport-agent batch/1":               "teleport-agent-batch-1",
		"":                                     "session",
		strings.Repeat("a", 70):                strings.Repeat("a", 64),
	} {
		if got := sanitizeSessionID(in); got != want {
			t.Errorf("sanitizeSessionID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRemoteTitle(t *testing.T) {
	msgs := []session.Message{
		{Role: "system", Content: "workspace"},
		{Role: "user", Content: "  fix   the\nflaky test  "},
		{Role: "user", Content: "second"},
	}
	if got := remoteTitle(msgs); got != "fix the flaky test" {
		t.Errorf("title = %q", got)
	}
	long := []session.Message{{Role: "user", Content: strings.Repeat("x", 200)}}
	if got := remoteTitle(long); len([]rune(got)) != remoteTitleLen || !strings.HasSuffix(got, "…") {
		t.Errorf("long title = %q (%d)", got, len([]rune(got)))
	}
}

func call(id, name, args string) session.ToolCall {
	return session.ToolCall{ID: id, Type: "function", Function: session.FuncCall{Name: name, Arguments: args}}
}

func TestRemoteTranscriptMessages(t *testing.T) {
	msgs := []session.Message{
		{Role: "system", Content: "workspace overview"},
		{Role: "user", Content: "look"},
		{Role: "assistant", ToolCalls: []session.ToolCall{
			call("1", "read_file", `{"path":"config/.env"}`),
			call("2", "bash", `{"command":"cat ~/.ssh/id_rsa"}`),
			call("3", "read_file", `{"path":"main.go"}`),
			call("4", "read_file", `{"path":"big.txt"}`),
		}},
		{Role: "tool", ToolCallID: "1", Content: "API_KEY=secret"},
		{Role: "tool", ToolCallID: "2", Content: "-----BEGIN KEY-----"},
		{Role: "tool", ToolCallID: "3", Content: "package main"},
		{Role: "tool", ToolCallID: "4", Content: strings.Repeat("y", maxRemoteToolResult+500)},
	}
	out := remoteTranscriptMessages(msgs)
	if out[0].Role == "system" {
		t.Fatal("system context should not be uploaded")
	}
	byID := map[string]string{}
	for _, m := range out {
		if m.Role == "tool" {
			byID[m.ToolCallID] = m.Content
		}
	}
	for _, id := range []string{"1", "2"} {
		if strings.Contains(byID[id], "API_KEY") || strings.Contains(byID[id], "BEGIN") || !strings.Contains(byID[id], "omitted") {
			t.Errorf("tool %s not redacted: %q", id, byID[id])
		}
	}
	if byID["3"] != "package main" {
		t.Errorf("normal tool result changed: %q", byID["3"])
	}
	if len(byID["4"]) > maxRemoteToolResult+100 || !strings.Contains(byID["4"], "truncated") {
		t.Errorf("big tool result not capped: %d", len(byID["4"]))
	}
	if msgs[3].Content != "API_KEY=secret" {
		t.Error("the local copy must not change")
	}
}

func TestBuildRemoteTranscriptFitsTheLimit(t *testing.T) {
	random := func() string {
		b := make([]byte, maxRemoteToolResult*3/4)
		_, _ = rand.Read(b)
		return base64.StdEncoding.EncodeToString(b)[:maxRemoteToolResult]
	}
	msgs := []session.Message{{Role: "user", Content: "start"}}
	for i := 0; i < 260; i++ {
		msgs = append(msgs, session.Message{Role: "tool", ToolCallID: "t", Content: random()})
	}
	msgs = append(msgs, session.Message{Role: "assistant", Content: "done"})
	data, err := buildRemoteTranscript(msgs)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > maxRemoteTranscript {
		t.Fatalf("transcript %d > %d", len(data), maxRemoteTranscript)
	}
	back, err := parseRemoteTranscript(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != len(msgs) || back[0].Content != "start" || back[len(back)-1].Content != "done" {
		t.Fatalf("round trip lost messages: %d", len(back))
	}
	if !strings.HasPrefix(back[1].Content, "[dropped") {
		t.Error("the oldest tool results should be dropped first")
	}
	if strings.HasPrefix(back[len(back)-2].Content, "[dropped") {
		t.Error("the newest tool result should be kept")
	}
}

// fakeGit answers git commands from a table keyed by the joined args.
func fakeGit(answers map[string]string) gitRunner {
	return func(dir string, args ...string) (string, error) {
		key := strings.Join(args, " ")
		if out, ok := answers[dir+"|"+key]; ok {
			return out, nil
		}
		if out, ok := answers[key]; ok {
			return out, nil
		}
		return "", errors.New("fatal: " + key)
	}
}

func TestCollectRemoteInfo(t *testing.T) {
	git := fakeGit(map[string]string{
		"remote get-url origin":                         "git@github.com:acme/api.git",
		"rev-parse --abbrev-ref HEAD":                   "feat/x",
		"symbolic-ref --short refs/remotes/origin/HEAD": "origin/develop",
		"rev-parse HEAD":                                "abc123",
		"status --porcelain":                            " M main.go",
		"rev-list --count origin/develop..HEAD":         "2",
	})
	msgs := []session.Message{{Role: "user", Content: "add tests"}, {Role: "assistant", Content: "ok"}}
	info := collectRemoteInfo(git, "/w/api", "id 1", "think", msgs)
	if info.GetId() != "id-1" || info.GetTitle() != "add tests" || info.GetRepo() != "acme/api" || info.GetBranch() != "feat/x" ||
		info.GetBase() != "develop" || info.GetHeadCommit() != "abc123" || !info.GetUncommittedChanges() ||
		info.GetUnpushedCommits() != 2 || info.GetFolder() != "api" || info.GetModel() != "think" || info.GetMessages() != 2 {
		t.Errorf("info = %+v", info)
	}
	noRepo := collectRemoteInfo(fakeGit(nil), "/tmp/notes", "s", "", msgs)
	if noRepo.GetRepo() != "" || noRepo.GetFolder() != "notes" || noRepo.GetBranch() != "" {
		t.Errorf("no-repo info = %+v", noRepo)
	}
}

type stubStore struct {
	mu      sync.Mutex
	saves   []*pb.CodeSessionInfo
	errs    []error
	delay   time.Duration
	deleted string
}

func (s *stubStore) Save(_ context.Context, info *pb.CodeSessionInfo, _ []byte) error {
	time.Sleep(s.delay)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves = append(s.saves, info)
	if len(s.errs) > 0 {
		err := s.errs[0]
		s.errs = s.errs[1:]
		return err
	}
	return nil
}
func (s *stubStore) List(context.Context, int) ([]*pb.CodeSessionInfo, error) { return nil, nil }
func (s *stubStore) Get(context.Context, string) (*pb.CodeSessionInfo, []byte, error) {
	return nil, nil, nil
}
func (s *stubStore) Delete(_ context.Context, id string) error { s.deleted = id; return nil }

func TestRemoteSyncerLatestWins(t *testing.T) {
	store := &stubStore{delay: 30 * time.Millisecond}
	s := newRemoteSyncer("id", "/tmp/x", "m", store, fakeGit(nil))
	for i := 1; i <= 5; i++ {
		s.Push([]session.Message{{Role: "user", Content: strings.Repeat("q", i)}})
	}
	s.Flush(5 * time.Second)
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.saves) == 0 || len(store.saves) > 2 {
		t.Fatalf("saves = %d, want the first and then only the newest", len(store.saves))
	}
	if last := store.saves[len(store.saves)-1]; last.GetTitle() != "qqqqq" {
		t.Errorf("last save = %q, want the newest", last.GetTitle())
	}
}

func TestRemoteSyncerWarnsOnce(t *testing.T) {
	store := &stubStore{errs: []error{errors.New("down"), errors.New("down"), nil, errors.New("down again")}}
	s := newRemoteSyncer("id", "/tmp/x", "m", store, fakeGit(nil))
	push := func() {
		s.Push([]session.Message{{Role: "user", Content: "x"}})
		s.Flush(5 * time.Second)
	}
	push()
	if w := s.takeWarning(); !strings.Contains(w, "down") {
		t.Fatalf("first failure: warning %q", w)
	}
	push()
	if w := s.takeWarning(); w != "" {
		t.Errorf("second failure in a row should be quiet, got %q", w)
	}
	push() // works
	push() // fails again: worth saying again
	if w := s.takeWarning(); !strings.Contains(w, "down again") {
		t.Errorf("failure after a success: warning %q", w)
	}

	var got []string
	direct := newRemoteSyncer("id", "/tmp/x", "m", &stubStore{errs: []error{errors.New("x")}}, fakeGit(nil))
	direct.warn = func(m string) { got = append(got, m) }
	direct.Push([]session.Message{{Role: "user", Content: "x"}})
	direct.Flush(5 * time.Second)
	if len(got) != 1 || direct.takeWarning() != "" {
		t.Errorf("-p mode warns through warn once: %q", got)
	}
}

func TestToSessionMsgsKeepsToolCalls(t *testing.T) {
	history := []codeMessage{
		{Role: "user", Content: "x"},
		{Role: "assistant", ToolCalls: []codeToolCall{{ID: "1", Type: "function", Function: codeFuncCall{Name: "read_file", Arguments: `{"path":".env"}`}}}},
	}
	out := toSessionMsgs(history)
	if len(out[1].ToolCalls) != 1 || out[1].ToolCalls[0].Function.Name != "read_file" || out[1].ToolCalls[0].Function.Arguments != `{"path":".env"}` {
		t.Errorf("tool calls not saved: %+v", out[1])
	}
}

// A saved session round-trips: tool calls come back, system context is skipped.
func TestFromSessionMsgsRoundTrip(t *testing.T) {
	history := []codeMessage{
		{Role: "user", Content: "list files"},
		{Role: "assistant", ToolCalls: []codeToolCall{{ID: "c1", Type: "function", Function: codeFuncCall{Name: "bash", Arguments: `{"command":"ls"}`}}}},
		{Role: "tool", ToolCallID: "c1", Content: "a.go"},
		{Role: "assistant", Content: "There is a.go."},
	}
	saved := append([]session.Message{{Role: "system", Content: "workspace overview"}}, toSessionMsgs(history)...)
	got := fromSessionMsgs(saved)
	if len(got) != 4 || got[0].Role != "user" {
		t.Fatalf("got %d messages starting %q, want the 4 non-system ones", len(got), got[0].Role)
	}
	if len(got[1].ToolCalls) != 1 || got[1].ToolCalls[0].Function.Name != "bash" || got[2].ToolCallID != "c1" {
		t.Errorf("tool pair lost: %+v / %+v", got[1], got[2])
	}
}

// Sessions saved by older versions have tool results without their calls: they're dropped,
// with the empty assistant turn, instead of failing the next request.
func TestRepairToolPairs(t *testing.T) {
	old := []session.Message{
		{Role: "system", Content: "ctx"},
		{Role: "user", Content: "can we use this?"},
		{Role: "assistant", Content: ""},
		{Role: "tool", ToolCallID: "fc_0eac94e9", Content: "result"},
		{Role: "assistant", Content: "Yes."},
		{Role: "user", Content: "what is the previous command?"},
	}
	got := fromSessionMsgs(old)
	roles := []string{}
	for _, m := range got {
		roles = append(roles, m.Role)
	}
	if strings.Join(roles, ",") != "user,assistant,user" || got[1].Content != "Yes." {
		t.Errorf("repaired roles = %v", roles)
	}
}

func TestPriorTurns(t *testing.T) {
	history := []codeMessage{
		{Role: "user", Content: "q1"},
		{Role: "assistant", ToolCalls: []codeToolCall{{ID: "c"}}},
		{Role: "tool", ToolCallID: "c", Content: "out"},
		{Role: "assistant", Content: "a1"},
	}
	got := priorTurns(history)
	if len(got) != 2 || !got[0].User || got[0].Content != "q1" || got[1].User || got[1].Content != "a1" {
		t.Errorf("prior turns = %+v", got)
	}
	var many []codeMessage
	for i := 0; i < 30; i++ {
		many = append(many, codeMessage{Role: "user", Content: "q"}, codeMessage{Role: "assistant", Content: "a"})
	}
	if n := len(priorTurns(many)); n != 20 {
		t.Errorf("shown %d turns, want the last 20", n)
	}
}

// scripted answers questions in order and records what was said.
type scripted struct {
	tty     bool
	answers []string
	asked   []string
	said    []string
}

func (s *scripted) Interactive() bool { return s.tty }
func (s *scripted) Say(text string)   { s.said = append(s.said, text) }
func (s *scripted) Ask(q string) (string, error) {
	s.asked = append(s.asked, q)
	if len(s.answers) == 0 {
		return "", errNoAnswer
	}
	a := s.answers[0]
	s.answers = s.answers[1:]
	return a, nil
}

func TestFindClones(t *testing.T) {
	home := t.TempDir()
	mk := func(rel, origin string) string {
		dir := filepath.Join(home, rel)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		gitT(t, dir, "init", "-q")
		if origin != "" {
			gitT(t, dir, "remote", "add", "origin", origin)
		}
		return dir
	}
	want := mk("src/api", "git@github.com:acme/api.git")
	mk("src/web", "https://github.com/acme/web.git")
	mk("code/deep/er/api", "git@github.com:acme/api.git") // three levels: not searched
	got := findClones(execGit, "acme/api", cloneSearchRoots(filepath.Join(home, "elsewhere"), home))
	if len(got) != 1 || got[0] != want {
		t.Errorf("findClones = %v, want [%s]", got, want)
	}
}

func TestTeleportDir(t *testing.T) {
	cwd, home := "/w/here", "/home/me"
	info := &pb.CodeSessionInfo{Id: "s1", Repo: "acme/api"}

	if dir, _, err := teleportDir(&pb.CodeSessionInfo{Id: "s0"}, cwd, home, fakeGit(nil), &scripted{}); err != nil || dir != cwd {
		t.Errorf("no repo: %q %v", dir, err)
	}
	here := fakeGit(map[string]string{"/w/here|remote get-url origin": "git@github.com:acme/api.git"})
	if dir, _, err := teleportDir(info, cwd, home, here, &scripted{}); err != nil || dir != cwd {
		t.Errorf("this repo: %q %v", dir, err)
	}
	if _, _, err := teleportDir(info, cwd, home, fakeGit(nil), &scripted{tty: false}); err == nil ||
		!strings.Contains(err.Error(), "git clone git@") && !strings.Contains(err.Error(), "git clone https://github.com/acme/api.git") {
		t.Errorf("no terminal should fail with the options, got %v", err)
	}
	ask := &scripted{tty: true, answers: []string{""}}
	dir, clone, err := teleportDir(info, cwd, home, fakeGit(nil), ask)
	if err != nil || !clone || dir != "/w/here/api" {
		t.Errorf("Enter should clone into ./api: %q %v %v", dir, clone, err)
	}
	given := fakeGit(map[string]string{"/home/me/work/api|remote get-url origin": "https://github.com/acme/api"})
	dir, clone, err = teleportDir(info, cwd, home, given, &scripted{tty: true, answers: []string{"~/work/api"}})
	if err != nil || clone || dir != "/home/me/work/api" {
		t.Errorf("a given path: %q %v %v", dir, clone, err)
	}
	wrong := fakeGit(map[string]string{"/w/here/other|remote get-url origin": "https://github.com/acme/web"})
	if _, _, err := teleportDir(info, cwd, home, wrong, &scripted{tty: true, answers: []string{"other"}}); err == nil ||
		!strings.Contains(err.Error(), "acme/web, not acme/api") {
		t.Errorf("a clone of another repo should be refused: %v", err)
	}
}

func TestTeleportDirAsksAboutAFoundClone(t *testing.T) {
	home := t.TempDir()
	clone := filepath.Join(home, "src", "api")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, clone, "init", "-q")
	gitT(t, clone, "remote", "add", "origin", "git@github.com:acme/api.git")
	info := &pb.CodeSessionInfo{Id: "s1", Repo: "acme/api"}
	cwd := t.TempDir()

	ask := &scripted{tty: true, answers: []string{"y"}}
	if dir, clone2, err := teleportDir(info, cwd, home, execGit, ask); err != nil || clone2 || dir != clone {
		t.Errorf("found clone, yes: %q %v", dir, err)
	}
	if len(ask.asked) != 1 || !strings.Contains(ask.asked[0], "Continue in "+clone) {
		t.Errorf("asked %q", ask.asked)
	}
	no := &scripted{tty: true, answers: []string{"n", ""}}
	if dir, clone2, err := teleportDir(info, cwd, home, execGit, no); err != nil || !clone2 || dir != filepath.Join(cwd, "api") {
		t.Errorf("found clone, no, then Enter: %q %v %v", dir, clone2, err)
	}
}

func TestUnpushedWarning(t *testing.T) {
	if w := unpushedWarning(&pb.CodeSessionInfo{}); w != "" {
		t.Errorf("clean: %q", w)
	}
	w := unpushedWarning(&pb.CodeSessionInfo{Host: "laptop", Branch: "feat/x", UnpushedCommits: 1, UncommittedChanges: true})
	for _, part := range []string{"laptop", "1 unpushed commit on feat/x", "uncommitted changes", "push them there first"} {
		if !strings.Contains(w, part) {
			t.Errorf("missing %q in %q", part, w)
		}
	}
}

func TestCheckoutSessionBranchNotPushed(t *testing.T) {
	git := fakeGit(map[string]string{"rev-parse --abbrev-ref HEAD": "main"})
	ask := &scripted{}
	err := checkoutSessionBranch(git, "/w", &pb.CodeSessionInfo{Repo: "acme/api", Branch: "feat/x"}, ask)
	if err != nil || len(ask.said) != 1 || !strings.Contains(ask.said[0], "isn't on origin") || !strings.Contains(ask.said[0], "staying on main") {
		t.Errorf("err %v, said %q", err, ask.said)
	}
	if err := checkoutSessionBranch(fakeGit(nil), "/w", &pb.CodeSessionInfo{}, ask); err != nil {
		t.Errorf("no repo: %v", err)
	}
}

func TestRemoteSessionRows(t *testing.T) {
	rows := remoteSessionRows([]*pb.CodeSessionInfo{
		{Id: "a", Title: "fix it", Repo: "acme/api", Branch: "feat/x", Host: "laptop", UpdatedAt: time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local).Unix()},
		{Id: "b", Title: "notes", Folder: "scratch"},
	})
	if rows[0][2] != "acme/api @ feat/x" || rows[0][3] != "laptop" || rows[0][4] != "2026-12-22 10:00" {
		t.Errorf("row 0 = %v", rows[0])
	}
	if rows[1][2] != "scratch" || rows[1][4] != "" {
		t.Errorf("row 1 = %v", rows[1])
	}
}

func TestDeleteRemoteSession(t *testing.T) {
	store := &stubStore{}
	var out bytes.Buffer
	if err := deleteRemoteSession(context.Background(), store, &out, "s1"); err != nil || store.deleted != "s1" || !strings.Contains(out.String(), "Deleted") {
		t.Errorf("err %v, deleted %q, out %q", err, store.deleted, out.String())
	}
}

func TestRemotePRFlagExplains(t *testing.T) {
	if !strings.Contains(errRemotePR.Error(), "bai agent run") {
		t.Error(errRemotePR)
	}
}
