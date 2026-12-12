package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestBtwQuestion(t *testing.T) {
	tests := []struct {
		in, q string
		ok    bool
	}{
		{"/btw what is x?", "what is x?", true},
		{"  /btw   spaced  ", "spaced", true},
		{"/btw", "", true},
		{"/btwx foo", "", false},
		{"btw foo", "", false},
		{"/retry", "", false},
	}
	for _, tt := range tests {
		q, ok := btwQuestion(tt.in)
		if q != tt.q || ok != tt.ok {
			t.Errorf("btwQuestion(%q) = %q, %v; want %q, %v", tt.in, q, ok, tt.q, tt.ok)
		}
	}
}

// TestBtw_WhileStreaming asks a side question mid-turn: it goes to BtwFn,
// leaves the turn, the queue and the conversation alone, shows a pending
// indicator, and its answer is drawn as an aside.
func TestBtw_WhileStreaming(t *testing.T) {
	m := streamingModel()
	submitted := false
	m.submitFn = func(_, _, _ string, _ bool) <-chan StreamEvent {
		submitted = true
		return nil
	}
	var gotModel, gotQ string
	m.cfg.BtwFn = func(model, q string) (string, error) {
		gotModel, gotQ = model, q
		return "It's **42**.", nil
	}
	before := len(m.messages)

	m.textarea.SetValue("/btw what was the answer?")
	m, cmd := update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.streaming || submitted || len(m.queued) != 0 {
		t.Fatalf("streaming=%v submitted=%v queued=%q; /btw must not touch the turn", m.streaming, submitted, m.queued)
	}
	if len(m.messages) != before || m.textarea.Value() != "" {
		t.Fatalf("messages %d→%d, input %q; want nothing added and the input cleared", before, len(m.messages), m.textarea.Value())
	}
	if v := m.View(); !strings.Contains(v, "btw › what was the answer?") {
		t.Errorf("pending indicator missing:\n%s", v)
	}

	msg := findBtwDone(t, cmd)
	if gotModel != "test" || gotQ != "what was the answer?" {
		t.Errorf("BtwFn(%q, %q), want the session model and the question", gotModel, gotQ)
	}
	m, _ = update(m, msg)
	if len(m.btwPending) != 0 {
		t.Errorf("pending = %q after the answer", m.btwPending)
	}
	last := m.messages[len(m.messages)-1]
	if last.Role != RoleSystem || last.aside != "what was the answer?" {
		t.Fatalf("answer message = %+v, want a system aside", last)
	}
	for _, msg := range m.messages {
		if msg.Role == RoleUser {
			t.Errorf("a user message was added: %q", msg.Content)
		}
	}
	if !m.streaming {
		t.Error("the turn should still be running")
	}
	out := ansi.Strip(m.renderMessageAt(len(m.messages)-1, 76))
	if !strings.Contains(out, "btw › what was the answer?") || !strings.Contains(out, "│") || !strings.Contains(out, "42") {
		t.Errorf("aside rendering:\n%s", out)
	}
	// /copy and Ctrl+Y take the conversation's last message, not the aside.
	if got, _ := nthMessageFromEnd(m.messages, 1); got.aside != "" {
		t.Error("the aside should not count as a conversation message")
	}
}

func TestBtw_Idle_ErrorAndUsage(t *testing.T) {
	m := newTestModel("")
	m.cfg.BtwFn = func(_, _ string) (string, error) { return "", errors.New("offline") }

	m.textarea.SetValue("/btw")
	m, cmd := update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil && len(m.btwPending) != 0 {
		t.Fatal("bare /btw should not ask anything")
	}
	if last := m.messages[len(m.messages)-1]; !strings.Contains(last.Content, "Usage: /btw") {
		t.Errorf("bare /btw: %q", last.Content)
	}

	m.textarea.SetValue("/btw why?")
	m, cmd = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = update(m, findBtwDone(t, cmd))
	if last := m.messages[len(m.messages)-1]; last.aside != "why?" || !strings.Contains(last.Content, "offline") {
		t.Errorf("error answer = %+v", last)
	}
}

func TestBtw_NotAvailable(t *testing.T) {
	m := newTestModel("")
	m.textarea.SetValue("/btw anything")
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if last := m.messages[len(m.messages)-1]; !strings.Contains(last.Content, "not available") {
		t.Errorf("without BtwFn: %q", last.Content)
	}
}

// findBtwDone runs cmd (and any batch it returns) and returns the
// btwDoneMsg it produces.
func findBtwDone(t *testing.T, cmd tea.Cmd) btwDoneMsg {
	t.Helper()
	var found *btwDoneMsg
	var walk func(tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil || found != nil {
			return
		}
		switch msg := c().(type) {
		case btwDoneMsg:
			found = &msg
		case tea.BatchMsg:
			for _, cc := range msg {
				walk(cc)
			}
		}
	}
	walk(cmd)
	if found == nil {
		t.Fatal("no btwDoneMsg from the command")
	}
	return *found
}
