package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// withImages returns a test model with n pasted images attached and mouse reporting synced.
func withImages(t *testing.T, n int) Model {
	t.Helper()
	m := newTestModel("")
	data := encodedImage(t, "png", 240, 120)
	for i := 0; i < n; i++ {
		m = m.addImage(Image{MediaType: "image/png", Data: data})
	}
	m, cmd := m.syncMouse()
	runCmd(cmd)
	return m
}

// pillCell finds a screen cell inside the pill of image i.
func pillCell(t *testing.T, m Model, i int) (int, int) {
	t.Helper()
	for y := 0; y < m.height; y++ {
		for x := 0; x < m.width; x++ {
			if m.pillAt(x, y) == i {
				return x, y
			}
		}
	}
	t.Fatalf("pill %d not on screen", i)
	return -1, -1
}

func mouse(x, y int, action tea.MouseAction, button tea.MouseButton) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Action: action, Button: button}
}

func imageNames(m Model) []string {
	var out []string
	for _, img := range m.images {
		out = append(out, img.Name)
	}
	return out
}

// Hovering a pill shows the remove "×" on that pill only; moving off hides it.
func TestPillHoverShowsRemoveOnThatPillOnly(t *testing.T) {
	stubMouse(t)
	m := withImages(t, 2)
	x, y := pillCell(t, m, 1)
	next, _ := m.handleMouse(mouse(x, y, tea.MouseActionMotion, tea.MouseButtonNone))
	m = next.(Model)
	if m.pillHover != 2 {
		t.Fatalf("pillHover = %d, want 2 (the second pill)", m.pillHover)
	}
	box := ansiStrip(m.renderInput())
	if n := removeMarks(box); n != 1 {
		t.Fatalf("want exactly one remove ×, got %d:\n%s", n, box)
	}
	row := strings.Split(box, "\n")[1]
	if strings.Index(row, "image-2.png") > lastRemoveMark(row) {
		t.Fatalf("the × should be on the second pill:\n%s", box)
	}

	next, _ = m.handleMouse(mouse(0, 0, tea.MouseActionMotion, tea.MouseButtonNone))
	m = next.(Model)
	if m.pillHover != 0 || removeMarks(ansiStrip(m.renderInput())) != 0 {
		t.Fatalf("× should go when the mouse leaves the pills (hover=%d)", m.pillHover)
	}
}

// Clicking a pill removes that image, not the others.
func TestPillClickRemovesThatImage(t *testing.T) {
	stubMouse(t)
	m := withImages(t, 3)
	x, y := pillCell(t, m, 1)
	next, _ := m.handleMouse(mouse(x, y, tea.MouseActionPress, tea.MouseButtonLeft))
	m = next.(Model)
	got := strings.Join(imageNames(m), ",")
	if got != "image.png,image-3.png" {
		t.Fatalf("images after clicking the second pill = %s", got)
	}
	if m.pillHover != 0 {
		t.Errorf("hover should reset after a removal, got %d", m.pillHover)
	}
}

// A click outside the pills removes nothing.
func TestClickOutsidePillsKeepsImages(t *testing.T) {
	stubMouse(t)
	m := withImages(t, 2)
	next, _ := m.handleMouse(mouse(0, 0, tea.MouseActionPress, tea.MouseButtonLeft))
	if n := len(next.(Model).images); n != 2 {
		t.Fatalf("images = %d, want 2", n)
	}
}

// Mouse reporting is on while an image is attached and off once the last one is removed.
func TestMouseOnWithImagesOffWhenLastRemoved(t *testing.T) {
	on, off := stubMouse(t)
	m := withImages(t, 1)
	if !m.mouseOn || *on != 1 {
		t.Fatalf("mouseOn=%v enable=%d; want mouse on with an image attached", m.mouseOn, *on)
	}
	m = m.removeImage(0)
	m, cmd := m.syncMouse()
	runCmd(cmd)
	if m.mouseOn || *off != 1 {
		t.Fatalf("mouseOn=%v disable=%d; want mouse off with no image and no menu", m.mouseOn, *off)
	}
}

// With an image attached, closing a menu keeps the mouse on; it goes off only when both are gone.
func TestMouseStaysOnUntilMenuAndPillsAreGone(t *testing.T) {
	on, off := stubMouse(t)
	m := withImages(t, 1)
	var cmd tea.Cmd
	m, cmd = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	runCmd(cmd)
	if !m.menuOpen() || !m.mouseOn {
		t.Fatalf("menu open=%v mouseOn=%v", m.menuOpen(), m.mouseOn)
	}
	m, cmd = update(m, tea.KeyMsg{Type: tea.KeyEsc})
	runCmd(cmd)
	if m.menuOpen() || !m.mouseOn || *off != 0 {
		t.Fatalf("after Esc: menu=%v mouseOn=%v disable=%d; the pill still wants the mouse", m.menuOpen(), m.mouseOn, *off)
	}
	m = m.removeImage(0)
	m, cmd = m.syncMouse()
	runCmd(cmd)
	if m.mouseOn || *off != 1 || *on != 1 {
		t.Fatalf("mouseOn=%v enable=%d disable=%d; want one on and one off", m.mouseOn, *on, *off)
	}
}

// The hover "×" takes the pill's padding cell: the pill's width doesn't change.
func TestPillHoverKeepsWidth(t *testing.T) {
	th := NewTheme(true)
	st := newChipStyles(th)
	data := encodedImage(t, "png", 240, 120)
	for name, c := range map[string]ImageChip{
		"thumbnail": {Name: "image.png", Width: 240, Height: 120, Thumb: makeThumb(data)},
		"glyph":     {Name: "image.png", Width: 240, Height: 120},
	} {
		plain, hovered := st.renderPillHover(c, false), st.renderPillHover(c, true)
		if lipgloss.Width(plain) != lipgloss.Width(hovered) || lipgloss.Width(plain) != pillWidth(c) {
			t.Errorf("%s: width plain=%d hovered=%d pillWidth=%d", name, lipgloss.Width(plain), lipgloss.Width(hovered), pillWidth(c))
		}
		if lipgloss.Height(plain) != lipgloss.Height(hovered) {
			t.Errorf("%s: height changed on hover", name)
		}
		if !strings.Contains(ansiStrip(hovered), "×") {
			t.Errorf("%s: hovered pill has no ×", name)
		}
	}
}

// The layout used for hit-testing matches what is drawn.
func TestPillLayoutMatchesRendering(t *testing.T) {
	th := NewTheme(true)
	data := encodedImage(t, "png", 240, 120)
	chips := []ImageChip{
		{Name: "image.png", Width: 240, Height: 120, Thumb: makeThumb(data)},
		{Name: "image-2.png", Width: 240, Height: 120, Thumb: makeThumb(data)},
	}
	lay := layoutImageChips(chips, 80)
	if len(lay.slots) != 2 {
		t.Fatalf("slots = %d", len(lay.slots))
	}
	last := lay.slots[1]
	if w := lipgloss.Width(renderImageChips(chips, 80, th)); w != last.x+last.w {
		t.Errorf("rendered width %d, layout ends at %d", w, last.x+last.w)
	}
}

// removeMarks counts the hover "×" marks in a rendered input box: a "×" that ends a pill (after
// a name, "image.png×", or after the size, "240×120×"), not the one inside a size.
func removeMarks(box string) int {
	return strings.Count(box, ".png×") + strings.Count(box, "120×")
}

// lastRemoveMark is the byte index of the hover mark in a row, or -1.
func lastRemoveMark(row string) int {
	return max(strings.LastIndex(row, ".png×"), strings.LastIndex(row, "120×"))
}
