package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// queuePlaceholder is the input's placeholder while a turn runs: what's typed then is queued
// and sent when the turn ends.
const queuePlaceholder = "Queue another message…"

// inputTakesKeys reports whether typing goes to the input box right now. It doesn't while
// the terminal window is in the background, while Ctrl+R history search, the model picker,
// an approval prompt or a question has the keys (unless that prompt is collecting a typed
// answer in the input).
func (m Model) inputTakesKeys() bool {
	switch {
	case m.focus == focusOut:
		return false
	case m.input.search != nil:
		return false
	case m.showModelPicker && len(m.modelPickerItems) > 0:
		return false
	case m.pendingApproval != nil && !m.approvalFeedback:
		return false
	case m.pendingQuestion != nil && !m.questionTyping:
		return false
	}
	return true
}

// syncInput matches the input box to the state after every update.
//
// Focus: the textarea draws the first character of an empty input's placeholder as the
// cursor, so a textarea that is never blurred showed a blinking block over the "A" of
// "Ask …" even while it couldn't be typed into. Blurred, the placeholder is drawn whole, in
// the muted style, with no cursor.
//
// Placeholder: "Queue another message…" while a turn runs, none while messages are already
// queued (they show above the input), otherwise the app's. Approval and question prompts
// set their own placeholder and are left alone.
func (m Model) syncInput() Model {
	if want := m.inputTakesKeys(); want && !m.textarea.Focused() {
		m.textarea.Focus()
	} else if !want && m.textarea.Focused() {
		m.textarea.Blur()
	}
	if m.pendingApproval == nil && m.pendingQuestion == nil {
		switch {
		case len(m.queued) > 0:
			m.textarea.Placeholder = ""
		case m.streaming:
			m.textarea.Placeholder = queuePlaceholder
		default:
			m.textarea.Placeholder = app.Current().Placeholder
		}
	}
	return m
}

// keyMeansFocused: a key press means the window has focus, whatever the last focus report
// said (a terminal can miss sending one), so the input never stays blurred under typing.
func (m Model) keyMeansFocused(msg tea.Msg) Model {
	if _, ok := msg.(tea.KeyMsg); ok && m.focus == focusOut {
		m.focus = focusIn
		m = m.syncInput()
	}
	return m
}
