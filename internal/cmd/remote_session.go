package cmd

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/status"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/session"
)

// Remote sessions: `bai --remote` is a normal local session that also saves
// itself to the server after every turn (SaveCodeSession), so `bai teleport
// <id>` can continue it on any machine. Nothing runs on the server.

const (
	// maxRemoteTranscript is the server's limit on a saved transcript (gzip).
	maxRemoteTranscript = 3 << 20
	// maxRemoteToolResult caps one tool result in the saved copy.
	maxRemoteToolResult = 20 << 10
	// remoteTitleLen bounds the title taken from the first prompt.
	remoteTitleLen = 80
)

var (
	sessionIDUnsafe = regexp.MustCompile(`[^A-Za-z0-9_-]`)
	// secretPath matches files whose contents are never uploaded.
	secretPath = regexp.MustCompile(`(?i)(^|[/\\])(\.env(\.[^/\\]*)?|id_rsa[^/\\]*|credentials[^/\\]*|[^/\\]*\.pem|[^/\\]*\.key)$`)
)

// sanitizeSessionID makes id match the server's [A-Za-z0-9_-]{1,64}.
func sanitizeSessionID(id string) string {
	id = sessionIDUnsafe.ReplaceAllString(id, "-")
	if len(id) > 64 {
		id = id[:64]
	}
	if id == "" {
		id = "session"
	}
	return id
}

// remoteTitle is the first user prompt, without the context bai prepends.
func remoteTitle(msgs []session.Message) string {
	for _, m := range msgs {
		if m.Role != "user" {
			continue
		}
		t := strings.Join(strings.Fields(stripPromptContext(m.Content)), " ")
		if t == "" {
			continue
		}
		if r := []rune(t); len(r) > remoteTitleLen {
			t = string(r[:remoteTitleLen-1]) + "…"
		}
		return t
	}
	return ""
}

// readsSecretFile reports whether a tool call's arguments name a secret file.
func readsSecretFile(args string) bool {
	var m map[string]any
	if json.Unmarshal([]byte(args), &m) != nil {
		return secretPath.MatchString(strings.TrimSpace(args))
	}
	for _, k := range []string{"path", "file_path", "file", "filename", "target"} {
		if s, ok := m[k].(string); ok && secretPath.MatchString(strings.TrimSpace(s)) {
			return true
		}
	}
	// A shell command that prints a secret file (cat .env).
	if s, ok := m["command"].(string); ok {
		for _, f := range strings.Fields(s) {
			if secretPath.MatchString(strings.Trim(f, `"'`)) {
				return true
			}
		}
	}
	return false
}

// remoteTranscriptMessages is the copy of a session that gets uploaded:
// without system context (the teleported session builds its own), with the
// results of tool calls that read secret files replaced, and each tool
// result capped.
func remoteTranscriptMessages(msgs []session.Message) []session.Message {
	secret := map[string]bool{}
	for _, m := range msgs {
		for _, c := range m.ToolCalls {
			if readsSecretFile(c.Function.Arguments) {
				secret[c.ID] = true
			}
		}
	}
	out := make([]session.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == "system" {
			continue
		}
		if m.Role == "tool" {
			switch {
			case secret[m.ToolCallID]:
				m.Content = "[omitted: secret file, not saved to the server]"
			case len(m.Content) > maxRemoteToolResult:
				m.Content = m.Content[:maxRemoteToolResult] + "\n[truncated in the saved copy]"
			}
		}
		out = append(out, m)
	}
	return out
}

// gzipJSONL encodes msgs as a gzipped JSONL session file.
func gzipJSONL(msgs []session.Message) ([]byte, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	enc := json.NewEncoder(zw)
	for _, m := range msgs {
		if err := enc.Encode(m); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// buildRemoteTranscript returns the gzipped transcript to upload, dropping
// the oldest tool results until it fits the server's limit.
func buildRemoteTranscript(msgs []session.Message) ([]byte, error) {
	msgs = remoteTranscriptMessages(msgs)
	for {
		data, err := gzipJSONL(msgs)
		if err != nil {
			return nil, err
		}
		if len(data) <= maxRemoteTranscript {
			return data, nil
		}
		dropped := false
		for i := range msgs {
			if msgs[i].Role == "tool" && !strings.HasPrefix(msgs[i].Content, "[dropped") {
				msgs[i].Content = "[dropped from the saved copy to fit the size limit]"
				dropped = true
				break
			}
		}
		if !dropped {
			return nil, fmt.Errorf("the session is too large to save (%d bytes compressed, limit %d)", len(data), maxRemoteTranscript)
		}
	}
}

// parseRemoteTranscript decodes a gzipped JSONL transcript.
func parseRemoteTranscript(data []byte) ([]session.Message, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read saved session: %w", err)
	}
	defer func() { _ = zr.Close() }()
	var out []session.Message
	dec := json.NewDecoder(zr)
	for dec.More() {
		var m session.Message
		if err := dec.Decode(&m); err != nil {
			return nil, fmt.Errorf("read saved session: %w", err)
		}
		out = append(out, m)
	}
	return out, nil
}

// gitRunner runs git in dir; tests replace it.
type gitRunner func(dir string, args ...string) (string, error)

func execGit(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// collectRemoteInfo describes the session for the server: where it ran and
// the state of its repo (pushed or not), so teleport can warn.
func collectRemoteInfo(git gitRunner, dir, id, model string, msgs []session.Message) *pb.CodeSessionInfo {
	info := &pb.CodeSessionInfo{
		Id:       sanitizeSessionID(id),
		Title:    remoteTitle(msgs),
		Folder:   filepath.Base(dir),
		Model:    model,
		Messages: int32(len(msgs)),
	}
	if h, err := os.Hostname(); err == nil {
		info.Host = h
	}
	origin, err := git(dir, "remote", "get-url", "origin")
	if err != nil {
		return info
	}
	info.Repo = repoFromRemote(origin)
	if b, err := git(dir, "rev-parse", "--abbrev-ref", "HEAD"); err == nil && b != "HEAD" {
		info.Branch = b
	}
	info.Base = "main"
	if ref, err := git(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		info.Base = strings.TrimPrefix(ref, "origin/")
	}
	if h, err := git(dir, "rev-parse", "HEAD"); err == nil {
		info.HeadCommit = h
	}
	if st, err := git(dir, "status", "--porcelain"); err == nil {
		info.UncommittedChanges = st != ""
	}
	against := "@{u}"
	if _, err := git(dir, "rev-parse", "--abbrev-ref", "@{u}"); err != nil {
		against = "origin/" + info.Base
	}
	if n, err := git(dir, "rev-list", "--count", against+"..HEAD"); err == nil {
		if v, err := strconv.Atoi(n); err == nil {
			info.UnpushedCommits = int32(v)
		}
	}
	return info
}

// codeSessionStore is the server's session store; tests stub it.
type codeSessionStore interface {
	Save(ctx context.Context, info *pb.CodeSessionInfo, transcript []byte) error
	List(ctx context.Context, limit int) ([]*pb.CodeSessionInfo, error)
	Get(ctx context.Context, id string) (*pb.CodeSessionInfo, []byte, error)
	Delete(ctx context.Context, id string) error
}

// bffSessionStore talks to cai-bff, one connection per call.
type bffSessionStore struct{}

func (bffSessionStore) Save(ctx context.Context, info *pb.CodeSessionInfo, transcript []byte) error {
	conn, _, err := bffConn()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_, err = conn.Client.SaveCodeSession(ctx, &pb.SaveCodeSessionRequest{Info: info, Transcript: transcript})
	return err
}

func (bffSessionStore) List(ctx context.Context, limit int) ([]*pb.CodeSessionInfo, error) {
	conn, _, err := bffConn()
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	resp, err := conn.Client.ListCodeSessions(ctx, &pb.ListCodeSessionsRequest{Limit: int32(limit)})
	if err != nil {
		return nil, err
	}
	return resp.GetSessions(), nil
}

func (bffSessionStore) Get(ctx context.Context, id string) (*pb.CodeSessionInfo, []byte, error) {
	conn, _, err := bffConn()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = conn.Close() }()
	resp, err := conn.Client.GetCodeSession(ctx, &pb.GetCodeSessionRequest{Id: id})
	if err != nil {
		return nil, nil, err
	}
	return resp.GetInfo(), resp.GetTranscript(), nil
}

func (bffSessionStore) Delete(ctx context.Context, id string) error {
	conn, _, err := bffConn()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_, err = conn.Client.DeleteCodeSession(ctx, &pb.DeleteCodeSessionRequest{Id: id})
	return err
}

// remoteSyncer uploads a session after each turn, off the UI: the newest
// snapshot wins over one still waiting, and a failure is reported once.
type remoteSyncer struct {
	id, dir, model string
	store          codeSessionStore
	git            gitRunner
	// warn reports the first failure (stderr in -p mode); in the TUI it is
	// nil and the warning waits for takeWarning.
	warn func(string)

	mu       sync.Mutex
	pending  []session.Message
	has      bool
	running  bool
	failed   bool
	warning  string
	idle     chan struct{}
	saveTime time.Duration
}

func newRemoteSyncer(id, dir, model string, store codeSessionStore, git gitRunner) *remoteSyncer {
	return &remoteSyncer{id: sanitizeSessionID(id), dir: dir, model: model, store: store, git: git, saveTime: 30 * time.Second}
}

// Push queues msgs for upload.
func (s *remoteSyncer) Push(msgs []session.Message) {
	cp := append([]session.Message(nil), msgs...)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending, s.has = cp, true
	if !s.running {
		s.running = true
		s.idle = make(chan struct{})
		go s.loop(s.idle)
	}
}

func (s *remoteSyncer) loop(idle chan struct{}) {
	for {
		s.mu.Lock()
		if !s.has {
			s.running = false
			s.mu.Unlock()
			close(idle)
			return
		}
		msgs := s.pending
		s.pending, s.has = nil, false
		s.mu.Unlock()
		s.upload(msgs)
	}
}

func (s *remoteSyncer) upload(msgs []session.Message) {
	err := func() error {
		data, err := buildRemoteTranscript(msgs)
		if err != nil {
			return err
		}
		info := collectRemoteInfo(s.git, s.dir, s.id, s.model, msgs)
		ctx, cancel := context.WithTimeout(context.Background(), s.saveTime)
		defer cancel()
		return s.store.Save(ctx, info, data)
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.failed = false
		return
	}
	if s.failed {
		return // reported already; stay quiet until a save works again
	}
	s.failed = true
	msg := "Couldn't save the session to the server (" + remoteErr("save the session", err).Error() + "); it is still saved on this machine."
	if s.warn != nil {
		s.warn(msg)
		return
	}
	s.warning = msg
}

// takeWarning returns a failure not yet shown, once.
func (s *remoteSyncer) takeWarning() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.warning
	s.warning = ""
	return w
}

// Flush waits up to d for queued uploads, so the last turn is saved before
// the process exits.
func (s *remoteSyncer) Flush(d time.Duration) {
	s.mu.Lock()
	idle := s.idle
	running := s.running
	s.mu.Unlock()
	if !running || idle == nil {
		return
	}
	select {
	case <-idle:
	case <-time.After(d):
	}
}

// remoteSync is the session's syncer while saving is on (--remote or /remote).
var (
	remoteSyncMu sync.Mutex
	remoteSync   *remoteSyncer
	// codeRemote: --remote was given (or a teleported session continues).
	codeRemote bool
)

// startRemoteSync turns saving on for the session and returns the line to
// show the user.
func startRemoteSync(id, dir, model string, warn func(string)) string {
	remoteSyncMu.Lock()
	defer remoteSyncMu.Unlock()
	if remoteSync == nil {
		remoteSync = newRemoteSyncer(id, dir, model, bffSessionStore{}, execGit)
		remoteSync.warn = warn
	}
	return remoteSessionLine(remoteSync.id)
}

func remoteSessionLine(id string) string {
	return fmt.Sprintf("Remote session %s — continue anywhere: bai teleport %s", id, id)
}

func activeRemoteSync() *remoteSyncer {
	remoteSyncMu.Lock()
	defer remoteSyncMu.Unlock()
	return remoteSync
}

// persistSession saves the session locally (#82) and, when remote saving is
// on, queues the upload.
func persistSession(sessPath string, history []codeMessage) {
	msgs := toSessionMsgs(history)
	session.Save(sessPath, msgs) //nolint:errcheck
	if s := activeRemoteSync(); s != nil {
		s.Push(withToolCalls(msgs, history))
	}
}

// withToolCalls adds the assistant tool calls the local file leaves out, so
// the uploaded copy can tell which tool results read secret files.
func withToolCalls(msgs []session.Message, history []codeMessage) []session.Message {
	out := append([]session.Message(nil), msgs...)
	for i := range out {
		if i >= len(history) {
			break
		}
		for _, c := range history[i].ToolCalls {
			out[i].ToolCalls = append(out[i].ToolCalls, session.ToolCall{
				ID: c.ID, Type: c.Type,
				Function: session.FuncCall{Name: c.Function.Name, Arguments: c.Function.Arguments},
			})
		}
	}
	return out
}

// remoteErr turns a gRPC error into a message for the user, like agent runs'.
func remoteErr(op string, err error) error {
	if _, ok := status.FromError(err); !ok {
		return err
	}
	return agentRPCError(op, err)
}
