package cmd

import "testing"

func TestFallbackModel_DefaultsToGemini(t *testing.T) {
	t.Setenv("BAI_FALLBACK_MODEL", "")
	if got := fallbackModel("groq"); got != "gemini" {
		t.Errorf("fallbackModel(groq) = %q, want gemini (never Claude by default)", got)
	}
	if got := fallbackModel("gemini"); got != "" {
		t.Errorf("fallbackModel(gemini) = %q, want none", got)
	}
	t.Setenv("BAI_FALLBACK_MODEL", "anthropic")
	if got := fallbackModel("groq"); got != "anthropic" {
		t.Errorf("BAI_FALLBACK_MODEL=anthropic: got %q", got)
	}
	t.Setenv("BAI_FALLBACK_MODEL", "off")
	if got := fallbackModel("groq"); got != "" {
		t.Errorf("BAI_FALLBACK_MODEL=off: got %q", got)
	}
}
