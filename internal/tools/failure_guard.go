package tools

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// failureGuard stops a model from burning steps on variations of a call that keeps failing
// (a wrong path tried three ways, the same command retried). After the same tool fails twice
// in a row, or three path errors in a row from any tools, the failing result carries a note
// telling the model to stop and ask the user a concrete question. A success resets it, and so
// does a pause long enough to be a new turn. The same for every model.
type failureGuard struct {
	mu         sync.Mutex
	lastTool   string
	sameStreak int
	pathStreak int
	lastAt     time.Time
	now        func() time.Time
	// tripped records that a failing result carried the note since the
	// last TakeFailureGuardTripped: the session may switch to a stronger
	// model when such a turn ends.
	tripped bool
}

// failureGuardIdle is the pause after which earlier failures no longer count (a new turn).
const failureGuardIdle = 2 * time.Minute

var failures = &failureGuard{now: time.Now}

const failureNote = "Note: this has failed %d times in a row. Stop trying variations of the same call. " +
	"Ask the user one concrete question (ask_user), for example which folder or file to use, " +
	"or say what you need from them."

// observe records one tool outcome and returns the note to append to a failing result, or "".
func (g *failureGuard) observe(name string, err error) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if err == nil {
		g.lastTool, g.sameStreak, g.pathStreak = "", 0, 0
		g.lastAt = now
		return ""
	}
	if !g.lastAt.IsZero() && now.Sub(g.lastAt) > failureGuardIdle {
		g.lastTool, g.sameStreak, g.pathStreak = "", 0, 0
	}
	g.lastAt = now
	if name == g.lastTool {
		g.sameStreak++
	} else {
		g.lastTool, g.sameStreak = name, 1
	}
	if isPathError(err) {
		g.pathStreak++
	} else {
		g.pathStreak = 0
	}
	switch {
	case g.sameStreak >= 2:
		g.tripped = true
		return fmt.Sprintf(failureNote, g.sameStreak)
	case g.pathStreak >= 3:
		g.tripped = true
		return fmt.Sprintf(failureNote, g.pathStreak)
	}
	return ""
}

// TakeFailureGuardTripped reports whether a tool result carried the
// repeated-failure note since the last call, and clears the record.
func TakeFailureGuardTripped() bool {
	failures.mu.Lock()
	defer failures.mu.Unlock()
	t := failures.tripped
	failures.tripped = false
	return t
}

// ResetFailureGuard forgets earlier failures (tests, or a caller that knows a turn started).
func ResetFailureGuard() {
	failures.mu.Lock()
	defer failures.mu.Unlock()
	failures.lastTool, failures.sameStreak, failures.pathStreak = "", 0, 0
	failures.lastAt = time.Time{}
	failures.tripped = false
}

func isPathError(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"outside the workspace", "no such file", "not found", "does not exist", "not a directory"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}
