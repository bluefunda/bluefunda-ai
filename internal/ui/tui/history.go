package tui

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// Prompt history and stash persistence. Each project (the session's working
// directory) has its own files under ~/<app dir>/history/:
//
//	<hash>.jsonl        append-only prompt history, one historyEntry per line
//	<hash>.stash.json   the prompt stash (Ctrl+S), newest last
//
// <hash> is a short SHA-256 of the project path, so paths don't leak into
// file names. Files are 0600 and the directory 0700: prompts can contain
// anything the user typed.

const (
	// historyMax is how many prompts Up/Down and Ctrl+R can reach.
	historyMax = 200
	// historyCompactAt rewrites the history file down to historyMax entries
	// once it holds this many lines, so the append-only file stays small.
	historyCompactAt = 4 * historyMax
	// stashMax is how many stashed prompts are kept; older ones are dropped.
	stashMax = 50
)

// historyEntry is one line of the history file.
type historyEntry struct {
	Text    string    `json:"text"`
	Time    time.Time `json:"ts"`
	Project string    `json:"project,omitempty"`
}

// historyStore persists prompt history and the stash for one project. A nil
// store keeps everything in memory only (tests, or no home directory).
type historyStore struct {
	project     string
	historyPath string
	stashPath   string
}

// newHistoryStore returns the store for project under the app home dir.
func newHistoryStore(project string) (*historyStore, error) {
	dir, err := app.HomePath("history")
	if err != nil {
		return nil, err
	}
	return newHistoryStoreAt(dir, project), nil
}

func newHistoryStoreAt(dir, project string) *historyStore {
	if abs, err := filepath.Abs(project); err == nil {
		project = abs
	}
	sum := sha256.Sum256([]byte(project))
	key := hex.EncodeToString(sum[:8])
	return &historyStore{
		project:     project,
		historyPath: filepath.Join(dir, key+".jsonl"),
		stashPath:   filepath.Join(dir, key+".stash.json"),
	}
}

// load returns the last historyMax prompts, oldest first, with consecutive
// duplicates collapsed. A missing file is an empty history.
func (s *historyStore) load() ([]string, error) {
	f, err := os.Open(s.historyPath)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var out []string
	lines := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		lines++
		var e historyEntry
		if json.Unmarshal(sc.Bytes(), &e) != nil || strings.TrimSpace(e.Text) == "" {
			continue // skip corrupt or partial lines
		}
		out = appendHistory(out, e.Text)
	}
	if err := sc.Err(); err != nil {
		return out, err
	}
	if lines >= historyCompactAt {
		_ = s.rewrite(out)
	}
	return out, nil
}

// append adds one prompt to the history file.
func (s *historyStore) append(text string) error {
	if err := os.MkdirAll(filepath.Dir(s.historyPath), 0o700); err != nil {
		return err
	}
	line, err := json.Marshal(historyEntry{Text: text, Time: time.Now().UTC(), Project: s.project})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.historyPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// rewrite replaces the history file with entries (compaction).
func (s *historyStore) rewrite(entries []string) error {
	var b strings.Builder
	now := time.Now().UTC()
	for _, text := range entries {
		line, err := json.Marshal(historyEntry{Text: text, Time: now, Project: s.project})
		if err != nil {
			return err
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	return writeFileAtomic(s.historyPath, []byte(b.String()))
}

// loadStash returns the stashed prompts, oldest first.
func (s *historyStore) loadStash() ([]string, error) {
	data, err := os.ReadFile(s.stashPath)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var stash []string
	if err := json.Unmarshal(data, &stash); err != nil {
		return nil, err
	}
	if len(stash) > stashMax {
		stash = stash[len(stash)-stashMax:]
	}
	return stash, nil
}

// saveStash writes the whole stash (it is small and popped from the end, so
// it is rewritten rather than appended to).
func (s *historyStore) saveStash(stash []string) error {
	if len(stash) == 0 {
		err := os.Remove(s.stashPath)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	data, err := json.Marshal(stash)
	if err != nil {
		return err
	}
	return writeFileAtomic(s.stashPath, data)
}

// writeFileAtomic writes data to path (mode 0600) via a temp file and rename.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// appendHistory adds text unless it repeats the last entry, keeping at most
// historyMax entries.
func appendHistory(h []string, text string) []string {
	if len(h) > 0 && h[len(h)-1] == text {
		return h
	}
	h = append(h, text)
	if len(h) > historyMax {
		h = append(h[:0:0], h[len(h)-historyMax:]...)
	}
	return h
}

// inputState groups the prompt-editing helpers: persistent history, Ctrl+R
// search, the stash, the external editor and the one-line notice shown above
// the input.
type inputState struct {
	store   *historyStore  // nil = history and stash stay in memory
	search  *historySearch // open Ctrl+R search, nil when closed
	stash   []string       // stashed drafts, newest last
	notice  string         // one-line notice above the input; cleared on the next key
	isError bool           // notice is an error
	editing bool           // $EDITOR is running (Ctrl+G); View renders nothing
}

// withPersistentHistory loads this project's history and stash and saves
// new prompts from now on. project is the session's working directory.
// Errors leave history in memory only.
func (m Model) withPersistentHistory(project string) Model {
	store, err := newHistoryStore(project)
	if err != nil {
		return m
	}
	return m.withHistoryStore(store)
}

func (m Model) withHistoryStore(store *historyStore) Model {
	m.input.store = store
	if h, err := store.load(); err == nil && len(h) > 0 {
		// Anything already typed this session comes after the saved history.
		for _, text := range m.inputHistory {
			h = appendHistory(h, text)
		}
		m.inputHistory = h
	}
	if st, err := store.loadStash(); err == nil {
		m.input.stash = st
	}
	m.historyIdx = -1
	return m
}

// recordHistory adds a sent prompt to history (in memory and on disk).
func (m *Model) recordHistory(input string) {
	m.historyIdx = -1
	if strings.TrimSpace(input) == "" {
		return
	}
	if n := len(m.inputHistory); n > 0 && m.inputHistory[n-1] == input {
		return
	}
	m.inputHistory = appendHistory(m.inputHistory, input)
	// Up recalls it this session either way; only the file is kept free
	// of what looks like a credential.
	if m.input.store != nil && !looksSecret(input) {
		_ = m.input.store.append(input)
	}
}

// secretPattern matches input that likely holds a credential: an
// assignment to a secret-sounding name (`export GITHUB_TOKEN=…`,
// `password: …`), a bearer token, a private key, or a well-known token
// format. It errs on the side of not saving.
var secretPattern = regexp.MustCompile(`(?i)` +
	`[a-z0-9_]*(?:secret|token|passw(?:or)?d|pwd|api[_-]?key|access[_-]?key|private[_-]?key|credential)[a-z0-9_]*\s*[=:]\s*\S` +
	`|bearer\s+[a-z0-9._~+/-]{16,}` +
	`|-----BEGIN [A-Z ]*PRIVATE KEY-----` +
	`|\b(?:ghp|gho|ghu|ghs|ghr)_[a-z0-9]{20,}|\bgithub_pat_[a-z0-9_]{20,}` +
	`|\bsk-[a-z0-9_-]{20,}|\bxox[abposr]-[a-z0-9-]{10,}` +
	`|\b(?:AKIA|ASIA)[A-Z0-9]{16}\b` +
	`|\beyJ[a-z0-9_-]{8,}\.eyJ[a-z0-9_-]{8,}\.`)

// looksSecret reports whether input should stay out of the history file.
func looksSecret(input string) bool { return secretPattern.MatchString(input) }

// setNotice shows a one-line notice above the input until the next key.
func (m *Model) setNotice(text string, isError bool) {
	m.input.notice, m.input.isError = text, isError
}

// renderInputExtras is the line drawn just above the input box: the Ctrl+R
// search line, or a notice. Empty when there is neither.
func (m Model) renderInputExtras() string {
	if m.input.search != nil {
		return m.renderHistorySearch()
	}
	if m.input.notice == "" {
		return ""
	}
	style := m.theme.ToolDim
	if m.input.isError {
		style = m.theme.ToolError
	}
	return "  " + style.Render(truncate(m.input.notice, max(m.width-4, 20)))
}
