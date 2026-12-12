package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestContextLeftPct(t *testing.T) {
	tests := []struct {
		used, limit, want int
		ok                bool
	}{
		{0, 100_000, 100, true},
		{50_000, 100_000, 50, true},
		{62_000, 100_000, 38, true},
		{62_500, 100_000, 37, true}, // rounds down: never claims more than is left
		{99_999, 100_000, 0, true},
		{100_000, 100_000, 0, true},
		{150_000, 100_000, 0, true},
		{-5, 100_000, 100, true},
		{10, 0, 0, false},
	}
	for _, tt := range tests {
		got, ok := contextLeftPct(tt.used, tt.limit)
		if got != tt.want || ok != tt.ok {
			t.Errorf("contextLeftPct(%d, %d) = %d, %v; want %d, %v", tt.used, tt.limit, got, ok, tt.want, tt.ok)
		}
	}
}

func modelWithContext(used, limit int) Model {
	m := newTestModel("")
	m.cfg.ContextFn = func() (int, int) { return used, limit }
	return m
}

func TestFooterContextLeft_Thresholds(t *testing.T) {
	tests := []struct {
		used     int
		want     string // "" = no gauge
		warnHint bool
	}{
		{0, "", false},
		{40_000, "", false},
		{49_000, "", false},
		{50_000, "context 50% left", false},
		{62_000, "context 38% left", false},
		{80_000, "context 20% left", false},
		{85_000, "context 15% left", true},
		{120_000, "context 0% left", true},
	}
	for _, tt := range tests {
		m := modelWithContext(tt.used, 100_000)
		footer := ansi.Strip(m.renderFooter())
		if tt.want == "" {
			if strings.Contains(footer, "context") {
				t.Errorf("used %d: footer %q should not show the gauge", tt.used, footer)
			}
			continue
		}
		if !strings.Contains(footer, tt.want) {
			t.Errorf("used %d: footer %q, want %q", tt.used, footer, tt.want)
		}
		if tt.warnHint != strings.Contains(footer, "/compact") {
			t.Errorf("used %d: footer %q, warning hint want %v", tt.used, footer, tt.warnHint)
		}
		if !strings.Contains(footer, "Enter send") {
			t.Errorf("used %d: hints should stay: %q", tt.used, footer)
		}
		if w := lipgloss.Width(m.renderFooter()); w != m.width {
			t.Errorf("used %d: footer width %d, want right-aligned to %d", tt.used, w, m.width)
		}
	}
}

func TestFooterContextLeft_NoContextFn(t *testing.T) {
	m := newTestModel("")
	if strings.Contains(ansi.Strip(m.renderFooter()), "context") {
		t.Error("no ContextFn: no gauge")
	}
}

func TestFooterContextLeft_FitsNarrowWidths(t *testing.T) {
	for _, width := range []int{40, 50, 60, 80, 120} {
		m := modelWithContext(90_000, 100_000)
		m.updateAvailable = "v9.9.9"
		m.width = width
		footer := m.renderFooter()
		if w := lipgloss.Width(footer); w > width {
			t.Errorf("width %d: footer is %d wide: %q", width, w, ansi.Strip(footer))
		}
		plain := ansi.Strip(footer)
		// The gauge outranks the update badge, which goes first.
		if strings.Contains(plain, "v9.9.9") && !strings.Contains(plain, "context 10% left") {
			t.Errorf("width %d: badge kept but gauge dropped: %q", width, plain)
		}
		if width >= 60 && !strings.Contains(plain, "context 10% left") {
			t.Errorf("width %d: gauge should fit: %q", width, plain)
		}
	}
	// Wide enough: both, and the update badge still works.
	m := modelWithContext(90_000, 100_000)
	m.updateAvailable = "v9.9.9"
	m.width = 160
	plain := ansi.Strip(m.renderFooter())
	if !strings.Contains(plain, "context 10% left") || !strings.Contains(plain, "v9.9.9") {
		t.Errorf("wide footer should show gauge and badge: %q", plain)
	}
}

func TestFooterUpdateBadgeWithoutGauge(t *testing.T) {
	m := newTestModel("")
	m.updateAvailable = "v9.9.9"
	plain := ansi.Strip(m.renderFooter())
	if !strings.Contains(plain, "v9.9.9") || strings.Contains(plain, "context") {
		t.Errorf("footer %q", plain)
	}
}
