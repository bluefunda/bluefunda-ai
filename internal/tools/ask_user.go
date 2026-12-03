package tools

import (
	"encoding/json"
	"errors"
	"strings"
)

// AskUserTool lets the model ask the user a question with answers to pick
// from; the TUI shows it as a choice box.
const AskUserTool = "ask_user"

// NoUserAnswer is the tool result when nobody can answer (headless run,
// background run, subagent).
const NoUserAnswer = "Nobody can answer here (unattended run). Choose the most reasonable option yourself, " +
	"say in your reply which one you chose and why, and continue."

// AskUserArgs is the ask_user call.
type AskUserArgs struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
}

// ParseAskUser reads an ask_user call, dropping empty options and keeping at
// most four.
func ParseAskUser(argsJSON string) (AskUserArgs, error) {
	var a AskUserArgs
	if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
		return a, err
	}
	a.Question = strings.TrimSpace(a.Question)
	if a.Question == "" {
		return a, errors.New("question is required")
	}
	opts := a.Options[:0]
	for _, o := range a.Options {
		if o = strings.TrimSpace(o); o != "" && len(opts) < 4 {
			opts = append(opts, o)
		}
	}
	a.Options = opts
	return a, nil
}

// AskUserResult is the tool result for the user's answer ("" = skipped).
func AskUserResult(answer string) string {
	if answer = strings.TrimSpace(answer); answer == "" {
		return "The user skipped the question without answering. Don't ask it again; choose the most reasonable option yourself and say which."
	}
	return "The user answered: " + answer
}
