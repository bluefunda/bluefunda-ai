package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const webTimeout = 30 * time.Second

const bashTimeout = 120 * time.Second

// PatchEdit is one old→new replacement within a patch_file call.
type PatchEdit struct {
	OldString  string `json:"old_string"`
	NewString  string `json:"new_string"`
	ReplaceAll bool   `json:"replace_all"`
}

// pathArgNames names which argument holds "the path" for each path-taking
// tool, so Execute can confine it to the workspace root in one place before
// dispatching. task's working_directory is optional (empty = use cwd).
var pathArgNames = map[string]string{
	"read_file":      "path",
	"write_file":     "path",
	"edit_file":      "path",
	"patch_file":     "path",
	"list_dir":       "path",
	"read_notebook":  "path",
	"edit_notebook":  "path",
	"search_files":   "dir",
	"search_content": "directory",
	"task":           "working_directory",
}

// Execute dispatches a tool call to the appropriate local implementation.
// Arguments is the JSON string from the LLM tool call.
func Execute(name, argumentsJSON string) (string, error) {
	return ExecuteContext(context.Background(), name, argumentsJSON)
}

// ExecuteContext is Execute with a context. A task call reports its
// subagent's activity to the context's ProgressFunc (see WithProgress).
func ExecuteContext(ctx context.Context, name, argumentsJSON string) (string, error) {
	out, err := executeContext(ctx, name, argumentsJSON)
	if note := failures.observe(name, err); note != "" {
		err = fmt.Errorf("%w\n\n%s", err, note)
	}
	return out, err
}

func executeContext(ctx context.Context, name, argumentsJSON string) (string, error) {
	if strings.TrimSpace(argumentsJSON) == "" {
		argumentsJSON = "{}" // no-argument call sent as "" by some models
	}
	if t, ok := lookupPackTool(name); ok {
		return t.Handler(context.Background(), argumentsJSON)
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(argumentsJSON), &args); err != nil {
		return "", fmt.Errorf("parse arguments: %w", err)
	}

	// Confine every path-taking tool to the workspace root before dispatch —
	// a hard boundary with no bypass (a stepping stone toward the OS-level
	// bash sandbox tracked separately; bash itself isn't content-confined
	// here since arbitrary shell syntax can't be statically validated).
	if argKey, ok := pathArgNames[name]; ok {
		if raw, ok := args[argKey].(string); ok && raw != "" {
			confined, err := confineToolPath(raw)
			if err != nil {
				return "", err
			}
			args[argKey] = confined
		}
	}

	switch name {
	case "read_file":
		if paths, ok := args["paths"].([]any); ok && len(paths) > 0 {
			return readFiles(paths)
		}
		path, _ := args["path"].(string)
		offset, _ := args["offset"].(float64)
		limit, _ := args["limit"].(float64)
		out, err := ReadFile(path, int(offset), int(limit))
		if err == nil {
			MarkRead(path)
		}
		return out, err
	case "edit_file":
		path, _ := args["path"].(string)
		oldStr, _ := args["old_string"].(string)
		newStr, _ := args["new_string"].(string)
		replaceAll, _ := args["replace_all"].(bool)
		if err := requireRead(path); err != nil {
			return "", err
		}
		out, err := EditFile(path, oldStr, newStr, replaceAll)
		if err == nil {
			MarkRead(path)
		}
		return out, err
	case "patch_file":
		var patchArgs struct {
			Path  string      `json:"path"`
			Edits []PatchEdit `json:"edits"`
		}
		if err := json.Unmarshal([]byte(argumentsJSON), &patchArgs); err != nil {
			return "", fmt.Errorf("parse patch_file arguments: %w", err)
		}
		// patch_file re-parses argumentsJSON directly above, bypassing the
		// generic args map — use the already-confined path instead of the
		// raw one patchArgs just parsed.
		if confined, ok := args["path"].(string); ok && confined != "" {
			patchArgs.Path = confined
		}
		if err := requireRead(patchArgs.Path); err != nil {
			return "", err
		}
		out, err := PatchFile(patchArgs.Path, patchArgs.Edits)
		if err == nil {
			MarkRead(patchArgs.Path)
		}
		return out, err
	case "write_file":
		path, _ := args["path"].(string)
		content, _ := args["content"].(string)
		// Overwriting an existing file needs a read too; a new file doesn't.
		if err := requireRead(path); err != nil {
			return "", err
		}
		out, err := WriteFile(path, content)
		if err == nil {
			MarkRead(path)
		}
		return out, err
	case "list_dir":
		path, _ := args["path"].(string)
		return ListDir(path)
	case "read_notebook":
		path, _ := args["path"].(string)
		return ReadNotebook(path)
	case "edit_notebook":
		path, _ := args["path"].(string)
		editMode, _ := args["edit_mode"].(string)
		newSource, _ := args["new_source"].(string)
		cellType, _ := args["cell_type"].(string)
		cellIndexF, _ := args["cell_index"].(float64)
		return EditNotebook(path, int(cellIndexF), editMode, newSource, cellType)
	case "search_files":
		dir, _ := args["dir"].(string)
		pattern, _ := args["pattern"].(string)
		return SearchFiles(dir, pattern)
	case "search_content":
		dir, _ := args["directory"].(string)
		glob, _ := args["glob"].(string)
		if patterns, ok := args["patterns"].([]any); ok && len(patterns) > 0 {
			return searchPatterns(patterns, dir, glob)
		}
		pattern, _ := args["pattern"].(string)
		return SearchContent(pattern, dir, glob)
	case "web_fetch":
		rawURL, _ := args["url"].(string)
		return WebFetch(rawURL)
	case "web_search":
		query, _ := args["query"].(string)
		return WebSearch(query)
	case "bash":
		command, _ := args["command"].(string)
		return Bash(command)
	case "memory_read":
		key, _ := args["key"].(string)
		return MemoryRead(key)
	case "memory_list":
		return MemoryList()
	case "todo_write":
		return TodoWrite(argumentsJSON)
	case AskUserTool:
		// The interactive session answers this itself; reaching here means
		// nobody can answer (headless run, subagent).
		return NoUserAnswer, nil
	case "skill":
		name, _ := args["name"].(string)
		file, _ := args["file"].(string)
		return LoadSkillTool(name, file)
	case "memory_write":
		key, _ := args["key"].(string)
		content, _ := args["content"].(string)
		supersedes, _ := args["supersedes"].(string)
		return MemoryWrite(key, content, supersedes)
	case "memory_delete":
		key, _ := args["key"].(string)
		return MemoryDelete(key)
	case "task":
		prompt, _ := args["prompt"].(string)
		workDir, _ := args["working_directory"].(string)
		maxTurnsF, _ := args["max_turns"].(float64)
		useWorktree, _ := args["use_worktree"].(bool)
		agentName, _ := args["subagent_type"].(string)
		agent, err := lookupAgentType(agentName)
		if err != nil {
			return "", err
		}
		return RunTask(ctx, agent, prompt, workDir, int(maxTurnsF), useWorktree)
	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

// workspaceRoot returns the confinement boundary for path-taking tools: the
// nearest ancestor directory (from cwd) containing a .git entry, or cwd
// itself if none is found (e.g. a scratch directory with no repo).
// WorkspaceRoot is the directory file tools are confined to: the git root
// above the working directory, or the working directory itself.
func WorkspaceRoot() string { return workspaceRoot() }

func workspaceRoot() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	dir := cwd
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return cwd
		}
		dir = parent
	}
}

// confinePath resolves path to an absolute, symlink-resolved form and
// verifies it falls within root (including defeating symlink escapes).
// Paths that don't exist yet (e.g. a new file write_file is about to create)
// are handled by walking up to the nearest existing ancestor to resolve.
// ConfineToWorkspace resolves path and rejects it if it escapes the
// workspace root and every added directory (SetExtraRoots), applying the same
// boundary as the built-in file tools.
// Product tool packs use it for any path argument they read or write.
func ConfineToWorkspace(path string) (string, error) {
	return confineToRoots(path)
}

func confinePath(root, path string) (string, error) {
	// Models sometimes pad a path with spaces (" .github/workflows/ci.yml");
	// no real path in a repo starts or ends with one.
	path = strings.TrimSpace(path)
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", path, err)
	}
	resolved := resolveSymlinksBestEffort(abs)
	rootResolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		rootResolved = root
	}
	rel, err := filepath.Rel(rootResolved, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q resolves outside the workspace root %q", path, rootResolved)
	}
	return resolved, nil
}

// resolveSymlinksBestEffort resolves symlinks in path, walking up to the
// nearest existing ancestor when path itself doesn't exist yet.
func resolveSymlinksBestEffort(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	dir := filepath.Dir(path)
	if dir == path {
		return path
	}
	return filepath.Join(resolveSymlinksBestEffort(dir), filepath.Base(path))
}

// ReadFile returns the contents of a file, optionally starting at line offset
// and reading at most limit lines. offset=0, limit=0 reads the whole file.
// Lines are returned prefixed with their 1-based line number.
// maxReadFiles bounds one batched read_file call.
const maxReadFiles = 20

// readFiles reads several whole files in one call (read_file with paths),
// each under a "=== path ===" header, so the model can gather what it needs
// in one step instead of one step per file. A file that cannot be read gets
// its error in place of its content.
func readFiles(paths []any) (string, error) {
	if len(paths) > maxReadFiles {
		return "", fmt.Errorf("read at most %d files per call (got %d)", maxReadFiles, len(paths))
	}
	var b strings.Builder
	for _, p := range paths {
		raw, _ := p.(string)
		if raw == "" {
			continue
		}
		fmt.Fprintf(&b, "=== %s ===\n", raw)
		confined, err := confineToolPath(raw)
		if err == nil {
			var out string
			if out, err = ReadFile(confined, 0, 0); err == nil {
				MarkRead(confined)
				b.WriteString(out)
				if !strings.HasSuffix(out, "\n") {
					b.WriteString("\n")
				}
				continue
			}
		}
		fmt.Fprintf(&b, "error: %v\n", err)
	}
	return b.String(), nil
}

func ReadFile(path string, offset, limit int) (string, error) {
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	if offset <= 0 && limit <= 0 {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", path, err)
		}
		return string(b), nil
	}

	var sb strings.Builder
	scanner := bufio.NewScanner(f)
	lineNum := 0
	written := 0
	for scanner.Scan() {
		lineNum++
		if lineNum <= offset {
			continue
		}
		fmt.Fprintf(&sb, "%4d\t%s\n", lineNum, scanner.Text())
		written++
		if limit > 0 && written >= limit {
			break
		}
	}
	return sb.String(), nil
}

// EditFile replaces the first (or all) occurrence(s) of oldStr with newStr in
// the file at path. Returns an error if oldStr does not appear exactly once
// when replaceAll is false.
func EditFile(path, oldStr, newStr string, replaceAll bool) (string, error) {
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	if oldStr == "" {
		return "", fmt.Errorf("old_string is required")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	content := string(b)
	count := strings.Count(content, oldStr)
	var updated, note string
	switch {
	case count == 0 && !replaceAll:
		start, end, n := findLoose(content, oldStr)
		if n == 0 {
			return "", fmt.Errorf("old_string not found in %s; read the file again and copy old_string exactly", path)
		}
		if n > 1 {
			return "", fmt.Errorf("old_string matches %d places in %s (ignoring whitespace and quote style); add more surrounding context", n, path)
		}
		updated, note, count = content[:start]+newStr+content[end:], looseNote, 1
	case count == 0:
		return "", fmt.Errorf("old_string not found in %s; read the file again and copy old_string exactly", path)
	case !replaceAll && count > 1:
		return "", fmt.Errorf("old_string matches %d occurrences in %s; add more surrounding context to make it unique", count, path)
	case replaceAll:
		updated = strings.ReplaceAll(content, oldStr, newStr)
	default:
		updated = strings.Replace(content, oldStr, newStr, 1)
	}

	// Atomic write: temp file in same directory, then rename.
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".bai-edit-*")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(updated); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("rename to %s: %w", path, err)
	}

	n := 1
	if replaceAll {
		n = count
	}
	return fmt.Sprintf("edited %d occurrence(s) in %s%s", n, path, note) + duplicateHeadingWarning(path, content, updated), nil
}

// PatchFile applies multiple old→new string replacements to a file atomically.
// All edits are validated before any change is written: if any old_string is
// absent or non-unique (and replace_all is false), the whole call fails.
// Returns a summary line and a unified diff of the changes.
func PatchFile(path string, edits []PatchEdit) (string, error) {
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	if len(edits) == 0 {
		return "", fmt.Errorf("edits must contain at least one entry")
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	original := string(b)

	// Validate every edit before touching the file.
	for i, e := range edits {
		if e.OldString == "" {
			return "", fmt.Errorf("edits[%d]: old_string is required", i)
		}
		count := strings.Count(original, e.OldString)
		if count == 0 && !e.ReplaceAll {
			_, _, count = findLoose(original, e.OldString)
			if count > 1 {
				return "", fmt.Errorf("edits[%d]: old_string matches %d places in %s (ignoring whitespace and quote style); add more surrounding context", i, count, path)
			}
		}
		if count == 0 {
			return "", fmt.Errorf("edits[%d]: old_string not found in %s; read the file again and copy old_string exactly", i, path)
		}
		if !e.ReplaceAll && count > 1 {
			return "", fmt.Errorf("edits[%d]: old_string matches %d occurrences in %s; add surrounding context to make it unique, or set replace_all: true", i, count, path)
		}
	}

	// Apply edits in order.
	content := original
	totalReplaced := 0
	for _, e := range edits {
		if e.ReplaceAll {
			n := strings.Count(content, e.OldString)
			content = strings.ReplaceAll(content, e.OldString, e.NewString)
			totalReplaced += n
		} else if strings.Contains(content, e.OldString) {
			content = strings.Replace(content, e.OldString, e.NewString, 1)
			totalReplaced++
		} else if start, end, n := findLoose(content, e.OldString); n == 1 {
			content = content[:start] + e.NewString + content[end:]
			totalReplaced++
		} else {
			return "", fmt.Errorf("old_string %q no longer found in %s after the earlier edits; nothing was written", firstLine(e.OldString), path)
		}
	}

	if content == original {
		return fmt.Sprintf("no changes made to %s (all replacements were no-ops)", path), nil
	}

	// Atomic write.
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".bai-patch-*")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("rename to %s: %w", path, err)
	}

	diff := unifiedDiff(path, original, content)
	return fmt.Sprintf("patched %s (%d replacement(s))%s\n\n%s", path, totalReplaced, duplicateHeadingWarning(path, original, content), diff), nil
}

// unifiedDiff returns a unified diff of original→updated content using the
// system diff(1) command. Returns an empty string if diff is unavailable.
func unifiedDiff(path, original, updated string) string {
	origTmp, err := os.CreateTemp("", ".bai-orig-*")
	if err != nil {
		return ""
	}
	defer func() { _ = os.Remove(origTmp.Name()) }()
	if _, err := origTmp.WriteString(original); err != nil || origTmp.Close() != nil {
		return ""
	}

	newTmp, err := os.CreateTemp("", ".bai-new-*")
	if err != nil {
		return ""
	}
	defer func() { _ = os.Remove(newTmp.Name()) }()
	if _, err := newTmp.WriteString(updated); err != nil || newTmp.Close() != nil {
		return ""
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "diff", "-u",
		"--label", "a/"+path,
		"--label", "b/"+path,
		origTmp.Name(), newTmp.Name())
	var out bytes.Buffer
	cmd.Stdout = &out
	_ = cmd.Run() // diff exits 1 when there are differences — expected
	return out.String()
}

// WriteFile writes content to a file, creating parent directories as needed.
func WriteFile(path, content string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", fmt.Errorf("create dirs for %s: %w", path, err)
	}
	before, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(content), path) + duplicateHeadingWarning(path, string(before), content), nil
}

// ListDir lists the immediate contents of a directory.
func ListDir(path string) (string, error) {
	if path == "" {
		path = "."
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return "", fmt.Errorf("list %s: %w", path, err)
	}
	var sb strings.Builder
	for _, e := range entries {
		if e.IsDir() {
			sb.WriteString(e.Name() + "/\n")
		} else {
			sb.WriteString(e.Name() + "\n")
		}
	}
	return sb.String(), nil
}

// SearchFiles walks dir and returns paths matching pattern (supports ** globs).
func SearchFiles(dir, pattern string) (string, error) {
	if dir == "" {
		dir = "."
	}
	if pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}
	// Normalise: strip leading **/ so filepath.Match can compare base names too.
	basePattern := strings.TrimPrefix(pattern, "**/")

	var matches []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // skip inaccessible entries
		}
		name := filepath.Base(path)
		ok, _ := filepath.Match(basePattern, name)
		if ok {
			matches = append(matches, path)
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("search %s: %w", dir, err)
	}
	if len(matches) == 0 {
		return "no files found", nil
	}
	return strings.Join(matches, "\n"), nil
}

// Bash runs a shell command with a timeout and returns combined stdout+stderr.
// A failed command still returns its output (with a nil error) so the model
// can read it, followed by its exit status, so a failure such as a rejected
// git push never reads as success.
func Bash(command string) (string, error) {
	return runBash(command, bashTimeout)
}

func runBash(command string, timeout time.Duration) (string, error) {
	if command == "" {
		return "", fmt.Errorf("command is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", "-c", command)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	// A killed shell can leave children holding the output pipe; stop waiting
	// for them shortly after the timeout.
	cmd.WaitDelay = 2 * time.Second

	err := cmd.Run()
	if err == nil {
		return out.String(), nil
	}
	output := strings.TrimRight(out.String(), "\n")
	var note string
	var exitErr *exec.ExitError
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		note = fmt.Sprintf("[timed out after %s; the command was killed]", timeout)
	case errors.As(err, &exitErr) && exitErr.ExitCode() >= 0:
		note = fmt.Sprintf("[exit status %d]", exitErr.ExitCode())
	default:
		note = fmt.Sprintf("[command failed: %v]", err)
	}
	if output == "" {
		return note, nil
	}
	return output + "\n" + note, nil
}

// searchContentMaxResults caps one search's matches, and searchLineMax each
// match line: every search result is re-sent to the model on every later
// step, so long results cost many times their size.
const (
	searchContentMaxResults = 60
	searchLineMax           = 240
	// searchPerPattern caps each pattern's matches in a batched search.
	searchPerPattern  = 20
	maxSearchPatterns = 10
)

// searchPatterns runs several searches in one call (search_content with
// patterns), each under a "=== pattern ===" header with at most
// searchPerPattern matches.
func searchPatterns(patterns []any, dir, glob string) (string, error) {
	if len(patterns) > maxSearchPatterns {
		return "", fmt.Errorf("search at most %d patterns per call (got %d)", maxSearchPatterns, len(patterns))
	}
	var b strings.Builder
	for _, p := range patterns {
		pattern, _ := p.(string)
		if pattern == "" {
			continue
		}
		fmt.Fprintf(&b, "=== %s ===\n", pattern)
		out, err := SearchContent(pattern, dir, glob)
		if err != nil {
			fmt.Fprintf(&b, "error: %v\n", err)
			continue
		}
		lines := strings.Split(out, "\n")
		if len(lines) > searchPerPattern {
			lines = append(lines[:searchPerPattern], fmt.Sprintf("... (%d more)", len(lines)-searchPerPattern))
		}
		b.WriteString(strings.Join(lines, "\n") + "\n")
	}
	return b.String(), nil
}

// clipLines shortens over-long match lines (minified files, long strings).
func clipLines(lines []string) []string {
	for i, l := range lines {
		if len(l) > searchLineMax {
			lines[i] = l[:searchLineMax] + "…"
		}
	}
	return lines
}

// SearchContent searches file contents for a regex pattern.
// Prefers ripgrep (rg) when available; falls back to pure-Go line scanning.
// Returns matching lines as "filepath:linenum: content", capped at 200 results.
func SearchContent(pattern, dir, glob string) (string, error) {
	if pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}
	if dir == "" {
		dir = "."
	}

	// Fast path: delegate to ripgrep when available.
	if rgPath, err := exec.LookPath("rg"); err == nil {
		return searchContentRg(rgPath, pattern, dir, glob)
	}

	return searchContentGo(pattern, dir, glob)
}

func searchContentRg(rgPath, pattern, dir, glob string) (string, error) {
	args := []string{"--line-number", "--no-heading", "--max-count", "1",
		"--max-filesize", "10M", pattern, dir}
	if glob != "" {
		args = append([]string{"--glob", glob}, args...)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, rgPath, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	_ = cmd.Run() // rg exits 1 when no matches; that's fine

	lines := clipLines(strings.Split(strings.TrimRight(out.String(), "\n"), "\n"))
	if len(lines) == 1 && lines[0] == "" {
		return "no matches found", nil
	}
	if len(lines) > searchContentMaxResults {
		lines = lines[:searchContentMaxResults]
		lines = append(lines, fmt.Sprintf("... (truncated at %d results)", searchContentMaxResults))
	}
	return strings.Join(lines, "\n"), nil
}

func searchContentGo(pattern, dir, glob string) (string, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", fmt.Errorf("invalid pattern: %w", err)
	}

	var results []string
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if glob != "" {
			matched, _ := filepath.Match(glob, filepath.Base(path))
			if !matched {
				return nil
			}
		}
		if info.Size() > 10*1024*1024 { // skip files > 10 MB
			return nil
		}
		if len(results) >= searchContentMaxResults {
			return filepath.SkipAll
		}

		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer func() { _ = f.Close() }()

		lineNum := 0
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			lineNum++
			line := scanner.Text()
			if re.MatchString(line) {
				results = append(results, clipLines([]string{fmt.Sprintf("%s:%d: %s", path, lineNum, line)})[0])
				if len(results) >= searchContentMaxResults {
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	if err != nil && err != filepath.SkipAll {
		return "", fmt.Errorf("search %s: %w", dir, err)
	}
	if len(results) == 0 {
		return "no matches found", nil
	}
	if len(results) >= searchContentMaxResults {
		results = append(results, fmt.Sprintf("... (truncated at %d results)", searchContentMaxResults))
	}
	return strings.Join(results, "\n"), nil
}

// WebFetch fetches a URL and returns its content as plain text. HTML tags are
// stripped to reduce token usage. Content is capped at 50 000 characters.
func WebFetch(rawURL string) (string, error) {
	if rawURL == "" {
		return "", fmt.Errorf("url is required")
	}
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}

	ctx, cancel := context.WithTimeout(context.Background(), webTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "bai/1.0 (https://bluefunda.com)")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024)) // 512 KB cap
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}

	text := stripHTML(string(body))
	if len(text) > 50_000 {
		text = text[:50_000] + "\n\n... (truncated at 50 000 chars)"
	}
	return fmt.Sprintf("URL: %s\nStatus: %d\n\n%s", rawURL, resp.StatusCode, text), nil
}

// stripHTML removes HTML tags and normalises whitespace.
func stripHTML(s string) string {
	// Remove script and style blocks.
	for _, tag := range []string{"script", "style", "head"} {
		open := "<" + tag
		close := "</" + tag + ">"
		for {
			start := strings.Index(strings.ToLower(s), open)
			if start < 0 {
				break
			}
			end := strings.Index(strings.ToLower(s[start:]), close)
			if end < 0 {
				s = s[:start]
				break
			}
			s = s[:start] + s[start+end+len(close):]
		}
	}
	// Strip remaining tags.
	inTag := false
	var out strings.Builder
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
			out.WriteByte(' ')
		case !inTag:
			out.WriteRune(r)
		}
	}
	// Collapse whitespace.
	lines := strings.Split(out.String(), "\n")
	var cleaned []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			cleaned = append(cleaned, l)
		}
	}
	return strings.Join(cleaned, "\n")
}

// WebSearch searches the web using DuckDuckGo's Lite JSON API (no API key
// required) and returns the top results as title + URL + snippet.
func WebSearch(query string) (string, error) {
	if query == "" {
		return "", fmt.Errorf("query is required")
	}

	apiURL := "https://api.duckduckgo.com/?q=" + url.QueryEscape(query) +
		"&format=json&no_html=1&skip_disambig=1"

	ctx, cancel := context.WithTimeout(context.Background(), webTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", "bai/1.0 (https://bluefunda.com)")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("search: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var ddg struct {
		AbstractText   string `json:"AbstractText"`
		AbstractURL    string `json:"AbstractURL"`
		AbstractSource string `json:"AbstractSource"`
		RelatedTopics  []struct {
			Text     string `json:"Text"`
			FirstURL string `json:"FirstURL"`
			Topics   []struct {
				Text     string `json:"Text"`
				FirstURL string `json:"FirstURL"`
			} `json:"Topics"`
		} `json:"RelatedTopics"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ddg); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Search: %s\n\n", query)

	if ddg.AbstractText != "" {
		fmt.Fprintf(&sb, "## %s\n%s\n%s\n\n", ddg.AbstractSource, ddg.AbstractText, ddg.AbstractURL)
	}

	count := 0
	for _, t := range ddg.RelatedTopics {
		if count >= 8 {
			break
		}
		if t.Text != "" && t.FirstURL != "" {
			fmt.Fprintf(&sb, "- %s\n  %s\n", t.Text, t.FirstURL)
			count++
		}
		for _, sub := range t.Topics {
			if count >= 8 {
				break
			}
			if sub.Text != "" && sub.FirstURL != "" {
				fmt.Fprintf(&sb, "- %s\n  %s\n", sub.Text, sub.FirstURL)
				count++
			}
		}
	}

	if sb.Len() == len(fmt.Sprintf("Search: %s\n\n", query)) {
		return fmt.Sprintf("No results found for: %s\nTry web_fetch with a specific URL instead.", query), nil
	}
	return sb.String(), nil
}

const looseNote = " (old_string matched after ignoring whitespace and quote differences)"

// findLoose finds oldStr in content line by line when there is no exact
// match, ignoring what models commonly get wrong when they copy text back:
// trailing spaces, CRLF, indentation, runs of spaces, and curly versus straight
// quotes and dashes. It returns the byte range of the matched lines and how
// many places matched; callers use the range only when exactly one did. A
// stricter pass (only trailing whitespace and quote style) runs first, so
// a looser pass never makes an otherwise unique match ambiguous.
func findLoose(content, oldStr string) (start, end, count int) {
	old := strings.Split(strings.TrimRight(strings.ReplaceAll(oldStr, "\r\n", "\n"), "\n"), "\n")
	if strings.TrimSpace(strings.Join(old, "")) == "" {
		return 0, 0, 0
	}
	lines := strings.SplitAfter(content, "\n")
	offsets := make([]int, len(lines)+1)
	for i, l := range lines {
		offsets[i+1] = offsets[i] + len(l)
	}
	for _, norm := range []func(string) string{normalizeLineStrict, normalizeLineLoose} {
		want := make([]string, len(old))
		for i, l := range old {
			want[i] = norm(l)
		}
		count = 0
		for i := 0; i+len(want) <= len(lines); i++ {
			match := true
			for k := range want {
				if norm(lines[i+k]) != want[k] {
					match = false
					break
				}
			}
			if !match {
				continue
			}
			count++
			if count == 1 {
				start = offsets[i]
				end = offsets[i+len(want)]
				// Keep the last line's newline unless old_string ended with one.
				if !strings.HasSuffix(oldStr, "\n") && strings.HasSuffix(content[start:end], "\n") {
					end--
					if end > start && content[end-1] == '\r' {
						end--
					}
				}
			}
		}
		if count > 0 {
			return start, end, count
		}
	}
	return 0, 0, 0
}

var quoteFolder = strings.NewReplacer(
	"\u2018", "'", "\u2019", "'", "\u201c", `"`, "\u201d", `"`,
	"\u2013", "-", "\u2014", "-", "\u00a0", " ",
)

func normalizeLineStrict(s string) string {
	return quoteFolder.Replace(strings.TrimRight(s, " \t\r\n"))
}

func normalizeLineLoose(s string) string {
	return strings.Join(strings.Fields(quoteFolder.Replace(s)), " ")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// duplicateHeadingWarning returns a note for the model when an edit to a
// Markdown file leaves a heading appearing more often than it did before:
// models adding a "## Setup" section often miss that the file already has one,
// and the doc ends up with two. Headings that were already repeated (e.g. a
// "### Example" under each command) are not reported.
func duplicateHeadingWarning(path, before, after string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdx":
	default:
		return ""
	}
	old, now := markdownHeadings(before), markdownHeadings(after)
	var dups []string
	for _, h := range now.order {
		if n := now.count[h]; n > 1 && n > old.count[h] {
			dups = append(dups, fmt.Sprintf("%q (%d times)", h, n))
		}
	}
	if len(dups) == 0 {
		return ""
	}
	return "\nwarning: these headings now appear more than once: " + strings.Join(dups, ", ") +
		". The file already had that section: merge the new text into the existing section and remove the copy."
}

type headingSet struct {
	count map[string]int
	order []string
}

// markdownHeadings counts ATX headings ("## Title"), outside fenced code.
func markdownHeadings(doc string) headingSet {
	hs := headingSet{count: map[string]int{}}
	inFence := false
	for _, line := range strings.Split(doc, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(t, "#") {
			continue
		}
		level := len(t) - len(strings.TrimLeft(t, "#"))
		if level > 6 || len(t) == level || t[level] != ' ' {
			continue
		}
		key := strings.Repeat("#", level) + " " + strings.Join(strings.Fields(strings.ToLower(strings.TrimRight(t[level:], " #"))), " ")
		if hs.count[key] == 0 {
			hs.order = append(hs.order, key)
		}
		hs.count[key]++
	}
	return hs
}
