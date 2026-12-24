package tui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// A pill's preview is a tiny picture of the image drawn with half blocks: each cell is "▀"
// with the foreground as the top pixel and the background as the bottom one, so a
// thumbCols × thumbRows cell box holds thumbCols × 2·thumbRows pixels. A cell is about twice
// as tall as it is wide, so each half block is roughly square and the box shows the image at
// a 6:4 shape. It works in every terminal with colour; without colour the pill keeps the
// imageGlyph.
const (
	thumbCols = 6
	thumbRows = 2
	thumbPxW  = thumbCols
	thumbPxH  = thumbRows * 2
)

// Image preview modes (config tui.image_previews).
const (
	// PreviewsAuto is the default: a crisp one-line pill (glyph, name, size), as Claude Code
	// shows an attached image. The half-block thumbnail is only a few pixels across and
	// looked blurry, so it is opt-in (PreviewsBlocks).
	PreviewsAuto   = "auto"
	PreviewsBlocks = "blocks" // the half-block colour thumbnail
	PreviewsOff    = "off"    // the glyph only
)

// ValidImagePreviews reports whether v is a tui.image_previews value ("" means auto).
func ValidImagePreviews(v string) bool {
	switch v {
	case "", PreviewsAuto, PreviewsBlocks, PreviewsOff:
		return true
	}
	return false
}

// Thumb is an image downscaled to the preview's pixels, decoded once when the image is
// attached. Its rendering is cached per colour profile, so frames don't redo the styling.
type Thumb struct {
	px [thumbPxH][thumbPxW]color.RGBA

	mu    sync.Mutex
	cache map[termenv.Profile][thumbRows]string
}

// makeThumb decodes data and scales it to the preview: centre-cropped to the box's shape
// (cover, like a photo thumbnail), each pixel the average of its source area. Nil when the
// format can't be decoded.
func makeThumb(data []byte) *Thumb {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return thumbOf(src)
}

func thumbOf(src image.Image) *Thumb {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	// Crop to thumbPxW:thumbPxH around the centre.
	cw, ch := w, h
	if w*thumbPxH > h*thumbPxW {
		cw = h * thumbPxW / thumbPxH
	} else {
		ch = w * thumbPxH / thumbPxW
	}
	if cw < 1 {
		cw = 1
	}
	if ch < 1 {
		ch = 1
	}
	x0 := b.Min.X + (w-cw)/2
	y0 := b.Min.Y + (h-ch)/2

	t := &Thumb{}
	for py := 0; py < thumbPxH; py++ {
		sy0, sy1 := y0+py*ch/thumbPxH, y0+(py+1)*ch/thumbPxH
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for px := 0; px < thumbPxW; px++ {
			sx0, sx1 := x0+px*cw/thumbPxW, x0+(px+1)*cw/thumbPxW
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			t.px[py][px] = averageColor(src, sx0, sy0, sx1, sy1)
		}
	}
	return t
}

// averageColor is the mean colour of src over [x0,x1)×[y0,y1), sampling at most 16×16 points
// so a large photo stays quick.
func averageColor(src image.Image, x0, y0, x1, y1 int) color.RGBA {
	stepX := max(1, (x1-x0)/16)
	stepY := max(1, (y1-y0)/16)
	var r, g, b, n uint64
	for y := y0; y < y1; y += stepY {
		for x := x0; x < x1; x += stepX {
			cr, cg, cb, _ := src.At(x, y).RGBA()
			r += uint64(cr >> 8)
			g += uint64(cg >> 8)
			b += uint64(cb >> 8)
			n++
		}
	}
	if n == 0 {
		return color.RGBA{A: 255}
	}
	return color.RGBA{R: uint8(r / n), G: uint8(g / n), B: uint8(b / n), A: 255}
}

// rows renders the thumbnail as thumbRows lines of thumbCols cells for the current colour
// profile; ok is false when the terminal has no colour (the pill then shows imageGlyph).
func (t *Thumb) rows() (out [thumbRows]string, ok bool) {
	if t == nil {
		return out, false
	}
	profile := lipgloss.ColorProfile()
	if profile == termenv.Ascii {
		return out, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if cached, hit := t.cache[profile]; hit {
		return cached, true
	}
	for r := 0; r < thumbRows; r++ {
		var sb strings.Builder
		for c := 0; c < thumbCols; c++ {
			top, bottom := t.px[2*r][c], t.px[2*r+1][c]
			sb.WriteString(lipgloss.NewStyle().
				Foreground(lipgloss.Color(hexColor(top))).
				Background(lipgloss.Color(hexColor(bottom))).
				Render("▀"))
		}
		out[r] = sb.String()
	}
	if t.cache == nil {
		t.cache = map[termenv.Profile][thumbRows]string{}
	}
	t.cache[profile] = out
	return out, true
}

func hexColor(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
