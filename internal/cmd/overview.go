package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// workingStyle is how an agentic session should spend its steps (every step
// is a full model round trip that re-sends the conversation, so fewer,
// fuller steps are faster and cheaper) and how it handles git, pull requests
// and CI. It is in every request's prompt, so keep it compact.
const workingStyle = `## Ground every answer

- Plan first: name the files you will read, read them in one step, then act.
- Read the relevant code before explaining how it works or proposing a fix.
- Never describe UI or behaviour you have not seen in the code; if you have
  not checked, say so.
- Use only fields, functions and files you have seen in this session; find
  where data is produced before using it. Prefer small exact edits.
- Before saying it works, run the project's checks and report what passed;
  for UI you cannot see, say "not checked in the browser".
- "Still not working": trace the data to find the cause and state it before
  changing code; never just move code.
- A path outside the workspace, or the same tool failing twice: stop trying
  variations and ask the user (ask_user) which folder or file to use.

## Working efficiently

Each tool step is a full model round trip, so use few, full steps:
- The workspace overview below already shows the layout; do not list
  directories you can see there.
- Read every file you need for a step in one call (read_file with paths), and
  check several things in one search (search_content with patterns); call
  independent tools together in one turn.
- Docs (README.md, AGENTS.md): read the docs, build files, entry points and
  config in one read_file call, check what is left with one batched search,
  then write. Do not grep claim by claim.
- "Update the docs" means correct what is wrong or missing, not rewrite them.
  Keep the existing structure and wording that is still right; change only
  the parts that are out of date. Rewrite the whole file only when asked to.
- Before adding a section, check the file's existing headings: if it already
  has that section, edit it in place. Never leave the same heading twice.
- When you restructure a doc, move each section's content to its new place;
  never drop it. Remove text only when it is wrong for the code as it is now.
- Check each fact you write (versions, file and script names, commands, env
  vars, config keys) against the repo; batch those checks into one search.
- Explore only what the task needs; do not re-read a file already in this
  conversation. After about 25 steps, stop reading and write.
- Do the work in this repo yourself, including README/AGENTS.md updates and
  tests: never hand it to a subagent (the task tool), which starts from
  scratch and is many times slower.
- When you need the user to choose (which approach, which repo, a name),
  call ask_user with 2-4 options instead of asking in plain text; never ask
  for things you can check yourself.
- Make each edit once, then verify (build/tests) when the task changes code.

## Engineering tasks: git, pull requests, CI

- Read the actual failure; never diagnose from stale local artifacts (old
  logs, build output) when a live source exists.
- Given a PR (URL or number), first run
  ` + "`gh pr view <n> --json headRefName,baseRefName,state,statusCheckRollup`" + `
  and ` + "`gh pr checks <n>`" + `, then read failing logs with
  ` + "`gh run view <run-id> --log-failed`" + `. Fix only what actually failed.
- A failure from infrastructure (timeout, hung runner, cancelled job, flaky
  simulator) is not a code bug: say so and offer
  ` + "`gh run rerun <run-id> --failed`" + ` instead of changing code. Do not edit a
  bot or release head branch (release-please--*, dependabot/*); explain.
- To fix a PR, work on its head branch (` + "`gh pr checkout <n>`" + `). For new
  work, ` + "`git fetch origin`" + ` then ` + "`git switch -c <type>/<short-name> origin/<default branch>`" + `.
  Never commit to or push the default branch.
- Check ` + "`git status`" + ` before starting. Never sweep the user's unrelated
  changes into a commit: stage only files you changed (` + "`git add <paths>`" + `,
  never ` + "`git add -A`" + ` or ` + "`git add .`" + ` when other changes exist).
- Commit, push or open a PR only when the user asked for it or approved it.
  Follow the repo's AGENTS.md/context conventions (e.g. Conventional
  Commits); PR title concise, body says what, why and how it was tested.
- Verify before claiming. After a push, check ` + "`git status -sb`" + ` or
  ` + "`git log -1 origin/<branch>`" + `; for a PR, ` + "`gh pr view <n> --json headRefOid,commits`" + `
  must show your commit as its head. After opening a PR, report its URL.
  Run the build/tests/lint relevant to the change before saying done.
- A command's output ending in [exit status N] means it failed. If a step
  failed or you skipped it, say so plainly; never report a success you did
  not observe.
- Multiple repos: handle each repo separately (read its AGENTS.md or
  .bai/context.md, its own branch, build/test and PR) and target it with
  ` + "`git -C <repo>`" + ` or absolute paths. End with the PR link for each repo.
- When done, reply briefly: what changed and where (file paths), how it was
  verified (results), PR links, and anything left for the user.`

// overviewMaxFiles bounds the files listed per directory in the overview.
const overviewMaxFiles = 15

// workspaceOverview is a system message with the working style and a map of
// the workspace (git branch, upstream, default branch, recent commits and
// status; stack; files by directory), so the agent starts knowing the layout
// instead of spending steps exploring it.
func workspaceOverview(dir string) codeMessage {
	var b strings.Builder
	b.WriteString(workingStyle)
	b.WriteString("\n\n## Workspace overview\n\n")
	abs, _ := filepath.Abs(dir)
	fmt.Fprintf(&b, "Directory: %s\n", abs)
	if branch := gitOut(dir, "branch", "--show-current"); branch != "" {
		b.WriteString("Git (snapshot from session start; re-check `git status` and the branch before committing or pushing):\n")
		fmt.Fprintf(&b, "Git branch: %s\n", branch)
		// git status -sb: a "## branch...upstream [ahead N, behind M]" header,
		// then the same lines as git status --short.
		head, st, _ := strings.Cut(gitOut(dir, "status", "-sb"), "\n")
		if strings.Contains(head, "...") {
			fmt.Fprintf(&b, "Upstream: %s\n", strings.TrimPrefix(head, "## "))
		}
		if def := defaultBranch(dir); def != "" {
			fmt.Fprintf(&b, "Default branch: %s\n", def)
		}
		if log := gitOut(dir, "log", "--oneline", "-5"); log != "" {
			fmt.Fprintf(&b, "Recent commits:\n%s\n", log)
		}
		if st != "" {
			lines := strings.Split(st, "\n")
			if len(lines) > 20 {
				lines = append(lines[:20], fmt.Sprintf("… %d more", len(lines)-20))
			}
			fmt.Fprintf(&b, "Uncommitted changes:\n%s\n", strings.Join(lines, "\n"))
		}
	}
	if stack := detectStack(dir); stack != "" {
		fmt.Fprintf(&b, "Stack: %s\n", stack)
	}
	if tree := fileTree(dir); tree != "" {
		fmt.Fprintf(&b, "\nFiles (tracked, by directory):\n%s", tree)
	}
	b.WriteString(reposSection(dir))
	return codeMessage{Role: "system", Content: b.String()}
}

// defaultBranch is origin's default branch (origin/HEAD), "main" when origin
// exists but its HEAD is not recorded, and "" without an origin remote.
func defaultBranch(dir string) string {
	if ref := gitOut(dir, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); ref != "" {
		return strings.TrimPrefix(ref, "origin/")
	}
	if gitOut(dir, "remote", "get-url", "origin") != "" {
		return "main"
	}
	return ""
}

func gitOut(dir string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}

// detectStack names the build files at the root and what they say.
func detectStack(dir string) string {
	var parts []string
	if b, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
		mod, goVer := "", ""
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Fields(l)
			if len(f) == 2 && f[0] == "module" {
				mod = f[1]
			}
			if len(f) == 2 && f[0] == "go" {
				goVer = f[1]
			}
		}
		parts = append(parts, strings.TrimSpace(fmt.Sprintf("Go module %s (go %s)", mod, goVer)))
	}
	for name, label := range map[string]string{
		"package.json": "Node (package.json)", "Cargo.toml": "Rust (Cargo.toml)", "pyproject.toml": "Python (pyproject.toml)",
		"build.gradle": "Gradle", "build.gradle.kts": "Gradle", "Package.swift": "Swift package", "Dockerfile": "Dockerfile",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			parts = append(parts, label)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "Makefile")); err == nil {
		var targets []string
		for _, l := range strings.Split(string(b), "\n") {
			if i := strings.Index(l, ":"); i > 0 && !strings.HasPrefix(l, "\t") && !strings.HasPrefix(l, ".") &&
				!strings.ContainsAny(l[:i], " $=#") {
				targets = append(targets, l[:i])
			}
		}
		if len(targets) > 0 {
			parts = append(parts, "Makefile targets: "+strings.Join(targets, ", "))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}

// fileTree lists tracked files grouped by directory, a few per directory.
func fileTree(dir string) string {
	out := gitOut(dir, "ls-files")
	if out == "" {
		return ""
	}
	byDir := map[string][]string{}
	for _, p := range strings.Split(out, "\n") {
		if strings.HasPrefix(p, "vendor/") || strings.Contains(p, "node_modules/") {
			continue
		}
		d, f := filepath.Split(p)
		if d == "" {
			d = "./"
		}
		byDir[d] = append(byDir[d], f)
	}
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	if len(dirs) > 80 {
		dirs = dirs[:80]
	}
	var b strings.Builder
	for _, d := range dirs {
		files := byDir[d]
		extra := ""
		if len(files) > overviewMaxFiles {
			extra = fmt.Sprintf(" … +%d", len(files)-overviewMaxFiles)
			files = files[:overviewMaxFiles]
		}
		fmt.Fprintf(&b, "%s %s%s\n", d, strings.Join(files, " "), extra)
	}
	return b.String()
}
