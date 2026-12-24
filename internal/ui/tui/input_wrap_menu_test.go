package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// A long single line wraps onto more rows as it is typed, instead of the box staying one
// row tall and showing only the end of the line.
func TestInputGrowsAsALongLineIsTyped(t *testing.T) {
	m := newTestModel("")
	text := strings.Repeat("planned inprogress completed archived ", 6) // ~230 chars, one line
	for _, r := range text {
		m, _ = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if got := m.textarea.Height(); got < 3 {
		t.Fatalf("input height after a ~230-char line at width 80 = %d, want at least 3 rows", got)
	}
	if got, want := m.textarea.Height(), m.effectiveInputRows(); got != want {
		t.Fatalf("input height %d, want the wrapped row count %d", got, want)
	}
}

func TestInputRowsCountWordWrap(t *testing.T) {
	m := newTestModel("")
	m.textarea.SetValue("short")
	if got := m.effectiveInputRows(); got != 1 {
		t.Fatalf("one short line: rows = %d, want 1", got)
	}
	m.textarea.SetValue(strings.Repeat("x", 2000))
	if got := m.effectiveInputRows(); got != inputMaxLines {
		t.Fatalf("very long text: rows = %d, want the cap %d", got, inputMaxLines)
	}
}

// The menus scroll only when the highlight would leave the visible rows, so hovering a row
// (which moves the highlight to it) never moves the list.
func TestScrollTopMovesOnlyWhenNeeded(t *testing.T) {
	cases := []struct{ idx, top, n, size, want int }{
		{0, 0, 3, 6, 0},    // fits: no scrolling
		{3, 0, 20, 6, 0},   // inside the window: stays
		{5, 0, 20, 6, 0},   // last visible row (a hover there): stays
		{6, 0, 20, 6, 1},   // one past: scrolls by one
		{2, 5, 20, 6, 2},   // above the window: scrolls up to it
		{19, 0, 20, 6, 14}, // the end
	}
	for _, c := range cases {
		if got := scrollTop(c.idx, c.top, c.n, c.size); got != c.want {
			t.Errorf("scrollTop(%d, %d, %d, %d) = %d, want %d", c.idx, c.top, c.n, c.size, got, c.want)
		}
	}
}

func TestHoveringTheLastVisibleRowDoesNotScroll(t *testing.T) {
	m := newTestModel("")
	m.slashMatches = make([]SlashCommand, 20)
	m.showSlash = true
	m.slashIdx, m.slashTop = 0, 0
	m = m.keepMenusInView()
	// A hover over the last visible row highlights it...
	m.slashIdx = slashMenuMax - 1
	m = m.keepMenusInView()
	if start, _ := m.slashWindow(); start != 0 {
		t.Fatalf("hovering the last visible row scrolled the menu to start %d", start)
	}
	// ...and stays put on the next render, so there is no feedback loop.
	m = m.keepMenusInView()
	if start, _ := m.slashWindow(); start != 0 {
		t.Fatalf("menu kept scrolling: start %d", start)
	}
}
