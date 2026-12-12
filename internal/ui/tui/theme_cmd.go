package tui

import (
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"
)

// handleThemeCommand runs /theme [light|dark|auto]: with no argument it
// shows the current theme, otherwise it switches the palette live and
// persists the choice through SetThemeFn.
func (m *Model) handleThemeCommand(arg string) {
	if arg == "" {
		m.messages = append(m.messages, newSystemMessage(
			"Theme: "+m.themeDescription()+". Switch with /theme light|dark|auto."))
		return
	}
	mode, ok := ParseThemeMode(arg)
	if !ok {
		m.messages = append(m.messages, newSystemMessage("Usage: /theme light|dark|auto"))
		return
	}
	m.setTheme(mode)
	msg := "Theme set to " + m.themeDescription()
	if m.cfg.SetThemeFn != nil {
		if err := m.cfg.SetThemeFn(string(mode)); err != nil {
			msg += " (not saved: " + err.Error() + ")"
		}
	}
	m.messages = append(m.messages, newSystemMessage(msg))
}

// themeDescription is "light", "dark", or "auto (dark)".
func (m *Model) themeDescription() string {
	active := "light"
	if m.theme.Dark {
		active = "dark"
	}
	if m.themeMode == ThemeAuto {
		return "auto (" + active + ")"
	}
	return active
}

// setTheme switches to mode's palette and drops rendered markdown so the
// messages still on screen are re-rendered in the new colors. Text already
// printed into the terminal's scrollback keeps its colors.
func (m *Model) setTheme(mode ThemeMode) {
	m.themeMode = mode
	m.cfg.Theme = string(mode)
	m.theme = themeFor(mode)
	styleTextarea(&m.textarea, m.theme)
	for i := range m.messages {
		m.messages[i].rendered = ""
	}
}

// styleTextarea applies th to the input box.
func styleTextarea(ta *textarea.Model, th Theme) {
	ta.FocusedStyle.Base = lipgloss.NewStyle().Foreground(th.Foreground)
	ta.FocusedStyle.Placeholder = lipgloss.NewStyle().Foreground(th.Muted)
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ta.BlurredStyle = ta.FocusedStyle
}
