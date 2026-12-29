package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestActivityLineShowsAToolCallBeingWritten(t *testing.T) {
	m := newTestModel("")
	m.ready = true
	m.streaming = true
	m.turnStart = time.Now()
	m.handleStreamEvent(StreamEvent{Kind: "chunk", Chunk: "Let me fix that."})
	if got := ansi.Strip(m.renderActivity()); !strings.Contains(got, "writing") {
		t.Fatalf("activity = %q", got)
	}
	m.handleStreamEvent(StreamEvent{Kind: "tool_writing", Summary: "writing · edit_file src/app.js (2.1 KB)"})
	if got := ansi.Strip(m.renderActivity()); !strings.Contains(got, "writing · edit_file src/app.js (2.1 KB)") {
		t.Fatalf("activity = %q", got)
	}
	m.handleStreamEvent(StreamEvent{Kind: "tool_call", ToolID: "1", ToolName: "edit_file", ToolArgs: `{"path":"src/app.js"}`})
	if got := ansi.Strip(m.renderActivity()); strings.Contains(got, "2.1 KB") {
		t.Fatalf("the progress stayed after the call arrived: %q", got)
	}
}
