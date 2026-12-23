package tui

import "sync"

// Steering: messages typed while a turn runs reach that turn instead of
// waiting for it to end. The TUI queues them here as well as in its own
// queue (for display and for Esc to edit); the agent loop takes them at its
// next step boundary — after a round's tool results, before the next model
// request — and reports which ones it took with a "steered" StreamEvent.
//
// Slash commands are never queued here: they stay in the TUI's queue and run
// when the turn ends.

// SteerMsg is one queued message the running turn can take.
type SteerMsg struct {
	ID     int
	Text   string
	Images []Image
}

var steering struct {
	sync.Mutex
	items   []SteerMsg
	nextID  int
	abort   func() // cancels the in-flight model request; nil when none
	sendNow bool   // the user asked to send the queue now
}

// queueSteer adds a message the running turn can take and returns its id.
func queueSteer(text string, images []Image) int {
	steering.Lock()
	defer steering.Unlock()
	steering.nextID++
	steering.items = append(steering.items, SteerMsg{ID: steering.nextID, Text: text, Images: images})
	return steering.nextID
}

// unqueueSteer takes message id back (Esc to edit it). It reports false when
// the loop already took it: then it is on its way to the model.
func unqueueSteer(id int) bool {
	steering.Lock()
	defer steering.Unlock()
	for i, it := range steering.items {
		if it.ID == id {
			steering.items = append(steering.items[:i], steering.items[i+1:]...)
			return true
		}
	}
	return false
}

// clearSteer drops everything not yet taken (the turn was interrupted, failed
// or ended: the TUI handles its queue itself then).
func clearSteer() {
	steering.Lock()
	defer steering.Unlock()
	steering.items = nil
	steering.sendNow = false
}

// TakeSteering returns the queued messages the running turn should read now,
// and forgets them. The agent loop calls it at each step boundary.
func TakeSteering() []SteerMsg {
	steering.Lock()
	defer steering.Unlock()
	out := steering.items
	steering.items = nil
	steering.sendNow = false
	return out
}

// HasSteering reports whether messages are waiting for the running turn.
func HasSteering() bool {
	steering.Lock()
	defer steering.Unlock()
	return len(steering.items) > 0
}

// SetStepAbort registers how to cancel the model request in flight (nil when
// none), so "send now" can cut it short.
func SetStepAbort(abort func()) {
	steering.Lock()
	defer steering.Unlock()
	steering.abort = abort
}

// requestSendNow asks the running turn to read the queue now: it cancels the
// model request in flight, if any; a running tool finishes first. It reports
// false when there is nothing queued for the turn to take.
func requestSendNow() bool {
	steering.Lock()
	defer steering.Unlock()
	if len(steering.items) == 0 {
		return false
	}
	steering.sendNow = true
	if steering.abort != nil {
		steering.abort()
	}
	return true
}

// TakeSendNow reports, once, whether the user asked to send the queue now.
// The loop checks it when a model request ends early, to tell a cut-short
// request from a failed one.
func TakeSendNow() bool {
	steering.Lock()
	defer steering.Unlock()
	v := steering.sendNow
	steering.sendNow = false
	return v
}
