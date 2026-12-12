package tools

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// MaxOutputChars caps the tool output sent back to the model. A single
// command can print megabytes (cat-ing logs, a broad find), and one such
// result fills the context window, and every later step re-sends it. Claude
// Code caps Bash output at 30 000 characters; this is a little lower because
// the agent loop re-sends recent results whole on each step.
const MaxOutputChars = 24_000

// Saved tool output: where it goes, how much of one result is kept, and
// how long files are kept.
const (
	ToolOutputDir       = "tool-output"
	MaxSavedOutputBytes = 10 << 20
	ToolOutputRetention = 7 * 24 * time.Hour
)

// CapOutput returns s unchanged when it fits in limit characters. Otherwise
// it keeps the start and the end — where commands print what they are doing
// and how it ended — and replaces the middle with a note telling the model
// how much was dropped and how to see less.
func CapOutput(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return capWithNote(s, limit, fmt.Sprintf("\n\n[... %d characters omitted: output too large. "+
		"Narrow the command (grep, head, tail, a smaller path) or read the file in parts with offset/limit ...]\n\n",
		len(s)-limit))
}

func capWithNote(s string, limit int, note string) string {
	head, tail := limit*2/3, limit/3
	return strings.ToValidUTF8(s[:head], "") + note + strings.ToValidUTF8(s[len(s)-tail:], "")
}

// CapToolResult caps a tool's result for the model. When it is too large,
// the full output is also saved to a file in the workspace (see
// SaveToolOutput) and the note gives its path, so the model can grep or
// page through what was cut instead of running the command again. Results
// of tools that read a file are only capped: the file is already there to
// read in parts, and saving them would let reading a saved file save it
// again. If saving fails the result is capped as before.
func CapToolResult(toolName, result string) string {
	if len(result) <= MaxOutputChars || readsFile(toolName) {
		return CapOutput(result, MaxOutputChars)
	}
	path, err := SaveToolOutput(result)
	if err != nil {
		return CapOutput(result, MaxOutputChars)
	}
	if rel, err := filepath.Rel(workspaceRoot(), path); err == nil {
		path = rel
	}
	lines := strings.Count(result, "\n") + 1
	saved := ""
	if len(result) > MaxSavedOutputBytes {
		saved = fmt.Sprintf(" (its first %d MB)", MaxSavedOutputBytes>>20)
	}
	return capWithNote(result, MaxOutputChars, fmt.Sprintf("\n\n[... %d characters omitted: output too large. "+
		"The full output (%d lines) is saved%s in %s — read parts of it with read_file offset/limit, "+
		"or grep it (e.g. grep -n 'error' %s), instead of running the command again ...]\n\n",
		len(result)-MaxOutputChars, lines, saved, path, path))
}

// readsFile reports whether a tool's output is the contents of files that
// can be read again in parts.
func readsFile(toolName string) bool {
	switch toolName {
	case "read_file", "read_notebook":
		return true
	}
	return false
}

var pruneToolOutputOnce sync.Once

// SaveToolOutput writes s (up to MaxSavedOutputBytes) to a new file in
// <workspace>/.bai/tool-output and returns its path. The directory holds a
// .gitignore of "*", so the files never show in git status, commits or
// /rewind snapshots, while file tools — confined to the workspace — can
// still read them. Files older than ToolOutputRetention are removed the
// first time a process saves one.
func SaveToolOutput(s string) (string, error) {
	dir := filepath.Join(workspaceRoot(), app.Current().Dir, ToolOutputDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("tool output dir: %w", err)
	}
	ignore := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(ignore); os.IsNotExist(err) {
		if err := os.WriteFile(ignore, []byte("*\n"), 0o600); err != nil {
			return "", fmt.Errorf("tool output dir: %w", err)
		}
	}
	pruneToolOutputOnce.Do(func() { pruneToolOutput(dir, ToolOutputRetention) })

	var id [4]byte
	_, _ = rand.Read(id[:])
	name := fmt.Sprintf("tool_%s_%s.txt", time.Now().Format("20060102-150405"), hex.EncodeToString(id[:]))
	if len(s) > MaxSavedOutputBytes {
		s = strings.ToValidUTF8(s[:MaxSavedOutputBytes], "")
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
		return "", fmt.Errorf("save tool output: %w", err)
	}
	return path, nil
}

// pruneToolOutput removes saved outputs in dir not changed for maxAge.
func pruneToolOutput(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "tool_") {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > maxAge {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
