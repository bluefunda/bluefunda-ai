package cmd

import "testing"

func TestNextFallback(t *testing.T) {
	t.Setenv("BAI_FALLBACK_MODEL", "")
	t.Setenv("BAI_ESCALATION_MODEL", "")
	cases := []struct {
		name        string
		step        int
		current     string
		interactive bool
		want        string
	}{
		{"step 2: cheap fallback", 2, "groq", true, "gemini"},
		{"step 3 interactive: escalate", 3, "gemini", true, "anthropic"},
		{"step 3 headless: stop", 3, "gemini", false, ""},
		{"already on escalation model", 3, "anthropic", true, ""},
		{"no step 4", 4, "anthropic", true, ""},
	}
	for _, c := range cases {
		if got := nextFallback(c.step, c.current, c.interactive); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	t.Setenv("BAI_ESCALATION_MODEL", "off")
	if got := nextFallback(3, "gemini", true); got != "" {
		t.Errorf("BAI_ESCALATION_MODEL=off: got %q", got)
	}
}
