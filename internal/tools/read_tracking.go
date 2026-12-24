package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Read-before-edit, as Claude Code enforces it: editing a file the model hasn't read this
// session is refused, so a change is always based on the file's real content rather than
// a guess (a guessed field name is how a "chart" got wired to data that doesn't exist).
// Creating a new file needs no read. A successful edit or write counts as a read: the
// model knows what it just wrote.

var readTracker = struct {
	sync.Mutex
	paths map[string]bool
}{paths: map[string]bool{}}

// trackKey is one name per file: absolute, cleaned, and with symlinks resolved (on macOS
// /var is /private/var, and the workspace confinement hands tools the resolved form).
func trackKey(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return filepath.Clean(abs)
}

// MarkRead records that path's content is known to the model.
func MarkRead(path string) {
	if path == "" {
		return
	}
	readTracker.Lock()
	readTracker.paths[trackKey(path)] = true
	readTracker.Unlock()
}

// ResetReadTracking forgets every read (a new session, /new, or a test).
func ResetReadTracking() {
	readTracker.Lock()
	readTracker.paths = map[string]bool{}
	readTracker.Unlock()
}

// requireRead refuses an edit of an existing file that hasn't been read this session.
// BAI_ALLOW_UNREAD_EDITS=1 turns the check off.
func requireRead(path string) error {
	if path == "" || os.Getenv("BAI_ALLOW_UNREAD_EDITS") == "1" {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil // a new file: nothing to have read
	}
	readTracker.Lock()
	known := readTracker.paths[trackKey(path)]
	readTracker.Unlock()
	if known {
		return nil
	}
	return fmt.Errorf("read %s first: edits are only allowed on files read in this session, so the change is based on the file's actual content", path)
}
