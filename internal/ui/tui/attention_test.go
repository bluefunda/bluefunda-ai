package tui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// captureAttention redirects notifications into a buffer for the test.
func captureAttention(t *testing.T) *bytes.Buffer {
	t.Helper()
	t.Setenv("TMUX", "")
	var buf bytes.Buffer
	old := attentionOut
	attentionOut = &buf
	t.Cleanup(func() { attentionOut = old })
	return &buf
}

// runCmds runs cmd and, recursively, the commands of any batch it returns.
// Other messages are dropped.
func runCmds(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if batch, ok := cmd().(tea.BatchMsg); ok {
		for _, c := range batch {
			runCmds(c)
		}
	}
}

// step runs one update and the commands it returns.
func step(m Model, msg tea.Msg) Model {
	m, cmd := update(m, msg)
	runCmds(cmd)
	return m
}

func TestFocusReportsSetFocusState(t *testing.T) {
	m := newTestModel("")
	if m.focus != focusUnknown {
		t.Fatalf("initial focus = %v, want unknown", m.focus)
	}
	m = step(m, tea.BlurMsg{})
	if m.focus != focusOut {
		t.Fatalf("after blur focus = %v, want out", m.focus)
	}
	m = step(m, tea.FocusMsg{})
	if m.focus != focusIn {
		t.Fatalf("after focus focus = %v, want in", m.focus)
	}
}

func TestAttention_TurnDoneNotifiesOnlyWhenBlurred(t *testing.T) {
	buf := captureAttention(t)

	m := step(streamingModel(), tea.FocusMsg{})
	step(m, StreamEvent{Kind: "done"})
	if buf.Len() != 0 {
		t.Fatalf("focused terminal got a notification: %q", buf.String())
	}

	m = step(streamingModel(), tea.BlurMsg{})
	step(m, StreamEvent{Kind: "done"})
	out := buf.String()
	if !strings.HasPrefix(out, "\a") || !strings.Contains(out, "\x1b]9;") || !strings.Contains(out, "finished") {
		t.Fatalf("blurred turn end: got %q, want bell + OSC 9 'finished'", out)
	}
}

func TestAttention_Events(t *testing.T) {
	tests := []struct {
		name string
		ev   tea.Msg
		want string
	}{
		{"approval", StreamEvent{Kind: "approval", ToolName: "bash", ReplyCh: make(chan ApprovalDecision, 1)}, "needs your permission to run bash"},
		{"question", StreamEvent{Kind: "question", Question: "which?", AnswerCh: make(chan string, 1)}, "has a question for you"},
		{"error", StreamEvent{Kind: "error", ErrMsg: "boom"}, "failed"},
		{"rate limited", StreamEvent{Kind: "rate_limited", ErrMsg: "limit"}, "failed"},
		{"stream error", StreamDoneMsg{Err: errTest("boom")}, "failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureAttention(t)
			m := step(streamingModel(), tea.BlurMsg{})
			step(m, tt.ev)
			if !strings.Contains(buf.String(), tt.want) {
				t.Errorf("notification = %q, want it to mention %q", buf.String(), tt.want)
			}
		})
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }

func TestAttention_NoNotificationForOtherUpdates(t *testing.T) {
	buf := captureAttention(t)
	m := step(streamingModel(), tea.BlurMsg{})
	m = step(m, StreamEvent{Kind: "chunk", Chunk: "hello"})
	m = step(m, tickMsg(time.Now()))
	step(m, StreamEvent{Kind: "heartbeat"})
	if buf.Len() != 0 {
		t.Fatalf("got a notification mid-turn: %q", buf.String())
	}
}

func TestAttention_InterruptByUserIsQuiet(t *testing.T) {
	buf := captureAttention(t)
	m := step(streamingModel(), tea.BlurMsg{})
	step(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if buf.Len() != 0 {
		t.Fatalf("Ctrl+C interrupt notified: %q", buf.String())
	}
}

func TestAttention_UnknownFocusOnlyForLongTurns(t *testing.T) {
	buf := captureAttention(t)
	m := streamingModel() // focus never reported
	step(m, StreamEvent{Kind: "done"})
	if buf.Len() != 0 {
		t.Fatalf("short turn with unknown focus notified: %q", buf.String())
	}

	m = streamingModel()
	m.turnStart = time.Now().Add(-(unknownFocusMinTurn + time.Second))
	step(m, StreamEvent{Kind: "done"})
	if !strings.Contains(buf.String(), "finished") {
		t.Fatalf("long turn with unknown focus: got %q, want a notification", buf.String())
	}
}

func TestAttention_Modes(t *testing.T) {
	tests := []struct {
		mode      string
		wantBell  bool
		wantOSC   bool
		wantEmpty bool
	}{
		{"", true, true, false},
		{notifyDesktop, true, true, false},
		{notifyBell, true, false, false},
		{notifyOff, false, false, true},
	}
	for _, tt := range tests {
		t.Run("mode="+tt.mode, func(t *testing.T) {
			buf := captureAttention(t)
			m := streamingModel()
			m.cfg.Notifications = tt.mode
			m = step(m, tea.BlurMsg{})
			step(m, StreamEvent{Kind: "done"})
			out := buf.String()
			if tt.wantEmpty != (out == "") ||
				tt.wantBell != strings.Contains(out, "\a") ||
				tt.wantOSC != strings.Contains(out, "\x1b]9;") {
				t.Errorf("mode %q wrote %q", tt.mode, out)
			}
		})
	}
}

func TestAttentionSeq_SanitizesAndWrapsForTmux(t *testing.T) {
	t.Setenv("TMUX", "")
	seq := attentionSeq(notifyDesktop, "a\x1b]9;evil\x07b\nc")
	if want := "\a\x1b]9;a ]9;evil b c\a"; seq != want {
		t.Errorf("seq = %q, want %q", seq, want)
	}
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	seq = attentionSeq(notifyDesktop, "done")
	if want := "\a\x1bPtmux;\x1b\x1b]9;done\a\x1b\\"; seq != want {
		t.Errorf("tmux seq = %q, want %q", seq, want)
	}
}
