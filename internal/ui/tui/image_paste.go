package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
)

// Image is an image attached to the next message (Ctrl+V or /paste).
type Image struct {
	MediaType string
	Data      []byte
	// Name and size in pixels, for its chip; set by addImage.
	Name          string
	Width, Height int
	// thumb is its preview, decoded once by addImage (nil with previews off).
	thumb *Thumb
}

// errNoClipboardImage means the clipboard holds no image (text, or nothing).
var errNoClipboardImage = errors.New("no image on the clipboard")

// Indirections so tests can stub the platform and the commands.
var (
	clipGOOS     = runtime.GOOS
	clipLookPath = exec.LookPath
	clipRun      = func(name string, args ...string) ([]byte, error) {
		return exec.Command(name, args...).Output()
	}
	clipTempDir = os.TempDir
)

// readClipboardImage returns the image on the system clipboard as PNG: on macOS through
// osascript (no extra tools needed), on Linux through wl-paste (Wayland) or xclip (X11).
func readClipboardImage() (Image, error) {
	switch clipGOOS {
	case "darwin":
		return readClipboardImageMac()
	case "linux":
		return readClipboardImageLinux()
	default:
		return Image{}, fmt.Errorf("pasting images isn't supported on %s; attach the file with @path instead", clipGOOS)
	}
}

func readClipboardImageMac() (Image, error) {
	f, err := os.CreateTemp(clipTempDir(), "bai-paste-*.png")
	if err != nil {
		return Image{}, err
	}
	path := f.Name()
	_ = f.Close()
	defer func() { _ = os.Remove(path) }()

	script := []string{
		"try",
		"set png to (the clipboard as «class PNGf»)",
		"on error",
		`return "none"`,
		"end try",
		fmt.Sprintf("set f to open for access (POSIX file %q) with write permission", path),
		"set eof f to 0",
		"write png to f",
		"close access f",
		`return "ok"`,
	}
	args := make([]string, 0, 2*len(script))
	for _, line := range script {
		args = append(args, "-e", line)
	}
	out, err := clipRun("osascript", args...)
	if err != nil {
		return Image{}, fmt.Errorf("reading the clipboard: %w", err)
	}
	if strings.TrimSpace(string(out)) != "ok" {
		return Image{}, errNoClipboardImage
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return Image{}, err
	}
	if len(data) == 0 {
		return Image{}, errNoClipboardImage
	}
	return Image{MediaType: "image/png", Data: data}, nil
}

func readClipboardImageLinux() (Image, error) {
	var list, get []string
	switch {
	case os.Getenv("WAYLAND_DISPLAY") != "" && hasTool("wl-paste"):
		list = []string{"wl-paste", "--list-types"}
		get = []string{"wl-paste", "--no-newline", "--type", "image/png"}
	case hasTool("xclip"):
		list = []string{"xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"}
		get = []string{"xclip", "-selection", "clipboard", "-t", "image/png", "-o"}
	default:
		return Image{}, errors.New("pasting images needs wl-paste (Wayland) or xclip (X11); attach the file with @path instead")
	}
	types, err := clipRun(list[0], list[1:]...)
	if err != nil || !strings.Contains(string(types), "image/png") {
		return Image{}, errNoClipboardImage
	}
	data, err := clipRun(get[0], get[1:]...)
	if err != nil {
		return Image{}, fmt.Errorf("reading the clipboard: %w", err)
	}
	if len(data) == 0 {
		return Image{}, errNoClipboardImage
	}
	return Image{MediaType: "image/png", Data: data}, nil
}

func hasTool(name string) bool {
	_, err := clipLookPath(name)
	return err == nil
}

// clipboardImageMsg carries the result of a clipboard read back to Update.
type clipboardImageMsg struct {
	img     Image
	err     error
	fromKey bool // Ctrl+V: with no image, the key goes on to the textarea's text paste
	silent  bool // an empty Cmd+V paste: with no image, nothing happens and nothing is said
}

// pasteImageCmd reads the clipboard off the UI goroutine (osascript takes a moment).
func pasteImageCmd(fromKey bool) tea.Cmd {
	return func() tea.Msg {
		img, err := readClipboardImage()
		return clipboardImageMsg{img: img, err: err, fromKey: fromKey}
	}
}

// emptyPasteImageCmd handles Cmd+V on macOS: the terminal pastes the clipboard's text, so with
// only an image on it the paste arrives empty (or whitespace). Look for an image instead; if
// there is none, stay silent.
func emptyPasteImageCmd() tea.Cmd {
	return func() tea.Msg {
		img, err := readClipboardImage()
		return clipboardImageMsg{img: img, err: err, silent: true}
	}
}

// isEmptyPaste reports whether msg is a bracketed paste with no text in it.
func isEmptyPaste(msg tea.KeyMsg) bool {
	return msg.Paste && strings.TrimSpace(string(msg.Runes)) == ""
}

// addImage attaches img to the next message. It shows as a pill in the row above the input
// (renderInput); nothing is typed into the text. Backspace at the start of the input
// removes the last one (removeLastImage).
func (m Model) addImage(img Image) Model {
	if img.Name == "" {
		img.Name = pastedImageName(len(m.images) + 1)
	}
	if img.Width == 0 && img.Height == 0 {
		img.Width, img.Height = imageDims(img.Data)
	}
	// Only the opt-in "blocks" previews draw the tiny thumbnail; by default (and "off") the
	// pill is one clean line.
	if img.thumb == nil && m.imagePreviews == PreviewsBlocks {
		img.thumb = makeThumb(img.Data)
	}
	m.images = append(m.images, img)
	return m.handleResize()
}

// cursorAtStart reports whether the input's cursor is before its first character.
func (m Model) cursorAtStart() bool {
	return m.textarea.Value() == "" || (m.textarea.Line() == 0 && m.textarea.LineInfo().ColumnOffset == 0)
}

// removeImage drops the i-th attached image (0-based), e.g. clicked on its pill's "×".
func (m Model) removeImage(i int) Model {
	if i < 0 || i >= len(m.images) {
		return m
	}
	m.images = append(m.images[:i:i], m.images[i+1:]...)
	m.pillHover = 0
	return m.handleResize()
}

// removeLastImage drops the most recently attached image.
func (m Model) removeLastImage() Model {
	if len(m.images) > 0 {
		m.images = m.images[:len(m.images)-1]
	}
	return m.handleResize()
}

// imageOnlyPrompt is the text sent with a message that has images but no words.
const imageOnlyPrompt = "(see the attached image)"

// The images of the message being submitted go to the session through this handoff:
// SubmitFn carries only text, so submitInput stores them right before calling it and the
// session's SubmitFn takes them.
var imageHandoff struct {
	sync.Mutex
	images []Image
}

func handOffImages(images []Image) {
	imageHandoff.Lock()
	imageHandoff.images = images
	imageHandoff.Unlock()
}

// TakeImages returns the images attached to the message just submitted and clears them.
// The session's SubmitFn calls it first thing.
func TakeImages() []Image {
	imageHandoff.Lock()
	defer imageHandoff.Unlock()
	out := imageHandoff.images
	imageHandoff.images = nil
	return out
}
