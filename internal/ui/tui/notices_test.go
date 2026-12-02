package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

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

func TestPromptCommandWithRunWhenEmpty(t *testing.T) {
	m := newTestModel("")
	var sent string
	m.submitFn = func(_, _, input string, _ bool) <-chan StreamEvent {
		sent = input
		ch := make(chan StreamEvent)
		close(ch)
		return ch
	}
	ran := false
	m.cfg.CustomCommands = []SlashCommand{{
		Name: "/agent", Prompt: "Do in background: $ARGUMENTS",
		Run: func(string) (string, error) { ran = true; return "your runs", nil },
	}}

	// Nothing after the command: Run, no prompt to the model.
	m.textarea.SetValue("/agent")
	m, cmd := update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("empty /agent should run its handler")
	}
	if msg, ok := cmd().(slashRunDoneMsg); !ok || msg.output != "your runs" || !ran || sent != "" {
		t.Fatalf("empty /agent: ran=%v sent=%q msg=%+v", ran, sent, msg)
	}

	// Text after the command: the prompt goes to the model.
	ran = false
	m = runSlash(t, m, "/agent refresh the docs")
	if ran || sent != "Do in background: refresh the docs" {
		t.Errorf("/agent with text: ran=%v sent=%q", ran, sent)
	}
}
