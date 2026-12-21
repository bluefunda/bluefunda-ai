package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfineToRoots_AllowsAddedDir(t *testing.T) {
	ws := t.TempDir()
	added := t.TempDir()
	outside := t.TempDir()
	t.Chdir(ws)
	SetExtraRoots([]string{added})
	t.Cleanup(func() { SetExtraRoots(nil) })

	if _, err := ConfineToWorkspace(filepath.Join(ws, "a.txt")); err != nil {
		t.Errorf("path in the workspace root rejected: %v", err)
	}
	if _, err := ConfineToWorkspace(filepath.Join(added, "sub", "b.txt")); err != nil {
		t.Errorf("path in an added dir rejected: %v", err)
	}
	if _, err := ConfineToWorkspace(filepath.Join(outside, "c.txt")); err == nil {
		t.Error("path outside every root was allowed")
	}
	if _, err := ConfineToWorkspace(filepath.Join(added, "..", filepath.Base(outside), "c.txt")); err == nil {
		t.Error("traversal out of an added dir was allowed")
	}
}

func TestExecute_ReadFileInAddedDir(t *testing.T) {
	ws := t.TempDir()
	added := t.TempDir()
	t.Chdir(ws)
	file := filepath.Join(added, "notes.txt")
	if err := os.WriteFile(file, []byte("hello from added"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Execute("read_file", `{"path":"`+file+`"}`); err == nil {
		t.Fatal("read outside the workspace allowed before the dir was added")
	}
	SetExtraRoots([]string{added})
	t.Cleanup(func() { SetExtraRoots(nil) })
	if _, err := Execute("read_file", `{"path":"`+file+`"}`); err != nil {
		t.Fatalf("read in added dir: %v", err)
	}
}

func TestExtraRoots_ReturnsCopy(t *testing.T) {
	SetExtraRoots([]string{"/a"})
	t.Cleanup(func() { SetExtraRoots(nil) })
	got := ExtraRoots()
	got[0] = "/changed"
	if ExtraRoots()[0] != "/a" {
		t.Error("ExtraRoots exposed internal state")
	}
}
