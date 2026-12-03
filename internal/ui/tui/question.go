package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// Question box: shown in place of the input box while an ask_user call waits
// for the user. Like the permission dialog it is a numbered list navigable
// with ↑/↓ or digits; the last row lets the user type their own answer.

// questionRequest is an ask_user call waiting for the user's answer.
type questionRequest struct {
	ToolID   string
	Question string
	Options  []string
	AnswerCh chan string // the answer; "" = skipped
}

// questionRows is the number of rows: the options plus "type your own".
func (q *questionRequest) questionRows() int { return len(q.Options) + 1 }

// handleQuestionKey drives the question box. While typing an own answer, keys
// go to the input box until Enter sends it or Esc goes back to the list.
func (m Model) handleQuestionKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	q := m.pendingQuestion
	if msg.String() == "ctrl+c" {
		m.quit = true
		q.AnswerCh <- ""
		m.pendingQuestion = nil
		return m, tea.Quit
	}

	if m.questionTyping {
		switch msg.String() {
		case "enter":
			text := strings.TrimSpace(m.textarea.Value())
			if text == "" {
				return m, nil
			}
			m.textarea.Reset()
			return m.answerQuestion(text)
		case "esc":
			m.textarea.Reset()
			m.questionTyping = false
			m.textarea.Placeholder = app.Current().Placeholder
			m = m.handleResize()
			return m, nil
		}
		var cmd tea.Cmd
		m.textarea, cmd = m.textarea.Update(msg)
		return m, cmd
	}

	rows := q.questionRows()
	switch key := msg.String(); key {
	case "up", "k", "shift+tab":
		m.questionIdx = (m.questionIdx + rows - 1) % rows
		return m, nil
	case "down", "j", "tab":
		m.questionIdx = (m.questionIdx + 1) % rows
		return m, nil
	case "enter":
		return m.chooseQuestion(m.questionIdx)
	case "esc":
		return m.answerQuestion("")
	default:
		if len(key) == 1 && key[0] >= '1' && int(key[0]-'0') <= rows {
			return m.chooseQuestion(int(key[0] - '1'))
		}
	}
	return m, nil
}

// chooseQuestion answers with option i, or opens the input box for the last
// row ("type your own answer").
func (m Model) chooseQuestion(i int) (tea.Model, tea.Cmd) {
	q := m.pendingQuestion
	if i < len(q.Options) {
		return m.answerQuestion(q.Options[i])
	}
	m.questionTyping = true
	m.textarea.Reset()
	m.textarea.Placeholder = "Type your answer…"
	m.textarea.Focus()
	m = m.handleResize()
	return m, nil
}

// answerQuestion closes the box, unblocks the agent goroutine and resumes the stream pump.
func (m Model) answerQuestion(answer string) (tea.Model, tea.Cmd) {
	q := m.pendingQuestion
	if q == nil {
		return m, nil
	}
	note := "✗ skipped"
	if answer != "" {
		note = "↳ " + answer
	}
	if i := m.streamingAssistant(); i >= 0 {
		m.messages[i].addToolEvent(ToolEvent{Kind: ToolNote, ID: q.ToolID, Name: "ask_user", Summary: note})
	} else {
		m.messages = append(m.messages, newSystemMessage("  "+note))
	}

	m.pendingQuestion = nil
	m.questionIdx = 0
	if m.questionTyping {
		m.questionTyping = false
		m.textarea.Placeholder = app.Current().Placeholder
	}
	m = m.handleResize()

	ch, stop, answerCh := m.streamCh, m.streamStop, q.AnswerCh
	return m, func() tea.Msg {
		answerCh <- answer // unblocks the agent goroutine
		return waitForStreamEvent(ch, stop)()
	}
}

// renderQuestion draws the question box.
func (m Model) renderQuestion() string {
	th := m.theme
	q := m.pendingQuestion
	width := max(m.width-4, 20)
	inner := width - 4 // border + padding

	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Foreground(th.AccentBold).Bold(true).Render(app.Current().DisplayName + " asks"))
	b.WriteByte('\n')
	b.WriteString(lipgloss.NewStyle().Foreground(th.Foreground).Width(inner).Render(q.Question))
	b.WriteString("\n\n")

	if m.questionTyping {
		b.WriteString(th.ToolDim.Render("Type your answer below  ·  Enter send  ·  Esc back to the options"))
	} else {
		for i := 0; i < q.questionRows(); i++ {
			text := "Type your own answer"
			if i < len(q.Options) {
				text = q.Options[i]
			}
			label := fmt.Sprintf("%d. %s", i+1, text)
			if i == m.questionIdx {
				b.WriteString(lipgloss.NewStyle().Foreground(th.AccentBold).Bold(true).Render("❯ " + label))
			} else {
				b.WriteString("  " + lipgloss.NewStyle().Foreground(th.Foreground).Render(label))
			}
			b.WriteByte('\n')
		}
		b.WriteString(th.ToolDim.Render(fmt.Sprintf("↑↓ select  ·  Enter confirm  ·  1-%d  ·  Esc skip", q.questionRows())))
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(th.AccentBold).
		Padding(0, 1).
		Width(width).
		Render(b.String())
}
