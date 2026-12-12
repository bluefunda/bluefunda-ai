package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

func keyRunes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func keyCtrl(t tea.KeyType) tea.KeyMsg { return tea.KeyMsg{Type: t} }

// sendPrompt submits text as if typed and sent with Enter.
func sendPrompt(m Model, text string) Model {
	m.textarea.SetValue(text)
	nm, _ := m.submitInput()
	m = nm.(Model)
	m, _ = update(m, StreamDoneMsg{})
	return m
}

// withTempHome points the app home dir at a temp dir.
func withTempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func TestHistoryPersistedAndReloaded(t *testing.T) {
	home := withTempHome(t)
	project := t.TempDir()

	m := newTestModel("").withPersistentHistory(project)
	if m.input.store == nil {
		t.Fatal("expected a history store")
	}
	m = sendPrompt(m, "first prompt")
	m = sendPrompt(m, "second prompt")
	m = sendPrompt(m, "second prompt") // consecutive duplicate: not saved again

	path := m.input.store.historyPath
	if !strings.HasPrefix(path, filepath.Join(home, app.Current().Dir, "history")) {
		t.Errorf("history path %q not under the app home dir", path)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("history file mode = %o, want 600", perm)
		}
	}
	data, _ := os.ReadFile(path)
	if n := strings.Count(string(data), "\n"); n != 2 {
		t.Errorf("history file has %d lines, want 2:\n%s", n, data)
	}

	// A new session in the same project sees the prompts; Up recalls them.
	m2 := newTestModel("").withPersistentHistory(project)
	if got := strings.Join(m2.inputHistory, "|"); got != "first prompt|second prompt" {
		t.Fatalf("reloaded history = %q", got)
	}
	m2, _ = update(m2, keyCtrl(tea.KeyUp))
	if got := m2.textarea.Value(); got != "second prompt" {
		t.Errorf("Up after reload = %q, want the last prompt", got)
	}

	// Another project has its own history.
	m3 := newTestModel("").withPersistentHistory(t.TempDir())
	if len(m3.inputHistory) != 0 {
		t.Errorf("other project sees history: %q", m3.inputHistory)
	}
}

func TestHistoryCapAndCompaction(t *testing.T) {
	dir := t.TempDir()
	store := newHistoryStoreAt(dir, "/proj")
	for i := range historyCompactAt + 5 {
		if err := store.append(fmt.Sprintf("p%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	// A duplicate run collapses on load.
	_ = store.append("dup")
	_ = store.append("dup")
	h, err := store.load()
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != historyMax {
		t.Fatalf("loaded %d entries, want %d", len(h), historyMax)
	}
	if h[len(h)-1] != "dup" || h[len(h)-2] == "dup" {
		t.Errorf("consecutive duplicates not collapsed: %q", h[len(h)-3:])
	}
	data, _ := os.ReadFile(store.historyPath)
	if n := strings.Count(string(data), "\n"); n != historyMax {
		t.Errorf("file not compacted: %d lines", n)
	}

	// In memory, the cap holds too.
	m := newTestModel("")
	for i := range historyMax + 10 {
		m.recordHistory(fmt.Sprintf("q%d", i))
	}
	m.recordHistory("   ")
	if len(m.inputHistory) != historyMax || m.inputHistory[0] != "q10" {
		t.Errorf("cap: len=%d first=%q", len(m.inputHistory), m.inputHistory[0])
	}
}

func TestHistoryLoadSkipsCorruptLines(t *testing.T) {
	dir := t.TempDir()
	store := newHistoryStoreAt(dir, "/proj")
	_ = store.append("good")
	f, _ := os.OpenFile(store.historyPath, os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString("{not json\n")
	_ = f.Close()
	_ = store.append("also good")
	h, err := store.load()
	if err != nil || strings.Join(h, "|") != "good|also good" {
		t.Errorf("load = %q, %v", h, err)
	}
}

func historyModel(entries ...string) Model {
	m := newTestModel("")
	m.inputHistory = entries
	return m
}

func TestHistorySearchMatchCycleAccept(t *testing.T) {
	m := historyModel("deploy staging", "run tests", "deploy prod", "fix lint", "deploy prod")
	m.textarea.SetValue("draft")

	m, _ = update(m, keyCtrl(tea.KeyCtrlR))
	if m.input.search == nil {
		t.Fatal("ctrl+r should open the search")
	}
	m, _ = update(m, keyRunes("DEP"))
	if got, _ := m.input.search.match(m.inputHistory); got != "deploy prod" {
		t.Fatalf("best match = %q, want most recent 'deploy prod'", got)
	}
	if !strings.Contains(m.View(), "deploy prod") {
		t.Error("search line should show the match")
	}
	if m.textarea.Value() != "draft" {
		t.Error("input must not change while searching")
	}

	// Ctrl+R again: older match, skipping the repeated "deploy prod".
	m, _ = update(m, keyCtrl(tea.KeyCtrlR))
	if got, _ := m.input.search.match(m.inputHistory); got != "deploy staging" {
		t.Fatalf("after ctrl+r = %q, want 'deploy staging'", got)
	}
	// No older match: stays.
	m, _ = update(m, keyCtrl(tea.KeyCtrlR))
	if got, _ := m.input.search.match(m.inputHistory); got != "deploy staging" {
		t.Fatalf("at oldest = %q", got)
	}

	// Backspace widens the query and restarts from the newest.
	m, _ = update(m, keyRunes("x"))
	if _, ok := m.input.search.match(m.inputHistory); ok {
		t.Error("'depx' should match nothing")
	}
	if !strings.Contains(m.View(), "no match") {
		t.Error("view should say there is no match")
	}
	m, _ = update(m, keyCtrl(tea.KeyBackspace))
	if got, _ := m.input.search.match(m.inputHistory); got != "deploy prod" {
		t.Fatalf("after backspace = %q", got)
	}

	// Enter accepts into the input without sending.
	sent := false
	m.submitFn = func(_, _, _ string, _ bool) <-chan StreamEvent { sent = true; return nil }
	m, _ = update(m, keyCtrl(tea.KeyEnter))
	if m.input.search != nil || m.textarea.Value() != "deploy prod" || sent || m.streaming {
		t.Errorf("enter: search=%v value=%q sent=%v", m.input.search != nil, m.textarea.Value(), sent)
	}
}

func TestHistorySearchTabAcceptsEscCancels(t *testing.T) {
	m := historyModel("alpha", "beta")
	m.textarea.SetValue("my draft")
	m, _ = update(m, keyCtrl(tea.KeyCtrlR))
	m, _ = update(m, keyRunes("al"))
	m, _ = update(m, keyCtrl(tea.KeyTab))
	if m.input.search != nil || m.textarea.Value() != "alpha" {
		t.Errorf("tab: value=%q", m.textarea.Value())
	}

	m.textarea.SetValue("my draft")
	m, _ = update(m, keyCtrl(tea.KeyCtrlR))
	m, _ = update(m, keyRunes("be"))
	m, _ = update(m, keyCtrl(tea.KeyEsc))
	if m.input.search != nil || m.textarea.Value() != "my draft" {
		t.Errorf("esc should restore the draft, got %q", m.textarea.Value())
	}
}

func TestStashPushPopCapAndPersist(t *testing.T) {
	withTempHome(t)
	project := t.TempDir()
	m := newTestModel("").withPersistentHistory(project)

	// Empty input and empty stash: a notice, nothing else.
	m, _ = update(m, keyCtrl(tea.KeyCtrlS))
	if !strings.Contains(m.View(), "No stashed prompts") {
		t.Error("expected a notice for an empty stash")
	}

	m.textarea.SetValue("first draft")
	m, _ = update(m, keyCtrl(tea.KeyCtrlS))
	if m.textarea.Value() != "" || len(m.input.stash) != 1 {
		t.Fatalf("stash: value=%q stash=%q", m.textarea.Value(), m.input.stash)
	}
	if !strings.Contains(m.View(), "Prompt stashed") {
		t.Error("expected a stashed notice")
	}
	m.textarea.SetValue("second draft")
	m, _ = update(m, keyCtrl(tea.KeyCtrlS))

	// Persisted: a new session sees both.
	m2 := newTestModel("").withPersistentHistory(project)
	if strings.Join(m2.input.stash, "|") != "first draft|second draft" {
		t.Fatalf("reloaded stash = %q", m2.input.stash)
	}

	// Pop: newest first.
	m, _ = update(m, keyCtrl(tea.KeyCtrlS))
	if m.textarea.Value() != "second draft" {
		t.Errorf("pop = %q", m.textarea.Value())
	}
	if !strings.Contains(m.View(), "restored") {
		t.Error("expected a restored notice")
	}
	// The notice goes away on the next key.
	m, _ = update(m, keyRunes("!"))
	if m.input.notice != "" {
		t.Error("notice should clear on the next key")
	}
	m.textarea.Reset()
	m, _ = update(m, keyCtrl(tea.KeyCtrlS))
	if m.textarea.Value() != "first draft" || len(m.input.stash) != 0 {
		t.Errorf("second pop = %q, stash %q", m.textarea.Value(), m.input.stash)
	}
	if _, err := os.Stat(m.input.store.stashPath); !os.IsNotExist(err) {
		t.Error("empty stash should remove the file")
	}

	// Cap.
	m.textarea.Reset()
	for i := range stashMax + 5 {
		m.textarea.SetValue(fmt.Sprintf("d%d", i))
		m, _ = update(m, keyCtrl(tea.KeyCtrlS))
	}
	if len(m.input.stash) != stashMax || m.input.stash[0] != "d5" {
		t.Errorf("cap: len=%d first=%q", len(m.input.stash), m.input.stash[0])
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(m.input.store.stashPath)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("stash file mode: %v %v", info, err)
		}
	}
}

func TestEditorCommandChoice(t *testing.T) {
	orig := lookPath
	defer func() { lookPath = orig }()
	lookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }

	t.Setenv("VISUAL", "code --wait")
	t.Setenv("EDITOR", "nano")
	cmd, err := editorCommand("/tmp/p.md")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cmd.Args, " "); got != "/usr/bin/code --wait /tmp/p.md" {
		t.Errorf("VISUAL cmd = %q", got)
	}

	t.Setenv("VISUAL", "")
	cmd, _ = editorCommand("/tmp/p.md")
	if got := strings.Join(cmd.Args, " "); got != "/usr/bin/nano /tmp/p.md" {
		t.Errorf("EDITOR cmd = %q", got)
	}

	t.Setenv("EDITOR", "")
	cmd, _ = editorCommand("/tmp/p.md")
	want := "/usr/bin/vi /tmp/p.md"
	if runtime.GOOS == "windows" {
		want = "/usr/bin/notepad /tmp/p.md"
	}
	if got := strings.Join(cmd.Args, " "); got != want {
		t.Errorf("fallback cmd = %q, want %q", got, want)
	}

	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	if _, err := editorCommand("/tmp/p.md"); !errors.Is(err, errNoEditor) {
		t.Errorf("missing editor err = %v", err)
	}
}

func TestCtrlGEditsInput(t *testing.T) {
	origExec, origLook := execProcess, lookPath
	defer func() { execProcess, lookPath = origExec, origLook }()
	lookPath = func(name string) (string, error) { return name, nil }
	t.Setenv("VISUAL", "myeditor")

	var ran *exec.Cmd
	var callback tea.ExecCallback
	execProcess = func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
		ran, callback = c, fn
		return nil
	}

	m := newTestModel("")
	m.textarea.SetValue("draft text")
	m, _ = update(m, keyCtrl(tea.KeyCtrlG))
	if ran == nil {
		t.Fatal("editor not started")
	}
	if ran.Args[0] != "myeditor" || len(ran.Args) != 2 {
		t.Fatalf("args = %q", ran.Args)
	}
	path := ran.Args[1]
	if data, _ := os.ReadFile(path); string(data) != "draft text" {
		t.Errorf("temp file = %q, want the input", data)
	}
	if !m.input.editing || m.View() != "" {
		t.Error("view should be empty while the editor runs")
	}

	// The "editor" saves new text; the callback reads it back.
	if err := os.WriteFile(path, []byte("edited\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	msg := callback(nil)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("temp file should be removed")
	}
	m, _ = update(m, msg)
	if m.input.editing {
		t.Error("editing should end")
	}
	if got := m.textarea.Value(); got != "edited\nsecond line" {
		t.Errorf("input = %q", got)
	}
	if !strings.Contains(m.View(), "second line") {
		t.Error("view should redraw with the edited input")
	}

	// Editor failure keeps the input and shows an error.
	m.textarea.SetValue("keep me")
	m, _ = update(m, keyCtrl(tea.KeyCtrlG))
	m, _ = update(m, callback(errors.New("exit status 1")))
	if m.textarea.Value() != "keep me" || !strings.Contains(m.View(), "Editor failed") {
		t.Errorf("failure: value=%q", m.textarea.Value())
	}
}

func TestCtrlGNoEditor(t *testing.T) {
	origLook := lookPath
	defer func() { lookPath = origLook }()
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	m := newTestModel("")
	m.textarea.SetValue("x")
	m, cmd := update(m, keyCtrl(tea.KeyCtrlG))
	if m.input.editing {
		t.Error("should not be editing")
	}
	_ = cmd
	if !strings.Contains(m.View(), "no editor found") || m.textarea.Value() != "x" {
		t.Error("expected a no-editor notice and the input kept")
	}
}

func TestLooksSecret(t *testing.T) {
	for _, s := range []string{
		"!export GITHUB_TOKEN=abc123",
		"!export AWS_SECRET_ACCESS_KEY=wJalrXUtnFEMI",
		"set password: hunter2 for the test user",
		"DB_PASSWORD = s3cret",
		"!curl -H 'Authorization: Bearer abcdefghijklmnop1234' https://x",
		"use ghp_abcdefghijklmnopqrstuvwxyz0123 to push",
		"key is sk-proj-abcdefghijklmnopqrstuv",
		"AKIAIOSFODNN7EXAMPLE is the key id",
		"token eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.sig",
		"-----BEGIN OPENSSH PRIVATE KEY-----",
	} {
		if !looksSecret(s) {
			t.Errorf("looksSecret(%q) = false, want true", s)
		}
	}
	for _, s := range []string{
		"fix the failing test in internal/auth",
		"!go test ./...",
		"rename the token variable to accessToken",
		"why does the password reset flow fail?",
	} {
		if looksSecret(s) {
			t.Errorf("looksSecret(%q) = true, want false", s)
		}
	}
}

// A prompt that looks like it holds a credential is recalled this session
// but never written to the history file.
func TestHistoryKeepsSecretsOffDisk(t *testing.T) {
	withTempHome(t)
	m := newTestModel("").withPersistentHistory(t.TempDir())
	m = sendPrompt(m, "first prompt")
	m = sendPrompt(m, "!export GITHUB_TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123")

	if got := m.inputHistory[len(m.inputHistory)-1]; !strings.Contains(got, "GITHUB_TOKEN") {
		t.Errorf("in-session history lost the prompt: %q", m.inputHistory)
	}
	data, _ := os.ReadFile(m.input.store.historyPath)
	if strings.Contains(string(data), "ghp_") || !strings.Contains(string(data), "first prompt") {
		t.Errorf("history file:\n%s", data)
	}
}
