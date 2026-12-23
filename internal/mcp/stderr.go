package mcp

import (
	"io"
	"os"
	"sync"
)

// MCP servers log to stderr. Forwarded straight to the terminal, a line a server writes while
// the TUI is drawing moves the cursor behind the renderer's back: its next repaint starts lower
// and leaves a stale copy of the input box and status line in the scrollback. So server stderr
// goes through a switchable sink: the terminal by default (headless runs, startup), and a log
// file while the TUI owns the screen (SetStderr).
var (
	stderrMu   sync.RWMutex
	stderrSink io.Writer = os.Stderr
)

// SetStderr routes every running and future MCP server's stderr to w, and returns the
// previous sink so the caller can restore it. A nil w discards the output.
func SetStderr(w io.Writer) io.Writer {
	if w == nil {
		w = io.Discard
	}
	stderrMu.Lock()
	defer stderrMu.Unlock()
	prev := stderrSink
	stderrSink = w
	return prev
}

// stderrWriter writes to the current sink; it is what each server's cmd.Stderr points at, so
// switching the sink also covers servers started before the switch.
type stderrWriter struct{}

func (stderrWriter) Write(p []byte) (int, error) {
	stderrMu.RLock()
	w := stderrSink
	stderrMu.RUnlock()
	return w.Write(p)
}
