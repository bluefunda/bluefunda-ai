package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/pflag"

	"github.com/bluefunda/bluefunda-ai/internal/config"
)

// codeAddDirs holds the --add-dir values: extra directories (usually other
// repos) the session may work in besides the working directory.
var codeAddDirs []string

func registerAddDirFlag(fs *pflag.FlagSet, dst *[]string) {
	fs.StringArrayVar(dst, "add-dir", nil,
		"Also work in this directory, e.g. another repo (repeatable)")
}

// resolveAddDirs makes each path absolute (relative paths against base, or
// the current directory when base is "") and requires an existing directory.
// Duplicates are dropped.
func resolveAddDirs(base string, paths []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if base != "" && !filepath.IsAbs(p) {
			p = filepath.Join(base, p)
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, fmt.Errorf("add-dir %q: %w", p, err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("add-dir %q: %w", p, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("add-dir %q: not a directory", p)
		}
		if !seen[abs] {
			seen[abs] = true
			out = append(out, abs)
		}
	}
	return out, nil
}

// sessionAddDirs merges the --add-dir directories (already resolved) with
// additional_dirs from the project's .bai/settings.yaml, which are relative
// to that project. A configured directory that does not exist is skipped
// with a warning instead of failing the session.
func sessionAddDirs(flagDirs []string, proj *config.ProjectConfig, warn io.Writer) []string {
	dirs := append([]string(nil), flagDirs...)
	if proj == nil {
		return dirs
	}
	for _, d := range proj.AdditionalDirs {
		resolved, err := resolveAddDirs(proj.Dir, []string{d})
		if err != nil {
			fmt.Fprintf(warn, "Warning: additional_dirs: %v (skipped)\n", err)
			continue
		}
		dirs = append(dirs, resolved...)
	}
	out, _ := resolveAddDirs("", dirs) // dedupe; all exist
	return out
}
