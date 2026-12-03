package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// workingStyle is how an agentic session should spend its steps. Every step
// is a full model round trip that re-sends the conversation, so fewer,
// fuller steps are faster and cheaper.
const workingStyle = `## Working efficiently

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
- Explore only what the task needs. After about 25 steps, stop reading and
  write with what you have.
- Do not read a file again that is already in this conversation.
- Do the work in this repo yourself, including README/AGENTS.md updates and
  tests: never hand it to a subagent (the task tool), which starts from
  scratch and is many times slower.
- When you need the user to choose (which approach, which repo, a name),
  call ask_user with 2-4 options instead of asking in plain text; never ask
  for things you can check yourself.
- Make each edit once, then verify (build/tests) when the task changes code.
- When done, reply in a few lines with what changed.`

// overviewMaxFiles bounds the files listed per directory in the overview.
const overviewMaxFiles = 15

// workspaceOverview is a system message with the working style and a map of
// the workspace (git branch and status, stack, files by directory), so the
// agent starts knowing the layout instead of spending steps exploring it.
func workspaceOverview(dir string) codeMessage {
	var b strings.Builder
	b.WriteString(workingStyle)
	b.WriteString("\n\n## Workspace overview\n\n")
	abs, _ := filepath.Abs(dir)
	fmt.Fprintf(&b, "Directory: %s\n", abs)
	if branch := gitOut(dir, "branch", "--show-current"); branch != "" {
		fmt.Fprintf(&b, "Git branch: %s\n", branch)
		if st := gitOut(dir, "status", "--short"); st != "" {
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
	return codeMessage{Role: "system", Content: b.String()}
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
