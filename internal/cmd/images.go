package cmd

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif" // decoders for shrinkImage
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/pflag"

	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

// codeImage is an image sent with a user message (cai-llm-router's ConversationImage):
// pasted with Ctrl+V or /paste, mentioned as @image.png, or passed with --image.
type codeImage struct {
	MediaType string `json:"media_type"`
	Data      string `json:"data"` // base64
}

const (
	// maxImageBytes caps one image as sent. Larger PNG/JPEG/GIF images are re-encoded as
	// JPEG, and halved in size if needed, to fit; anything else over it is refused.
	maxImageBytes = 5 << 20
	// maxImagesPerMessage caps the images on one message.
	maxImagesPerMessage = 5
	// keepImageTurns is how many of the latest user messages with images keep them in the
	// history sent each turn; older ones keep only their text, so a long session doesn't
	// resend every screenshot on every request.
	keepImageTurns = 2
)

// codeImages holds --image (bai and bai code): images attached to the first message.
var codeImages []string

func registerImageFlag(fs *pflag.FlagSet, dst *[]string) {
	fs.StringArrayVar(dst, "image", nil,
		"Attach an image (PNG, JPEG, GIF or WebP) to the first message; repeat for several")
}

var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true}

// isImagePath reports whether path names an image by its extension.
func isImagePath(path string) bool {
	return imageExts[strings.ToLower(filepath.Ext(path))]
}

var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

// prepareImage checks data is a supported image and fits maxImageBytes (shrinking it when
// it can), and encodes it for the request. name is used in errors.
func prepareImage(name string, data []byte) (codeImage, error) {
	mt := http.DetectContentType(data)
	if !imageTypes[mt] {
		return codeImage{}, fmt.Errorf("%s is not a PNG, JPEG, GIF or WebP image", name)
	}
	if len(data) > maxImageBytes {
		small, err := shrinkImage(data)
		if err != nil {
			return codeImage{}, fmt.Errorf("%s is too large (%.1f MB); the limit is %d MB", name, float64(len(data))/(1<<20), maxImageBytes>>20)
		}
		data, mt = small, "image/jpeg"
	}
	return codeImage{MediaType: mt, Data: base64.StdEncoding.EncodeToString(data)}, nil
}

// shrinkImage re-encodes an image as JPEG, halving its size up to three times, until it fits
// maxImageBytes.
func shrinkImage(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	for i := 0; i < 4; i++ {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
			return nil, err
		}
		if buf.Len() <= maxImageBytes {
			return buf.Bytes(), nil
		}
		img = halve(img)
	}
	return nil, fmt.Errorf("still over %d bytes", maxImageBytes)
}

// halve scales img to half its width and height (nearest neighbour; enough for screenshots).
func halve(img image.Image) image.Image {
	b := img.Bounds()
	w, h := max(b.Dx()/2, 1), max(b.Dy()/2, 1)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.Set(x, y, img.At(b.Min.X+2*x, b.Min.Y+2*y))
		}
	}
	return out
}

// loadImageFile reads and prepares the image at path.
func loadImageFile(path string) (codeImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return codeImage{}, err
	}
	return prepareImage(filepath.Base(path), data)
}

// collectImages prepares the images for one user message: pasted from the clipboard, given
// with --image, and mentioned as @image (already prepared), in that order, capped at
// maxImagesPerMessage.
func collectImages(pasted []tui.Image, files []string, mentioned []codeImage) ([]codeImage, error) {
	var out []codeImage
	for i, p := range pasted {
		img, err := prepareImage(fmt.Sprintf("pasted image %d", i+1), p.Data)
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	for _, f := range files {
		img, err := loadImageFile(f)
		if err != nil {
			return nil, fmt.Errorf("--image %s: %w", f, err)
		}
		out = append(out, img)
	}
	out = append(out, mentioned...)
	if len(out) > maxImagesPerMessage {
		return nil, fmt.Errorf("%d images attached; at most %d can go with one message", len(out), maxImagesPerMessage)
	}
	return out, nil
}

// withoutOldImages returns history with images kept only on the latest keepImageTurns user
// messages that have them; earlier ones keep their text and a note. history is not changed.
func withoutOldImages(history []codeMessage) []codeMessage {
	kept, out := 0, history
	copied := false
	for i := len(history) - 1; i >= 0; i-- {
		if len(history[i].Images) == 0 {
			continue
		}
		if kept < keepImageTurns {
			kept++
			continue
		}
		if !copied {
			out = append([]codeMessage(nil), history...)
			copied = true
		}
		n := len(out[i].Images)
		out[i].Images = nil
		out[i].Content += fmt.Sprintf("\n\n[%d earlier image(s) not resent]", n)
	}
	return out
}
