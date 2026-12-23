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
	pill, dims, more lipgloss.Style
}

func newChipStyles(th Theme) chipStyles {
	bg := th.CodePanel
	return chipStyles{
		pill: lipgloss.NewStyle().Background(bg).Foreground(th.Foreground),
		dims: lipgloss.NewStyle().Background(bg).Foreground(th.Muted),
		more: lipgloss.NewStyle().Foreground(th.Muted),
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
func (st chipStyles) renderPill(c ImageChip) string {
	thumb, ok := c.Thumb.rows()
	if !ok {
		out := st.pill.Render(" " + imageGlyph + " " + c.Name)
		if d := c.dims(); d != "" {
			out += st.dims.Render("  " + d)
		}
		return out + st.pill.Render(" ")
	}
	textW := max(lipgloss.Width(c.Name), lipgloss.Width(c.dims()))
	pad := func(s string) string { return s + strings.Repeat(" ", textW-lipgloss.Width(s)) }
	line1 := st.pill.Render(" ") + thumb[0] + st.pill.Render(" "+pad(c.Name)+" ")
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

// renderImageChips lays chips out as pills on one line within width, two spaces apart. A long
// name is shortened with "…"; pills that don't fit become "+N more".
func renderImageChips(chips []ImageChip, width int, th Theme) string {
	if len(chips) == 0 || width <= 0 {
		return ""
	}
	st := newChipStyles(th)
	const maxName = 28
	var parts []string
	used := 0
	for i, c := range chips {
		if r := []rune(c.Name); len(r) > maxName {
			c.Name = string(r[:maxName-1]) + "…"
		}
		need := pillWidth(c)
		if used > 0 {
			need += 2
		}
		rest := len(chips) - i
		reserve := 0 // room for "+N more" unless this is the last chip
		if rest > 1 {
			reserve = 2 + lipgloss.Width(fmt.Sprintf("+%d more", rest-1))
		}
		if used+need+reserve > width {
			if used == 0 { // not even one fits: plain, cut text
				parts = append(parts, st.pill.Render(truncateRunes(c.String(), width)))
			} else {
				parts = append(parts, st.more.Render(fmt.Sprintf("+%d more", rest)))
			}
			break
		}
		parts = append(parts, st.renderPill(c))
		used += need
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

// removeHint is shown after the pills in the input, while there's room.
const removeHint = "⌫ to remove"

// renderInputChipRow is the input's attachment row: the pills, the remove hint when it fits,
// and a thin divider line between the row and the text.
func renderInputChipRow(chips []ImageChip, width int, th Theme) string {
	if len(chips) == 0 || width <= 0 {
		return ""
	}
	row := renderImageChips(chips, width, th)
	if lipgloss.Width(row)+3+lipgloss.Width(removeHint) <= width {
		lines := strings.Split(row, "\n")
		lines[0] += strings.Repeat(" ", lipgloss.Width(row)-lipgloss.Width(lines[0])) +
			"   " + lipgloss.NewStyle().Foreground(th.Muted).Render(removeHint)
		row = strings.Join(lines, "\n")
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
