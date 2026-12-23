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
	Width, Height int // 0 when the format's header couldn't be read (WebP)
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

// String is the chip's text: glyph, name and, when known, dimensions.
func (c ImageChip) String() string {
	s := imageGlyph + " " + c.Name
	if c.Width > 0 && c.Height > 0 {
		s += fmt.Sprintf(" %d×%d", c.Width, c.Height)
	}
	return s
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
	return ImageChip{Name: name, Width: img.Width, Height: img.Height}
}

// renderImageChips lays chips out on one line within width, separated by two spaces. A long
// name is shortened with "…"; chips that don't fit become "+N more".
func renderImageChips(chips []ImageChip, width int, style lipgloss.Style) string {
	if len(chips) == 0 || width <= 0 {
		return ""
	}
	const maxName = 28
	var parts []string
	used := 0
	for i, c := range chips {
		if r := []rune(c.Name); len(r) > maxName {
			c.Name = string(r[:maxName-1]) + "…"
		}
		text := c.String()
		need := lipgloss.Width(text)
		if used > 0 {
			need += 2
		}
		rest := len(chips) - i
		more := fmt.Sprintf("+%d more", rest)
		// Leave room for "+N more" unless this is the last chip.
		reserve := 0
		if rest > 1 {
			reserve = 2 + lipgloss.Width(fmt.Sprintf("+%d more", rest-1))
		}
		if used+need+reserve > width {
			if used == 0 { // not even one fits: cut the text
				parts = append(parts, truncateRunes(text, width))
			} else {
				parts = append(parts, more)
			}
			break
		}
		parts = append(parts, text)
		used += need
	}
	return style.Render(strings.Join(parts, "  "))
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
