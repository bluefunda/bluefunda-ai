package tui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
)

// The footer shows how much context is left before auto-compaction, as
// Claude Code does: only once half of it is used, and in the warning color
// when little is left. SessionConfig.ContextFn reports the estimate and the
// compaction threshold.

const (
	// contextShowLeftPct: the gauge appears once at most this much is left.
	contextShowLeftPct = 50
	// contextWarnLeftPct: below this much left, it turns warning-colored.
	contextWarnLeftPct = 20
)

// contextLeftPct is the percentage of limit not yet used by used, rounded
// down and clamped to [0, 100]. ok is false when there is no limit.
func contextLeftPct(used, limit int) (pct int, ok bool) {
	if limit <= 0 {
		return 0, false
	}
	used = max(used, 0)
	if used >= limit {
		return 0, true
	}
	return (limit - used) * 100 / limit, true
}

// renderContextLeft is the footer's context gauge ("context 38% left"), or
// "" while more than contextShowLeftPct is left or nothing is known.
func (m Model) renderContextLeft() string {
	if m.cfg.ContextFn == nil {
		return ""
	}
	pct, ok := contextLeftPct(m.cfg.ContextFn())
	if !ok || pct > contextShowLeftPct {
		return ""
	}
	text := fmt.Sprintf("context %d%% left", pct)
	if pct < contextWarnLeftPct {
		return lipgloss.NewStyle().Foreground(m.theme.Warning).Render(text + " · /compact")
	}
	return m.theme.Footer.Render(text)
}
