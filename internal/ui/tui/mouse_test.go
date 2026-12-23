package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// stubMouse counts mouse on/off commands and silences the cursor query.
func stubMouse(t *testing.T) (on, off *int) {
	t.Helper()
	var onN, offN int
	e, d, q := enableMouse, disableMouse, queryCursor
	enableMouse = func() tea.Msg { onN++; return nil }
	disableMouse = func() tea.Msg { offN++; return nil }
	queryCursor = func() {}
	t.Cleanup(func() { enableMouse, disableMouse, queryCursor = e, d, q })
	return &onN, &offN
}

// runCmd runs cmd and, for a batch, every command in it (not following
// further commands they return).
func runCmd(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if b, ok := cmd().(tea.BatchMsg); ok {
		for _, c := range b {
			runCmd(c)
		}
	}
}

func openSlashMenu(t *testing.T, typed string) (Model, tea.Cmd) {
	t.Helper()
	m := newTestModel("")
	var cmd tea.Cmd
	for _, r := range typed {
		m, cmd = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if !m.menuOpen() {
		t.Fatalf("menu not open after typing %q", typed)
	}
	return m, cmd
}

// screenRowOf finds the screen row the given menu item is drawn on.
func screenRowOf(t *testing.T, m Model, item int) int {
	t.Helper()
	for y := 0; y < m.height; y++ {
		if m.menuItemAt(4, y) == item {
			return y
		}
	}
	t.Fatalf("item %d not on screen", item)
	return -1
}

func indexOf(m Model, name string) int {
	for i, c := range m.slashMatches {
		if c.Name == name {
			return i
		}
	}
	return -1
}

// Mouse reporting is on only while a menu is open.
func TestMouseOnlyWhileMenuIsOpen(t *testing.T) {
	on, off := stubMouse(t)
	m, cmd := openSlashMenu(t, "/")
	runCmd(cmd)
	if !m.mouseOn || *on != 1 {
		t.Fatalf("mouseOn=%v enable=%d; want mouse on when the menu opens", m.mouseOn, *on)
	}
	m, cmd = update(m, tea.KeyMsg{Type: tea.KeyEsc})
	runCmd(cmd)
	if m.mouseOn || *off != 1 {
		t.Errorf("mouseOn=%v disable=%d; want mouse off when the menu closes", m.mouseOn, *off)
	}
}

// A click on a row runs that command.
func TestClickRunsCommand(t *testing.T) {
	stubMouse(t)
	m, _ := openSlashMenu(t, "/he")
	i := indexOf(m, "/help")
	if i < 0 {
		t.Fatal("/help not in the menu")
	}
	y := screenRowOf(t, m, i)
	m, _ = update(m, tea.MouseMsg{X: 4, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.showSlash || !strings.Contains(lastSystemText(m), "Enter") {
		t.Errorf("menu=%v last=%q; want /help run by the click", m.showSlash, lastSystemText(m))
	}
}

// A click on a command that needs an argument fills it in and waits.
func TestClickCompletesCommandNeedingArgument(t *testing.T) {
	stubMouse(t)
	m, _ := openSlashMenu(t, "/res")
	i := indexOf(m, "/resume")
	if i < 0 {
		t.Fatal("/resume not in the menu")
	}
	before := len(m.messages)
	m, _ = update(m, tea.MouseMsg{X: 4, Y: screenRowOf(t, m, i), Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.textarea.Value() != "/resume " || len(m.messages) != before {
		t.Errorf("input=%q; want \"/resume \" and nothing run", m.textarea.Value())
	}
}

// Hover highlights; the wheel moves the highlight; clicks outside are ignored.
func TestHoverWheelAndOutsideClicks(t *testing.T) {
	stubMouse(t)
	m, _ := openSlashMenu(t, "/")
	m, _ = update(m, tea.MouseMsg{X: 4, Y: screenRowOf(t, m, 2), Action: tea.MouseActionMotion, Button: tea.MouseButtonNone})
	if m.slashIdx != 2 || !m.showSlash {
		t.Fatalf("slashIdx=%d; want hover to highlight row 2 without running it", m.slashIdx)
	}
	m, _ = update(m, tea.MouseMsg{X: 4, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if m.slashIdx != 3 {
		t.Errorf("slashIdx=%d; want the wheel to move the highlight down", m.slashIdx)
	}
	m, _ = update(m, tea.MouseMsg{X: 4, Y: m.height - 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if !m.showSlash || m.textarea.Value() != "/" {
		t.Errorf("menu=%v input=%q; a click outside the menu must do nothing", m.showSlash, m.textarea.Value())
	}
}

// The model picker works the same way.
func TestClickPicksModel(t *testing.T) {
	stubMouse(t)
	m := newTestModel("")
	m, _ = update(m, ModelsLoadedMsg{Items: []ModelInfo{{Name: "groq"}, {Name: "anthropic"}, {Name: "qwen-coder"}}})
	if !m.menuOpen() {
		t.Fatal("model picker not open")
	}
	m, _ = update(m, tea.MouseMsg{X: 4, Y: screenRowOf(t, m, 1), Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.cfg.Model != "anthropic" || m.showModelPicker {
		t.Errorf("model=%q picker=%v; want the clicked model chosen", m.cfg.Model, m.showModelPicker)
	}
}

func TestCursorReport(t *testing.T) {
	if row, ok := parseCursorReport("?CSI[49 50 59 49 82]?"); !ok || row != 12 {
		t.Errorf("row=%d ok=%v; want 12", row, ok)
	}
	for _, bad := range []string{"?CSI[49 50 59 49 65]?", "?CSI[]?", "?CSI[x]?"} {
		if _, ok := parseCursorReport(bad); ok {
			t.Errorf("%q parsed as a cursor report", bad)
		}
	}
	// The view ends above the screen's last line: its top stays put.
	m, _ := openSlashMenu(t, "/")
	viewLines := lipgloss.Height(m.View())
	lastRow := viewLines + 1 // 1-based: the view's last line, two rows above where it would start at the top
	if lastRow >= m.height {
		t.Skipf("view of %d lines doesn't leave room on a %d-row screen", viewLines, m.height)
	}
	m = m.placeFromCursor(lastRow)
	if !m.place.known || m.place.bottom || m.place.top != lastRow-viewLines {
		t.Fatalf("place = %+v; want a fixed top at row %d", m.place, lastRow-viewLines)
	}
	y := screenRowOf(t, m, 0)
	if y < m.place.top || y >= lastRow {
		t.Errorf("first item on row %d; want it inside the view (rows %d–%d)", y, m.place.top, lastRow-1)
	}
	// At the screen's bottom: anchored there.
	if p := m.placeFromCursor(m.height).place; !p.bottom {
		t.Errorf("place = %+v; want bottom-anchored", p)
	}
}
