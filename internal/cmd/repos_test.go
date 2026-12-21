package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/bluefunda/bluefunda-ai/internal/config"
)

// initBranchRepo creates a git repo at dir on branch with one commit, isolated from
// the user's git config.
func initBranchRepo(t *testing.T, dir, branch string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", branch},
		{"-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(t.TempDir()))
}

func TestReposSection_ParentFolderListsChildren(t *testing.T) {
	requireGit(t)
	parent := t.TempDir()
	initBranchRepo(t, filepath.Join(parent, "alpha"), "main")
	initBranchRepo(t, filepath.Join(parent, "beta"), "feat/x")
	initBranchRepo(t, filepath.Join(parent, ".hidden"), "main")
	initBranchRepo(t, filepath.Join(parent, "old-archive"), "main")
	if err := os.WriteFile(filepath.Join(parent, "beta", "AGENTS.md"), []byte("# beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "beta", "dirty.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(parent, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := reposSectionFor(parent, nil)
	for _, want := range []string{
		"## Repos",
		"- alpha: main, clean\n",
		"- beta: feat/x, 2 changed [AGENTS.md]\n",
		reposGuidance,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{".hidden", "old-archive", "notes"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("%q should not be listed:\n%s", unwanted, got)
		}
	}

	// The overview of a parent folder has no file tree, just the repos.
	ov := workspaceOverview(parent).Content
	if strings.Contains(ov, "Files (tracked") || !strings.Contains(ov, "- alpha: main") {
		t.Errorf("parent-folder overview should list repos without a file tree:\n%s", ov)
	}
}

func TestReposSection_CapsChildren(t *testing.T) {
	requireGit(t)
	parent := t.TempDir()
	for i := 0; i < reposMaxChildren+2; i++ {
		// A bare .git dir is enough to count as a child repo.
		if err := os.MkdirAll(filepath.Join(parent, "r"+strings.Repeat("x", i), ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := reposSectionFor(parent, nil)
	if !strings.Contains(got, "… 2 more repos not listed") {
		t.Errorf("expected a count of unlisted repos:\n%s", got)
	}
}

func TestReposSection_SingleRepoListsItself(t *testing.T) {
	requireGit(t)
	repo := t.TempDir()
	initBranchRepo(t, repo, "main")
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := reposSectionFor(repo, nil)
	if !strings.Contains(got, "- . (current repo): main, clean\n") {
		t.Errorf("repo should list itself:\n%s", got)
	}
	if got := reposSectionFor(filepath.Join(repo, "sub"), nil); !strings.Contains(got, "(current repo): main") {
		t.Errorf("a sub-folder should list its repo:\n%s", got)
	}
}

func TestReposSection_AddedDir(t *testing.T) {
	requireGit(t)
	repo := t.TempDir()
	initBranchRepo(t, repo, "main")
	other := t.TempDir()
	initBranchRepo(t, other, "develop")
	big := "# Other repo\n" + strings.Repeat("line of conventions\n", 400) // ~8 KB
	if err := os.WriteFile(filepath.Join(other, "AGENTS.md"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}

	got := reposSectionFor(repo, []string{other, repo})
	if !strings.Contains(got, other+" (added): develop, 1 changed [AGENTS.md]") {
		t.Errorf("added dir missing:\n%s", got)
	}
	if strings.Count(got, "(current repo)") != 1 || strings.Contains(got, ". (added)") {
		t.Errorf("an added dir equal to the current repo should not repeat:\n%s", got)
	}

	ctx := addedDirsContext([]string{other})
	if !strings.Contains(ctx, "# Context for added directory "+other+" (AGENTS.md)") ||
		!strings.Contains(ctx, "# Other repo") || !strings.Contains(ctx, "truncated; read") {
		t.Errorf("added context not inlined and capped:\n%.300s", ctx)
	}
	if len(ctx) > addedDirContextMax+500 {
		t.Errorf("added context is %d bytes, want about %d", len(ctx), addedDirContextMax)
	}
}

func TestReposSection_EmptyFolder(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := reposSectionFor(dir, nil); got != "" {
		t.Errorf("folder without repos should have no repos section, got:\n%s", got)
	}
}

func TestResolveAddDirs(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := resolveAddDirs(base, []string{"a", filepath.Join(base, "a"), ""})
	if err != nil || len(got) != 1 || got[0] != filepath.Join(base, "a") {
		t.Errorf("resolveAddDirs = %v, %v; want one absolute dir", got, err)
	}
	if _, err := resolveAddDirs(base, []string{"missing"}); err == nil {
		t.Error("a missing dir should be rejected")
	}
	if _, err := resolveAddDirs(base, []string{"file"}); err == nil {
		t.Error("a file should be rejected")
	}
}

func TestSessionAddDirs_MergesProjectSettings(t *testing.T) {
	root := t.TempDir()
	proj, sib, flagDir := filepath.Join(root, "proj"), filepath.Join(root, "sib"), filepath.Join(root, "flag")
	for _, d := range []string{proj, sib, flagDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var warn strings.Builder
	got := sessionAddDirs([]string{flagDir}, &config.ProjectConfig{
		Dir:            proj,
		AdditionalDirs: []string{"../sib", "nope", flagDir},
	}, &warn)
	if len(got) != 2 || got[0] != flagDir || got[1] != sib {
		t.Errorf("sessionAddDirs = %v, want [%s %s]", got, flagDir, sib)
	}
	if !strings.Contains(warn.String(), "nope") {
		t.Errorf("missing dir should warn, got %q", warn.String())
	}
}

func TestAddDirFlag(t *testing.T) {
	if rootCmd.Flags().Lookup("add-dir") == nil {
		t.Error("root command missing --add-dir")
	}
	if codeCmd.Flags().Lookup("add-dir") == nil {
		t.Error("code command missing --add-dir")
	}
	var dirs []string
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	registerAddDirFlag(fs, &dirs)
	if err := fs.Parse([]string{"--add-dir", "../a", "--add-dir=/b,c"}); err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 2 || dirs[0] != "../a" || dirs[1] != "/b,c" {
		t.Errorf("--add-dir parsed as %q, want repeatable values kept whole", dirs)
	}
}
