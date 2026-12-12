package tui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// /btw <question> asks the model a quick side question about the
// conversation (SessionConfig.BtwFn): no tools, nothing added to the
// conversation, and it works while a turn is streaming. The answer is shown
// as an aside — a system message the TUI never sends anywhere — under a
// "btw ›" label.

const btwCommand = "/btw"

// btwDoneMsg carries a side question's answer.
type btwDoneMsg struct {
	question, answer string
	err              error
}

// btwQuestion reports whether input is a /btw command and returns its
// question ("" when none was typed).
func btwQuestion(input string) (string, bool) {
	input = strings.TrimSpace(input)
	if input != btwCommand && !strings.HasPrefix(input, btwCommand+" ") && !strings.HasPrefix(input, btwCommand+"\n") {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(input, btwCommand)), true
}

// startBtw asks question off the UI goroutine. The input is cleared, but
// nothing is added to the conversation or the input history's turn flow;
// a running turn carries on untouched.
func (m Model) startBtw(question string) (Model, tea.Cmd) {
	m.textarea.Reset()
	m.showSlash, m.showMention = false, false
	m.historyIdx = -1
	switch {
	case m.cfg.BtwFn == nil:
		m.messages = append(m.messages, newSystemMessage("/btw is not available in this session."))
		return m.handleResize(), nil
	case question == "":
		m.messages = append(m.messages, newSystemMessage("Usage: /btw <question>  — a quick side question about the conversation; no tools, not added to it."))
		return m.handleResize(), nil
	}
	m.btwPending = append(m.btwPending, question)
	fn, model := m.cfg.BtwFn, m.cfg.Model
	return m.handleResize(), func() tea.Msg {
		answer, err := fn(model, question)
		return btwDoneMsg{question: question, answer: answer, err: err}
	}
}

// btwDone shows a side question's answer as an aside.
func (m Model) btwDone(msg btwDoneMsg) Model {
	for i, q := range m.btwPending {
		if q == msg.question {
			m.btwPending = append(m.btwPending[:i:i], m.btwPending[i+1:]...)
			break
		}
	}
	text := msg.answer
	if msg.err != nil {
		text = "couldn't answer: " + msg.err.Error()
	}
	aside := newSystemMessage(text)
	aside.aside = msg.question
	m.messages = append(m.messages, aside)
	return m
}

// renderBtwPending is the indicator for side questions still being answered.
func (m Model) renderBtwPending() string {
	if len(m.btwPending) == 0 {
		return ""
	}
	th := m.theme
	frame := spinnerFrames[m.spinnerIdx%len(spinnerFrames)]
	text := "btw › " + strings.Join(strings.Fields(m.btwPending[len(m.btwPending)-1]), " ")
	if n := len(m.btwPending); n > 1 {
		text += " (+" + strconv.Itoa(n-1) + " more)"
	}
	return "  " + th.Spinner.Render(frame) + " " + th.ToolDim.Render(truncate(text, max(m.width-6, 20)))
}

// renderAside draws a /btw answer: the label and question on one line, the
// answer below behind a bar, so it reads as a side note and not as part of
// the conversation.
func (m Model) renderAside(msg ChatMessage, width int) string {
	th := m.theme
	label := lipgloss.NewStyle().Foreground(th.AccentBold).Bold(true).Render("btw ›")
	q := th.ToolDim.Render(" " + truncate(strings.Join(strings.Fields(msg.aside), " "), max(width-8, 10)))
	bar := th.ToolDim.Render("│ ")
	lines := strings.Split(renderMixed(msg.Content, max(width-4, 20), th), "\n")
	// Drop the blank lines markdown rendering puts around the body.
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[0])) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(ansi.Strip(lines[len(lines)-1])) == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		lines[i] = "  " + bar + l
	}
	return "\n  " + label + q + "\n" + strings.Join(lines, "\n")
}
