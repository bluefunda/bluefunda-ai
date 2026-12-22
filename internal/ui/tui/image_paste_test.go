package tui

import (
	"errors"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// stubClipboard replaces the platform, tool lookup and command runner for one test.
func stubClipboard(t *testing.T, goos string, tools []string, run func(name string, args ...string) ([]byte, error)) {
	t.Helper()
	oldOS, oldLook, oldRun, oldTmp := clipGOOS, clipLookPath, clipRun, clipTempDir
	t.Cleanup(func() { clipGOOS, clipLookPath, clipRun, clipTempDir = oldOS, oldLook, oldRun, oldTmp })
	dir := t.TempDir()
	clipGOOS, clipRun, clipTempDir = goos, run, func() string { return dir }
	clipLookPath = func(name string) (string, error) {
		for _, tool := range tools {
			if tool == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestReadClipboardImage_Mac(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\nfake")
	stubClipboard(t, "darwin", nil, func(name string, args ...string) ([]byte, error) {
		if name != "osascript" {
			t.Fatalf("ran %s", name)
		}
		script := strings.Join(args, " ")
		if !strings.Contains(script, "«class PNGf»") {
			t.Fatalf("script does not read PNG: %s", script)
		}
		// The script writes the PNG to the temp file named in it.
		start := strings.Index(script, `POSIX file "`) + len(`POSIX file "`)
		path := script[start : start+strings.Index(script[start:], `"`)]
		if err := os.WriteFile(path, png, 0o600); err != nil {
			t.Fatal(err)
		}
		return []byte("ok\n"), nil
	})
	img, err := readClipboardImage()
	if err != nil || img.MediaType != "image/png" || string(img.Data) != string(png) {
		t.Fatalf("img=%+v err=%v", img, err)
	}
}

func TestReadClipboardImage_MacNoImage(t *testing.T) {
	stubClipboard(t, "darwin", nil, func(string, ...string) ([]byte, error) { return []byte("none\n"), nil })
	if _, err := readClipboardImage(); !errors.Is(err, errNoClipboardImage) {
		t.Fatalf("err = %v, want errNoClipboardImage", err)
	}
}

func TestReadClipboardImage_Linux(t *testing.T) {
	t.Setenv("WAYLAND_DISPLAY", "")
	stubClipboard(t, "linux", []string{"xclip"}, func(name string, args ...string) ([]byte, error) {
		if strings.Contains(strings.Join(args, " "), "TARGETS") {
			return []byte("TARGETS\nimage/png\n"), nil
		}
		return []byte("PNGDATA"), nil
	})
	img, err := readClipboardImage()
	if err != nil || string(img.Data) != "PNGDATA" {
		t.Fatalf("xclip: img=%+v err=%v", img, err)
	}

	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	stubClipboard(t, "linux", []string{"wl-paste"}, func(name string, args ...string) ([]byte, error) {
		if name != "wl-paste" {
			t.Fatalf("ran %s", name)
		}
		if slicesContains(args, "--list-types") {
			return []byte("text/plain\n"), nil
		}
		return nil, nil
	})
	if _, err := readClipboardImage(); !errors.Is(err, errNoClipboardImage) {
		t.Fatalf("wayland text-only clipboard: err = %v", err)
	}

	stubClipboard(t, "linux", nil, func(string, ...string) ([]byte, error) { return nil, nil })
	if _, err := readClipboardImage(); err == nil || !strings.Contains(err.Error(), "xclip") {
		t.Fatalf("no tool: err = %v", err)
	}
	stubClipboard(t, "windows", nil, nil)
	if _, err := readClipboardImage(); err == nil || errors.Is(err, errNoClipboardImage) {
		t.Fatalf("unsupported OS: err = %v", err)
	}
}

func slicesContains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// A pasted image puts a marker in the input and goes to the session with the message; a
// deleted marker drops its image.
func TestPastedImageGoesWithMessage(t *testing.T) {
	m := newTestModel("")
	m, _ = update(m, clipboardImageMsg{img: Image{MediaType: "image/png", Data: []byte("one")}})
	m, _ = update(m, clipboardImageMsg{img: Image{MediaType: "image/png", Data: []byte("two")}})
	if v := m.textarea.Value(); !strings.Contains(v, "[image 1]") || !strings.Contains(v, "[image 2]") {
		t.Fatalf("input = %q", v)
	}
	m.textarea.SetValue("compare [image 2] with this")
	_ = TakeImages()
	m, _ = update(m, tea.KeyMsg{Type: tea.KeyEnter})
	got := TakeImages()
	if len(got) != 1 || string(got[0].Data) != "two" {
		t.Fatalf("handed off %+v, want only image 2", got)
	}
	if len(m.images) != 0 {
		t.Fatalf("images not cleared after submit: %d", len(m.images))
	}
}

// With no image on the clipboard, Ctrl+V falls back to text paste quietly; /paste says so.
func TestPasteWithoutImage(t *testing.T) {
	m := newTestModel("")
	m, _ = update(m, clipboardImageMsg{err: errNoClipboardImage, fromKey: true})
	if m.input.notice != "" || len(m.images) != 0 {
		t.Fatalf("Ctrl+V without an image: notice %q images %d", m.input.notice, len(m.images))
	}
	m, _ = update(m, clipboardImageMsg{err: errNoClipboardImage})
	if m.input.notice == "" || m.input.isError {
		t.Fatalf("/paste without an image: notice %q isError %v", m.input.notice, m.input.isError)
	}
}

func TestImagesIn(t *testing.T) {
	imgs := []Image{{Data: []byte("a")}, {Data: []byte("b")}}
	got := imagesIn("[image 2] [image 9] [image 2] [image 1]", imgs)
	if len(got) != 2 || string(got[0].Data) != "b" || string(got[1].Data) != "a" {
		t.Fatalf("got %+v", got)
	}
	if imagesIn("no markers", imgs) != nil {
		t.Fatal("no markers: no images")
	}
}
