package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// Notes are the user's own remembered facts, written with /remember: one
// dated bullet per note in ~/.bai/memory.md (every session) or
// <repo root>/.bai/memory.md (this project). Unlike the agent's memory
// entries, both files go into the system context at session start, cut to
// their last NotesMaxBytes so requests stay lean.

// notesFile is the notes file name inside the product directory.
const notesFile = "memory.md"

// NotesMaxBytes is how much of each notes file (its newest end) goes into a
// session's context.
const NotesMaxBytes = 4 * 1024

// UserNotesPath is ~/.bai/memory.md, or "" when the home directory is unknown.
func UserNotesPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, app.Current().Dir, notesFile)
}

// ProjectNotesPath is .bai/memory.md at the root of the git repository holding
// cwd, or in cwd itself outside a repository.
func ProjectNotesPath(cwd string) string {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return ""
	}
	root := abs
	for dir := abs; ; {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			root = dir
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return filepath.Join(root, app.Current().Dir, notesFile)
}

// AppendNote adds "- <date>: <text>" to the notes file at path, creating the
// file and its directory as needed. A multi-line text becomes one line, and
// text that looks like a credential is refused.
func AppendNote(path, text string, now time.Time) error {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return fmt.Errorf("nothing to remember")
	}
	if path == "" {
		return fmt.Errorf("no place to keep the note")
	}
	if name := detectSecret(text); name != "" {
		return fmt.Errorf("not saved: the note looks like it contains a %s", name)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	prefix := ""
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 && b[len(b)-1] != '\n' {
		prefix = "\n"
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	_, werr := fmt.Fprintf(f, "%s- %s: %s\n", prefix, now.Format("2006-01-02"), text)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return fmt.Errorf("write %s: %w", path, werr)
	}
	return nil
}

// ReadNotes returns the notes file at path, trimmed, keeping only its last max
// bytes (cut at a line start) when it is longer; "" when it is missing or empty.
func ReadNotes(path string, max int) string {
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return tailLines(strings.TrimSpace(string(b)), max)
}

// tailLines is the end of s within max bytes, starting at a whole line.
func tailLines(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	s = s[len(s)-max:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSpace(s)
}

// NotesContext is the system-context block with the user's and the project's
// notes (each capped to NotesMaxBytes), or "" when there are none.
func NotesContext(cwd string) string {
	user, project := UserNotesPath(), ProjectNotesPath(cwd)
	var parts []string
	if n := ReadNotes(user, NotesMaxBytes); n != "" {
		parts = append(parts, "--- Notes the user asked you to remember (all projects) ---\n"+n)
	}
	if project != user {
		if n := ReadNotes(project, NotesMaxBytes); n != "" {
			parts = append(parts, "--- Notes the user asked you to remember (this project) ---\n"+n)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n--- End of remembered notes ---"
}
