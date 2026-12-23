package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func lastSystemText(m Model) string {
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].Role == RoleSystem {
			return m.messages[i].Content
		}
	}
	return ""
}

// "/model" typed in full and Enter: it runs on the first press (the model list
// loads), not only fills the input.
func TestSlashEnterRunsTypedCommandAtOnce(t *testing.T) {
	m := newTestModel("")
	called := false
	m.cfg.ListModelsFn = func() ([]ModelInfo, error) { called = true; return nil, nil }
	m.textarea.SetValue("/model")
	m.updateSlashMenu()
	m, cmd := update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if lastSystemText(m) != "Loading models…" || cmd == nil {
		t.Fatalf("last system message = %q; want the model list loading on the first Enter", lastSystemText(m))
	}
	cmd()
	if !called || m.textarea.Value() != "" {
		t.Errorf("called=%v input=%q; want the list requested and the input cleared", called, m.textarea.Value())
	}
}

// Picking a suggestion with the arrows and pressing Enter runs it.
func TestSlashEnterRunsHighlightedSuggestion(t *testing.T) {
	m := newTestModel("")
	m.textarea.SetValue("/h")
	m.updateSlashMenu()
	for i, c := range m.slashMatches {
		if c.Name == "/help" {
			m.slashIdx = i
		}
	}
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.showSlash || m.textarea.Value() != "" || !strings.Contains(lastSystemText(m), "Enter") {
		t.Errorf("menu=%v input=%q last=%q; want /help run on the first Enter", m.showSlash, m.textarea.Value(), lastSystemText(m))
	}
}

// A command that needs an argument is filled in with a space and waits.
func TestSlashEnterWaitsForArgument(t *testing.T) {
	m := newTestModel("")
	before := len(m.messages)
	m.textarea.SetValue("/resume")
	m.updateSlashMenu()
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.textarea.Value() != "/resume " || len(m.messages) != before {
		t.Errorf("input=%q messages=%d→%d; want \"/resume \" and nothing run", m.textarea.Value(), before, len(m.messages))
	}
}

// Tab only completes, even for a command that runs bare.
func TestSlashTabOnlyCompletes(t *testing.T) {
	m := newTestModel("")
	before := len(m.messages)
	m.textarea.SetValue("/hel")
	m.updateSlashMenu()
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.textarea.Value() != "/help" || len(m.messages) != before {
		t.Errorf("input=%q messages=%d→%d; want /help filled in, not run", m.textarea.Value(), before, len(m.messages))
	}
}

// Custom (.bai/commands) commands run on the first Enter too.
func TestSlashEnterRunsCustomCommand(t *testing.T) {
	m := newTestModel("")
	var sent string
	m.submitFn = func(_, _, input string, _ bool) <-chan StreamEvent {
		sent = input
		ch := make(chan StreamEvent)
		close(ch)
		return ch
	}
	m.cfg.CustomCommands = []SlashCommand{{Name: "/review", Description: "Review the diff", Prompt: "Review the current diff."}}
	m.textarea.SetValue("/rev")
	m.updateSlashMenu()
	for i, c := range m.slashMatches {
		if c.Name == "/review" {
			m.slashIdx = i
		}
	}
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(sent, "Review the current diff.") {
		t.Errorf("sent = %q; want the custom command's prompt sent on the first Enter", sent)
	}
}
