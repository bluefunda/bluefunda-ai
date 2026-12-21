package tools

import "sync"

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
