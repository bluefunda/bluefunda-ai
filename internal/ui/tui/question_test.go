package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func questionModel() (Model, chan string) {
	m := newTestModel("")
	m.ready = true
	m.width, m.height = 80, 30
	m.streamCh = make(chan StreamEvent)
	m.streamStop = make(chan struct{})
	answerCh := make(chan string, 1)
	m.pendingQuestion = &questionRequest{
		ToolID:   "t1",
		Question: "Which repo?",
		Options:  []string{"cai-gw", "odata-mcp"},
		AnswerCh: answerCh,
	}
	return m, answerCh
}

func keyOf(key string) tea.KeyMsg {
	switch key {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
}

// pressQuestionKeys presses keys in order and returns the answer sent.
func pressQuestionKeys(t *testing.T, m Model, answerCh chan string, keys ...string) string {
	t.Helper()
	var tm tea.Model = m
	for _, k := range keys {
		var cmd tea.Cmd
		tm, cmd = tm.Update(keyOf(k))
		if cmd != nil {
			go cmd()
		}
	}
	select {
	case a := <-answerCh:
		return a
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for the answer")
		return ""
	}
}

func TestQuestion_DigitPicksOption(t *testing.T) {
	m, ch := questionModel()
	if got := pressQuestionKeys(t, m, ch, "2"); got != "odata-mcp" {
		t.Errorf("answer = %q, want odata-mcp", got)
	}
}

func TestQuestion_ArrowAndEnter(t *testing.T) {
	m, ch := questionModel()
	if got := pressQuestionKeys(t, m, ch, "down", "enter"); got != "odata-mcp" {
		t.Errorf("answer = %q, want odata-mcp", got)
	}
}

func TestQuestion_OwnAnswer(t *testing.T) {
	m, ch := questionModel()
	if got := pressQuestionKeys(t, m, ch, "3", "b", "o", "t", "h", "enter"); got != "both" {
		t.Errorf("answer = %q, want both", got)
	}
}

func TestQuestion_EscSkips(t *testing.T) {
	m, ch := questionModel()
	if got := pressQuestionKeys(t, m, ch, "esc"); got != "" {
		t.Errorf("answer = %q, want empty (skipped)", got)
	}
}

func TestQuestion_Render(t *testing.T) {
	m, _ := questionModel()
	out := m.renderQuestion()
	for _, want := range []string{"Which repo?", "1. cai-gw", "2. odata-mcp", "3. Type your own answer", "Esc skip"} {
		if !strings.Contains(out, want) {
			t.Errorf("box missing %q:\n%s", want, out)
		}
	}
}
