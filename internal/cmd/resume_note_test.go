package cmd

import (
	"strings"
	"testing"
	"time"

	"github.com/bluefunda/bluefunda-ai/internal/session"
)

func TestResumeNote(t *testing.T) {
	if got := resumeNote("abc", nil, session.Info{}); got != "" {
		t.Fatalf("a new session has no note, got %q", got)
	}
	history := []codeMessage{
		{Role: "user", Content: "fix the build"},
		{Role: "assistant", Content: "done"},
		{Role: "user", Content: "now add tests"},
		{Role: "assistant", Content: "added"},
	}
	at := time.Date(2026, 12, 24, 9, 30, 0, 0, time.Local)
	got := resumeNote("b4c543d2-1111-2222", history, session.Info{UpdatedAt: at})
	want := "Resumed session b4c543d2 · 2 earlier prompts · last used 2026-12-24 09:30"
	if got != want {
		t.Fatalf("resumeNote = %q, want %q", got, want)
	}
}

func TestResumeNoteSaysWhenOnlyTheLastMessagesShow(t *testing.T) {
	var history []codeMessage
	for i := 0; i < 15; i++ {
		history = append(history, codeMessage{Role: "user", Content: "q"}, codeMessage{Role: "assistant", Content: "a"})
	}
	if got := resumeNote("s", history, session.Info{}); !strings.Contains(got, "showing the last 20 messages") {
		t.Fatalf("resumeNote = %q, want the truncation hint", got)
	}
}
