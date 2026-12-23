package cmd

import (
	"testing"

	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

// At a step boundary — history ending in the round's tool results — queued
// messages are appended as user messages, before the next model request, and
// the TUI is told which ones were taken.
func TestInjectSteeringAtStepBoundary(t *testing.T) {
	orig := takeSteering
	t.Cleanup(func() { takeSteering = orig })
	queue := []tui.SteerMsg{{ID: 4, Text: "/Users/me/bluefunda-ai is the repo"}, {ID: 5, Text: "and skip the tests"}}
	takeSteering = func() []tui.SteerMsg { out := queue; queue = nil; return out }

	history := []codeMessage{
		{Role: "user", Content: "fix the bug"},
		{Role: "assistant", ToolCalls: []codeToolCall{{ID: "c1", Function: codeFuncCall{Name: "list_dir"}}}},
		{Role: "tool", ToolCallID: "c1", Content: "path resolves outside the workspace"},
	}
	ch := make(chan tui.StreamEvent, 4)
	got, added := injectSteering(history, ch)
	if !added || len(got) != 5 {
		t.Fatalf("added=%v len=%d; want both messages appended", added, len(got))
	}
	if got[2].Role != "tool" || got[3].Role != "user" || got[3].Content != "/Users/me/bluefunda-ai is the repo" || got[4].Content != "and skip the tests" {
		t.Errorf("history tail = %+v; want the tool result, then the two user messages", got[2:])
	}
	ev := <-ch
	if ev.Kind != "steered" || len(ev.SteerIDs) != 2 || ev.SteerIDs[0] != 4 || ev.SteerIDs[1] != 5 {
		t.Errorf("event = %+v; want steered with ids 4, 5", ev)
	}

	// Nothing queued: history unchanged, no event.
	again, added := injectSteering(got, ch)
	if added || len(again) != len(got) || len(ch) != 0 {
		t.Errorf("empty queue changed something: added=%v len=%d events=%d", added, len(again), len(ch))
	}
}
