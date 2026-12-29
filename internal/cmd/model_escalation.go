package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/bluefunda/bluefunda-ai/internal/config"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
)

// stillWrongPhrases are what a user types when the last result still
// doesn't work. Two such messages in a row switch an interactive session to
// the escalation model (see modelEscalator). Matched case-insensitively as
// substrings; keep this the only list.
var stillWrongPhrases = []string{
	"still not working",
	"not working",
	"still failing",
	"same error",
	"still broken",
	"doesn't work",
	"does not work",
}

// saysStillWrong reports whether msg tells the agent its result still
// doesn't work.
func saysStillWrong(msg string) bool {
	msg = strings.ToLower(strings.ReplaceAll(msg, "’", "'"))
	for _, p := range stillWrongPhrases {
		if strings.Contains(msg, p) {
			return true
		}
	}
	return false
}

// modelEscalator switches an interactive session to a stronger model, once,
// when the work keeps failing: after the user says the result is still wrong
// twice in a row, or after a turn in which the tool failure guard tripped.
// It never switches when the user chose the model (--model, or /model during
// the session), when escalation is off, or when the session already runs on
// the target.
type modelEscalator struct {
	mu         sync.Mutex
	target     string // "" = escalation off
	explicit   bool   // the user picked the model
	done       bool   // already switched once this session
	complaints int    // "still wrong" messages in a row
	current    string // the model the session runs with
	// fallback is the model to use when the target fails outright (e.g. a
	// router that doesn't know the alias yet); "" = none. Used once.
	fallback string
	fellBack bool
}

// sessionEscalationTarget is the model a session escalates to: the configured
// escalation.model (or BAI_ESCALATION_MODEL), else opus; "" when escalation
// is off.
func sessionEscalationTarget(cfg *config.Config) string {
	m, enabled := cfg.EscalationModel()
	if !enabled {
		return ""
	}
	if m == "" {
		m = opusModel
	}
	return m
}

func newModelEscalator(start, target string, explicit bool) *modelEscalator {
	return &modelEscalator{current: start, target: target, explicit: explicit}
}

// escalationNotice is the one line shown when the session switches model.
func escalationNotice(model string) string {
	return fmt.Sprintf("Switched to %s for this session because the last attempts didn't work. /model to change.", model)
}

// model is the session's current model.
func (e *modelEscalator) model() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.current
}

// beforeTurn is called with the model the UI asks for and the user's
// message. It returns the model to run the turn with and, when it switched,
// the notice to show.
func (e *modelEscalator) beforeTurn(requested, input string) (model, notice string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if requested != e.current {
		// Only /model (or /retry --model) changes the UI's model: the user chose.
		e.explicit = true
		e.current = requested
	}
	if saysStillWrong(input) {
		e.complaints++
	} else {
		e.complaints = 0
	}
	if e.complaints >= 2 && e.escalateLocked() {
		return e.current, escalationNotice(e.current)
	}
	return e.current, ""
}

// afterTurn is called when a turn ends; toolsKeptFailing reports that the
// failure guard tripped during it. When the session switches, it returns the
// new model and the notice to show; the following turns use it.
func (e *modelEscalator) afterTurn(toolsKeptFailing bool) (model, notice string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if toolsKeptFailing && e.escalateLocked() {
		return e.current, escalationNotice(e.current)
	}
	return "", ""
}

// unavailable is called when a turn on model ended in err. If the session had
// escalated to model and the error doesn't look like a passing problem (rate
// limit, context size, auth, a stall, an interrupt), the target is treated as
// unavailable: the session moves to the fallback, once, and the caller runs
// the turn again on it. It returns the fallback and the notice, or "", "".
func (e *modelEscalator) unavailable(model string, err error) (fallback, notice string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.done || e.fellBack || e.fallback == "" || model != e.target || e.current != e.target ||
		!isModelUnavailableError(err) {
		return "", ""
	}
	e.fellBack = true
	e.current = e.fallback
	return e.fallback, fmt.Sprintf("%s isn't available right now; switched to %s for this session instead. /model to change.", model, e.fallback)
}

// isModelUnavailableError reports an error that could mean the model itself
// can't be used, as opposed to a passing or unrelated problem.
func isModelUnavailableError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, errStreamIdle) ||
		caigrpc.IsAuthError(err) || isContextWindowError(err) {
		return false
	}
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.ResourceExhausted, codes.Canceled, codes.Unauthenticated, codes.PermissionDenied:
			return false
		}
	}
	msg := err.Error()
	return !strings.Contains(msg, "budget limit") && !strings.Contains(msg, "context too large") &&
		!strings.Contains(msg, "context window limit")
}

func (e *modelEscalator) escalateLocked() bool {
	if e.target == "" || e.explicit || e.done || strings.EqualFold(e.target, e.current) {
		return false
	}
	e.done = true
	e.current = e.target
	e.complaints = 0
	return true
}
