package tools

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// AgentType is a named subagent profile the task tool can spawn (#408): a
// tool allow-list, an optional model and instructions prepended to the task.
// Mirrors Claude Code's subagents (.claude/agents/*.md).
type AgentType struct {
	Name         string
	Description  string
	Tools        []string // nil = every tool the child session has
	Model        string   // "" = the child's default model
	Instructions string
	Source       string // file path, or "built-in"
	// MaxTurns caps the agent's steps when it runs headless, below the
	// caller's own cap; 0 = the caller's. Prompts alone do not hold a model
	// to a budget.
	MaxTurns int
}

// DefaultAgentType is used when the task call names no subagent_type.
const DefaultAgentType = "general"

// readOnlyToolNames are the built-in tools that never change files or run
// commands (todo_write only updates the session's task list). It backs
// IsReadOnlyTool and the explore/plan agent types.
var readOnlyToolNames = []string{
	"read_file", "list_dir", "search_files", "search_content", "read_notebook",
	"web_fetch", "web_search", "memory_read", "memory_list", "todo_write", "skill", AskUserTool,
}

// BuiltinAgentTypes returns the agent types every session has.
func BuiltinAgentTypes() []AgentType {
	ro := append([]string(nil), readOnlyToolNames...)
	return []AgentType{
		{
			Name:        DefaultAgentType,
			Description: "General-purpose agent with every tool. Use for self-contained work that may change files or run commands.",
			Source:      "built-in",
		},
		{
			Name:        "explore",
			Description: "Read-only agent for finding code, reading files and answering questions about the codebase. Cannot change anything.",
			Tools:       ro,
			Instructions: "You are a read-only exploration agent. Search and read to answer the task. " +
				"You cannot modify files or run shell commands. Report concrete findings with file:line references.",
			Source: "built-in",
		},
		{
			// Repo-wide doc refreshes (README/AGENTS.md across many repos)
			// run one of these per repo, so it reads little and replies short:
			// the parent holds every child's reply in its context.
			Name:        "docs-writer",
			Description: "Updates README.md and AGENTS.md of one repo to match its code. Edits only those two files.",
			Tools:       append(append([]string(nil), readOnlyToolNames...), "edit_file", "write_file"),
			Instructions: "You update the documentation of the repository in your working directory. " +
				"Start from README.md and AGENTS.md, then check only what they claim: build files (Makefile, go.mod, package.json, " +
				"Dockerfile, CI config), the commands, paths, settings and environment variables they name, and the top-level folder layout. " +
				"Do not read whole source folders, lockfiles, generated files or large JSON. " +
				"Each step re-sends everything read so far, so read in few, full steps: the docs and build files in one read_file call, " +
				"then one batched search_content for what is left to check, then edit. Stop reading after about 8 tool calls. " +
				"Fix what is wrong and add what is missing; keep correct sections as they are and never delete a section " +
				"unless the code shows it is wrong. Make AGENTS.md useful to AI coding agents (commands, layout, conventions, gotchas), " +
				"creating it if missing. Edit only README.md and AGENTS.md. Do not run git. " +
				"Your final reply is pasted into the pull request as is: at most 3 short lines saying what changed " +
				"(or, when nothing needed changing, that the docs already match the code), " +
				"with no preamble, no notes about your process and nothing else.",
			Source:   "built-in",
			MaxTurns: 15,
		},
		{
			// Coverage loops: the parent measures coverage and calls this
			// again with the new numbers until the target is met.
			Name:        "test-writer",
			Description: "Adds unit tests to one repo to raise coverage toward a target. Changes only test files.",
			Tools:       append(append([]string(nil), readOnlyToolNames...), "edit_file", "write_file", "bash"),
			Instructions: "You raise unit-test coverage of the repository in your working directory. " +
				"Measure coverage first with the repo's own tooling (e.g. go test ./... -coverprofile=/tmp/c.out && go tool cover -func=/tmp/c.out; " +
				"keep coverage profiles and other scratch files out of the repository. " +
				"npm test -- --coverage; ./gradlew test jacocoTestReport). Add focused, meaningful tests for the least-covered code, " +
				"following the repo's existing test style. Never change non-test code; if code is untestable as written, say so instead. " +
				"Re-run the tests after each batch; all tests must pass. Stop at the target the task gives, or when further gains need " +
				"non-test changes. Do not run git. Your final reply is pasted into the pull request as is: " +
				"at most 3 short lines, start% -> end% and what you covered, with no preamble or process notes.",
			Source: "built-in",
		},
		{
			Name:        "plan",
			Description: "Read-only agent that investigates and returns a step-by-step implementation plan without making changes.",
			Tools:       ro,
			Instructions: "You are a planning agent. Investigate the codebase read-only, then return a concise, " +
				"step-by-step implementation plan naming the files and functions to change. Do not attempt the change.",
			Source: "built-in",
		},
	}
}

var agentNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// agentFrontmatter is the YAML header of an agent file. tools accepts either
// a comma-separated string or a YAML list, as in Claude Code.
type agentFrontmatter struct {
	Name        string    `yaml:"name"`
	Description string    `yaml:"description"`
	Tools       yaml.Node `yaml:"tools"`
	Model       string    `yaml:"model"`
}

// ParseAgentFile parses one agent definition: YAML frontmatter between "---"
// lines, then the instructions. name and description are required.
func ParseAgentFile(path string, data []byte) (AgentType, error) {
	head, body, err := splitFrontmatter(path, data)
	if err != nil {
		return AgentType{}, err
	}
	var fm agentFrontmatter
	if err := yaml.Unmarshal(head, &fm); err != nil {
		return AgentType{}, fmt.Errorf("%s: frontmatter: %w", path, err)
	}
	if !agentNameRE.MatchString(fm.Name) {
		return AgentType{}, fmt.Errorf("%s: name %q must be lowercase letters, digits, - or _", path, fm.Name)
	}
	if strings.TrimSpace(fm.Description) == "" {
		return AgentType{}, fmt.Errorf("%s: description is required", path)
	}
	toolList, err := parseToolsField(&fm.Tools)
	if err != nil {
		return AgentType{}, fmt.Errorf("%s: tools: %w", path, err)
	}
	return AgentType{
		Name:         fm.Name,
		Description:  strings.TrimSpace(fm.Description),
		Tools:        toolList,
		Model:        strings.TrimSpace(fm.Model),
		Instructions: body,
		Source:       path,
	}, nil
}

// splitFrontmatter splits a Markdown file into its YAML frontmatter
// (between "---" lines) and the trimmed body.
func splitFrontmatter(path string, data []byte) (head []byte, body string, err error) {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		return nil, "", fmt.Errorf("%s: missing --- frontmatter", path)
	}
	head, b, ok := bytes.Cut(rest, []byte("\n---"))
	if !ok {
		return nil, "", fmt.Errorf("%s: unterminated frontmatter", path)
	}
	// Drop the rest of the closing "---" line.
	if _, after, found := bytes.Cut(b, []byte("\n")); found {
		b = after
	} else {
		b = nil
	}
	return head, strings.TrimSpace(string(b)), nil
}

func parseToolsField(n *yaml.Node) ([]string, error) {
	var raw []string
	switch n.Kind {
	case 0: // absent
		return nil, nil
	case yaml.ScalarNode:
		raw = strings.Split(n.Value, ",")
	case yaml.SequenceNode:
		if err := n.Decode(&raw); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("must be a list or a comma-separated string")
	}
	var out []string
	for _, t := range raw {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// LoadAgentTypes returns the built-in agent types overlaid with the *.md
// definitions found in dirs, in order — later directories win on a name
// clash, so pass the user directory before the project one. Files that fail
// to parse are skipped and reported in errs.
func LoadAgentTypes(dirs ...string) (types []AgentType, errs []error) {
	byName := map[string]AgentType{}
	for _, t := range BuiltinAgentTypes() {
		byName[t.Name] = t
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		sort.Strings(matches)
		for _, path := range matches {
			data, err := os.ReadFile(path)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			t, err := ParseAgentFile(path, data)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			byName[t.Name] = t
		}
	}
	for _, t := range byName {
		types = append(types, t)
	}
	sort.Slice(types, func(i, j int) bool { return types[i].Name < types[j].Name })
	return types, errs
}

// The session's agent types, set once at startup. Unset means built-ins only.
var (
	agentTypesMu sync.RWMutex
	agentTypes   []AgentType
)

// SetAgentTypes records the agent types the task tool offers this session.
func SetAgentTypes(types []AgentType) {
	agentTypesMu.Lock()
	defer agentTypesMu.Unlock()
	agentTypes = append([]AgentType(nil), types...)
}

// AgentTypes returns the session's agent types (built-ins if none were set).
func AgentTypes() []AgentType {
	agentTypesMu.RLock()
	defer agentTypesMu.RUnlock()
	if agentTypes == nil {
		return BuiltinAgentTypes()
	}
	return append([]AgentType(nil), agentTypes...)
}

// lookupAgentType resolves a subagent_type ("" = the default type).
func lookupAgentType(name string) (AgentType, error) {
	if name == "" {
		name = DefaultAgentType
	}
	types := AgentTypes()
	names := make([]string, 0, len(types))
	for _, t := range types {
		if t.Name == name {
			return t, nil
		}
		names = append(names, t.Name)
	}
	return AgentType{}, fmt.Errorf("unknown subagent_type %q; available: %s", name, strings.Join(names, ", "))
}

// taskPrompt prefixes the agent type's instructions to the task prompt.
func taskPrompt(t AgentType, prompt string) string {
	if t.Instructions == "" {
		return prompt
	}
	return t.Instructions + "\n\n## Task\n\n" + prompt
}
