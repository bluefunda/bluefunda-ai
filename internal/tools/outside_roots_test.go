package tools

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// outsideSetup makes a workspace repo and a sibling repo with a file, chdirs into the
// workspace, and clears roots, approver and declined folders.
func outsideSetup(t *testing.T) (sibling, file string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ws := filepath.Join(base, "ws")
	sibling = filepath.Join(base, "other")
	for _, d := range []string{filepath.Join(ws, ".git"), filepath.Join(sibling, ".git"), filepath.Join(sibling, "pkg")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	file = filepath.Join(sibling, "pkg", "a.go")
	if err := os.WriteFile(file, []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(ws)
	t.Setenv("HOME", filepath.Join(base, "home"))
	SetExtraRoots(nil)
	SetOutsideRootApprover(nil)
	outsideMu.Lock()
	outsideDeclined = map[string]bool{}
	outsideMu.Unlock()
	ResetFailureGuard()
	t.Cleanup(func() { SetExtraRoots(nil); SetOutsideRootApprover(nil); ResetFailureGuard() })
	return sibling, file
}

func TestOutsideRoot_YesAddsTheRepoAndRetries(t *testing.T) {
	sibling, file := outsideSetup(t)
	var asked []string
	SetOutsideRootApprover(func(dir string) bool { asked = append(asked, dir); return true })

	out, err := Execute("read_file", `{"path":"`+file+`"}`)
	if err != nil || !strings.Contains(out, "package pkg") {
		t.Fatalf("read after allowing: %q, %v", out, err)
	}
	if len(asked) != 1 || asked[0] != sibling {
		t.Fatalf("asked %v, want the repo root %s", asked, sibling)
	}
	if roots := ExtraRoots(); len(roots) != 1 || roots[0] != sibling {
		t.Fatalf("extra roots %v", roots)
	}
	// Allowed for the session: no second question.
	if _, err := Execute("read_file", `{"path":"`+file+`"}`); err != nil || len(asked) != 1 {
		t.Fatalf("second read: %v, asked %d times", err, len(asked))
	}
}

func TestOutsideRoot_NoReturnsTheHintAndDoesNotAskAgain(t *testing.T) {
	sibling, file := outsideSetup(t)
	asked := 0
	SetOutsideRootApprover(func(string) bool { asked++; return false })
	for i := 0; i < 2; i++ {
		_, err := Execute("read_file", `{"path":"`+file+`"}`)
		if err == nil || !strings.Contains(err.Error(), "resolves outside the workspace root") ||
			!strings.Contains(err.Error(), "bai --add-dir "+sibling) {
			t.Fatalf("declined: %v", err)
		}
	}
	if asked != 1 {
		t.Fatalf("asked %d times, want once per folder", asked)
	}
}

func TestOutsideRoot_HeadlessReturnsTheHint(t *testing.T) {
	_, file := outsideSetup(t)
	_, err := Execute("read_file", `{"path":"`+file+`"}`)
	if err == nil || !strings.Contains(err.Error(), "ask the user which folder to use") {
		t.Fatalf("no approver: %v", err)
	}
	if len(ExtraRoots()) != 0 {
		t.Fatal("nothing should be added without asking")
	}
}

func TestOutsideRoot_HomeAndRootAreTooBroad(t *testing.T) {
	outsideSetup(t)
	home := os.Getenv("HOME")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	asked := 0
	SetOutsideRootApprover(func(string) bool { asked++; return true })
	for _, p := range []string{home, "/", filepath.Dir(home)} {
		_, err := Execute("list_dir", `{"path":"`+p+`"}`)
		if err == nil || !strings.Contains(err.Error(), "too broad") {
			t.Errorf("%s: %v", p, err)
		}
	}
	if asked != 0 {
		t.Fatalf("asked %d times for home/root folders", asked)
	}
}

func TestFailureGuard(t *testing.T) {
	g := &failureGuard{now: time.Now}
	errPath := errors.New(`path "x" resolves outside the workspace root "/w"`)
	other := errors.New("boom")

	if note := g.observe("list_dir", errPath); note != "" {
		t.Fatalf("first failure: %q", note)
	}
	if note := g.observe("list_dir", errPath); !strings.Contains(note, "2 times in a row") {
		t.Fatalf("second same-tool failure: %q", note)
	}
	g.observe("bash", nil) // a success resets
	if note := g.observe("bash", other); note != "" {
		t.Fatalf("after success: %q", note)
	}

	// Three path errors from different tools.
	g2 := &failureGuard{now: time.Now}
	g2.observe("list_dir", errPath)
	g2.observe("read_file", errPath)
	if note := g2.observe("search_content", errors.New("no such file or directory")); !strings.Contains(note, "3 times") {
		t.Fatalf("three path errors: %q", note)
	}

	// A long pause starts over.
	clock := time.Now()
	g3 := &failureGuard{now: func() time.Time { return clock }}
	g3.observe("bash", other)
	clock = clock.Add(failureGuardIdle + time.Second)
	if note := g3.observe("bash", other); note != "" {
		t.Fatalf("after a pause: %q", note)
	}
}

func TestExecuteAppendsTheFailureNote(t *testing.T) {
	outsideSetup(t)
	_, err1 := Execute("read_file", `{"path":"does-not-exist.go"}`)
	_, err2 := Execute("read_file", `{"path":"does-not-exist-2.go"}`)
	if err1 == nil || strings.Contains(err1.Error(), "Stop trying") {
		t.Fatalf("first: %v", err1)
	}
	if err2 == nil || !strings.Contains(err2.Error(), "Stop trying variations") {
		t.Fatalf("second: %v", err2)
	}
}

// Paths the user typed (@mentions) and product tool packs keep the strict boundary: no question.
func TestConfineToWorkspaceStaysStrict(t *testing.T) {
	_, file := outsideSetup(t)
	asked := 0
	SetOutsideRootApprover(func(string) bool { asked++; return true })
	if _, err := ConfineToWorkspace(file); err == nil || asked != 0 {
		t.Fatalf("ConfineToWorkspace: err=%v asked=%d", err, asked)
	}
}
