package cmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"strings"
	"testing"

	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

func pngBytes(t *testing.T, w, h int, noisy bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewSource(1))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{R: 200, G: 30, B: 30, A: 255}
			if noisy {
				c = color.RGBA{R: uint8(r.Intn(256)), G: uint8(r.Intn(256)), B: uint8(r.Intn(256)), A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPrepareImage(t *testing.T) {
	small := pngBytes(t, 8, 8, false)
	img, err := prepareImage("shot.png", small)
	if err != nil || img.MediaType != "image/png" {
		t.Fatalf("img=%+v err=%v", img, err)
	}
	if raw, _ := base64.StdEncoding.DecodeString(img.Data); !bytes.Equal(raw, small) {
		t.Fatal("small image must be sent as is")
	}
	if _, err := prepareImage("notes.png", []byte("just text")); err == nil || !strings.Contains(err.Error(), "not a PNG") {
		t.Fatalf("text: err = %v", err)
	}
}

// An image over the limit is shrunk to JPEG under it; one that can't be decoded is refused.
func TestPrepareImage_SizeLimit(t *testing.T) {
	big := pngBytes(t, 1400, 1400, true) // random noise: PNG well over 5 MB
	if len(big) <= maxImageBytes {
		t.Skipf("test image only %d bytes", len(big))
	}
	img, err := prepareImage("big.png", big)
	if err != nil || img.MediaType != "image/jpeg" {
		t.Fatalf("img type %q err %v", img.MediaType, err)
	}
	if raw, _ := base64.StdEncoding.DecodeString(img.Data); len(raw) > maxImageBytes {
		t.Fatalf("shrunk image still %d bytes", len(raw))
	}

	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), make([]byte, maxImageBytes)...)
	if _, err := prepareImage("huge.webp", webp); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("undecodable big image: err = %v", err)
	}
}

func TestCollectImages(t *testing.T) {
	chdirTemp(t)
	small := pngBytes(t, 4, 4, false)
	if err := os.WriteFile("a.png", small, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := collectImages([]tui.Image{{Data: small}}, []string{"a.png"}, []codeImage{{MediaType: "image/png", Data: "x"}})
	if err != nil || len(got) != 3 {
		t.Fatalf("got %d err %v", len(got), err)
	}
	if _, err := collectImages(nil, []string{"missing.png"}, nil); err == nil || !strings.Contains(err.Error(), "--image missing.png") {
		t.Fatalf("missing file: err = %v", err)
	}
	many := make([]codeImage, maxImagesPerMessage+1)
	if _, err := collectImages(nil, nil, many); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Fatalf("too many: err = %v", err)
	}
}

// @image mentions attach the image (inside or outside the workspace) instead of text.
func TestExpandMentions_Images(t *testing.T) {
	dir := chdirTemp(t)
	small := pngBytes(t, 4, 4, false)
	outside := t.TempDir() + "/err.png"
	if err := os.WriteFile(outside, small, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/ui.png", small, 0o644); err != nil {
		t.Fatal(err)
	}
	msg, images := expandMentions("compare @ui.png and @" + outside + ", please")
	if len(images) != 2 || strings.Contains(msg, "Contents of") {
		t.Fatalf("images %d msg %q", len(images), msg)
	}
	if got := mentionedImages("look at @ui.png @ui.png @missing.png"); len(got) != 1 {
		t.Fatalf("mentionedImages = %d, want 1", len(got))
	}
}

// Images ride on the message as "images" and are omitted when there are none, so
// text-only requests are byte-identical to before.
func TestCodeMessageImagesEncoding(t *testing.T) {
	b, _ := json.Marshal(codeMessage{Role: "user", Content: "hi"})
	if strings.Contains(string(b), "images") {
		t.Fatalf("images must be omitted when empty: %s", b)
	}
	b, _ = json.Marshal(codeMessage{Role: "user", Content: "hi", Images: []codeImage{{MediaType: "image/png", Data: "AA=="}}})
	if !strings.Contains(string(b), `"images":[{"media_type":"image/png","data":"AA=="}]`) {
		t.Fatalf("encoded %s", b)
	}
}

// Only the latest user messages with images resend them.
func TestWithoutOldImages(t *testing.T) {
	img := []codeImage{{MediaType: "image/png", Data: "AA=="}}
	history := []codeMessage{
		{Role: "user", Content: "one", Images: img},
		{Role: "assistant", Content: "ok"},
		{Role: "user", Content: "two", Images: img},
		{Role: "user", Content: "three", Images: img},
	}
	out := withoutOldImages(history)
	if out[0].Images != nil || !strings.Contains(out[0].Content, "not resent") {
		t.Fatalf("oldest kept its image: %+v", out[0])
	}
	if out[2].Images == nil || out[3].Images == nil {
		t.Fatal("latest two must keep their images")
	}
	if history[0].Images == nil || history[0].Content != "one" {
		t.Fatal("history itself must not change")
	}
	plain := []codeMessage{{Role: "user", Content: "x"}}
	if got := withoutOldImages(plain); &got[0] != &plain[0] {
		t.Fatal("no images: history returned as is")
	}
}
