package tools

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// ToolCall represents a tool invocation request from the LLM.
type ToolCall struct {
	ID        string `json:"tool_call_id"`
	Name      string `json:"tool_name"`
	Arguments string `json:"arguments"` // JSON string
}

// ToolSchema is the JSON schema definition sent to the LLM.
type ToolSchema struct {
	Type     string      `json:"type"`
	Function FunctionDef `json:"function"`
}

// FunctionDef describes a tool function.
type FunctionDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

// LocalToolSchemas returns the JSON-encoded tool schemas to send to the LLM.
// Tools of registered packs (see RegisterPack) are appended after the built-ins.
func LocalToolSchemas() (string, error) {
	b, err := json.Marshal(append(append(builtinSchemas(), skillSchemas()...), packSchemas()...))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// builtinSchemas returns the schemas of the platform's own local tools.
func builtinSchemas() []ToolSchema {
	return []ToolSchema{
		{
			Type: "function",
			Function: FunctionDef{
				Name: "read_file",
				Description: "Read local files. Pass paths to read several whole files in one call (preferred when you need more than one); " +
					"or path, optionally with offset and limit, to read one file or a window of its lines — lines are returned with line numbers.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"path":   {"type": "string", "description": "Absolute or relative file path"},
						"paths":  {"type": "array", "items": {"type": "string"}, "description": "Several files to read whole, in one call (up to 20)"},
						"offset": {"type": "integer", "description": "First line to return (1-based). Default: 0 (start of file)."},
						"limit":  {"type": "integer", "description": "Maximum number of lines to return. Default: 0 (all lines)."}
					}
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "edit_file",
				Description: "Replace a unique string in a file with a new string. Use for surgical edits without rewriting the entire file. Fails if old_string appears more than once (add surrounding context to make it unique) or not at all.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"path":        {"type": "string", "description": "Absolute or relative file path"},
						"old_string":  {"type": "string", "description": "The exact string to replace (must appear exactly once unless replace_all is true)"},
						"new_string":  {"type": "string", "description": "The replacement string"},
						"replace_all": {"type": "boolean", "description": "Replace all occurrences instead of requiring uniqueness. Default: false."}
					},
					"required": ["path", "old_string", "new_string"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "patch_file",
				Description: "Apply multiple old→new string replacements to a file in a single atomic operation. All edits are validated before any change is written — if any old_string is absent or non-unique the entire call fails with no modifications. Prefer this over multiple edit_file calls when making several changes to the same file. Returns a unified diff of the applied changes.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"path": {"type": "string", "description": "Absolute or relative file path"},
						"edits": {
							"type": "array",
							"description": "Ordered list of replacements to apply",
							"items": {
								"type": "object",
								"properties": {
									"old_string":  {"type": "string", "description": "Exact string to replace (must appear exactly once unless replace_all is true)"},
									"new_string":  {"type": "string", "description": "Replacement string"},
									"replace_all": {"type": "boolean", "description": "Replace all occurrences instead of requiring uniqueness. Default: false."}
								},
								"required": ["old_string", "new_string"]
							},
							"minItems": 1
						}
					},
					"required": ["path", "edits"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "write_file",
				Description: "Write content to a local file, creating it if it does not exist and overwriting it if it does. Prefer edit_file for modifying existing files.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"path":    {"type": "string", "description": "Absolute or relative file path"},
						"content": {"type": "string", "description": "Full file content to write"}
					},
					"required": ["path", "content"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "list_dir",
				Description: "List the files and directories at a given path (one level deep).",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"path": {"type": "string", "description": "Directory path to list"}
					},
					"required": ["path"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "read_notebook",
				Description: "Read a Jupyter notebook (.ipynb) as structured text: each cell's index, type, execution state, source, and a short output summary. Non-text outputs (images, HTML, widgets) are named, not reproduced.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"path": {"type": "string", "description": "Path to the .ipynb file"}
					},
					"required": ["path"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "edit_notebook",
				Description: "Edit one cell of an existing Jupyter notebook (.ipynb) by index. Use read_notebook first to see current cell indices.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"path":       {"type": "string", "description": "Path to the .ipynb file"},
						"cell_index": {"type": "integer", "description": "0-based cell index. For edit_mode 'insert', the new cell is placed before this index (use the current cell count to append at the end)."},
						"edit_mode":  {"type": "string", "enum": ["replace", "insert", "delete", "clear_outputs"], "description": "replace (default): overwrite the cell's source, clearing its outputs. insert: add a new cell. delete: remove the cell. clear_outputs: clear outputs without touching source."},
						"new_source": {"type": "string", "description": "New cell source. Required for replace and insert."},
						"cell_type":  {"type": "string", "enum": ["code", "markdown", "raw"], "description": "Cell type for insert (default 'code'), or to change an existing cell's type on replace."}
					},
					"required": ["path", "cell_index"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "search_files",
				Description: "Search for files matching a glob pattern under a directory.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"dir":     {"type": "string", "description": "Root directory to search from"},
						"pattern": {"type": "string", "description": "Glob pattern, e.g. '*.go' or '**/*.ts'"}
					},
					"required": ["dir", "pattern"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "bash",
				Description: "Run a shell command and return combined stdout and stderr. Keep commands short and non-interactive.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"command": {"type": "string", "description": "Shell command to execute"}
					},
					"required": ["command"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name: "search_content",
				Description: "Search file contents using regular expressions. Returns matching lines as 'filepath:linenum: content'. " +
					"Pass patterns to run several searches in one call (preferred when checking more than one thing). " +
					"Use this before read_file to locate relevant sections in large files.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"pattern":   {"type": "string", "description": "Regular expression to search for"},
						"patterns":  {"type": "array", "items": {"type": "string"}, "description": "Several regular expressions, searched in one call (up to 10)"},
						"directory": {"type": "string", "description": "Directory to search in (default: current directory)"},
						"glob":      {"type": "string", "description": "Optional glob to filter files, e.g. \"*.go\" or \"*.ts\""}
					}
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "web_fetch",
				Description: "Fetch a URL and return its content as plain text. Use for documentation, specs, READMEs, news articles, or any web page. HTML is stripped. Content capped at 50 000 characters.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"url": {"type": "string", "description": "Full URL to fetch (https:// assumed if scheme is omitted)"}
					},
					"required": ["url"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "web_search",
				Description: "Search the web using DuckDuckGo and return the top results (title, URL, snippet). Use for current events, news, weather, sports, stock prices, software versions, API docs, or any question where up-to-date information matters.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"query": {"type": "string", "description": "Search query"}
					},
					"required": ["query"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "memory_read",
				Description: "Read a persistent memory note by key. Memory is durable context carried across sessions (project-level .bai/memory/<key>.md, user-level ~/.bai/memory/<key>.md), not durable authority — it can be stale or wrong, so weigh it accordingly against the current request.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"key": {"type": "string", "description": "Memory key (filename without extension)"}
					},
					"required": ["key"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name: AskUserTool,
				Description: "Ask the user a question with a few answers to choose from; they pick one in a box or type their own. " +
					"Use it when you are blocked on a decision that is the user's to make and that changes what you do next " +
					"(which approach, which repo, what to name it). Don't use it for facts you can check yourself, for " +
					"permission to run a tool (approval is asked separately), or for \"shall I continue?\". " +
					"Put your recommended option first.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"question": {"type": "string", "description": "The question, ending with a question mark."},
						"options":  {"type": "array", "items": {"type": "string"}, "minItems": 2, "maxItems": 4, "description": "2-4 short answers; the user can also type their own."}
					},
					"required": ["question", "options"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name: "todo_write",
				Description: "Keep a visible task list for the current work; the user sees it as a checklist. " +
					"Use it for work with 3 or more steps, or when the user gives several tasks: write the list up front, " +
					"mark one task in_progress before starting it, and mark it completed as soon as it is done (not in batches). " +
					"Add tasks you discover along the way. Skip it for a single quick task or a question. " +
					"Each call replaces the whole list.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"todos": {
							"type": "array",
							"items": {
								"type": "object",
								"properties": {
									"content":    {"type": "string", "description": "The task, imperative: \"Run the tests\"."},
									"status":     {"type": "string", "enum": ["pending", "in_progress", "completed"]},
									"activeForm": {"type": "string", "description": "Present continuous, shown while in progress: \"Running the tests\"."}
								},
								"required": ["content", "status"]
							}
						}
					},
					"required": ["todos"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "memory_list",
				Description: "List all persistent memory keys (project and user level) with a one-line preview of each. Use memory_read to get an entry's full content.",
				Parameters:  json.RawMessage(`{"type": "object", "properties": {}}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "memory_write",
				Description: "Create or overwrite a project-level persistent memory note at .bai/memory/<key>.md. Use for facts worth recalling in future sessions (architecture, conventions, known bugs) — not for task-scoped or ephemeral details. Refuses to write content that looks like it contains a credential.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"key":        {"type": "string", "description": "Memory key (filename without extension, no path separators)"},
						"content":    {"type": "string", "description": "Full Markdown content to store"},
						"supersedes": {"type": "string", "description": "Optional: key of an existing memory entry this one replaces. That entry is marked superseded (kept on disk, dropped from recall) once this write succeeds."}
					},
					"required": ["key", "content"]
				}`),
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "memory_delete",
				Description: "Delete a project-level persistent memory note at .bai/memory/<key>.md. Does not affect user-level memory.",
				Parameters: json.RawMessage(`{
					"type": "object",
					"properties": {
						"key": {"type": "string", "description": "Memory key (filename without extension)"}
					},
					"required": ["key"]
				}`),
			},
		},
		taskSchema(),
	}
}

// taskSchema describes the task tool, listing the session's agent types so
// the model can pick one by name (#408).
func taskSchema() ToolSchema {
	types := AgentTypes()
	names := make([]string, 0, len(types))
	var list strings.Builder
	for _, t := range types {
		names = append(names, t.Name)
		fmt.Fprintf(&list, "\n- %s: %s", t.Name, t.Description)
	}
	enum, _ := json.Marshal(names)
	typeDesc, _ := json.Marshal("Which kind of subagent to run (default: " + DefaultAgentType + "). Prefer explore for read-only questions and plan for designing a change.")
	return ToolSchema{
		Type: "function",
		Function: FunctionDef{
			Name: "task",
			Description: "Spawn a headless bai subagent to handle a self-contained subtask and return its output. " +
				"Use only to fan out several large, independent pieces of work in parallel, or a broad exploration whose details you do not need. " +
				"Never for a task you can do yourself in a few steps (one repo, a few files, a docs update, one test file), " +
				"and never for the repo you are working in: docs-writer and test-writer are for running over several OTHER repos at once. " +
				"a subagent starts from scratch, re-reads what you already know, and is much slower. " +
				"The child runs autonomously, limited to its agent type's tools, and its output is returned as the result. " +
				"Budget controls are NOT forwarded to children to avoid double-counting.\n\nAgent types:" + list.String(),
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"prompt":            {"type": "string", "description": "Full task description for the subagent — be specific about what to do and what to return."},
					"subagent_type":     {"type": "string", "enum": ` + string(enum) + `, "description": ` + string(typeDesc) + `},
					"working_directory": {"type": "string", "description": "Working directory for the subagent (absolute path). Defaults to the current directory."},
					"max_turns":         {"type": "integer", "description": "Maximum agentic iterations for the child. Default: no limit."},
					"use_worktree":      {"type": "boolean", "description": "Give the subagent an isolated git worktree (--worktree). Useful for experimental changes. Default: false."}
				},
				"required": ["prompt"]
			}`),
		},
	}
}

// FilterSchemas keeps only the tools in schemasJSON for which keep returns
// true, and reports the names of the ones it dropped.
func FilterSchemas(schemasJSON string, keep func(name string) bool) (string, []string, error) {
	var schemas []ToolSchema
	if err := json.Unmarshal([]byte(schemasJSON), &schemas); err != nil {
		return "", nil, fmt.Errorf("parse schemas: %w", err)
	}
	kept := schemas[:0]
	var dropped []string
	for _, s := range schemas {
		if keep(s.Function.Name) {
			kept = append(kept, s)
		} else {
			dropped = append(dropped, s.Function.Name)
		}
	}
	b, err := json.Marshal(kept)
	if err != nil {
		return "", nil, err
	}
	return string(b), dropped, nil
}

// MergeSchemas appends extra ToolSchemas to the JSON-encoded base schema string
// and returns the combined JSON.
func MergeSchemas(base string, extra []ToolSchema) (string, error) {
	var schemas []ToolSchema
	if err := json.Unmarshal([]byte(base), &schemas); err != nil {
		return "", fmt.Errorf("parse base schemas: %w", err)
	}
	schemas = append(schemas, extra...)
	b, err := json.Marshal(schemas)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// NeedsApproval returns true for tools that modify state and require user confirmation.
func NeedsApproval(toolName string) bool {
	if t, ok := lookupPackTool(toolName); ok {
		return !t.ReadOnly
	}
	switch toolName {
	case "write_file", "edit_file", "patch_file", "edit_notebook", "bash", "task", "memory_write", "memory_delete":
		return true
	}
	return false
}

// AlwaysAsk reports whether a tool must be approved every time, even with
// auto-apply on (PackTool.AlwaysAsk).
func AlwaysAsk(toolName string) bool {
	t, ok := lookupPackTool(toolName)
	return ok && t.AlwaysAsk
}

// IsReadOnlyTool reports whether a tool only reads/inspects state, never
// mutates it — the baseline tool set permitted while plan mode is active.
func IsReadOnlyTool(toolName string) bool {
	if t, ok := lookupPackTool(toolName); ok {
		return t.ReadOnly
	}
	return slices.Contains(readOnlyToolNames, toolName)
}

// IsSafeBashCommand reports whether a bash tool call (its JSON arguments)
// only reads state and can run without an approval prompt. Every segment of
// a compound command must be read-only — see BashReadOnly.
func IsSafeBashCommand(argumentsJSON string) bool {
	var args map[string]any
	if err := json.Unmarshal([]byte(argumentsJSON), &args); err != nil {
		return false
	}
	cmd, _ := args["command"].(string)
	return BashReadOnly(strings.TrimSpace(cmd))
}

// IsKnownTool reports whether name is a built-in or pack tool.
func IsKnownTool(name string) bool {
	if _, ok := lookupPackTool(name); ok {
		return true
	}
	if name == taskSchema().Function.Name {
		return true
	}
	for _, s := range builtinSchemas() {
		if s.Function.Name == name {
			return true
		}
	}
	return false
}

// StripNamespace maps a tool name with an invented namespace prefix
// ("repo_browser.list_dir", "functions.read_file") to the known tool it
// names. Other names come back unchanged.
func StripNamespace(name string) string {
	if IsKnownTool(name) {
		return name
	}
	if i := strings.LastIndex(name, "."); i >= 0 && IsKnownTool(name[i+1:]) {
		return name[i+1:]
	}
	return name
}
