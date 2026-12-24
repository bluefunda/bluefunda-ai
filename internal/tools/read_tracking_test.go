package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditsNeedAReadFirst(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ResetReadTracking()
	path := filepath.Join(dir, "a.js")
	if err := os.WriteFile(path, []byte("const a = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	edit := `{"path":"` + path + `","old_string":"1","new_string":"2"}`

	_, err := Execute("edit_file", edit)
	if err == nil || !strings.Contains(err.Error(), "read") {
		t.Fatalf("editing an unread file: want a read-first error, got %v", err)
	}
	if _, err := Execute("write_file", `{"path":"`+path+`","content":"x"}`); err == nil {
		t.Fatal("overwriting an unread file should be refused")
	}

	if _, err := Execute("read_file", `{"path":"`+path+`"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute("edit_file", edit); err != nil {
		t.Fatalf("editing after a read: %v", err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "const a = 2;\n" {
		t.Fatalf("file = %q", b)
	}
}

func TestNewFilesNeedNoRead(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ResetReadTracking()
	path := filepath.Join(dir, "new.go")
	if _, err := Execute("write_file", `{"path":"`+path+`","content":"package x\n"}`); err != nil {
		t.Fatalf("creating a new file: %v", err)
	}
	// What was just written counts as read.
	if _, err := Execute("edit_file", `{"path":"`+path+`","old_string":"x","new_string":"y"}`); err != nil {
		t.Fatalf("editing a file it just wrote: %v", err)
	}
}

func TestReadFilesMarksEach(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ResetReadTracking()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	_ = os.WriteFile(a, []byte("one"), 0o644)
	_ = os.WriteFile(b, []byte("two"), 0o644)
	if _, err := Execute("read_file", `{"paths":["`+a+`","`+b+`"]}`); err != nil {
		t.Fatal(err)
	}
	if err := requireRead(a); err != nil {
		t.Error(err)
	}
	if err := requireRead(b); err != nil {
		t.Error(err)
	}
}
