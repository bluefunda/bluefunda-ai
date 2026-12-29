package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var noteDay = time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

func TestAppendNoteWritesDatedBullets(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".bai", "memory.md")
	if err := AppendNote(path, "use pnpm, not npm", noteDay); err != nil {
		t.Fatal(err)
	}
	if err := AppendNote(path, "  tests live in\n  ./e2e  ", noteDay.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "- 2026-12-29: use pnpm, not npm\n- 2026-12-30: tests live in ./e2e\n"
	if string(b) != want {
		t.Errorf("file =\n%q\nwant\n%q", b, want)
	}
}

func TestAppendNoteStartsOnANewLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.md")
	if err := os.WriteFile(path, []byte("hand-written line"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := AppendNote(path, "x", noteDay); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "hand-written line\n- 2026-12-29: x\n" {
		t.Errorf("file = %q", b)
	}
}

func TestAppendNoteRefusesEmptyAndSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.md")
	if err := AppendNote(path, "   ", noteDay); err == nil {
		t.Error("an empty note was saved")
	}
	if err := AppendNote(path, "api_key = abcdefghijklmnop1234", noteDay); err == nil {
		t.Error("a credential was saved")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("a refused note created the file")
	}
}

func TestReadNotesKeepsTheNewestEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.md")
	var b strings.Builder
	for i := 0; i < 400; i++ {
		b.WriteString("- 2026-12-29: note number " + strings.Repeat("x", 10) + "\n")
	}
	b.WriteString("- 2026-12-29: the newest note\n")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	got := ReadNotes(path, NotesMaxBytes)
	if len(got) > NotesMaxBytes {
		t.Errorf("read %d bytes, cap is %d", len(got), NotesMaxBytes)
	}
	if !strings.HasSuffix(got, "the newest note") {
		t.Error("the newest note was cut")
	}
	if !strings.HasPrefix(got, "- 2026-12-29:") {
		t.Errorf("the cut does not start at a whole line: %q", got[:30])
	}
	if ReadNotes(filepath.Join(t.TempDir(), "missing.md"), NotesMaxBytes) != "" {
		t.Error("a missing file should read as empty")
	}
}

func TestProjectNotesPathIsAtTheRepoRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := ProjectNotesPath(sub), filepath.Join(root, ".bai", "memory.md"); got != want {
		t.Errorf("ProjectNotesPath = %q, want %q", got, want)
	}
}

func TestNotesContextLabelsBothFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := t.TempDir()
	if err := os.Mkdir(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if NotesContext(project) != "" {
		t.Fatal("no notes should give no context")
	}
	if err := AppendNote(UserNotesPath(), "answer in short bullets", noteDay); err != nil {
		t.Fatal(err)
	}
	if err := AppendNote(ProjectNotesPath(project), "run make test before committing", noteDay); err != nil {
		t.Fatal(err)
	}
	ctx := NotesContext(project)
	for _, want := range []string{"remember (all projects)", "answer in short bullets", "remember (this project)", "run make test before committing", "End of remembered notes"} {
		if !strings.Contains(ctx, want) {
			t.Errorf("context lacks %q:\n%s", want, ctx)
		}
	}
}
