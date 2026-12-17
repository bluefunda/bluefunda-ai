package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluefunda/bluefunda-ai/internal/session"
)

// The run's conversation lands in the hidden ref next to its branch, one file
// per round, with secrets masked; bai teleport resumes it from there.
func TestRunAgent_SavesTheConversationNextToTheBranch(t *testing.T) {
	f := newFixture(t, "readme")
	if _, err := f.r.RunAgent(context.Background(), docsInput()); err != nil {
		t.Fatal(err)
	}
	ref := session.RemoteRef("bai/docs-sync")
	if files := run(t, f.origin, "ls-tree", "--name-only", ref); files != "round-1.jsonl" {
		t.Fatalf("transcript files = %q", files)
	}
	got := run(t, f.origin, "show", ref+":round-1.jsonl")
	if !strings.Contains(got, `"content":"Update the docs"`) || !strings.Contains(got, "Updated README.md") ||
		!strings.Contains(got, `"name":"read_file"`) {
		t.Errorf("transcript = %s", got)
	}
	if strings.Contains(got, "ghp_abcdefghijklmnopqrstuvwxyz0123") || !strings.Contains(got, "token ***") {
		t.Errorf("the token was not masked: %s", got)
	}
	// It's no branch: only bai/docs-sync and main are.
	if branches := run(t, f.origin, "branch", "--format=%(refname:short)"); branches != "bai/docs-sync\nmain" {
		t.Errorf("branches = %q", branches)
	}

	// A later round adds round-2 on top.
	in := docsInput()
	in.Continue = true
	if _, err := f.r.RunAgent(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if files := run(t, f.origin, "ls-tree", "--name-only", ref); files != "round-1.jsonl\nround-2.jsonl" {
		t.Errorf("after round 2: %q", files)
	}
}

// Without a session (bai saved none), the branch is still pushed.
func TestRunAgent_NoSessionStillPushes(t *testing.T) {
	f := newFixture(t, "readme")
	empty := t.TempDir()
	f.r.SessionDir = func(string) string { return filepath.Join(empty, "none") }
	f.r.Env = append(f.r.Env[:len(f.r.Env)-1], "FAKE_SESSION_DIR=")
	res, err := f.r.RunAgent(context.Background(), docsInput())
	if err != nil || !res.Pushed {
		t.Fatalf("res %+v err %v", res, err)
	}
	if out, _ := os.ReadDir(empty); len(out) != 0 {
		t.Errorf("unexpected files: %v", out)
	}
}

func TestCleanTranscript(t *testing.T) {
	long := strings.Repeat("x", maxTranscriptMessage+100)
	raw := strings.Join([]string{
		`{"role":"user","content":"deploy with AKIAABCDEFGHIJKLMNOP and password=hunter22"}`,
		`not json`,
		`{"role":"tool","content":"` + long + `","tool_call_id":"c1"}`,
		`{"role":"assistant","content":"done","tool_calls":[{"id":"c2","type":"function","function":{"name":"bash","arguments":"Authorization: Bearer abcdefghijklmnopqrstuvwxyz"}}]}`,
	}, "\n")
	got := string(cleanTranscript([]byte(raw)))
	for _, secret := range []string{"AKIAABCDEFGHIJKLMNOP", "hunter22", "abcdefghijklmnopqrstuvwxyz"} {
		if strings.Contains(got, secret) {
			t.Errorf("%q not masked: %s", secret, got)
		}
	}
	if strings.Contains(got, "not json") || strings.Count(got, "\n") != 3 {
		t.Errorf("lines = %q", got)
	}
	if !strings.Contains(got, "trimmed by bai-runner") || len(got) > 3*maxTranscriptMessage {
		t.Errorf("long message not trimmed (%d bytes)", len(got))
	}
}

// bai saves in HOME/.bai/sessions/<hash of its working directory>; the
// runner looks there with Env's HOME.
func TestSessionDirFollowsBai(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	r := &Runner{Env: []string{"PATH=/bin", "HOME=" + home}}
	real, _ := filepath.EvalSymlinks(repo)
	if got, want := r.sessionDir(repo), session.DirFor(home, ".bai", real); got != want {
		t.Errorf("sessionDir = %q, want %q", got, want)
	}
}
