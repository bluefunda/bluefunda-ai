package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func resetSteering(t *testing.T) {
	t.Helper()
	clearSteer()
	SetStepAbort(nil)
	t.Cleanup(func() { clearSteer(); SetStepAbort(nil) })
}

// A message typed while a turn runs is queued for the turn to read; a slash
// command stays in the TUI's queue and waits for the turn to end.
func TestQueuedMessagesGoToTheRunningTurn(t *testing.T) {
	resetSteering(t)
	m := typeAndEnter(streamingModel(), "this is the one")
	m = typeAndEnter(m, "/model fast")
	m = typeAndEnter(m, "!ls")

	got := TakeSteering()
	if len(got) != 1 || got[0].Text != "this is the one" {
		t.Fatalf("steering = %+v; want only the plain message", got)
	}
	if len(m.queued) != 3 || m.queued[1].id != 0 || m.queued[2].id != 0 {
		t.Fatalf("queued = %+v; want all three shown, commands not for the turn", m.queued)
	}
}

// When the turn takes queued messages, they leave the queue and appear in the
// conversation, labelled, after the reply so far.
func TestSteeredMessagesJoinTheConversation(t *testing.T) {
	resetSteering(t)
	m := typeAndEnter(streamingModel(), "look in bluefunda-ai")
	m = typeAndEnter(m, "/help")
	taken := TakeSteering()

	m, _ = update(m, StreamEvent{Kind: "steered", SteerIDs: []int{taken[0].ID}})
	if len(m.queued) != 1 || m.queued[0].text != "/help" {
		t.Fatalf("queued = %+v; want only the command left", m.queued)
	}
	last := m.messages[len(m.messages)-1]
	if last.Role != RoleUser || last.Content != "look in bluefunda-ai" || !last.steered {
		t.Fatalf("last message = %+v; want the steered user message", last)
	}
	if m.messages[len(m.messages)-2].Streaming {
		t.Error("the reply before it should be finished, so the next chunk starts a new one")
	}
	if out := m.renderMessageAt(len(m.messages)-1, 80); !strings.Contains(out, "sent while working") {
		t.Errorf("label missing:\n%s", out)
	}
}

// Esc takes the last queued message back only while the turn hasn't read it.
func TestEscEditsOnlyWhatTheTurnHasNotTaken(t *testing.T) {
	resetSteering(t)
	m := typeAndEnter(streamingModel(), "first")
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.textarea.Value() != "first" || len(m.queued) != 0 || HasSteering() {
		t.Fatalf("input=%q queued=%v steering=%v; want it back to edit and off the turn's queue", m.textarea.Value(), m.queued, HasSteering())
	}

	m.textarea.Reset()
	m = typeAndEnter(m, "second")
	TakeSteering() // the turn read it
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.textarea.Value() != "" || len(m.queued) != 1 {
		t.Fatalf("input=%q queued=%v; a message the turn took can't be pulled back", m.textarea.Value(), m.queued)
	}
}

// Enter on an empty input with messages queued cuts the model request short.
func TestEnterOnEmptyInputSendsNow(t *testing.T) {
	resetSteering(t)
	aborted := 0
	SetStepAbort(func() { aborted++ })
	m := typeAndEnter(streamingModel(), "stop, use the other repo")
	m = typeAndEnter(m, "")
	if aborted != 1 || !TakeSendNow() {
		t.Fatalf("aborted=%d; want the in-flight request cancelled and send-now set", aborted)
	}
	if len(m.queued) != 1 {
		t.Errorf("the message stays queued until the turn takes it: %v", m.queued)
	}

	// Only a command queued: nothing for the turn to take.
	resetSteering(t)
	aborted = 0
	SetStepAbort(func() { aborted++ })
	m = typeAndEnter(streamingModel(), "/clear")
	m = typeAndEnter(m, "")
	if aborted != 0 || TakeSendNow() {
		t.Errorf("aborted=%d; a queued command must not cut the turn short", aborted)
	}
	if !strings.Contains(m.input.notice, "when the turn ends") {
		t.Errorf("notice = %q", m.input.notice)
	}
}

func TestFooterOffersSendNowWhileQueued(t *testing.T) {
	resetSteering(t)
	m := streamingModel()
	if strings.Contains(m.footerLeft(200), "send now") {
		t.Error("no send-now hint without a queue")
	}
	m = typeAndEnter(m, "next")
	if f := m.footerLeft(200); !strings.Contains(f, "Enter (empty) send now") || !strings.Contains(f, "Esc edit") {
		t.Errorf("footer = %q", f)
	}
}

// Images attached while the turn runs go with the message queued then.
func TestQueuedMessageCarriesItsImages(t *testing.T) {
	resetSteering(t)
	m := streamingModel()
	m.images = []Image{{Name: "image.png", MediaType: "image/png", Data: []byte("x")}}
	m = typeAndEnter(m, "what is this")
	if len(m.images) != 0 || len(m.queued) != 1 || len(m.queued[0].images) != 1 {
		t.Fatalf("images=%d queued=%+v; want the image moved onto the queued message", len(m.images), m.queued)
	}
	if got := TakeSteering(); len(got) != 1 || len(got[0].Images) != 1 {
		t.Errorf("steering = %+v; want the image with the message", got)
	}
}

// An interrupted turn puts queued messages back in the input and empties the
// turn's queue.
func TestInterruptClearsTheTurnsQueue(t *testing.T) {
	resetSteering(t)
	m := typeAndEnter(streamingModel(), "queued one")
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if HasSteering() || m.textarea.Value() != "queued one" {
		t.Errorf("steering=%v input=%q; want the queue back in the input only", HasSteering(), m.textarea.Value())
	}
}
