package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func withProfile(t *testing.T, p termenv.Profile) {
	t.Helper()
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(p)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

// A 6×4 image whose pixels are already the thumbnail's: left half red, right half blue,
// top two rows bright, bottom two dark.
func quadImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, thumbPxW, thumbPxH))
	for y := 0; y < thumbPxH; y++ {
		for x := 0; x < thumbPxW; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= thumbPxW/2 {
				c = color.RGBA{B: 255, A: 255}
			}
			if y >= thumbPxH/2 {
				c.R /= 2
				c.B /= 2
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestThumbPixels(t *testing.T) {
	th := makeThumb(pngBytes(t, quadImage()))
	if th == nil {
		t.Fatal("no thumb")
	}
	if got := th.px[0][0]; got != (color.RGBA{R: 255, A: 255}) {
		t.Errorf("top-left = %v, want red", got)
	}
	if got := th.px[0][thumbPxW-1]; got != (color.RGBA{B: 255, A: 255}) {
		t.Errorf("top-right = %v, want blue", got)
	}
	if got := th.px[thumbPxH-1][0]; got != (color.RGBA{R: 127, A: 255}) {
		t.Errorf("bottom-left = %v, want dark red", got)
	}
}

// A wide screenshot is centre-cropped to the box's shape, not squashed: a 120×20 image
// with a green middle third shows green in the middle columns only… and its edges red.
func TestThumbCoverCrop(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 120; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= 55 && x < 65 {
				c = color.RGBA{G: 255, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	th := thumbOf(img)
	// Crop is 30×20 around the centre (x 45..75): green is x 55..65, the middle third.
	if th.px[0][0].R != 255 || th.px[0][thumbPxW-1].R != 255 {
		t.Errorf("edges not red: %v %v", th.px[0][0], th.px[0][thumbPxW-1])
	}
	if th.px[0][thumbPxW/2].G == 0 && th.px[0][thumbPxW/2-1].G == 0 {
		t.Errorf("centre not green: %v %v", th.px[0][thumbPxW/2-1], th.px[0][thumbPxW/2])
	}
}

func TestThumbUndecodable(t *testing.T) {
	if makeThumb([]byte("not an image")) != nil {
		t.Error("garbage should give no thumb")
	}
}

func TestThumbRowsByProfile(t *testing.T) {
	th := thumbOf(quadImage())

	withProfile(t, termenv.TrueColor)
	rows, ok := th.rows()
	if !ok {
		t.Fatal("truecolor should draw the thumbnail")
	}
	for _, r := range rows {
		if w := ansi.StringWidth(r); w != thumbCols {
			t.Errorf("row width %d, want %d", w, thumbCols)
		}
	}
	if !strings.Contains(rows[0], "38;2;255;0;0") { // truecolor red foreground
		t.Errorf("truecolor row lacks 24-bit red: %q", rows[0])
	}

	withProfile(t, termenv.ANSI256)
	rows256, ok := th.rows()
	if !ok || strings.Contains(rows256[0], "38;2;") || !strings.Contains(rows256[0], "38;5;") {
		t.Errorf("256-colour row should use 38;5 codes: %q", rows256[0])
	}

	withProfile(t, termenv.Ascii)
	if _, ok := th.rows(); ok {
		t.Error("no colour: the pill should keep the glyph")
	}
	var nilThumb *Thumb
	if _, ok := nilThumb.rows(); ok {
		t.Error("nil thumb draws nothing")
	}
}

// Rendering is cached per profile: the second call returns the same strings without
// restyling (the cache holds them).
func TestThumbRowsCached(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	th := thumbOf(quadImage())
	first, _ := th.rows()
	if len(th.cache) != 1 {
		t.Fatalf("cache entries = %d, want 1", len(th.cache))
	}
	th.px[0][0] = color.RGBA{G: 255, A: 255} // a decode would change it; the cache must not
	second, _ := th.rows()
	if first != second {
		t.Error("second render should come from the cache")
	}
}

func TestPillWithThumb(t *testing.T) {
	withProfile(t, termenv.TrueColor)
	c := ImageChip{Name: "image.png", Width: 1638, Height: 578, Thumb: thumbOf(quadImage())}
	st := newChipStyles(NewTheme(true))
	pill := st.renderPill(c)
	lines := strings.Split(pill, "\n")
	if len(lines) != 2 {
		t.Fatalf("pill lines = %d, want 2", len(lines))
	}
	plain := ansi.Strip(pill)
	if !strings.Contains(plain, "image.png") || !strings.Contains(plain, "1638×578") || strings.Contains(plain, imageGlyph) {
		t.Errorf("pill = %q", plain)
	}
	for _, l := range lines {
		if w := ansi.StringWidth(l); w != pillWidth(c) {
			t.Errorf("line width %d, want pillWidth %d", w, pillWidth(c))
		}
	}

	// Two pills side by side keep both lines aligned, and the input row adds the hint and divider.
	row := renderInputChipRow([]ImageChip{c, c}, 80, NewTheme(true))
	rl := strings.Split(row, "\n")
	if len(rl) != 3 || !strings.Contains(ansi.Strip(rl[0]), removeHint) || !strings.HasPrefix(ansi.Strip(rl[2]), "──") {
		t.Errorf("input row = %q", ansi.Strip(row))
	}
}

func TestAddImagePreviewsConfig(t *testing.T) {
	data := pngBytes(t, quadImage())
	// The default is a clean one-line pill, as Claude Code shows an image; the tiny
	// half-block thumbnail is opt-in.
	auto := New(SessionConfig{ChatID: "chat-12345678"}, nil).addImage(Image{MediaType: "image/png", Data: data})
	if auto.images[0].thumb != nil {
		t.Error("auto: a one-line pill, no thumbnail")
	}
	on := New(SessionConfig{ChatID: "chat-12345678", ImagePreviews: PreviewsBlocks}, nil).addImage(Image{MediaType: "image/png", Data: data})
	if on.images[0].thumb == nil {
		t.Error("blocks: the thumb is decoded when the image is attached")
	}
	off := New(SessionConfig{ChatID: "chat-12345678", ImagePreviews: PreviewsOff}, nil).addImage(Image{MediaType: "image/png", Data: data})
	if off.images[0].thumb != nil {
		t.Error("off: no thumb")
	}
	for _, v := range []string{"", "auto", "blocks", "off"} {
		if !ValidImagePreviews(v) {
			t.Errorf("%q should be valid", v)
		}
	}
	if ValidImagePreviews("inline") {
		t.Error("inline is not a value")
	}
}
