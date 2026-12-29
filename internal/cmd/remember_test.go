package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluefunda/bluefunda-ai/internal/memory"
)

func TestRememberedNoteReachesTheSessionOnce(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	// A running session: context, then a turn.
	history := append(buildContextHistory(dir),
		codeMessage{Role: "user", Content: "fix the build"},
		codeMessage{Role: "assistant", Content: "done"})
	turnStart := len(history) // where a /rewind point for the next turn sits

	// /remember writes the file and hands the note to the session.
	note := "deploys go through gitops"
	if err := memory.AppendNote(memory.UserNotesPath(), note, time.Now()); err != nil {
		t.Fatal(err)
	}
	history = addRememberedNote(history, note)

	last := history[len(history)-1]
	if last.Role != "system" || !strings.Contains(last.Content, note) {
		t.Fatalf("the note is not in the session's context: %+v", last)
	}
	if history[turnStart-1].Content != "done" {
		t.Error("earlier messages moved: /rewind positions would break")
	}

	// Resuming the saved session: system messages are dropped and the
	// context is rebuilt from the files, so the note appears exactly once.
	resumed := append(buildContextHistory(dir), fromSessionMsgs(toSessionMsgs(history))...)
	n := 0
	for _, m := range resumed {
		n += strings.Count(m.Content, note)
	}
	if n != 1 {
		t.Errorf("the note appears %d times after resume, want 1", n)
	}
}
