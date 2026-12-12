package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Ctrl+R reverse history search, as in shells and Claude Code: typing
// narrows to the most recent prompt containing the query, Ctrl+R again steps
// to older matches, Enter/Tab puts the match in the input (without sending)
// and Esc puts back what was there before.

type historySearch struct {
	query string
	saved string // input before the search, restored on cancel
	idx   int    // index into inputHistory of the shown match; -1 = none
	// seen holds the matches shown for this query, so cycling skips older
	// copies of a prompt already shown.
	seen map[string]bool
}

// openHistorySearch starts a Ctrl+R search over the input history.
func (m Model) openHistorySearch() Model {
	m.showSlash, m.showMention = false, false
	s := &historySearch{saved: m.textarea.Value(), idx: -1}
	s.find(m.inputHistory, len(m.inputHistory)-1)
	m.input.search = s
	return m
}

// find shows the newest match at or before index from; it keeps the current
// match when there is no older one.
func (s *historySearch) find(history []string, from int) bool {
	q := strings.ToLower(s.query)
	for i := min(from, len(history)-1); i >= 0; i-- {
		text := history[i]
		if s.seen[text] || !strings.Contains(strings.ToLower(text), q) {
			continue
		}
		if s.seen == nil {
			s.seen = map[string]bool{}
		}
		s.seen[text] = true
		s.idx = i
		return true
	}
	return false
}

// setQuery searches again from the newest prompt.
func (s *historySearch) setQuery(history []string, q string) {
	s.query, s.idx, s.seen = q, -1, nil
	s.find(history, len(history)-1)
}

func (s *historySearch) match(history []string) (string, bool) {
	if s.idx < 0 || s.idx >= len(history) {
		return "", false
	}
	return history[s.idx], true
}

// handleHistorySearchKey handles keys while the search line is open.
func (m Model) handleHistorySearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := m.input.search
	switch msg.String() {
	case "ctrl+r", "up":
		if s.idx > 0 {
			s.find(m.inputHistory, s.idx-1)
		}
		return m, nil
	case "enter", "tab", "right", "end", "ctrl+e":
		text, ok := s.match(m.inputHistory)
		if !ok {
			text = s.saved
		}
		m.input.search = nil
		m.textarea.SetValue(text)
		m.textarea.CursorEnd()
		m.historyIdx = -1
		return m.handleResize(), nil
	case "esc", "ctrl+c", "ctrl+g":
		m.input.search = nil
		m.textarea.SetValue(s.saved)
		m.textarea.CursorEnd()
		return m.handleResize(), nil
	case "backspace", "ctrl+h":
		if r := []rune(s.query); len(r) > 0 {
			s.setQuery(m.inputHistory, string(r[:len(r)-1]))
		}
		return m, nil
	case "ctrl+u":
		s.setQuery(m.inputHistory, "")
		return m, nil
	}
	if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
		text := string(msg.Runes)
		if msg.Type == tea.KeySpace {
			text = " "
		}
		text = strings.ReplaceAll(text, "\n", " ")
		s.setQuery(m.inputHistory, s.query+text)
	}
	return m, nil
}

// renderHistorySearch draws the search line: the query and the match.
func (m Model) renderHistorySearch() string {
	s := m.input.search
	th := m.theme
	label := "search history: "
	text, ok := s.match(m.inputHistory)
	var result string
	switch {
	case ok:
		result = strings.Join(strings.Fields(text), " ")
	case len(m.inputHistory) == 0:
		result = "(no history yet)"
	default:
		result = "(no match)"
	}
	head := label + s.query + "▏  "
	room := max(m.width-4-len([]rune(head)), 10)
	line := th.ToolDim.Render(label) + s.query + th.ToolDim.Render("▏  ")
	if ok {
		line += truncate(result, room)
	} else {
		line += th.ToolDim.Render(result)
	}
	return ansi.Truncate("  "+line, max(m.width-1, 20), "…")
}
