package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkingStyleCoversEngineeringRules(t *testing.T) {
	for _, want := range []string{
		"gh pr checks <n>",
		"statusCheckRollup",
		"--log-failed",
		"gh run rerun <run-id> --failed",
		"release-please",
		"gh pr checkout <n>",
		"origin/<default branch>",
		"Never commit to or push the default branch",
		"git add <paths>",
		"git status -sb",
		"headRefOid",
		"[exit status N]",
		"never report a success you did",
		"Multiple repos",
		"git -C <repo>",
		"PR links",
	} {
		if !strings.Contains(workingStyle, want) {
			t.Errorf("workingStyle lacks %q", want)
		}
	}
}

// isolateGit keeps the user's git configuration and any enclosing
// repository out of a test.
func isolateGit(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestWorkspaceOverviewGitContext(t *testing.T) {
	root := t.TempDir()
	isolateGit(t, root)
	remote := filepath.Join(root, "remote.git")
	repo := filepath.Join(root, "repo")
	runGit(t, root, "init", "-q", "--bare", "-b", "main", remote)
	runGit(t, root, "init", "-q", "-b", "main", repo)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "a.txt")
	runGit(t, repo, "commit", "-q", "-m", "feat: first commit")
	runGit(t, repo, "remote", "add", "origin", remote)
	runGit(t, repo, "push", "-q", "-u", "origin", "main")
	runGit(t, repo, "remote", "set-head", "origin", "main")
	runGit(t, repo, "switch", "-q", "-c", "fix/thing", "--track", "origin/main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "commit", "-q", "-am", "fix: second commit")

	got := workspaceOverview(repo).Content
	for _, want := range []string{
		"snapshot from session start",
		"Git branch: fix/thing",
		"Upstream: fix/thing...origin/main [ahead 1]",
		"Default branch: main",
		"Recent commits:\n",
		"fix: second commit",
		"feat: first commit",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("overview lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Uncommitted changes") {
		t.Errorf("clean tree should list no changes:\n%s", got)
	}

	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := workspaceOverview(repo).Content; !strings.Contains(got, "Uncommitted changes:\n?? b.txt") {
		t.Errorf("overview lacks the untracked file:\n%s", got)
	}
}

func TestWorkspaceOverviewGitContextWithoutRemote(t *testing.T) {
	repo := t.TempDir()
	isolateGit(t, repo)
	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "commit", "-q", "--allow-empty", "-m", "chore: init")

	got := workspaceOverview(repo).Content
	if !strings.Contains(got, "Git branch: main") || !strings.Contains(got, "chore: init") {
		t.Errorf("overview lacks branch or commits:\n%s", got)
	}
	for _, absent := range []string{"Upstream:", "Default branch:"} {
		if strings.Contains(got, absent) {
			t.Errorf("no remote, yet overview has %q:\n%s", absent, got)
		}
	}
}

func TestWorkspaceOverviewOutsideRepo(t *testing.T) {
	dir := t.TempDir()
	isolateGit(t, dir)
	got := workspaceOverview(dir).Content
	if !strings.Contains(got, "## Workspace overview") {
		t.Fatalf("overview missing header:\n%s", got)
	}
	for _, absent := range []string{"Git branch:", "snapshot from session start", "Upstream:", "Default branch:", "Recent commits:"} {
		if strings.Contains(got, absent) {
			t.Errorf("outside a repo, overview has %q:\n%s", absent, got)
		}
	}
}

func TestWorkingStyleGroundsAnswers(t *testing.T) {
	for _, want := range []string{
		"Plan first",
		"Read the relevant code before explaining how it works",
		"Never describe UI or behaviour you have not seen in the code",
		"same tool failing twice",
	} {
		if !strings.Contains(workingStyle, want) {
			t.Errorf("workingStyle lacks %q", want)
		}
	}
	// It is in every request: keep it compact.
	if n := len(workingStyle); n > 4800 {
		t.Errorf("workingStyle is %d chars, keep it under 4800", n)
	}
}

func TestIsAllowFolderAnswer(t *testing.T) {
	for answer, want := range map[string]bool{allowFolderOption: true, "yes": true, "Y": true, "No": false, "": false, "nope": false} {
		if got := isAllowFolderAnswer(answer); got != want {
			t.Errorf("%q = %v, want %v", answer, got, want)
		}
	}
}
