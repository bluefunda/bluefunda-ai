package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

const reverseVideo = "\x1b[7m" // how the textarea's cursor block is drawn

func sizedModel(t *testing.T) Model {
	t.Helper()
	withProfile(t, termenv.ANSI256)
	m := New(SessionConfig{ChatID: "chat-12345678"}, nil)
	nm, _ := m.Update(tea.WindowSizeMsg{Width: 70, Height: 20})
	return nm.(Model)
}

func applyMsg(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	nm, _ := m.Update(msg)
	return nm.(Model)
}

func firstInputLine(m Model) string { return strings.Split(m.textarea.View(), "\n")[0] }

func TestInputFocusedEmpty(t *testing.T) {
	m := sizedModel(t)
	if !m.textarea.Focused() {
		t.Fatal("idle input should take keys")
	}
	line := firstInputLine(m)
	if !strings.Contains(line, reverseVideo) {
		t.Errorf("focused: caret expected before the placeholder: %q", line)
	}
	if !strings.Contains(ansi.Strip(line), app.Current().Placeholder) {
		t.Errorf("focused: placeholder missing: %q", ansi.Strip(line))
	}
}

// Before: the textarea was never blurred, so a background window, history search or an
// approval prompt still drew the cursor block over the placeholder's first letter.
func TestInputUnfocusedEmptyShowsWholePlaceholderNoCaret(t *testing.T) {
	m := sizedModel(t)
	cases := map[string]Model{
		"terminal in background": applyMsg(t, m, tea.BlurMsg{}),
		"history search":         m.openHistorySearch().syncInput(),
	}
	ap := m
	ap.pendingApproval = &ApprovalRequestMsg{ToolName: "bash"}
	cases["approval prompt"] = ap.syncInput()
	mp := m
	mp.showModelPicker, mp.modelPickerItems = true, []ModelInfo{{Name: "groq"}}
	cases["model picker"] = mp.syncInput()

	for name, um := range cases {
		if um.textarea.Focused() {
			t.Errorf("%s: input should be blurred", name)
		}
		line := firstInputLine(um)
		if strings.Contains(line, reverseVideo) {
			t.Errorf("%s: no caret while unfocused: %q", name, line)
		}
		if name != "approval prompt" && !strings.Contains(ansi.Strip(line), app.Current().Placeholder) {
			t.Errorf("%s: whole placeholder expected: %q", name, ansi.Strip(line))
		}
	}
}

func TestInputNonEmptyNoPlaceholder(t *testing.T) {
	m := sizedModel(t)
	m.textarea.SetValue("hello")
	for name, um := range map[string]Model{"focused": m, "unfocused": applyMsg(t, m, tea.BlurMsg{})} {
		plain := ansi.Strip(um.textarea.View())
		if strings.Contains(plain, app.Current().Placeholder) || !strings.Contains(plain, "hello") {
			t.Errorf("%s with text: %q", name, plain)
		}
	}
	if !m.textarea.Focused() || strings.Count(firstInputLine(m), reverseVideo) != 1 {
		t.Error("focused with text keeps one caret")
	}
}

func TestInputRefocus(t *testing.T) {
	m := applyMsg(t, sizedModel(t), tea.BlurMsg{})
	if back := applyMsg(t, m, tea.FocusMsg{}); !back.textarea.Focused() {
		t.Error("focus report should refocus the input")
	}
	// A key press means the window has focus even without a focus report.
	typed := applyMsg(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if !typed.textarea.Focused() || typed.textarea.Value() != "x" {
		t.Errorf("typing after a missed focus report: focused=%v value=%q", typed.textarea.Focused(), typed.textarea.Value())
	}
}

func TestInputPlaceholderByState(t *testing.T) {
	m := sizedModel(t)
	s := m
	s.streaming = true
	if s = s.syncInput(); s.textarea.Placeholder != queuePlaceholder {
		t.Errorf("streaming placeholder = %q", s.textarea.Placeholder)
	}
	if !s.textarea.Focused() {
		t.Error("streaming: typing queues, so the input keeps the keys")
	}
	q := s
	q.queued = []queuedMsg{{text: "next"}}
	if q = q.syncInput(); q.textarea.Placeholder != "" {
		t.Errorf("queued: no placeholder, got %q", q.textarea.Placeholder)
	}
	if idle := m.syncInput(); idle.textarea.Placeholder != app.Current().Placeholder {
		t.Errorf("idle placeholder = %q", idle.textarea.Placeholder)
	}
}

func TestInputPlaceholderUnderPills(t *testing.T) {
	m := sizedModel(t)
	m.images = []Image{{Name: "image.png", Width: 10, Height: 10}}
	plain := ansi.Strip(m.renderInput())
	div := strings.Index(plain, "──")
	ph := strings.Index(plain, app.Current().Placeholder)
	if div < 0 || ph < div {
		t.Errorf("placeholder should show under the divider: %q", plain)
	}
}
