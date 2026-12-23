package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func encodedImage(t *testing.T, format string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&buf, img)
	case "jpeg":
		err = jpeg.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageDims(t *testing.T) {
	if w, h := imageDims(encodedImage(t, "png", 1638, 578)); w != 1638 || h != 578 {
		t.Errorf("png = %d×%d", w, h)
	}
	if w, h := imageDims(encodedImage(t, "jpeg", 40, 30)); w != 40 || h != 30 {
		t.Errorf("jpeg = %d×%d", w, h)
	}
	if w, h := imageDims([]byte("not an image")); w != 0 || h != 0 {
		t.Errorf("unknown = %d×%d, want 0×0", w, h)
	}
}

func TestImageChipRendering(t *testing.T) {
	plain := lipgloss.NewStyle()
	chips := []ImageChip{{Name: "image.png", Width: 1638, Height: 578}, {Name: "image-2.png"}}
	got := renderImageChips(chips, 80, plain)
	if got != "▣ image.png 1638×578  ▣ image-2.png" {
		t.Errorf("chips = %q", got)
	}
	long := []ImageChip{{Name: strings.Repeat("a", 60) + ".png", Width: 10, Height: 10}}
	if got := renderImageChips(long, 80, plain); !strings.Contains(got, "…") || lipgloss.Width(got) > 80 {
		t.Errorf("long name = %q", got)
	}
	many := []ImageChip{{Name: "image.png"}, {Name: "image-2.png"}, {Name: "image-3.png"}, {Name: "image-4.png"}}
	if got := renderImageChips(many, 30, plain); !strings.Contains(got, "more") || lipgloss.Width(got) > 30 {
		t.Errorf("narrow = %q (width %d)", got, lipgloss.Width(got))
	}
	if renderImageChips(nil, 80, plain) != "" {
		t.Error("no images should render nothing")
	}
}

// A pasted image gets a name and its size; its chip shows in the input and leaves with its marker.
func TestImageChipsFollowMarkers(t *testing.T) {
	m := newTestModel("")
	m, _ = update(m, clipboardImageMsg{img: Image{MediaType: "image/png", Data: encodedImage(t, "png", 1638, 578)}})
	m, _ = update(m, clipboardImageMsg{img: Image{MediaType: "image/png", Data: encodedImage(t, "png", 10, 20)}})
	if m.images[0].Name != "image.png" || m.images[1].Name != "image-2.png" || m.images[0].Width != 1638 {
		t.Fatalf("images = %+v", m.images)
	}
	if m.input.notice != "" {
		t.Errorf("attach notice still shown: %q", m.input.notice)
	}
	in := m.renderInput()
	if !strings.Contains(in, "image.png 1638×578") || !strings.Contains(in, "image-2.png 10×20") {
		t.Fatalf("input box has no chips:\n%s", in)
	}
	m.textarea.SetValue("only [image 2] please")
	if in := m.renderInput(); strings.Contains(in, "1638×578") || !strings.Contains(in, "image-2.png") {
		t.Fatalf("chip didn't follow the deleted marker:\n%s", in)
	}
}

func TestSentMessageShowsChips(t *testing.T) {
	m := newTestModel("")
	m, _ = update(m, clipboardImageMsg{img: Image{MediaType: "image/png", Data: encodedImage(t, "png", 1638, 578)}})
	m.textarea.SetValue("what is this [image 1]")
	_ = TakeImages()
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	_ = TakeImages()
	idx := -1
	for i := range m.messages {
		if m.messages[i].Role == RoleUser {
			idx = i
		}
	}
	if idx < 0 || len(m.messages[idx].Images) != 1 || m.messages[idx].Images[0].Name != "image.png" {
		t.Fatalf("user message chips missing (idx %d)", idx)
	}
	if out := m.renderMessageAt(idx, 80); !strings.Contains(out, "▣ image.png 1638×578") {
		t.Fatalf("sent message has no chip:\n%s", out)
	}
}

// Cmd+V on macOS: an empty or whitespace-only bracketed paste looks for an image; text pastes don't.
func TestEmptyPasteLooksForImage(t *testing.T) {
	for _, runes := range []string{"", " ", "\n\t "} {
		if !isEmptyPaste(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(runes), Paste: true}) {
			t.Errorf("paste %q should look for an image", runes)
		}
	}
	if isEmptyPaste(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("https://x/y.png"), Paste: true}) {
		t.Error("a text paste must stay a text paste")
	}
	if isEmptyPaste(tea.KeyMsg{Type: tea.KeyRunes, Runes: nil}) {
		t.Error("a non-paste key isn't a paste")
	}

	m := newTestModel("")
	_, cmd := update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: nil, Paste: true})
	if cmd == nil {
		t.Fatal("empty paste returned no clipboard read")
	}
	// No image on the clipboard after an empty paste: silent.
	m, _ = update(m, clipboardImageMsg{err: errNoClipboardImage, silent: true})
	if m.input.notice != "" || len(m.images) != 0 {
		t.Fatalf("silent: notice %q images %d", m.input.notice, len(m.images))
	}
	// An image found that way attaches like Ctrl+V.
	m, _ = update(m, clipboardImageMsg{img: Image{MediaType: "image/png", Data: encodedImage(t, "png", 4, 4)}, silent: true})
	if len(m.images) != 1 || !strings.Contains(m.textarea.Value(), "[image 1]") {
		t.Fatalf("image from empty paste not attached: %d %q", len(m.images), m.textarea.Value())
	}
}
