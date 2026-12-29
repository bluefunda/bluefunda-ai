package tui

import "testing"

func TestModelSwitchEventChangesTheSessionModel(t *testing.T) {
	m := newTestModel("")
	m.ready = true
	m.streaming = true
	m.handleStreamEvent(StreamEvent{Kind: "model_switch", Model: "strong", Summary: "Switched to strong for this session because the last attempts didn't work. /model to change."})
	if m.cfg.Model != "strong" {
		t.Errorf("model = %q, want strong", m.cfg.Model)
	}
	if !lastMessageContains(m, "Switched to strong") {
		t.Errorf("the switch was not announced: %+v", m.messages)
	}
}
