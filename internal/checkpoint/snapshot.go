package checkpoint

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// CaptureTimeout bounds one snapshot of the working tree. A tree that takes
// longer (huge, or full of large untracked files) turns snapshots off for
// the session and /rewind falls back to the edit tools' backups.
const CaptureTimeout = 10 * time.Second

// SnapshotMaxAge is how old a leftover snapshot directory (from a session
// that did not exit cleanly) may get before a new session removes it.
const SnapshotMaxAge = 7 * 24 * time.Hour

// gitlinkMode is a nested repository's entry mode. Its contents are not in
// the snapshot, so it is never restored or removed.
const gitlinkMode = "160000"

// snapshotter records the working tree as git trees in a git directory of
// its own: `add -A` into a private index, then `write-tree`. The user's
// repository (index, HEAD, refs, stash, objects, hooks) is never touched,
// and nothing is ever committed.
type snapshotter struct {
	root   string // the work tree: the session's repository top level
	gitDir string // private, removed by Close
	// tooLarge records, per tree, the paths left out of it for being over
	// MaxFileBytes. Such a path existed when the tree was taken, so a
	// restore must not treat it as created since and remove it.
	tooLarge map[string]map[string]bool
}

// newSnapshotter starts snapshots of the git work tree containing dir,
// kept in a fresh directory under base. It fails when dir is not in a git
// repository or git is missing.
func newSnapshotter(dir, base string) (*snapshotter, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return nil, errors.New("git is not installed")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	// The top level as a path from dir (not --show-toplevel, which
	// resolves symlinks), so paths match the edit tools' backups.
	cmd := exec.Command("git", "rev-parse", "--show-cdup")
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.New("not a git repository")
	}
	root := filepath.Clean(filepath.Join(dir, strings.TrimSpace(string(out))))
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, err
	}
	pruneSnapshots(base, SnapshotMaxAge)
	gitDir, err := os.MkdirTemp(base, "snap-")
	if err != nil {
		return nil, err
	}
	s := &snapshotter{root: root, gitDir: gitDir, tooLarge: map[string]map[string]bool{}}
	if _, err := s.git(context.Background(), nil, "init", "-q"); err != nil {
		s.Close()
		return nil, err
	}
	// The repository's own exclude file, so what it ignores stays out of
	// the snapshot as it does from `git status`.
	cmd = exec.Command("git", "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	cmd.Dir = root
	cmd.Env = gitEnv()
	if out, err := cmd.Output(); err == nil {
		if data, err := os.ReadFile(strings.TrimSpace(string(out))); err == nil {
			_ = os.MkdirAll(filepath.Join(gitDir, "info"), 0o700)
			_ = os.WriteFile(filepath.Join(gitDir, "info", "exclude"), data, 0o600)
		}
	}
	return s, nil
}

// pruneSnapshots removes snapshot directories under base not used for
// maxAge.
func pruneSnapshots(base string, maxAge time.Duration) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "snap-") {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > maxAge {
			_ = os.RemoveAll(filepath.Join(base, e.Name()))
		}
	}
}

// Close removes the snapshot directory.
func (s *snapshotter) Close() {
	if s != nil {
		_ = os.RemoveAll(s.gitDir)
	}
}

// gitEnv is the environment without variables that would point git at
// another repository or index.
func gitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		switch strings.SplitN(kv, "=", 2)[0] {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_COMMON_DIR", "GIT_PREFIX":
			continue
		}
		env = append(env, kv)
	}
	return env
}

// git runs a git command against the snapshot directory and work tree,
// with extraEnv added to the environment.
func (s *snapshotter) git(ctx context.Context, extraEnv []string, args ...string) ([]byte, error) {
	return s.gitIn(ctx, extraEnv, nil, args...)
}

// gitIn is git with stdin.
func (s *snapshotter) gitIn(ctx context.Context, extraEnv []string, stdin []byte, args ...string) ([]byte, error) {
	full := append([]string{
		"--git-dir=" + s.gitDir, "--work-tree=" + s.root,
		// Settings the user's global config must not change here: no line
		// ending conversion, no fsmonitor daemon, no hooks, no signing, no
		// background gc.
		"-c", "core.autocrlf=false", "-c", "core.safecrlf=false",
		"-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull,
		"-c", "commit.gpgsign=false", "-c", "gc.auto=0", "-c", "core.quotePath=false",
		"-c", "advice.addEmbeddedRepo=false",
	}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = s.root
	cmd.Env = append(gitEnv(), extraEnv...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("git %s: took longer than %s", args[0], CaptureTimeout)
		}
		return nil, fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// capture records the work tree as it is now (what `git status` would
// see, ignored files left out) and returns the tree's hash. Files over
// MaxFileBytes are left out too, so a large untracked file (a dataset, a
// build artifact) is not copied into the snapshot directory on every turn.
func (s *snapshotter) capture() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), CaptureTimeout)
	defer cancel()
	large, err := s.largeFiles(ctx)
	if err != nil {
		return "", err
	}
	pathspec := []string{"."}
	if len(large) > 0 {
		// Drop any earlier, smaller version from the snapshot index; the
		// exclude below only keeps add from picking the file up again.
		stdin := []byte(strings.Join(large, "\x00") + "\x00")
		if _, err := s.gitIn(ctx, []string{"GIT_LITERAL_PATHSPECS=1"}, stdin,
			"rm", "--cached", "-f", "-q", "--ignore-unmatch", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return "", err
		}
		for _, p := range large {
			pathspec = append(pathspec, ":(exclude,literal)"+p)
		}
	}
	stdin := []byte(strings.Join(pathspec, "\x00") + "\x00")
	if _, err := s.gitIn(ctx, nil, stdin, "add", "-A", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
		return "", err
	}
	out, err := s.git(ctx, nil, "write-tree")
	if err != nil {
		return "", err
	}
	tree := strings.TrimSpace(string(out))
	if len(large) > 0 {
		set := s.tooLarge[tree]
		if set == nil {
			set = map[string]bool{}
			s.tooLarge[tree] = set
		}
		for _, p := range large {
			set[p] = true
		}
	}
	return tree, nil
}

// largeFiles lists the files `add -A` would record (untracked and not
// ignored, or changed since the last capture) that are over MaxFileBytes,
// relative to the root.
func (s *snapshotter) largeFiles(ctx context.Context) ([]string, error) {
	out, err := s.git(ctx, nil, "ls-files", "-z", "--others", "--modified", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var large []string
	seen := map[string]bool{}
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		if info, err := os.Lstat(s.abs(p)); err == nil && info.Mode().IsRegular() && info.Size() > MaxFileBytes {
			large = append(large, p)
		}
	}
	return large, nil
}

// keep reports whether a change between tree and now must be left alone:
// a nested repository, or a file that tree left out for being too large
// (it existed then, so it is not a file created since).
func (s *snapshotter) keep(tree string, c change) bool {
	return c.gitlink || (!c.inSnap && s.tooLarge[tree][c.path])
}

// change is one path that differs between a snapshot and now.
type change struct {
	path    string // relative to root, slash-separated
	inSnap  bool   // the path exists in the snapshot (restore it), else remove it
	gitlink bool   // a nested repository on either side: left alone
}

// diff lists the paths that differ between trees from and to.
func (s *snapshotter) diff(from, to string) ([]change, error) {
	out, err := s.git(context.Background(), nil, "diff-tree", "-r", "-z", "--no-renames", "--raw", from, to)
	if err != nil {
		return nil, err
	}
	var changes []change
	fields := strings.Split(string(out), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		meta := strings.Fields(strings.TrimPrefix(fields[i], ":"))
		if len(meta) < 5 {
			break
		}
		changes = append(changes, change{
			path:    fields[i+1],
			inSnap:  meta[4] != "A",
			gitlink: meta[0] == gitlinkMode || meta[1] == gitlinkMode,
		})
	}
	return changes, nil
}

// changedSince returns the absolute paths that differ between tree and the
// work tree now.
func (s *snapshotter) changedSince(tree, now string) ([]string, error) {
	changes, err := s.diff(tree, now)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, c := range changes {
		if !s.keep(tree, c) {
			paths = append(paths, s.abs(c.path))
		}
	}
	return paths, nil
}

func (s *snapshotter) abs(rel string) string {
	return filepath.Join(s.root, filepath.FromSlash(rel))
}

// restore puts the work tree back to tree: files that differ get their
// contents from it, files created since are removed. It returns the
// absolute paths it changed.
func (s *snapshotter) restore(tree string) ([]string, error) {
	now, err := s.capture()
	if err != nil {
		return nil, err
	}
	changes, err := s.diff(tree, now)
	if err != nil {
		return nil, err
	}
	var restored, checkout []string
	var errs []error
	for _, c := range changes {
		switch {
		case s.keep(tree, c):
		case c.inSnap:
			checkout = append(checkout, c.path)
		default:
			p := s.abs(c.path)
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, fmt.Errorf("%s: %w", p, err))
				continue
			}
			s.removeEmptyParents(filepath.Dir(p))
			restored = append(restored, p)
		}
	}
	if len(checkout) > 0 {
		// Check the files out of the snapshot through a scratch index, so
		// the snapshot index keeps its file stat cache.
		idx := filepath.Join(s.gitDir, "restore-index")
		defer func() { _ = os.Remove(idx) }()
		env := []string{"GIT_INDEX_FILE=" + idx}
		ctx := context.Background()
		if _, err := s.git(ctx, env, "read-tree", tree); err != nil {
			return restored, errors.Join(append(errs, err)...)
		}
		stdin := []byte(strings.Join(checkout, "\x00") + "\x00")
		if _, err := s.gitIn(ctx, env, stdin, "checkout-index", "-f", "-z", "--stdin"); err != nil {
			return restored, errors.Join(append(errs, err)...)
		}
		for _, c := range checkout {
			restored = append(restored, s.abs(c))
		}
	}
	return restored, errors.Join(errs...)
}

// removeEmptyParents removes dir and its parents up to (not including) the
// root while they are empty.
func (s *snapshotter) removeEmptyParents(dir string) {
	for dir != s.root && strings.HasPrefix(dir, s.root+string(filepath.Separator)) {
		if os.Remove(dir) != nil { // fails unless empty
			return
		}
		dir = filepath.Dir(dir)
	}
}
