package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.temporal.io/sdk/temporal"
)

const runToken = "ghs_runtoken123"

// fakeBai stands in for bai: it checks it got its BlueFunda token through
// BAI_TOKEN_COMMAND and that the GitHub token is nowhere in the clone, then
// does what FAKE_ACTION says and prints stream-json like bai.
const fakeBai = `#!/bin/sh
if [ "$FAKE_ACTION" = "silent" ]; then echo "Not signed in. Run bai login to get started."; exit 0; fi
tok=$(sh -c "$BAI_TOKEN_COMMAND")
if [ "$tok" != "bf-access-token" ]; then echo '{"type":"error","error":"no bluefunda token"}'; exit 1; fi
if grep -rq "ghs_runtoken123" .git/config 2>/dev/null || env | grep -q "ghs_runtoken123"; then
  echo '{"type":"error","error":"github token leaked to the agent"}'; exit 1
fi
echo '{"type":"tool_use","name":"read_file"}'
if [ -n "$FAKE_SESSION_DIR" ]; then
  mkdir -p "$FAKE_SESSION_DIR"
  printf '%s\n' '{"role":"user","content":"Update the docs"}' \
    '{"role":"assistant","content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"README.md\"}"}}]}' \
    '{"role":"tool","content":"# api with token ghp_abcdefghijklmnopqrstuvwxyz0123","tool_call_id":"c1"}' \
    '{"role":"assistant","content":"Updated README.md"}' > "$FAKE_SESSION_DIR/s-$$.jsonl"
fi
case "$FAKE_ACTION" in
  readme)  echo "updated" >> README.md; echo '{"type":"text","text":"Updated README.md"}' ;;
  newfile) echo "# Agents" > AGENTS.md; echo '{"type":"text","text":"Added AGENTS.md"}' ;;
  gomod)   echo "// x" >> go.mod; echo '{"type":"text","text":"Edited go.mod"}' ;;
  none)    echo '{"type":"text","text":"Docs already match"}' ;;
  fail)    echo '{"type":"error","error":"API usage limit reached"}'; exit 1 ;;
  maxturns) echo '{"type":"text","text":"Let me write it."}'; echo '{"type":"result","stop_reason":"max_turns"}'; exit 0 ;;
  scratch) echo "x" > c.out; echo "updated" >> README.md; echo '{"type":"text","text":"Updated README.md"}' ;;
  scratchonly) echo "x" > c.out; echo '{"type":"text","text":"Nothing to add"}' ;;
  quiet)   ;;
  halfdone) echo "half" >> README.md; echo '{"type":"tool_use","name":"edit_file"}'; echo '{"type":"text","text":"Half the docs. ⚠  Paused after 25 steps (max-turns limit). Rerun with --max-turns N."}'; echo '{"type":"result","stop_reason":"max_turns"}'; exit 0 ;;
  chatty)  echo '{"type":"text","text":"Let me fix the README."}'; echo "updated" >> README.md; echo '{"type":"tool_use","name":"edit_file"}'; echo '{"type":"text","text":"Updated README.md"}' ;;
esac
echo '{"type":"result","stop_reason":"end_turn"}'
`

type fixture struct {
	r      *Runner
	origin string // bare repo acme/api.git
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@x", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@x")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func newFixture(t *testing.T, action string) *fixture {
	t.Helper()
	root := t.TempDir()
	origin := filepath.Join(root, "gh", "acme", "api.git")
	run(t, root, "init", "-q", "--bare", "-b", "main", origin)
	seed := filepath.Join(root, "seed")
	run(t, root, "init", "-q", "-b", "main", seed)
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("# api\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seed, "go.mod"), []byte("module api\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, seed, "add", "-A")
	run(t, seed, "commit", "-q", "-m", "init")
	run(t, seed, "push", "-q", origin, "main")

	bai := filepath.Join(root, "bai")
	if err := os.WriteFile(bai, []byte(fakeBai), 0o755); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	sessions := filepath.Join(root, "sessions")
	return &fixture{
		origin: origin,
		r: &Runner{
			WorkDir:   work,
			Bai:       bai,
			GitHubURL: "file://" + filepath.Join(root, "gh"),
			Env: []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "FAKE_ACTION=" + action,
				"FAKE_SESSION_DIR=" + sessions},
			Token:      func(context.Context) (string, error) { return "bf-access-token", nil },
			SessionDir: func(string) string { return sessions },
		},
	}
}

func docsInput() Input {
	return Input{
		Repo: "acme/api", Base: "main", Branch: "bai/docs-sync", AgentType: "docs-writer",
		Prompt: "Update the docs", Allowed: []string{"*.md"}, CommitMessage: "docs: update README and AGENTS.md",
		Token: runToken,
	}
}

func errType(err error) string {
	var ae *temporal.ApplicationError
	if errors.As(err, &ae) {
		return ae.Type()
	}
	return ""
}

func (f *fixture) branchExists(t *testing.T, branch string) bool {
	t.Helper()
	out, _ := exec.Command("git", "-C", f.origin, "branch", "--list", branch).Output()
	return strings.TrimSpace(string(out)) != ""
}

func TestRunAgent_PushesTheBranch(t *testing.T) {
	for action, want := range map[string]string{"readme": "README.md", "newfile": "AGENTS.md"} {
		t.Run(action, func(t *testing.T) {
			f := newFixture(t, action)
			res, err := f.r.RunAgent(context.Background(), docsInput())
			if err != nil {
				t.Fatal(err)
			}
			if !res.Pushed || len(res.Changed) != 1 || res.Changed[0] != want || !strings.Contains(res.Summary, want) {
				t.Errorf("result = %+v", res)
			}
			msg := run(t, f.origin, "log", "-1", "--format=%an|%s", "bai/docs-sync")
			if msg != "bai-runner|docs: update README and AGENTS.md" {
				t.Errorf("pushed commit = %q", msg)
			}
			if main := run(t, f.origin, "log", "-1", "--format=%s", "main"); main != "init" {
				t.Errorf("main moved to %q; only the bai/ branch may be pushed", main)
			}
			entries, _ := os.ReadDir(f.r.WorkDir)
			if len(entries) != 0 {
				t.Errorf("workspace not removed: %v", entries)
			}
		})
	}
}

func TestRunAgent_NoChangesPushesNothing(t *testing.T) {
	f := newFixture(t, "none")
	res, err := f.r.RunAgent(context.Background(), docsInput())
	if err != nil || res.Pushed || res.Summary != "Docs already match" {
		t.Fatalf("result = %+v, err = %v", res, err)
	}
	if f.branchExists(t, "bai/docs-sync") {
		t.Error("nothing to push, but the branch exists")
	}
}

func TestRunAgent_ChangeOutsideAllowedIsNotPushed(t *testing.T) {
	f := newFixture(t, "gomod")
	_, err := f.r.RunAgent(context.Background(), docsInput())
	if errType(err) != ErrDisallowedChange || !strings.Contains(err.Error(), "go.mod") {
		t.Fatalf("err = %v, want %s naming go.mod", err, ErrDisallowedChange)
	}
	if f.branchExists(t, "bai/docs-sync") {
		t.Error("a disallowed change was pushed")
	}
}

func TestRunAgent_FailingCheckIsNotPushed(t *testing.T) {
	f := newFixture(t, "readme")
	in := docsInput()
	in.Check = "echo 'lint: README too short' >&2; exit 1"
	_, err := f.r.RunAgent(context.Background(), in)
	if errType(err) != ErrCheckFailed || !strings.Contains(err.Error(), "README too short") {
		t.Fatalf("err = %v, want %s with the check output", err, ErrCheckFailed)
	}
	if f.branchExists(t, "bai/docs-sync") {
		t.Error("a run whose check failed was pushed")
	}
}

func TestRunAgent_AgentErrorIsReported(t *testing.T) {
	f := newFixture(t, "fail")
	_, err := f.r.RunAgent(context.Background(), docsInput())
	if errType(err) != ErrAgentFailed || !strings.Contains(err.Error(), "API usage limit reached") {
		t.Fatalf("err = %v, want %s with bai's error", err, ErrAgentFailed)
	}
}

func TestRunAgent_AgentThatNeverRanIsAnError(t *testing.T) {
	f := newFixture(t, "silent")
	_, err := f.r.RunAgent(context.Background(), docsInput())
	if errType(err) != ErrAgentFailed || !strings.Contains(err.Error(), "Not signed in") {
		t.Fatalf("err = %v, want %s with bai's output", err, ErrAgentFailed)
	}
}

func TestRunAgent_StoppedAtTurnLimitIsAnError(t *testing.T) {
	f := newFixture(t, "maxturns")
	_, err := f.r.RunAgent(context.Background(), docsInput())
	if errType(err) != ErrAgentFailed || !strings.Contains(err.Error(), "turn limit") {
		t.Fatalf("err = %v, want %s naming the turn limit", err, ErrAgentFailed)
	}
	if f.branchExists(t, "bai/docs-sync") {
		t.Error("a run that ran out of turns was pushed")
	}
}

func TestRunAgent_SummaryIsTheFinalReply(t *testing.T) {
	f := newFixture(t, "chatty")
	res, err := f.r.RunAgent(context.Background(), docsInput())
	if err != nil || res.Summary != "Updated README.md" {
		t.Fatalf("summary = %q, err = %v; want only the reply after the last tool call", res.Summary, err)
	}
}

func TestRunAgent_RejectsBadInput(t *testing.T) {
	cases := map[string]func(*Input){
		"branch outside bai/": func(in *Input) { in.Branch = "main" },
		"branch is base":      func(in *Input) { in.Base = "bai/docs-sync" },
		"repo path traversal": func(in *Input) { in.Repo = "acme/../x" },
		"no token":            func(in *Input) { in.Token = "" },
		"unknown agent":       func(in *Input) { in.AgentType = "nope" },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, "readme")
			in := docsInput()
			edit(&in)
			if _, err := f.r.RunAgent(context.Background(), in); errType(err) != ErrInvalidInput {
				t.Fatalf("err = %v, want %s", err, ErrInvalidInput)
			}
			if f.branchExists(t, "bai/docs-sync") {
				t.Error("an invalid run pushed")
			}
		})
	}
}

func TestAllowedPath(t *testing.T) {
	cases := []struct {
		path    string
		allowed []string
		ok      bool
	}{
		{"README.md", []string{"*.md"}, true},
		{"docs/guide.md", []string{"*.md"}, true},
		{"go.mod", []string{"*.md"}, false},
		{"AGENTS.md", []string{"README.md", "AGENTS.md"}, true},
		{"internal/x/y_test.go", []string{"**/*_test.go"}, true},
		{"internal/x/y.go", []string{"**/*_test.go"}, false},
		{"docs/a.md", []string{"docs/*.md"}, true},
		{"other/a.md", []string{"docs/*.md"}, false},
		{"a/b/testdata/x.json", []string{"**/testdata/*"}, true},
	}
	for _, c := range cases {
		if got := allowedPath(c.path, c.allowed); got != c.ok {
			t.Errorf("allowedPath(%q, %q) = %v, want %v", c.path, c.allowed, got, c.ok)
		}
	}
	if outside([]string{"go.mod"}, nil) != nil {
		t.Error("no Allowed globs should allow everything")
	}
}

func setAction(f *fixture, action string) {
	for i, e := range f.r.Env {
		if strings.HasPrefix(e, "FAKE_ACTION=") {
			f.r.Env[i] = "FAKE_ACTION=" + action
		}
	}
}

func TestRunAgent_ContinueAddsToTheBranch(t *testing.T) {
	f := newFixture(t, "readme")
	if _, err := f.r.RunAgent(context.Background(), docsInput()); err != nil {
		t.Fatal(err)
	}
	setAction(f, "newfile")
	in := docsInput()
	in.Continue, in.CommitMessage = true, "docs: round 2"
	res, err := f.r.RunAgent(context.Background(), in)
	if err != nil || !res.Pushed || len(res.Changed) != 1 || res.Changed[0] != "AGENTS.md" {
		t.Fatalf("round 2 = %+v, err = %v; want only AGENTS.md added", res, err)
	}
	log := run(t, f.origin, "log", "--format=%s", "bai/docs-sync")
	if !strings.Contains(log, "docs: round 2") || !strings.Contains(log, "docs: update README and AGENTS.md") {
		t.Errorf("branch log = %q, want both rounds", log)
	}
}

func TestRunAgent_PushPartialPushesWhatWasDone(t *testing.T) {
	f := newFixture(t, "halfdone")
	in := docsInput()
	in.PushPartial = true
	res, err := f.r.RunAgent(context.Background(), in)
	if err != nil || !res.Pushed || !res.Partial || res.Summary != "Half the docs." {
		t.Fatalf("result = %+v, err = %v; want the half done work pushed as partial", res, err)
	}
}

func TestRunAgent_MeasuresCoverage(t *testing.T) {
	f := newFixture(t, "readme")
	calls := 0
	f.r.Coverage = func(context.Context, string) float64 { calls++; return []float64{60, 72.5}[calls-1] }
	in := docsInput()
	in.MeasureCoverage = true
	res, err := f.r.RunAgent(context.Background(), in)
	if err != nil || res.CoverageBefore != 60 || res.Coverage != 72.5 {
		t.Fatalf("result = %+v, err = %v; want 60 -> 72.5", res, err)
	}
}

func TestCoverTotal(t *testing.T) {
	report := "api/a.go:3:\tAdd\t100.0%\napi/b.go:9:\tSub\t0.0%\ntotal:\t\t\t(statements)\t61.2%\n"
	if got := coverTotal(report); got != 61.2 {
		t.Errorf("coverTotal = %v, want 61.2", got)
	}
	if got := coverTotal("no tests"); got != -1 {
		t.Errorf("coverTotal without a total = %v, want -1", got)
	}
}

func TestGoCoverage(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain")
	}
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":    "module m\n\ngo 1.21\n",
		"m.go":      "package m\n\nfunc Add(a, b int) int { return a + b }\n\nfunc Sub(a, b int) int { return a - b }\n",
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal()\n\t}\n}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := goCoverage(context.Background(), os.Environ(), dir, filepath.Join(t.TempDir(), "cover.out"))
	if got != 50 {
		t.Errorf("goCoverage = %v, want 50 (Add covered, Sub not)", got)
	}
}

func TestRunAgent_DropsScratchFilesOutsideAllowed(t *testing.T) {
	f := newFixture(t, "scratch")
	res, err := f.r.RunAgent(context.Background(), docsInput())
	if err != nil || !res.Pushed || len(res.Changed) != 1 || res.Changed[0] != "README.md" {
		t.Fatalf("result = %+v, err = %v; want README.md pushed and c.out dropped", res, err)
	}
	if files := run(t, f.origin, "ls-tree", "--name-only", "bai/docs-sync"); strings.Contains(files, "c.out") {
		t.Errorf("c.out was pushed: %s", files)
	}
}

func TestRunAgent_OnlyScratchFilesIsNoChanges(t *testing.T) {
	f := newFixture(t, "scratchonly")
	res, err := f.r.RunAgent(context.Background(), docsInput())
	if err != nil || res.Pushed {
		t.Fatalf("result = %+v, err = %v; want no changes", res, err)
	}
}

func TestForRepo_PrivateGoModules(t *testing.T) {
	repo := t.TempDir()
	r := &Runner{Env: []string{"PATH=" + os.Getenv("PATH")}}
	in := Input{Repo: "acme/api", ReadToken: "ghs_readtoken"}

	// Not a Go repo: nothing changes.
	if got := r.forRepo(context.Background(), repo, in); len(got.Env) != 1 {
		t.Errorf("non-Go repo env = %q", got.Env)
	}

	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module acme/api\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A fake go records the environment `go mod download` gets.
	bin := t.TempDir()
	envFile := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nenv > "+envFile+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	got := r.forRepo(context.Background(), repo, in)
	env := strings.Join(got.Env, "\n")
	if !strings.Contains(env, "GOPRIVATE=github.com/acme/*") || !strings.Contains(env, "GONOSUMDB=github.com/acme/*") {
		t.Errorf("run env = %q, want acme marked private", got.Env)
	}
	if strings.Contains(env, "ghs_readtoken") {
		t.Error("the read token leaked into the env bai and the check run with")
	}
	if len(r.Env) != 1 {
		t.Error("forRepo changed the shared runner's env")
	}
	dl, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("go mod download did not run: %v", err)
	}
	if !strings.Contains(string(dl), "GIT_CONFIG_KEY_0=url.https://x-access-token:ghs_readtoken@github.com/acme/.insteadOf") ||
		!strings.Contains(string(dl), "GIT_CONFIG_VALUE_0=https://github.com/acme/") {
		t.Errorf("download env lacks the token rewrite:\n%s", dl)
	}

	// No read token: private marking only, no download.
	_ = os.Remove(envFile)
	in.ReadToken = ""
	r.forRepo(context.Background(), repo, in)
	if _, err := os.Stat(envFile); err == nil {
		t.Error("downloaded without a read token")
	}
}

func TestRunAgent_SilentStopIsAnError(t *testing.T) {
	f := newFixture(t, "quiet")
	_, err := f.r.RunAgent(context.Background(), docsInput())
	if errType(err) != ErrAgentFailed || !strings.Contains(err.Error(), "without changing anything") {
		t.Fatalf("err = %v, want %s for no changes and no reply", err, ErrAgentFailed)
	}
}
