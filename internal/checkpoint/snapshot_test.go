package checkpoint

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// gitRepo makes a repository in a temp dir with one commit. Signing is off
// in the repository itself, whatever the global config says.
func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(gitEnv(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	run("config", "commit.gpgsign", "false")
	for name, data := range map[string]string{
		"tracked.go": "v0", "sub/keep.txt": "k0", ".gitignore": "ignored.log\nbuild/\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, p, data)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "init")
	return dir
}

// repoState is what a capture or restore must never change in the user's
// repository.
func repoState(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	for _, args := range [][]string{
		{"rev-parse", "HEAD"}, {"status", "--porcelain=v1", "--untracked-files=all"},
		{"ls-files", "--stage"}, {"for-each-ref"}, {"stash", "list"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		// No optional locks: `git status` must not refresh the index itself.
		cmd.Env = append(gitEnv(), "GIT_OPTIONAL_LOCKS=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		b.Write(out)
	}
	// The index byte for byte, and the repository's top-level entries.
	b.WriteString(read(t, filepath.Join(dir, ".git", "index")))
	entries, _ := os.ReadDir(filepath.Join(dir, ".git"))
	for _, e := range entries {
		b.WriteString(e.Name() + "\n")
	}
	return b.String()
}

func snapStore(t *testing.T, dir string) (*Store, string) {
	t.Helper()
	base := t.TempDir()
	s := New()
	if err := s.EnableSnapshots(dir, base); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, base
}

// Changes made without the edit tools (as a shell command would) are
// restored from the turn's snapshot: modified files get their contents
// back, files created since are removed, ignored files are left alone, and
// the user's repository is not touched.
func TestSnapshotRestoresShellChanges(t *testing.T) {
	dir := gitRepo(t)
	tracked, keep := filepath.Join(dir, "tracked.go"), filepath.Join(dir, "sub", "keep.txt")
	untracked := filepath.Join(dir, "notes.md")
	write(t, untracked, "n0") // untracked but not ignored: in the snapshot
	write(t, filepath.Join(dir, "ignored.log"), "log0")
	before := repoState(t, dir)

	s, _ := snapStore(t, dir)
	s.Begin("one", "one", 0)
	write(t, tracked, "v1")                 // `sed -i`
	if err := os.Remove(keep); err != nil { // `rm`
		t.Fatal(err)
	}
	write(t, untracked, "n1")
	created := filepath.Join(dir, "gen", "deep", "out.go") // `go generate`
	if err := os.MkdirAll(filepath.Dir(created), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, created, "generated")
	write(t, filepath.Join(dir, "ignored.log"), "log1")
	if err := os.MkdirAll(filepath.Join(dir, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "build", "bin"), "x")

	pts := s.Points()
	if len(pts) != 1 || pts[0].Files != 4 || pts[0].NoSnapshot != "" {
		t.Fatalf("points = %+v", pts)
	}

	got, err := s.RestoreCode(1)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{created, untracked, keep, tracked}; !slices.Equal(got, want) {
		t.Errorf("restored %q, want %q", got, want)
	}
	if read(t, tracked) != "v0" || read(t, keep) != "k0" || read(t, untracked) != "n0" || read(t, created) != "<missing>" {
		t.Errorf("tracked=%q keep=%q untracked=%q created=%q", read(t, tracked), read(t, keep), read(t, untracked), read(t, created))
	}
	if _, err := os.Stat(filepath.Join(dir, "gen")); !os.IsNotExist(err) {
		t.Errorf("empty directories left behind: %v", err)
	}
	if read(t, filepath.Join(dir, "ignored.log")) != "log1" || read(t, filepath.Join(dir, "build", "bin")) != "x" {
		t.Error("ignored files were changed")
	}
	// Restore the ignored ones by hand: the user's repository must look
	// exactly as before.
	write(t, filepath.Join(dir, "ignored.log"), "log0")
	if after := repoState(t, dir); after != before {
		t.Errorf("user repository changed:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if pts := s.Points(); pts[0].Files != 0 {
		t.Errorf("after restore: %+v", pts)
	}
}

// Snapshots and backups together: an ignored file changed by an edit tool
// comes back from its backup, a tracked one changed by a shell from the
// snapshot; restoring an earlier turn reaches past later ones.
func TestSnapshotWithBackups(t *testing.T) {
	dir := gitRepo(t)
	tracked, ignored := filepath.Join(dir, "tracked.go"), filepath.Join(dir, "ignored.log")
	write(t, ignored, "log0")
	s, _ := snapStore(t, dir)

	s.Begin("one", "one", 0)
	write(t, tracked, "v1")
	s.Begin("two", "two", 2)
	s.BeforeEdit(ignored)
	write(t, ignored, "log2")
	write(t, tracked, "v2")

	if pts := s.Points(); pts[0].Files != 2 || pts[1].Files != 2 {
		t.Fatalf("points = %+v", pts)
	}
	if _, err := s.RestoreCode(2); err != nil {
		t.Fatal(err)
	}
	if read(t, tracked) != "v1" || read(t, ignored) != "log0" {
		t.Errorf("after restore to 2: tracked=%q ignored=%q", read(t, tracked), read(t, ignored))
	}
	if _, err := s.RestoreCode(1); err != nil {
		t.Fatal(err)
	}
	if read(t, tracked) != "v0" {
		t.Errorf("after restore to 1: tracked=%q", read(t, tracked))
	}
}

// Outside a git repository only the edit tools' backups are kept, and
// Points says why shell changes are not covered.
func TestSnapshotFallbackOutsideGit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	s := New()
	if err := s.EnableSnapshots(dir, t.TempDir()); err == nil {
		t.Fatal("EnableSnapshots should fail outside a git repository")
	}
	f, shell := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, f, "a0")
	write(t, shell, "b0")
	s.Begin("one", "one", 0)
	s.BeforeEdit(f)
	write(t, f, "a1")
	write(t, shell, "b1")
	pts := s.Points()
	if pts[0].Files != 1 || !strings.Contains(pts[0].NoSnapshot, "not a git repository") {
		t.Fatalf("points = %+v", pts)
	}
	if got, err := s.RestoreCode(1); err != nil || !slices.Equal(got, []string{f}) {
		t.Fatalf("restored %q, %v", got, err)
	}
	if read(t, f) != "a0" || read(t, shell) != "b1" {
		t.Errorf("a=%q b=%q", read(t, f), read(t, shell))
	}
}

// Close removes the snapshot directory; old leftovers are pruned.
func TestSnapshotCleanup(t *testing.T) {
	dir := gitRepo(t)
	base := t.TempDir()
	stale := filepath.Join(base, "snap-old")
	if err := os.MkdirAll(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-SnapshotMaxAge - time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	s := New()
	if err := s.EnableSnapshots(dir, base); err != nil {
		t.Fatal(err)
	}
	s.Begin("one", "one", 0)
	entries, _ := os.ReadDir(base)
	if len(entries) != 1 || entries[0].Name() == "snap-old" {
		t.Fatalf("entries = %v", entries)
	}
	s.Close()
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
	if pts := s.Points(); pts[0].NoSnapshot == "" {
		t.Error("closed store still reports snapshots")
	}
}

// BenchmarkCapture measures one snapshot of this repository's work tree
// (after the first, which hashes every file).
func BenchmarkCapture(b *testing.B) {
	snap, err := newSnapshotter(".", b.TempDir())
	if err != nil {
		b.Skip(err)
	}
	defer snap.Close()
	b.Logf("root %s", snap.root)
	start := time.Now()
	if _, err := snap.capture(); err != nil {
		b.Fatal(err)
	}
	b.Logf("first capture: %s", time.Since(start))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := snap.capture(); err != nil {
			b.Fatal(err)
		}
	}
}

// dirSize is the total size of the files under dir.
func dirSize(t *testing.T, dir string) int64 {
	t.Helper()
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if info, err := d.Info(); err == nil && d.Type().IsRegular() {
			n += info.Size()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Files over MaxFileBytes stay out of the snapshot directory. A restore
// never removes one that existed (too large) when the snapshot was taken,
// leaves one created since alone, and still restores a file that was small
// in the snapshot and has grown past the limit since.
func TestSnapshotLeavesOutLargeFiles(t *testing.T) {
	dir := gitRepo(t)
	big := strings.Repeat("x", MaxFileBytes+1)
	shrunk := filepath.Join(dir, "data.bin")  // large at the snapshot, small after
	grown := filepath.Join(dir, "tracked.go") // small at the snapshot, large after
	created := filepath.Join(dir, "dump.bin") // large, created after the snapshot
	write(t, shrunk, big)

	s, base := snapStore(t, dir)
	s.Begin("one", "one", 0)
	if n := dirSize(t, base); n > MaxFileBytes {
		t.Fatalf("snapshot directory is %d bytes: the large file was copied in", n)
	}
	write(t, shrunk, "small now")
	write(t, grown, big)
	write(t, created, big)

	if pts := s.Points(); len(pts) != 1 || pts[0].Files != 1 {
		t.Fatalf("points = %+v, want only tracked.go changed", pts)
	}
	got, err := s.RestoreCode(1)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{grown}) {
		t.Errorf("restored %q, want only %q", got, grown)
	}
	if read(t, grown) != "v0" {
		t.Error("a file grown past the limit was not restored")
	}
	if read(t, shrunk) != "small now" {
		t.Errorf("data.bin = %q: a file too large to snapshot was removed or changed", read(t, shrunk))
	}
	if read(t, created) != big {
		t.Error("a large file created since the snapshot was removed")
	}
	if n := dirSize(t, base); n > MaxFileBytes {
		t.Errorf("snapshot directory is %d bytes after restore", n)
	}
}
