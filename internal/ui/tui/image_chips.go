package tui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // DecodeConfig: GIF dimensions
	_ "image/jpeg" // DecodeConfig: JPEG dimensions
	_ "image/png"  // DecodeConfig: PNG dimensions
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ImageChip is what an attached image shows as, in the input box and on the sent message:
// a glyph, its name and its size in pixels ("▣ image.png 1638×578").
type ImageChip struct {
	Name          string
	Width, Height int    // 0 when the format's header couldn't be read (WebP)
	Thumb         *Thumb // the image's preview; nil shows the glyph
}

const imageGlyph = "▣"

// pastedImageName names the n-th pasted image (1-based) like a screenshot app does:
// image.png, image-2.png, …
func pastedImageName(n int) string {
	if n <= 1 {
		return "image.png"
	}
	return fmt.Sprintf("image-%d.png", n)
}

// imageDims reads only the header of data for its size; 0×0 when the format isn't known.
func imageDims(data []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// String is the chip's plain text: glyph, name and, when known, dimensions.
func (c ImageChip) String() string {
	s := imageGlyph + " " + c.Name
	if d := c.dims(); d != "" {
		s += "  " + d
	}
	return s
}

func (c ImageChip) dims() string {
	if c.Width > 0 && c.Height > 0 {
		return fmt.Sprintf("%d×%d", c.Width, c.Height)
	}
	return ""
}

// chipsOf turns attached images into chips.
func chipsOf(images []Image) []ImageChip {
	out := make([]ImageChip, 0, len(images))
	for _, img := range images {
		out = append(out, img.chip())
	}
	return out
}

func (img Image) chip() ImageChip {
	name := img.Name
	if name == "" {
		name = "image"
	}
	return ImageChip{Name: name, Width: img.Width, Height: img.Height, Thumb: img.thumb}
}

// chipStyles are the pill's parts: the filled background with the name, and the dimensions
// in a dimmer color on the same background.
type chipStyles struct {
	pill, dims, more, remove lipgloss.Style
}

func newChipStyles(th Theme) chipStyles {
	bg := th.CodePanel
	return chipStyles{
		pill: lipgloss.NewStyle().Background(bg).Foreground(th.Foreground),
		dims: lipgloss.NewStyle().Background(bg).Foreground(th.Muted),
		more: lipgloss.NewStyle().Foreground(th.Muted),
		// The hover "×" on a pill, bold on the pill's background.
		remove: lipgloss.NewStyle().Background(bg).Foreground(th.Foreground).Bold(true),
	}
}

// renderPill draws one chip as a filled pill. With a preview it is two lines tall, the
// thumbnail on the left and the name over the dimensions:
//
//	▀▀▀▀▀▀ image.png
//	▀▀▀▀▀▀ 1638×578
//
// Without one (no colour, previews off, or an undecodable format) it is one line:
// " ▣ image.png  1638×578 ".
func (st chipStyles) renderPill(c ImageChip) string { return st.renderPillHover(c, false) }

// renderPillHover is renderPill with, when hovered, a "×" in the pill's last (padding) cell of
// its first line — same width, so layout and hit-testing don't change.
func (st chipStyles) renderPillHover(c ImageChip, hovered bool) string {
	end := st.pill.Render(" ")
	if hovered {
		end = st.remove.Render("×")
	}
	thumb, ok := c.Thumb.rows()
	if !ok {
		out := st.pill.Render(" " + imageGlyph + " " + c.Name)
		if d := c.dims(); d != "" {
			out += st.dims.Render("  " + d)
		}
		return out + end
	}
	textW := max(lipgloss.Width(c.Name), lipgloss.Width(c.dims()))
	pad := func(s string) string { return s + strings.Repeat(" ", textW-lipgloss.Width(s)) }
	line1 := st.pill.Render(" ") + thumb[0] + st.pill.Render(" "+pad(c.Name)) + end
	line2 := st.pill.Render(" ") + thumb[1] + st.dims.Render(" "+pad(c.dims())+" ")
	return line1 + "\n" + line2
}

// pillWidth is the width renderPill takes.
func pillWidth(c ImageChip) int {
	if _, ok := c.Thumb.rows(); ok {
		return 1 + thumbCols + 1 + max(lipgloss.Width(c.Name), lipgloss.Width(c.dims())) + 1
	}
	return lipgloss.Width(c.String()) + 2
}

// pillSlot is one pill as laid out on the row: which image it is, its chip (name possibly
// shortened) and the columns it takes, from x to x+w-1.
type pillSlot struct {
	index int
	chip  ImageChip
	x, w  int
}

// chipLayout is how chips fit on one line within width: the pills shown, and when some don't
// fit the "+N more" text (more > 0), or a single plain cut chip (cut != "").
type chipLayout struct {
	slots []pillSlot
	more  int
	cut   string
}

const maxChipName = 28

// layoutImageChips places chips on one line within width, two spaces apart. A long name is
// shortened with "…"; pills that don't fit become "+N more". Drawing and mouse hit-testing
// both use it, so a click lands on the pill that is drawn there.
func layoutImageChips(chips []ImageChip, width int) chipLayout {
	var lay chipLayout
	used := 0
	for i, c := range chips {
		if r := []rune(c.Name); len(r) > maxChipName {
			c.Name = string(r[:maxChipName-1]) + "…"
		}
		need := pillWidth(c)
		gap := 0
		if used > 0 {
			gap = 2
		}
		rest := len(chips) - i
		reserve := 0 // room for "+N more" unless this is the last chip
		if rest > 1 {
			reserve = 2 + lipgloss.Width(fmt.Sprintf("+%d more", rest-1))
		}
		if used+gap+need+reserve > width {
			if used == 0 { // not even one fits: plain, cut text
				lay.cut = truncateRunes(c.String(), width)
			} else {
				lay.more = rest
			}
			break
		}
		lay.slots = append(lay.slots, pillSlot{index: i, chip: c, x: used + gap, w: need})
		used += gap + need
	}
	return lay
}

// renderImageChips lays chips out as pills on one line within width (layoutImageChips).
func renderImageChips(chips []ImageChip, width int, th Theme) string {
	return renderImageChipsHover(chips, width, th, -1)
}

// renderImageChipsHover is renderImageChips with the pill of image hover (0-based; -1 none)
// showing its remove "×".
func renderImageChipsHover(chips []ImageChip, width int, th Theme, hover int) string {
	if len(chips) == 0 || width <= 0 {
		return ""
	}
	st := newChipStyles(th)
	lay := layoutImageChips(chips, width)
	var parts []string
	for _, sl := range lay.slots {
		parts = append(parts, st.renderPillHover(sl.chip, sl.index == hover))
	}
	switch {
	case lay.cut != "":
		parts = append(parts, st.pill.Render(lay.cut))
	case lay.more > 0:
		parts = append(parts, st.more.Render(fmt.Sprintf("+%d more", lay.more)))
	}
	if len(parts) == 1 {
		return parts[0]
	}
	joined := []string{parts[0]}
	for _, p := range parts[1:] {
		joined = append(joined, "  ", p)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, joined...)
}

// removeHint is shown after the pills in the input, while there's room; the short one when the
// long one doesn't fit.
const (
	removeHint      = "⌫ or click × to remove"
	removeHintShort = "⌫ to remove"
)

// renderInputChipRow is the input's attachment row: the pills, the remove hint when it fits,
// and a thin divider line between the row and the text.
func renderInputChipRow(chips []ImageChip, width int, th Theme) string {
	return renderInputChipRowHover(chips, width, th, -1)
}

// renderInputChipRowHover is renderInputChipRow with the hovered pill's remove "×" shown.
func renderInputChipRowHover(chips []ImageChip, width int, th Theme, hover int) string {
	if len(chips) == 0 || width <= 0 {
		return ""
	}
	row := renderImageChipsHover(chips, width, th, hover)
	for _, hint := range []string{removeHint, removeHintShort} {
		if lipgloss.Width(row)+3+lipgloss.Width(hint) <= width {
			lines := strings.Split(row, "\n")
			lines[0] += strings.Repeat(" ", lipgloss.Width(row)-lipgloss.Width(lines[0])) +
				"   " + lipgloss.NewStyle().Foreground(th.Muted).Render(hint)
			row = strings.Join(lines, "\n")
			break
		}
	}
	divider := lipgloss.NewStyle().Foreground(th.Border).Render(strings.Repeat("─", width))
	return row + "\n" + divider
}

func truncateRunes(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	if width <= 1 {
		return "…"
	}
	return string(r[:width-1]) + "…"
}
