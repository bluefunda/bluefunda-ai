package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestCapOutput(t *testing.T) {
	if got := CapOutput("short", 100); got != "short" {
		t.Errorf("short output changed: %q", got)
	}
	big := "BEGIN" + strings.Repeat("x", 10_000) + "END"
	got := CapOutput(big, 300)
	if !strings.HasPrefix(got, "BEGIN") || !strings.HasSuffix(got, "END") {
		t.Error("start and end must be kept")
	}
	if !strings.Contains(got, "characters omitted") {
		t.Error("missing truncation note")
	}
	if len(got) > 300+300 {
		t.Errorf("capped output too long: %d", len(got))
	}
	// Cutting through a multi-byte rune must not leave invalid UTF-8.
	if s := CapOutput(strings.Repeat("é", 1000), 101); !strings.Contains(s, "omitted") || strings.ContainsRune(s, '�') {
		t.Error("multi-byte cut produced invalid text")
	}
}

func TestExecute_EmptyArgumentsMeanNone(t *testing.T) {
	// Models sometimes call no-argument tools with "" instead of "{}".
	if _, err := Execute("list_dir", ""); err != nil && strings.Contains(err.Error(), "parse arguments") {
		t.Errorf("empty arguments should be accepted: %v", err)
	}
}

// toolWorkspace makes a temp git workspace and moves into it.
func toolWorkspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

var savedPath = regexp.MustCompile(`in (\S*tool_[0-9a-f_-]+\.txt) `)

func TestCapToolResult_SavesLargeOutput(t *testing.T) {
	dir := toolWorkspace(t)
	if got := CapToolResult("bash", "small"); got != "small" {
		t.Errorf("small result changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".bai", ToolOutputDir)); !os.IsNotExist(err) {
		t.Error("a small result must not create the output dir")
	}

	big := "BEGIN\n" + strings.Repeat("line of build output\n", 5000) + "END"
	got := CapToolResult("bash", big)
	if !strings.HasPrefix(got, "BEGIN") || !strings.HasSuffix(got, "END") || len(got) > MaxOutputChars+600 {
		t.Errorf("capped result: start/end lost or too long (%d)", len(got))
	}
	m := savedPath.FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("note names no saved file:\n%s", got[MaxOutputChars*2/3:MaxOutputChars*2/3+400])
	}
	if filepath.IsAbs(m[1]) || !strings.HasPrefix(m[1], filepath.Join(".bai", ToolOutputDir)+string(filepath.Separator)) {
		t.Errorf("saved path %q should be relative to the workspace, under .bai/tool-output", m[1])
	}
	data, err := os.ReadFile(filepath.Join(dir, m[1]))
	if err != nil || string(data) != big {
		t.Fatalf("saved file does not hold the full output: %v", err)
	}
	// The model can read it back: file tools are confined to the workspace.
	if _, err := ConfineToWorkspace(m[1]); err != nil {
		t.Errorf("saved file is outside the workspace: %v", err)
	}
	if ig, _ := os.ReadFile(filepath.Join(dir, ".bai", ToolOutputDir, ".gitignore")); string(ig) != "*\n" {
		t.Errorf(".gitignore = %q", ig)
	}
	if !strings.Contains(got, "5002 lines") || !strings.Contains(got, "read_file offset/limit") {
		t.Errorf("note lacks line count or how to read it")
	}
}

// Reading a file is only capped: the file can be read in parts, and saving
// a read of a saved file would save it again.
func TestCapToolResult_FileReadsAreOnlyCapped(t *testing.T) {
	dir := toolWorkspace(t)
	got := CapToolResult("read_file", strings.Repeat("x", MaxOutputChars*2))
	if !strings.Contains(got, "characters omitted") || strings.Contains(got, "saved") {
		t.Errorf("read_file result should be capped without saving")
	}
	if _, err := os.Stat(filepath.Join(dir, ".bai", ToolOutputDir)); !os.IsNotExist(err) {
		t.Error("read_file output was saved")
	}
}

func TestSaveToolOutput_LimitsSizeAndIgnoredByGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	t.Chdir(dir)
	got := CapToolResult("bash", strings.Repeat("y", MaxSavedOutputBytes+100))
	m := savedPath.FindStringSubmatch(got)
	if m == nil || !strings.Contains(got, "first 10 MB") {
		t.Fatalf("note should say only the first 10 MB were saved")
	}
	if info, err := os.Stat(m[1]); err != nil || info.Size() != MaxSavedOutputBytes {
		t.Errorf("saved size = %v, %v; want %d", info.Size(), err, MaxSavedOutputBytes)
	}
	status, err := exec.Command("git", "status", "--porcelain", "--untracked-files=all").CombinedOutput()
	if err != nil || len(status) != 0 {
		t.Errorf("saved output shows in git status: %q %v", status, err)
	}
}

func TestPruneToolOutput(t *testing.T) {
	dir := t.TempDir()
	old, fresh, other := filepath.Join(dir, "tool_old.txt"), filepath.Join(dir, "tool_new.txt"), filepath.Join(dir, ".gitignore")
	for _, p := range []string{old, fresh, other} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-ToolOutputRetention - time.Hour)
	for _, p := range []string{old, other} {
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatal(err)
		}
	}
	pruneToolOutput(dir, ToolOutputRetention)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old output not removed")
	}
	for _, p := range []string{fresh, other} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s removed: %v", filepath.Base(p), err)
		}
	}
}
