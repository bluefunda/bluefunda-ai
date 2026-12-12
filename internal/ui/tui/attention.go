package tui

import (
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// Attention notifications, like opencode's and Claude Code's: when the
// terminal isn't focused, a finished or failed turn, a permission prompt or
// an ask_user question rings the bell and, in desktop mode, raises an OSC 9
// desktop notification. Focus comes from the terminal's focus reports
// (tea.WithReportFocus); a terminal that never reports focus leaves it
// unknown, and then only turns that ran longer than unknownFocusMinTurn
// notify, so quick exchanges at the keyboard stay quiet.

// focusState is what the terminal last reported about focus.
type focusState int

const (
	focusUnknown focusState = iota // no report yet (or the terminal doesn't report)
	focusIn
	focusOut
)

// Notification modes (SessionConfig.Notifications); "" is desktop.
const (
	notifyOff     = "off"
	notifyBell    = "bell"
	notifyDesktop = "desktop"
)

// unknownFocusMinTurn is how long a turn must have run before it notifies
// when the terminal hasn't reported focus.
const unknownFocusMinTurn = 30 * time.Second

// attentionOut is where notifications are written. They go straight to the
// terminal rather than through the renderer: BEL and OSC 9 move no cursor,
// so the inline renderer's line accounting is unaffected, and each is one
// small write, which the terminal driver doesn't interleave with the
// renderer's frame writes.
var attentionOut io.Writer = os.Stdout

// handleFocus records a focus report; ok is false for any other message.
func (m Model) handleFocus(msg tea.Msg) (Model, bool) {
	switch msg.(type) {
	case tea.FocusMsg:
		m.focus = focusIn
	case tea.BlurMsg:
		m.focus = focusOut
	default:
		return m, false
	}
	return m, true
}

// attention compares the model before (prev) and after an update and returns
// a command that notifies the user when something now needs them.
func (m Model) attention(prev Model, msg tea.Msg) tea.Cmd {
	text := ""
	switch {
	case prev.pendingApproval == nil && m.pendingApproval != nil:
		text = "needs your permission to run " + m.pendingApproval.ToolName
	case prev.pendingQuestion == nil && m.pendingQuestion != nil:
		text = "has a question for you"
	case prev.streaming && !m.streaming:
		if _, key := msg.(tea.KeyMsg); key {
			return nil // the user stopped it themselves
		}
		text = "finished"
		if m.turnFailed {
			text = "failed"
		}
	default:
		return nil
	}
	if !m.shouldNotify(prev.turnStart, time.Now()) {
		return nil
	}
	return notifyCmd(attentionSeq(m.cfg.Notifications, app.Current().DisplayName+" "+text))
}

// shouldNotify reports whether to notify now, given when the turn began.
func (m Model) shouldNotify(turnStart, now time.Time) bool {
	if mode := m.cfg.Notifications; mode == notifyOff {
		return false
	}
	switch m.focus {
	case focusIn:
		return false
	case focusOut:
		return true
	}
	return !turnStart.IsZero() && now.Sub(turnStart) >= unknownFocusMinTurn
}

// attentionSeq is the escape sequence for a notification in the given mode:
// a bell, plus an OSC 9 notification in desktop mode ("" = desktop). Inside
// tmux the OSC is wrapped for passthrough (needs `allow-passthrough on`);
// tmux handles the bell itself.
func attentionSeq(mode, text string) string {
	switch mode {
	case notifyOff:
		return ""
	case notifyBell:
		return "\a"
	}
	osc := "\x1b]9;" + sanitizeOSC(text) + "\a"
	if os.Getenv("TMUX") != "" {
		osc = "\x1bPtmux;" + strings.ReplaceAll(osc, "\x1b", "\x1b\x1b") + "\x1b\\"
	}
	return "\a" + osc
}

// sanitizeOSC drops control characters, which would end or break the
// sequence, and caps the length.
func sanitizeOSC(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return ' '
		}
		return r
	}, s)
	return truncate(s, 200)
}

// notifyCmd writes seq to the terminal.
func notifyCmd(seq string) tea.Cmd {
	if seq == "" {
		return nil
	}
	return func() tea.Msg {
		_, _ = io.WriteString(attentionOut, seq)
		return nil
	}
}
