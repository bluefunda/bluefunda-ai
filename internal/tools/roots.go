package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// extraRoots are directories added to the session (--add-dir or
// additional_dirs in .bai/settings.yaml). File tools may work under them as
// well as under the workspace root.
var (
	extraRootsMu sync.RWMutex
	extraRoots   []string
)

// SetExtraRoots sets the added directories (absolute paths) that path-taking
// tools may use besides the workspace root. nil clears them.
func SetExtraRoots(dirs []string) {
	extraRootsMu.Lock()
	defer extraRootsMu.Unlock()
	extraRoots = append([]string(nil), dirs...)
}

// ExtraRoots returns the added directories set by SetExtraRoots.
func ExtraRoots() []string {
	extraRootsMu.RLock()
	defer extraRootsMu.RUnlock()
	return append([]string(nil), extraRoots...)
}

// confineToRoots resolves path and accepts it when it falls under the
// workspace root or any added directory. The error names the workspace root,
// as it does without added directories.
func confineToRoots(path string) (string, error) {
	return confineToKnownRoots(path)
}

// confineToolPath is confineToRoots for a path the model passed to a built-in tool: a path
// outside every root asks the user (askOutsideRoot) instead of failing straight away. Paths
// the user typed (@mentions) and product tool packs keep the strict boundary.
func confineToolPath(path string) (string, error) {
	resolved, err := confineToKnownRoots(path)
	if err == nil {
		return resolved, nil
	}
	return askOutsideRoot(path, err)
}

func confineToKnownRoots(path string) (string, error) {
	resolved, err := confinePath(workspaceRoot(), path)
	if err == nil {
		return resolved, nil
	}
	for _, root := range ExtraRoots() {
		if r, extraErr := confinePath(root, path); extraErr == nil {
			return r, nil
		}
	}
	return "", err
}

// Outside-workspace paths: instead of failing a tool call on a path outside every root (and
// leaving the model to guess at other paths), an interactive session asks the user once per
// folder whether bai may work there for the rest of the session. Yes adds it like --add-dir
// and the same call goes on; no, or a session that can't ask, returns the error with a hint
// telling the model to ask the user which folder to use.
var (
	outsideMu       sync.Mutex
	outsideApprover func(dir string) bool
	outsideDeclined = map[string]bool{}
)

// SetOutsideRootApprover sets how to ask the user whether bai may work in dir (an absolute
// folder outside the workspace and added directories); nil means the session can't ask.
func SetOutsideRootApprover(f func(dir string) bool) {
	outsideMu.Lock()
	defer outsideMu.Unlock()
	outsideApprover = f
}

func askOutsideRoot(path string, cause error) (string, error) {
	dir, tooBroad := outsideCandidate(path)
	if dir == "" || tooBroad {
		return "", fmt.Errorf("%w; that folder is too broad to open: ask the user which project folder to use, "+
			"or tell them to run bai --add-dir <project folder>", cause)
	}
	hint := fmt.Errorf("%w; ask the user which folder to use, or tell them to run bai --add-dir %s", cause, dir)
	outsideMu.Lock()
	approver, declined := outsideApprover, outsideDeclined[dir]
	outsideMu.Unlock()
	if approver == nil || declined {
		return "", hint
	}
	if !approver(dir) {
		outsideMu.Lock()
		outsideDeclined[dir] = true
		outsideMu.Unlock()
		return "", hint
	}
	SetExtraRoots(append(ExtraRoots(), dir))
	return confineToKnownRoots(path)
}

// outsideCandidate is the folder to offer for path: the git repository that contains it, else
// its nearest existing folder. tooBroad reports a folder that must not be opened whole: the
// filesystem root, the home folder, or a folder that contains the home folder.
func outsideCandidate(path string) (dir string, tooBroad bool) {
	abs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return "", false
	}
	start := resolveSymlinksBestEffort(abs)
	for {
		if fi, statErr := os.Stat(start); statErr == nil && fi.IsDir() {
			break
		}
		parent := filepath.Dir(start)
		if parent == start {
			break
		}
		start = parent
	}
	dir = start
	for d := start; ; {
		if _, statErr := os.Stat(filepath.Join(d, ".git")); statErr == nil {
			dir = d
			break
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return dir, tooBroadToOpen(dir)
}

func tooBroadToOpen(dir string) bool {
	if dir == filepath.Dir(dir) { // filesystem root
		return true
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	if h, evalErr := filepath.EvalSymlinks(home); evalErr == nil {
		home = h
	}
	rel, err := filepath.Rel(dir, home)
	return err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))))
}
