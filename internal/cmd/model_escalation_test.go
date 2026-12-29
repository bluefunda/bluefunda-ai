package cmd

import (
	"strings"
	"testing"

	"github.com/bluefunda/bluefunda-ai/internal/config"
)

func TestSaysStillWrong(t *testing.T) {
	cases := map[string]bool{
		"still not working":                   true,
		"It's STILL FAILING on CI":            true,
		"same error as before":                true,
		"the page is still broken":            true,
		"that doesn't work":                   true,
		"that doesn’t work":                   true,
		"login is not working after your fix": true,
		"thanks, looks good":                  false,
		"now add a test for it":               false,
		"":                                    false,
	}
	for msg, want := range cases {
		if got := saysStillWrong(msg); got != want {
			t.Errorf("saysStillWrong(%q) = %v, want %v", msg, got, want)
		}
	}
}

func TestEscalatorSwitchesAfterTwoComplaintsInARow(t *testing.T) {
	e := newModelEscalator("groq", "strong", false)
	if m, n := e.beforeTurn("groq", "fix the login page"); m != "groq" || n != "" {
		t.Fatalf("first turn: %q %q", m, n)
	}
	if m, n := e.beforeTurn("groq", "still not working"); m != "groq" || n != "" {
		t.Fatalf("one complaint must not switch: %q %q", m, n)
	}
	m, n := e.beforeTurn("groq", "same error")
	if m != "strong" || !strings.Contains(n, "Switched to strong") || !strings.Contains(n, "/model") {
		t.Fatalf("second complaint in a row: %q %q", m, n)
	}
	// The UI now asks for the new model: not an explicit choice, no new notice.
	if m, n := e.beforeTurn("strong", "ok"); m != "strong" || n != "" {
		t.Fatalf("after the switch: %q %q", m, n)
	}
	if e.explicit {
		t.Fatal("the escalated model counted as the user's choice")
	}
}

func TestEscalatorComplaintsMustBeConsecutive(t *testing.T) {
	e := newModelEscalator("groq", "strong", false)
	e.beforeTurn("groq", "not working")
	e.beforeTurn("groq", "what does this function do?")
	if m, n := e.beforeTurn("groq", "still failing"); m != "groq" || n != "" {
		t.Fatalf("complaints with a normal message between them switched: %q %q", m, n)
	}
}

func TestEscalatorOnlyOnce(t *testing.T) {
	e := newModelEscalator("groq", "strong", false)
	if _, n := e.afterTurn(true); n == "" {
		t.Fatal("a turn ended by repeated tool failures should switch")
	}
	// The user moves back with /model: that's their choice from now on.
	e.beforeTurn("groq", "still broken")
	if m, n := e.beforeTurn("groq", "still broken"); m != "groq" || n != "" {
		t.Fatalf("escalated twice: %q %q", m, n)
	}
	if _, n := e.afterTurn(true); n != "" {
		t.Fatal("escalated twice after tool failures")
	}
}

func TestEscalatorNeverOverridesAnExplicitModel(t *testing.T) {
	e := newModelEscalator("openai", "strong", true) // --model openai
	e.beforeTurn("openai", "not working")
	if m, n := e.beforeTurn("openai", "not working"); m != "openai" || n != "" {
		t.Fatalf("--model was overridden: %q %q", m, n)
	}
	if _, n := e.afterTurn(true); n != "" {
		t.Fatal("--model was overridden after tool failures")
	}

	e = newModelEscalator("groq", "strong", false)
	e.beforeTurn("gemini", "use gemini now") // /model gemini
	e.beforeTurn("gemini", "not working")
	if m, n := e.beforeTurn("gemini", "not working"); m != "gemini" || n != "" {
		t.Fatalf("/model was overridden: %q %q", m, n)
	}
}

func TestEscalatorDisabledOrAlreadyOnTarget(t *testing.T) {
	e := newModelEscalator("groq", "", false) // escalation off
	if _, n := e.afterTurn(true); n != "" {
		t.Fatal("escalated while disabled")
	}
	e = newModelEscalator("strong", "strong", false)
	if _, n := e.afterTurn(true); n != "" {
		t.Fatal("escalated to the model already in use")
	}
	e = newModelEscalator("groq", "strong", false)
	if _, n := e.afterTurn(false); n != "" {
		t.Fatal("escalated after a turn without repeated failures")
	}
}

func TestSessionEscalationTarget(t *testing.T) {
	t.Setenv("BAI_ESCALATION_MODEL", "")
	off := false
	if got := sessionEscalationTarget(&config.Config{}); got == "" || got != escalationModel("") {
		t.Errorf("default target = %q, want the built-in escalation model %q", got, escalationModel(""))
	}
	if got := sessionEscalationTarget(&config.Config{Escalation: config.Escalation{Model: "strong"}}); got != "strong" {
		t.Errorf("configured target = %q", got)
	}
	if got := sessionEscalationTarget(&config.Config{Escalation: config.Escalation{Model: "strong", Enabled: &off}}); got != "" {
		t.Errorf("disabled target = %q", got)
	}
}
