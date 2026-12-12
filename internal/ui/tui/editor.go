package tui

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// Ctrl+G edits the prompt in $VISUAL / $EDITOR, as in Claude Code: the input
// is written to a temp file, the editor runs with the terminal handed over
// (tea.ExecProcess) and whatever is saved comes back into the input.

// editorDoneMsg carries the edited prompt back from the editor.
type editorDoneMsg struct {
	text string
	err  error
}

// Seams for tests: execProcess runs the editor; lookPath finds it.
var (
	execProcess = tea.ExecProcess
	lookPath    = exec.LookPath
)

var errNoEditor = errors.New("no editor found: set $VISUAL or $EDITOR")

// editorCommand builds the command that edits path: $VISUAL, then $EDITOR
// (either may carry arguments, e.g. "code --wait"), then notepad on Windows
// or vi elsewhere.
func editorCommand(path string) (*exec.Cmd, error) {
	var args []string
	for _, env := range []string{"VISUAL", "EDITOR"} {
		if f := strings.Fields(os.Getenv(env)); len(f) > 0 {
			args = f
			break
		}
	}
	if len(args) == 0 {
		if runtime.GOOS == "windows" {
			args = []string{"notepad"}
		} else {
			args = []string{"vi"}
		}
	}
	bin, err := lookPath(args[0])
	if err != nil {
		return nil, errNoEditor
	}
	cmd := exec.Command(bin, append(args[1:], path)...)
	return cmd, nil
}

// openEditor starts editing the current input in an external editor.
func (m Model) openEditor() (Model, tea.Cmd) {
	f, err := os.CreateTemp("", app.Current().Name+"-prompt-*.md")
	if err != nil {
		m.setNotice("Could not open the editor: "+err.Error(), true)
		return m, nil
	}
	path := f.Name()
	_, werr := f.WriteString(m.textarea.Value())
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
		m.setNotice("Could not open the editor: "+werr.Error(), true)
		return m, nil
	}
	cmd, err := editorCommand(path)
	if err != nil {
		_ = os.Remove(path)
		m.setNotice(err.Error(), true)
		return m, nil
	}
	m.showSlash, m.showMention = false, false
	// View renders nothing while the editor runs: Bubble Tea flushes that
	// empty frame when it releases the terminal, so the input box isn't left
	// behind in the inline screen area, and redraws in full when it resumes.
	m.input.editing = true
	return m, execProcess(cmd, func(err error) tea.Msg {
		defer func() { _ = os.Remove(path) }()
		if err != nil {
			return editorDoneMsg{err: err}
		}
		data, err := os.ReadFile(path)
		return editorDoneMsg{text: string(data), err: err}
	})
}

// editorDone loads the edited prompt into the input.
func (m Model) editorDone(msg editorDoneMsg) (tea.Model, tea.Cmd) {
	m.input.editing = false
	if msg.err != nil {
		m.setNotice("Editor failed: "+msg.err.Error(), true)
		return m.handleResize(), textarea.Blink
	}
	text := strings.ReplaceAll(msg.text, "\r\n", "\n")
	// Editors end the file with a newline; it isn't part of the prompt.
	text = strings.TrimRight(text, "\n")
	m.textarea.SetValue(text)
	m.textarea.CursorEnd()
	m.historyIdx = -1
	m.textarea.Focus()
	m.updateSlashMenu()
	return m.handleResize(), textarea.Blink
}
