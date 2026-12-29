package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runRememberSlash(t *testing.T, input string) Model {
	t.Helper()
	m := newTestModel("")
	m.ready = true
	m.textarea.SetValue(input)
	nm, _ := m.submitInput()
	return nm.(Model)
}

func TestRememberSlashCommandWritesUserAndProjectNotes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := t.TempDir()
	if err := os.Mkdir(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(project)

	m := runRememberSlash(t, "/remember prefer table-driven tests")
	if !lastMessageContains(m, "Remembered in your notes") {
		t.Errorf("no confirmation: %+v", m.messages)
	}
	m = runRememberSlash(t, "/remember --project the API lives in ./server")
	if !lastMessageContains(m, "this project's notes") {
		t.Errorf("no project confirmation: %+v", m.messages)
	}

	user, _ := os.ReadFile(filepath.Join(home, ".bai", "memory.md"))
	if !strings.Contains(string(user), ": prefer table-driven tests\n") || strings.Contains(string(user), "server") {
		t.Errorf("user notes = %q", user)
	}
	proj, _ := os.ReadFile(filepath.Join(project, ".bai", "memory.md"))
	if !strings.Contains(string(proj), ": the API lives in ./server\n") || strings.Contains(string(proj), "--project") {
		t.Errorf("project notes = %q", proj)
	}

	m = runRememberSlash(t, "/memory")
	for _, want := range []string{"Your notes (", "prefer table-driven tests", "Project notes (", "the API lives in ./server"} {
		if !lastMessageContains(m, want) {
			t.Errorf("/memory lacks %q: %+v", want, m.messages)
		}
	}
}

func TestRememberSlashCommandNeedsText(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	if m := runRememberSlash(t, "/remember --project"); !lastMessageContains(m, "Usage: /remember") {
		t.Errorf("no usage hint: %+v", m.messages)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".bai", "memory.md")); !os.IsNotExist(err) {
		t.Error("an empty /remember wrote a file")
	}
}

func TestRememberSlashCommandGivesTheNoteToTheRunningSession(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	var got []string
	m := newTestModel("")
	m.ready = true
	m.cfg.RememberFn = func(note string) { got = append(got, note) }

	m.textarea.SetValue("/remember  use   pnpm ")
	nm, _ := m.submitInput()
	m = nm.(Model)
	if len(got) != 1 || got[0] != "use pnpm" {
		t.Fatalf("RememberFn got %q", got)
	}
	if !lastMessageContains(m, "This session and new ones use it") {
		t.Errorf("reply: %+v", m.messages)
	}

	m.textarea.SetValue("/remember api_key = abcdefghijklmnop1234")
	nm, _ = m.submitInput()
	if len(got) != 1 {
		t.Errorf("a note that wasn't saved reached the session: %q", got)
	}
	if !lastMessageContains(nm.(Model), "Could not remember that") {
		t.Errorf("no refusal shown: %+v", nm.(Model).messages)
	}
}
