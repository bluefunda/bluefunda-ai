package tui

import (
	"fmt"
	"strings"
)

// Prompt stash (Ctrl+S, from opencode): set a draft aside to ask something
// else first. With text in the input, Ctrl+S stashes it and clears the
// input; on an empty input it brings the most recent stash back. Up to
// stashMax drafts are kept, saved next to the history.

// toggleStash stashes the current draft or, on an empty input, pops the
// most recent one.
func (m Model) toggleStash() Model {
	draft := m.textarea.Value()
	if strings.TrimSpace(draft) != "" {
		m.input.stash = append(m.input.stash, draft)
		if len(m.input.stash) > stashMax {
			m.input.stash = append(m.input.stash[:0:0], m.input.stash[len(m.input.stash)-stashMax:]...)
		}
		err := m.saveStash()
		m.textarea.Reset()
		m.showSlash, m.showMention = false, false
		m.historyIdx = -1
		n := len(m.input.stash)
		m.setNotice(fmt.Sprintf("Prompt stashed (%d stashed) · ctrl+s on an empty input restores it", n), false)
		m.stashError(err)
		return m.handleResize()
	}
	n := len(m.input.stash)
	if n == 0 {
		m.setNotice("No stashed prompts · ctrl+s stashes the current input", false)
		return m
	}
	text := m.input.stash[n-1]
	m.input.stash = m.input.stash[:n-1]
	err := m.saveStash()
	m.textarea.SetValue(text)
	m.textarea.CursorEnd()
	m.historyIdx = -1
	if left := len(m.input.stash); left > 0 {
		m.setNotice(fmt.Sprintf("Stashed prompt restored (%d more stashed)", left), false)
	} else {
		m.setNotice("Stashed prompt restored", false)
	}
	m.stashError(err)
	return m.handleResize()
}

// saveStash persists the stash; in-memory only without a store.
func (m *Model) saveStash() error {
	if m.input.store == nil {
		return nil
	}
	return m.input.store.saveStash(m.input.stash)
}

// stashError replaces the notice with a save failure, if any.
func (m *Model) stashError(err error) {
	if err != nil {
		m.setNotice("Could not save the stash: "+err.Error(), true)
	}
}
