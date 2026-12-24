package session

import (
	"testing"
	"time"
)

func TestLatestSkipsRunsWithoutAnAnswer(t *testing.T) {
	now := time.Now()
	infos := []Info{
		{ID: "failed-run", UpdatedAt: now, Answers: 0},                // "continue" that hit a rate limit
		{ID: "real-work", UpdatedAt: now.Add(-time.Hour), Answers: 7}, // the conversation to continue
		{ID: "older", UpdatedAt: now.Add(-2 * time.Hour), Answers: 3},
	}
	got, ok := Latest(infos)
	if !ok || got.ID != "real-work" {
		t.Fatalf("Latest = %q, %v; want real-work", got.ID, ok)
	}
}

func TestLatestFallsBackToTheNewest(t *testing.T) {
	got, ok := Latest([]Info{{ID: "a"}, {ID: "b"}})
	if !ok || got.ID != "a" {
		t.Fatalf("Latest = %q, %v; want a", got.ID, ok)
	}
	if _, ok := Latest(nil); ok {
		t.Fatal("no sessions: want ok false")
	}
}

func TestCountAnswers(t *testing.T) {
	msgs := []Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "  "}, // a tool-call step with no text
		{Role: "assistant", Content: "hello"},
		{Role: "tool", Content: "result"},
		{Role: "assistant", Content: "done"},
	}
	if got := countAnswers(msgs); got != 2 {
		t.Fatalf("countAnswers = %d, want 2", got)
	}
}
