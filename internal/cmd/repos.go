package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/tools"
)

const (
	// reposMaxChildren caps the child repos listed for a parent folder.
	reposMaxChildren = 40
	// reposGitBudget bounds all the git calls of the repos section together.
	reposGitBudget = 2 * time.Second
	// reposGitWorkers is how many repos are queried at once.
	reposGitWorkers = 8
	// addedDirContextMax caps an added directory's inlined context file.
	addedDirContextMax = 4 << 10
)

// reposGuidance is the one line of advice under the repos list.
const reposGuidance = "Before editing in a repo, read its AGENTS.md or .bai/context.md; " +
	"target it with git -C <repo> or absolute paths; one branch and PR per repo."

// repoEntry is one directory in the repos section.
type repoEntry struct {
	path  string // absolute
	note  string // "current repo", "added", or ""
	state string // filled by repoState
}

// reposSection lists the git repos the session can work in, for the end of
// the workspace overview. See reposSectionFor.
func reposSection(dir string) string {
	return reposSectionFor(dir, tools.ExtraRoots())
}

// reposSectionFor lists the repos the session can work in: the repo holding
// dir or, when dir is not in a repo, its child repos (a parent folder such
// as ~/src), plus each added directory. Each line has the path (relative to
// dir when possible), branch, a short dirty and ahead/behind marker, and
// which context files the repo has so the model can read them on demand.
// It is "" when there is nothing to list.
func reposSectionFor(dir string, added []string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	var entries []repoEntry
	more := 0
	if top := gitOut(abs, "rev-parse", "--show-toplevel"); top != "" {
		entries = append(entries, repoEntry{path: top, note: "current repo"})
	} else {
		children := childGitDirs(abs)
		if len(children) > reposMaxChildren {
			more = len(children) - reposMaxChildren
			children = children[:reposMaxChildren]
		}
		for _, c := range children {
			entries = append(entries, repoEntry{path: c})
		}
	}
	seen := map[string]bool{}
	for _, e := range entries {
		seen[canonicalPath(e.path)] = true
	}
	for _, d := range added {
		if c := canonicalPath(d); !seen[c] {
			seen[c] = true
			entries = append(entries, repoEntry{path: d, note: "added"})
		}
	}
	if len(entries) == 0 {
		return ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), reposGitBudget)
	defer cancel()
	var wg sync.WaitGroup
	sem := make(chan struct{}, reposGitWorkers)
	for i := range entries {
		wg.Add(1)
		go func(e *repoEntry) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			e.state = repoState(ctx, e.path)
		}(&entries[i])
	}
	wg.Wait()

	var b strings.Builder
	b.WriteString("\n## Repos\n\nGit repos in this session (snapshot from session start):\n")
	for _, e := range entries {
		label := displayPath(abs, e.path)
		if e.note != "" {
			label += " (" + e.note + ")"
		}
		line := "- " + label + ": " + e.state
		if files := contextFilesIn(e.path); len(files) > 0 {
			line += " [" + strings.Join(files, ", ") + "]"
		}
		b.WriteString(line + "\n")
	}
	if more > 0 {
		fmt.Fprintf(&b, "… %d more repos not listed\n", more)
	}
	b.WriteString(reposGuidance + "\n")
	return b.String()
}

// childGitDirs returns dir's immediate sub-folders that are git repos,
// sorted, skipping hidden and archived ones.
func childGitDirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || strings.Contains(strings.ToLower(name), "archive") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name, ".git")); err == nil {
			out = append(out, filepath.Join(dir, name))
		}
	}
	sort.Strings(out)
	return out
}

// repoState is "branch, N changed, ahead A, behind B" for a git repo, from
// one git status call bounded by ctx.
func repoState(ctx context.Context, dir string) string {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if gitOut(dir, "rev-parse", "--show-toplevel") == "" {
			return "not a git repo"
		}
	}
	out, err := exec.CommandContext(ctx, "git", "--no-optional-locks", "-C", dir,
		"status", "--porcelain=v2", "--branch").Output()
	if err != nil {
		return "git status unavailable"
	}
	branch := ""
	var marks []string
	changed := 0
	for _, l := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(l, "# branch.head "):
			branch = strings.TrimPrefix(l, "# branch.head ")
		case strings.HasPrefix(l, "# branch.ab "):
			var ahead, behind int
			if _, err := fmt.Sscanf(strings.TrimPrefix(l, "# branch.ab "), "+%d -%d", &ahead, &behind); err == nil {
				if ahead > 0 {
					marks = append(marks, fmt.Sprintf("ahead %d", ahead))
				}
				if behind > 0 {
					marks = append(marks, fmt.Sprintf("behind %d", behind))
				}
			}
		case l != "" && !strings.HasPrefix(l, "#"):
			changed++
		}
	}
	parts := []string{branch}
	if changed > 0 {
		parts = append(parts, fmt.Sprintf("%d changed", changed))
	} else {
		parts = append(parts, "clean")
	}
	return strings.Join(append(parts, marks...), ", ")
}

// contextFilesIn names the context files at the top of dir.
func contextFilesIn(dir string) []string {
	var out []string
	for _, f := range []string{"AGENTS.md", filepath.Join(app.Current().Dir, "context.md")} {
		if info, err := os.Stat(filepath.Join(dir, f)); err == nil && !info.IsDir() {
			out = append(out, filepath.ToSlash(f))
		}
	}
	return out
}

// displayPath is p relative to base when p is inside base, else p itself.
func displayPath(base, p string) string {
	cb, cp := canonicalPath(base), canonicalPath(p)
	if cb == cp {
		return "."
	}
	if rel, err := filepath.Rel(cb, cp); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return rel
	}
	return p
}

// canonicalPath resolves symlinks when it can, so /tmp and /private/tmp
// compare equal.
func canonicalPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// addedDirsContext inlines each added directory's context file
// (.bai/context.md, else AGENTS.md), capped at addedDirContextMax bytes, as a
// system message body. Added directories are few and chosen on purpose, so
// their conventions belong up front like the main project's.
func addedDirsContext(added []string) string {
	var parts []string
	for _, d := range added {
		for _, f := range []string{filepath.Join(app.Current().Dir, "context.md"), "AGENTS.md"} {
			path := filepath.Join(d, f)
			b, err := os.ReadFile(path)
			if err != nil || len(b) == 0 {
				continue
			}
			body := string(b)
			if len(body) > addedDirContextMax {
				cut := body[:addedDirContextMax]
				if i := strings.LastIndexByte(cut, '\n'); i > 0 {
					cut = cut[:i]
				}
				body = cut + fmt.Sprintf("\n… (truncated; read %s for the rest)", path)
			}
			parts = append(parts, fmt.Sprintf("# Context for added directory %s (%s)\n\n%s", d, filepath.ToSlash(f), body))
			break
		}
	}
	return strings.Join(parts, "\n\n---\n\n")
}
