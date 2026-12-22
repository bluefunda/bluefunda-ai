package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/session"
)

// prompter asks the person running teleport; tests script it.
type prompter interface {
	Interactive() bool
	// Ask returns the trimmed answer ("" for just Enter).
	Ask(question string) (string, error)
	Say(text string)
}

type termPrompter struct {
	in  *bufio.Reader
	out io.Writer
	tty bool
}

func newTermPrompter() *termPrompter {
	return &termPrompter{in: bufio.NewReader(os.Stdin), out: os.Stdout, tty: term.IsTerminal(int(os.Stdin.Fd()))}
}

func (p *termPrompter) Interactive() bool { return p.tty }
func (p *termPrompter) Say(text string)   { _, _ = fmt.Fprintln(p.out, text) }
func (p *termPrompter) Ask(question string) (string, error) {
	_, _ = fmt.Fprint(p.out, question)
	line, err := p.in.ReadString('\n')
	if err != nil && line == "" {
		if errors.Is(err, io.EOF) {
			return "", errNoAnswer
		}
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// yes reads a [Y/n] answer: Enter means yes.
func yes(answer string) bool {
	switch strings.ToLower(answer) {
	case "", "y", "yes":
		return true
	}
	return false
}

// cloneSearchRoots are the folders teleport looks in (two levels deep) for a
// clone of the session's repo, after the current folder's parent and children.
func cloneSearchRoots(cwd, home string) []string {
	roots := []string{filepath.Dir(cwd), cwd}
	if home != "" {
		roots = append(roots, home)
		for _, d := range []string{"src", "code", "projects", "dev", "bluefunda"} {
			roots = append(roots, filepath.Join(home, d))
		}
	}
	return roots
}

// findClones returns folders (at most two levels under each root, roots
// included) whose origin is repo, without duplicates.
func findClones(git gitRunner, repo string, roots []string) []string {
	seen := map[string]bool{}
	var out []string
	check := func(dir string) {
		if seen[dir] {
			return
		}
		seen[dir] = true
		if st, err := os.Stat(filepath.Join(dir, ".git")); err != nil || st == nil {
			return
		}
		if origin, err := git(dir, "remote", "get-url", "origin"); err == nil && strings.EqualFold(repoFromRemote(origin), repo) {
			out = append(out, dir)
		}
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		check(dir)
		if depth == 0 {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" {
				walk(filepath.Join(dir, e.Name()), depth-1)
			}
		}
	}
	for _, r := range roots {
		walk(r, 2)
	}
	return out
}

// cloneURL is repo's clone URL over SSH when the person's other remotes use
// it (origin of the current folder), HTTPS otherwise.
func cloneURL(git gitRunner, cwd, repo string) string {
	if origin, err := git(cwd, "remote", "get-url", "origin"); err == nil &&
		(strings.HasPrefix(origin, "git@") || strings.HasPrefix(origin, "ssh://")) {
		return "git@github.com:" + repo + ".git"
	}
	return "https://github.com/" + repo + ".git"
}

// teleportDir decides where a saved session continues: the current folder
// when the session had no repo or this is its repo, a clone found nearby
// (asked first), or a path the person gives — cloning when they just press
// Enter. Without a terminal it never asks: it fails with the options.
func teleportDir(info *pb.CodeSessionInfo, cwd, home string, git gitRunner, ask prompter) (dir string, clone bool, err error) {
	repo := info.GetRepo()
	if repo == "" {
		return cwd, false, nil
	}
	if origin, err := git(cwd, "remote", "get-url", "origin"); err == nil && strings.EqualFold(repoFromRemote(origin), repo) {
		return cwd, false, nil
	}
	name := repo[strings.LastIndex(repo, "/")+1:]
	found := findClones(git, repo, cloneSearchRoots(cwd, home))
	if !ask.Interactive() {
		hint := fmt.Sprintf("run bai teleport %s inside a clone of %s", info.GetId(), repo)
		if len(found) > 0 {
			hint = fmt.Sprintf("cd %s && bai teleport %s", found[0], info.GetId())
		}
		return "", false, fmt.Errorf("session %s is on %s, which isn't this folder: %s (or clone it: git clone %s)",
			info.GetId(), repo, hint, cloneURL(git, cwd, repo))
	}
	for _, f := range found {
		a, err := ask.Ask(fmt.Sprintf("Continue in %s? [Y/n] ", f))
		if err != nil {
			return "", false, err
		}
		if yes(a) {
			return f, false, nil
		}
	}
	a, err := ask.Ask(fmt.Sprintf("Where is %s checked out? Enter a path, or press Enter to clone it into ./%s: ", repo, name))
	if err != nil {
		return "", false, err
	}
	if a == "" {
		return filepath.Join(cwd, name), true, nil
	}
	if strings.HasPrefix(a, "~/") && home != "" {
		a = filepath.Join(home, a[2:])
	}
	if !filepath.IsAbs(a) {
		a = filepath.Join(cwd, a)
	}
	origin, err := git(a, "remote", "get-url", "origin")
	if err != nil {
		return "", false, fmt.Errorf("%s is not a git repo with an origin", a)
	}
	if !strings.EqualFold(repoFromRemote(origin), repo) {
		return "", false, fmt.Errorf("%s is a clone of %s, not %s", a, repoFromRemote(origin), repo)
	}
	return a, false, nil
}

// unpushedWarning describes work the session's machine had not pushed, or "".
func unpushedWarning(info *pb.CodeSessionInfo) string {
	var parts []string
	if n := info.GetUnpushedCommits(); n > 0 {
		s := "s"
		if n == 1 {
			s = ""
		}
		parts = append(parts, fmt.Sprintf("%d unpushed commit%s on %s", n, s, info.GetBranch()))
	}
	if info.GetUncommittedChanges() {
		parts = append(parts, "uncommitted changes")
	}
	if len(parts) == 0 {
		return ""
	}
	host := info.GetHost()
	if host == "" {
		host = "the machine it was saved on"
	}
	return fmt.Sprintf("⚠ On %s this session had %s: push them there first, or they won't be here.", host, strings.Join(parts, " and "))
}

// checkoutSessionBranch puts dir on the session's branch when origin has it;
// otherwise it says so and leaves the current branch.
func checkoutSessionBranch(git gitRunner, dir string, info *pb.CodeSessionInfo, ask prompter) error {
	branch := info.GetBranch()
	if info.GetRepo() == "" || branch == "" {
		return nil
	}
	if _, err := git(dir, "ls-remote", "--exit-code", "--heads", "origin", branch); err != nil {
		cur, _ := git(dir, "rev-parse", "--abbrev-ref", "HEAD")
		ask.Say(fmt.Sprintf("⚠ Branch %s isn't on origin (it was never pushed); staying on %s.", branch, cur))
		return nil
	}
	if cur, _ := git(dir, "rev-parse", "--abbrev-ref", "HEAD"); cur == branch {
		if st, _ := git(dir, "status", "--porcelain"); st != "" {
			ask.Say(fmt.Sprintf("Already on %s (with local changes; not updating it).", branch))
			return nil
		}
	}
	return checkoutRunBranch(dir, branch)
}

// runSessionTeleport continues a session saved by `bai --remote`.
func runSessionTeleport(info *pb.CodeSessionInfo, transcript []byte, ask prompter, git gitRunner) error {
	msgs, err := parseRemoteTranscript(transcript)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	saved := "saved " + time.Unix(info.GetUpdatedAt(), 0).Format("2006-01-02 15:04")
	if info.GetHost() != "" {
		saved += " on " + info.GetHost()
	}
	ask.Say(fmt.Sprintf("Session %s: %s (%s)", info.GetId(), info.GetTitle(), saved))

	dir, clone, err := teleportDir(info, cwd, home, git, ask)
	if err != nil {
		return err
	}
	if w := unpushedWarning(info); w != "" {
		ask.Say(w)
		if ask.Interactive() {
			a, err := ask.Ask("Continue anyway? [Y/n] ")
			if err != nil {
				return err
			}
			if !yes(a) {
				return errors.New("teleport cancelled")
			}
		}
	}
	if clone {
		url := cloneURL(git, cwd, info.GetRepo())
		ask.Say(fmt.Sprintf("Cloning %s into %s…", url, dir))
		if out, err := git(cwd, "clone", url, dir); err != nil {
			return fmt.Errorf("git clone %s: %s", url, out)
		}
	}
	if err := checkoutSessionBranch(git, dir, info, ask); err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	path, err := session.Path(dir, info.GetId())
	if err != nil {
		return err
	}
	if err := session.Save(path, msgs); err != nil {
		return err
	}
	ask.Say(fmt.Sprintf("✓ Continuing in %s (%d messages).", dir, len(msgs)))
	if !teleportChat {
		return nil
	}
	// It stays a remote session: later turns keep saving under the same id.
	codeRemote = true
	rootResume = info.GetId()
	return runDefault(rootCmd, nil)
}
