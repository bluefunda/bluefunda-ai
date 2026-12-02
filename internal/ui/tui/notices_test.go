package tui

import "testing"

func TestNoticesAreShownAndPollingContinues(t *testing.T) {
	m := New(SessionConfig{ChatID: "chat-12345678", NoticesFn: func() []string { return nil }}, nil)
	before := len(m.messages)
	next, cmd := m.Update(noticesMsg{"Background run agent-batch-1 completed"})
	nm := next.(Model)
	if len(nm.messages) != before+1 || nm.messages[len(nm.messages)-1].Content != "Background run agent-batch-1 completed" {
		t.Fatalf("messages = %+v", nm.messages)
	}
	if cmd == nil {
		t.Error("polling should continue after a notice")
	}
	if pollNoticesCmd(nil) != nil {
		t.Error("no NoticesFn, no polling")
	}
}
