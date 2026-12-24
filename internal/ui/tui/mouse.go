package tui

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Mouse support for the slash-command menu and the model picker (hover
// highlights an item, a left click picks it as Enter does, the wheel moves the
// highlight) and for the image pills above the input (hover shows a remove
// "×", a click removes that image). Mouse reporting is on only while a menu is
// open or an image is attached, so everywhere else the terminal's own text
// selection and copy work as usual.
//
// The view is drawn inline at the bottom of the terminal's text, not on a
// full screen, so a click's row is turned into a view line from where the
// view sits: asked of the terminal (a cursor position report) when a menu
// opens, else assumed at the bottom of the screen.

const (
	slashMenuMax       = 6 // slash menu rows shown at once
	modelPickerVisible = 8 // model picker rows shown at once
)

// Swappable for tests.
var (
	enableMouse  tea.Cmd = tea.EnableMouseAllMotion // motion without a button held, for hover
	disableMouse tea.Cmd = tea.DisableMouse
	// queryCursor asks the terminal where the cursor is; the reply comes back
	// as input (cursorRow). The renderer leaves the cursor at the start of
	// the view's last line.
	queryCursor = func() { _, _ = os.Stdout.WriteString("\x1b[6n") }
)

// viewPlace is where the view sits on the screen, from a cursor report.
type viewPlace struct {
	known  bool
	bottom bool // the view ends on the screen's last line (it moves up as it grows)
	top    int  // otherwise: its first screen row, which stays put
}

// menuOpen reports whether a list the mouse can pick from is shown.
func (m Model) menuOpen() bool {
	return (m.showSlash && len(m.slashMatches) > 0 && !m.showMention) ||
		(m.showModelPicker && len(m.modelPickerItems) > 0)
}

// pillsShown reports whether image pills are on screen in the input box.
func (m Model) pillsShown() bool {
	return len(m.images) > 0 && m.ready && !m.input.editing &&
		(m.pendingApproval == nil || m.approvalFeedback) && (m.pendingQuestion == nil || m.questionTyping)
}

// mouseWanted reports whether anything on screen takes the mouse: a menu or image pills.
func (m Model) mouseWanted() bool {
	return m.menuOpen() || m.pillsShown()
}

// syncMouse turns mouse reporting on when a menu opens or an image is attached, and off once
// neither is shown.
func (m Model) syncMouse() (Model, tea.Cmd) {
	want := m.mouseWanted()
	if m.pillHover > len(m.images) || !m.pillsShown() {
		m.pillHover = 0
	}
	switch {
	case want && !m.mouseOn:
		m.mouseOn = true
		m.place = viewPlace{}
		return m, tea.Batch(enableMouse, locateView)
	case !want && m.mouseOn:
		m.mouseOn = false
		m.place = viewPlace{}
		return m, disableMouse
	}
	return m, nil
}

// locateView asks for the cursor position once the menu's frame is drawn.
func locateView() tea.Msg {
	time.Sleep(60 * time.Millisecond)
	queryCursor()
	return nil
}

// cursorRow reads a cursor position report ("ESC [ row ; col R"), which the
// input reader hands over as an unrecognised CSI sequence. Rows are 1-based.
func cursorRow(msg tea.Msg) (int, bool) {
	if fmt.Sprintf("%T", msg) != "tea.unknownCSISequenceMsg" {
		return 0, false
	}
	s, ok := msg.(fmt.Stringer)
	if !ok {
		return 0, false
	}
	return parseCursorReport(s.String())
}

// parseCursorReport reads the row from the input reader's text for an
// unrecognised CSI sequence, "?CSI[49 50 59 49 82]?" (the bytes after
// "ESC [", here "12;1R").
func parseCursorReport(str string) (int, bool) {
	inner := strings.TrimSuffix(strings.TrimPrefix(str, "?CSI["), "]?")
	var b []byte
	for _, f := range strings.Fields(inner) {
		n, err := strconv.Atoi(f)
		if err != nil {
			return 0, false
		}
		b = append(b, byte(n))
	}
	text := string(b)
	if !strings.HasSuffix(text, "R") {
		return 0, false
	}
	row, _, found := strings.Cut(strings.TrimSuffix(text, "R"), ";")
	if !found {
		return 0, false
	}
	n, err := strconv.Atoi(row)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// placeFromCursor records where the view is from the cursor's row (1-based),
// which is the view's last line.
func (m Model) placeFromCursor(row int) Model {
	last := row - 1
	shown := min(lipgloss.Height(m.View()), max(m.height, 1))
	if last >= m.height-1 {
		m.place = viewPlace{known: true, bottom: true}
	} else {
		m.place = viewPlace{known: true, top: last - shown + 1}
	}
	return m
}

// viewLineAt turns a screen row into a line of the current view, or -1.
func (m Model) viewLineAt(y int) int {
	lines := lipgloss.Height(m.View())
	shown := min(lines, max(m.height, 1))
	top := m.height - shown
	if m.place.known && !m.place.bottom {
		top = m.place.top
	}
	line := y - top
	if line < 0 || line >= shown {
		return -1
	}
	return line + (lines - shown) // the renderer drops lines above the screen
}

// menuStart is the view line of the open menu's top border.
func (m Model) menuStart() int {
	return lipgloss.Height(m.View()) - lipgloss.Height(m.viewBottom())
}

// menuItemAt is the index of the slash command or model under screen row y,
// or -1 (the borders, the picker's header, or outside the menu).
func (m Model) menuItemAt(x, y int) int {
	line := m.viewLineAt(y)
	if line < 0 || x < 0 || x >= m.width {
		return -1
	}
	rel := line - m.menuStart() - 1 // below the top border
	switch {
	case m.showSlash && len(m.slashMatches) > 0 && !m.showMention:
		start, end := m.slashWindow()
		if rel >= 0 && rel < end-start {
			return start + rel
		}
	case m.showModelPicker && len(m.modelPickerItems) > 0:
		rel-- // the header line
		start, end := m.modelPickerWindow()
		if rel >= 0 && rel < end-start {
			return start + rel
		}
	}
	return -1
}

// pillAt is the index of the image whose pill is under screen cell (x, y), or -1. The pill row
// is the first line(s) inside the input box, laid out by layoutImageChips at the same width
// renderInput uses, after the box's border and left padding.
func (m Model) pillAt(x, y int) int {
	if !m.pillsShown() {
		return -1
	}
	line := m.viewLineAt(y)
	if line < 0 {
		return -1
	}
	width := m.width - 6
	chips := chipsOf(m.images)
	tail := lipgloss.Height(m.renderInput()) + lipgloss.Height(m.renderHeader()) + lipgloss.Height(m.renderFooter())
	rowStart := lipgloss.Height(m.View()) - tail + 1 // below the input box's top border
	rowH := lipgloss.Height(renderImageChips(chips, width, m.theme))
	if line < rowStart || line >= rowStart+rowH {
		return -1
	}
	col := x - inputContentLeft
	for _, sl := range layoutImageChips(chips, width).slots {
		if col >= sl.x && col < sl.x+sl.w {
			return sl.index
		}
	}
	return -1
}

// inputContentLeft is the input box's first content column: its border and left padding.
const inputContentLeft = 2

// handleMouse highlights on hover, picks on a left click and scrolls on the
// wheel, in whichever menu is open; with no menu, it handles the image pills.
func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if !m.menuOpen() {
		return m.handlePillMouse(msg)
	}
	slash := m.showSlash && len(m.slashMatches) > 0 && !m.showMention
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		step := 1
		if msg.Button == tea.MouseButtonWheelUp {
			step = -1
		}
		if slash {
			m.slashIdx = clampIdx(m.slashIdx+step, len(m.slashMatches))
		} else {
			m.modelPickerIdx = clampIdx(m.modelPickerIdx+step, len(m.modelPickerItems))
		}
		return m, nil
	}
	i := m.menuItemAt(msg.X, msg.Y)
	if i < 0 {
		return m, nil
	}
	if slash {
		m.slashIdx = i
	} else {
		m.modelPickerIdx = i
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil // hover
	}
	if slash {
		return m.runSlash(m.slashMatches[i])
	}
	return m.handleModelPickerKey(tea.KeyMsg{Type: tea.KeyEnter})
}

func clampIdx(i, n int) int {
	return max(0, min(i, n-1))
}

// The menus scroll as Claude Code's do: the visible rows move only when the highlight would
// leave them (keyboard or wheel), never to centre it. Centring made a hover scroll the list —
// the rows moved under a still pointer, which hovered the next row, and so on.

// scrollTop is the first visible row for a list of n rows shown size at a time, moved from top
// only as far as needed to keep idx in view.
func scrollTop(idx, top, n, size int) int {
	if n <= size {
		return 0
	}
	if idx < top {
		top = idx
	}
	if idx >= top+size {
		top = idx - size + 1
	}
	return max(0, min(top, n-size))
}

// slashWindow is the range of slash commands shown (at most slashMenuMax).
func (m Model) slashWindow() (int, int) {
	n := len(m.slashMatches)
	start := scrollTop(m.slashIdx, m.slashTop, n, slashMenuMax)
	return start, min(start+slashMenuMax, n)
}

// modelPickerWindow is the range of models shown (at most modelPickerVisible).
func (m Model) modelPickerWindow() (int, int) {
	n := len(m.modelPickerItems)
	start := scrollTop(m.modelPickerIdx, m.modelPickerTop, n, modelPickerVisible)
	return start, min(start+modelPickerVisible, n)
}

// keepMenusInView stores where each menu's visible rows start, after the highlight moved.
func (m Model) keepMenusInView() Model {
	m.slashTop, _ = m.slashWindow()
	m.modelPickerTop, _ = m.modelPickerWindow()
	return m
}

// handlePillMouse shows the remove "×" on the pill under the mouse and removes that image on a
// left click.
func (m Model) handlePillMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	i := m.pillAt(msg.X, msg.Y)
	m.pillHover = i + 1
	if i >= 0 && msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
		return m.removeImage(i), nil
	}
	return m, nil
}
