package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/app"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/tools"
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

// Background agent runs from inside an interactive session: a tool pack the
// model uses for long or unattended work (it asks before starting, like any
// tool that changes things), the /agent command, and notices when a run
// started here finishes. The work happens on the server; see agent.go.

// Standard prompts for `--docs` / `/agent docs` and coverage runs.
const (
	docsPrompt     = "Review README.md and AGENTS.md against the current code. Fix anything outdated or missing. Keep changes small and factual."
	coveragePrompt = "Add unit tests to raise coverage. Start with the packages with the lowest coverage. Do not change non-test code."
)

// agentRunsInstructions tells the model when to send work to the server.
const agentRunsInstructions = `## Background agent runs

background_agent_run runs work on BlueFunda's servers instead of this machine:
the server clones each repo, does the task, and opens one pull request per repo.

Use it ONLY for a message that starts with "` + agentRequestPrefix + `" (the
user typed /agent). For every other request, do the work here, locally, with
your normal tools, even for docs or tests; if the work is long, you may mention
in one line that /agent can run it in the background, but do not start a run.
background_agent_status may be used any time the user asks about their runs.

- repos: leave empty for the repo of the current folder. In a folder that
  holds several repos, list its sub-folders and pass their names (e.g.
  "trm-worker") or owner/name.
- agent: "docs-writer" for README.md/AGENTS.md, "test-writer" with
  coverage_goal for tests; empty for anything else.
- Starting a run shows the user a Yes / No approval box, so never ask for
  confirmation in your reply ("Shall I go ahead?"): say in one line what will
  run where and call background_agent_run in the same turn; the box does the
  asking. If they choose No, follow what they say instead. Afterwards give the
  run ID; check it with background_agent_status. Do not start the same run
  twice.`

// agentTracker remembers the runs started in this session and reports when
// they finish.
type agentTracker struct {
	mu   sync.Mutex
	runs map[string]bool // run ID → already reported finished
}

var sessionRuns = &agentTracker{runs: map[string]bool{}}

func (t *agentTracker) add(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.runs[id] = false
}

// notices returns one line per tracked run that finished since the last
// call. It is the TUI's NoticesFn.
func (t *agentTracker) notices() []string {
	t.mu.Lock()
	var open []string
	for id, done := range t.runs {
		if !done {
			open = append(open, id)
		}
	}
	t.mu.Unlock()
	if len(open) == 0 {
		return nil
	}
	sort.Strings(open)
	conn, _, err := bffConn()
	if err != nil {
		return nil
	}
	defer conn.Close()
	var out []string
	for _, id := range open {
		resp, err := getAgentRun(conn, id)
		if err != nil || resp.GetRun().GetStatus() == "running" {
			continue
		}
		t.mu.Lock()
		t.runs[id] = true
		t.mu.Unlock()
		var b strings.Builder
		fmt.Fprintf(&b, "Background run %s %s", id, resp.GetRun().GetStatus())
		for _, r := range resp.GetRepos() {
			b.WriteString("\n  " + agentRepoLine(r))
		}
		out = append(out, b.String())
	}
	return out
}

// startBackgroundRun starts a run, tracks it for the session's notices, and
// describes it.
func startBackgroundRun(req *pb.StartAgentRunRequest) (string, error) {
	conn, _, err := bffConn()
	if err != nil {
		return "", err
	}
	defer conn.Close()
	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()
	resp, err := conn.Client.StartAgentRun(ctx, req)
	if err != nil {
		return "", agentRPCError("start the run", err)
	}
	sessionRuns.add(resp.GetId())
	return fmt.Sprintf("Started background run %s on %s (branch %s). It runs on the server, one pull request per repo, "+
		"and keeps going if you exit; a notice shows here when it ends.",
		resp.GetId(), strings.Join(req.GetRepos(), ", "), resp.GetBranch()), nil
}

// ── Repos from folders ───────────────────────────────────────────────────────

// githubRemote matches the owner/name of a GitHub remote URL in any of its
// forms: https, ssh, scp-like, and ssh host aliases (git@github-devops:…).
var githubRemote = regexp.MustCompile(`github[^/:]*(?::[0-9]+)?[:/]+([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// repoFromRemote returns owner/name from a git remote URL, or "".
func repoFromRemote(url string) string {
	m := githubRemote.FindStringSubmatch(strings.TrimSpace(url))
	if m == nil {
		return ""
	}
	return m[1] + "/" + m[2]
}

// repoOfDir returns owner/name of the git repo at dir (its origin remote).
func repoOfDir(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
	if err != nil {
		return "", fmt.Errorf("%s is not a git repo with an origin remote", dir)
	}
	repo := repoFromRemote(string(out))
	if repo == "" {
		return "", fmt.Errorf("%s: origin %q is not a GitHub repo", dir, strings.TrimSpace(string(out)))
	}
	return repo, nil
}

// errNoRepoHere explains, when no repo was named and the current folder isn't a GitHub repo,
// that a background run needs one and how to give it — and what to use when there's no repo.
func errNoRepoHere(cause error) error {
	why := "This folder isn't a git repo."
	if strings.Contains(cause.Error(), "is not a GitHub repo") {
		why = "This folder's git origin isn't on GitHub (" + cause.Error() + ")."
	}
	return errors.New("a background agent run needs a GitHub repo: it works on the repo on the server and opens a pull request.\n" +
		why + " Either:\n" +
		"  • run it inside a repo:   cd <your repo> && bai agent run \"…\"\n" +
		"  • name the repo:          bai agent run --repo owner/name \"…\"\n" +
		"  • or name repo folders from their parent folder: bai agent run <folder> <folder> \"…\"\n" +
		"No repo needed? Use bai \"…\" for an answer now.")
}

// resolveRepos turns what the user named into owner/name: a local folder (a
// repo, e.g. "trm-worker" in a parent folder) becomes its GitHub repo,
// owner/name stays as is, and nothing means the repo of the current folder.
func resolveRepos(names []string) ([]string, error) {
	if len(names) == 0 {
		repo, err := repoOfDir(".")
		if err != nil {
			return nil, errNoRepoHere(err)
		}
		return []string{repo}, nil
	}
	var out []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if cwd, err := os.Getwd(); err == nil && n == filepath.Base(cwd) {
			if repo, err := repoOfDir("."); err == nil {
				// The current folder named by its name (the model does this).
				out = append(out, repo)
				continue
			}
		}
		if st, err := os.Stat(n); err == nil && st.IsDir() {
			repo, err := repoOfDir(n)
			if err != nil {
				return nil, err
			}
			out = append(out, repo)
			continue
		}
		owner, name, ok := strings.Cut(n, "/")
		if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
			return nil, fmt.Errorf("%q is neither a repo folder here nor owner/name", n)
		}
		out = append(out, n)
	}
	return out, nil
}

// childRepos lists the GitHub repos in dir's sub-folders, for "all repos
// here" in a parent folder.
func childRepos(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), ".git")); err != nil {
			continue
		}
		if repo, err := repoOfDir(filepath.Join(dir, e.Name())); err == nil {
			out = append(out, e.Name()+" ("+repo+")")
		}
	}
	return out
}

// ── Tool pack ────────────────────────────────────────────────────────────────

type backgroundRunArgs struct {
	Repos        []string `json:"repos"`
	Prompt       string   `json:"prompt"`
	Agent        string   `json:"agent"`
	CoverageGoal float64  `json:"coverage_goal"`
	Model        string   `json:"model"`
}

// agentRunsPack is the background run tools for an interactive session.
func agentRunsPack() tools.Pack {
	return tools.Pack{
		Name:         "agent-runs",
		Instructions: agentRunsInstructions,
		Tools: []tools.PackTool{
			{
				Name: "background_agent_run",
				Description: "Start a background agent run on BlueFunda's servers: for each repo, clone it, do the task, " +
					"and open a pull request. Keeps running after this session. For long or unattended work only.",
				Parameters: json.RawMessage(`{"type":"object","properties":{
"repos":{"type":"array","items":{"type":"string"},"description":"owner/name or local repo folder names; empty = the current folder's repo"},
"prompt":{"type":"string","description":"the task; may be empty with agent docs-writer or a coverage_goal"},
"agent":{"type":"string","enum":["","docs-writer","test-writer"],"description":"docs-writer: README.md/AGENTS.md only; test-writer: tests only"},
"coverage_goal":{"type":"number","description":"Go test coverage goal in percent; the run goes in rounds until met"},
"model":{"type":"string","description":"model alias; empty = default"}}}`),
				PrimaryArg: "repos",
				AlwaysAsk:  true,
				Handler: func(_ context.Context, argsJSON string) (string, error) {
					if !backgroundAllowed.Load() {
						return "", errors.New("background runs start only when the user types /agent; do this task here, locally, with your normal tools")
					}
					var a backgroundRunArgs
					if err := json.Unmarshal([]byte(argsJSON), &a); err != nil {
						return "", fmt.Errorf("arguments: %w", err)
					}
					req, err := backgroundRequest(a.Repos, a.Agent, a.Prompt, a.CoverageGoal)
					if err != nil {
						return "", err
					}
					req.Model = a.Model
					return startBackgroundRun(req)
				},
			},
			{
				Name:        "background_agent_status",
				Description: "Show background agent runs: one run's progress per repo (round, coverage, pull request) by id, or the user's recent runs without an id. Also lists the repo folders under the current folder.",
				Parameters:  json.RawMessage(`{"type":"object","properties":{"id":{"type":"string","description":"run id; empty = list recent runs"}}}`),
				ReadOnly:    true,
				Handler: func(_ context.Context, argsJSON string) (string, error) {
					var a struct {
						ID string `json:"id"`
					}
					_ = json.Unmarshal([]byte(argsJSON), &a)
					return agentStatusText(a.ID)
				},
			},
			{
				Name:        "background_agent_cancel",
				Description: "Cancel a background agent run by id.",
				Parameters:  json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`),
				PrimaryArg:  "id",
				AlwaysAsk:   true,
				Handler: func(_ context.Context, argsJSON string) (string, error) {
					var a struct {
						ID string `json:"id"`
					}
					if err := json.Unmarshal([]byte(argsJSON), &a); err != nil || a.ID == "" {
						return "", errors.New("id is required")
					}
					return cancelBackgroundRun(a.ID)
				},
			},
		},
	}
}

// backgroundRequest builds a run from what the user or model gave: the
// agent and goal pick the standard prompt when none is given, and the repos
// come from folders when not named as owner/name.
func backgroundRequest(names []string, agent, prompt string, coverage float64) (*pb.StartAgentRunRequest, error) {
	if coverage > 0 && agent == "" {
		agent = "test-writer"
	}
	if strings.TrimSpace(prompt) == "" {
		switch {
		case agent == "docs-writer":
			prompt = docsPrompt
		case agent == "test-writer" || coverage > 0:
			prompt = coveragePrompt
		default:
			return nil, errors.New("say what the run should do (a prompt), or use docs / a coverage goal")
		}
	}
	repos, err := resolveRepos(names)
	if err != nil {
		return nil, err
	}
	return &pb.StartAgentRunRequest{Repos: repos, Prompt: prompt, AgentType: agent, CoverageGoal: coverage}, nil
}

func agentStatusText(id string) (string, error) {
	conn, _, err := bffConn()
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if id != "" {
		resp, err := getAgentRun(conn, id)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		printAgentRun(&b, resp)
		return b.String(), nil
	}
	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()
	resp, err := conn.Client.ListAgentRuns(ctx, &pb.ListAgentRunsRequest{Limit: 10})
	if err != nil {
		return "", agentRPCError("list runs", err)
	}
	var b strings.Builder
	if len(resp.GetRuns()) == 0 {
		b.WriteString("No background runs yet.\n")
	}
	for _, r := range resp.GetRuns() {
		fmt.Fprintf(&b, "%s  %s  %s  %s  %s\n", r.GetId(), r.GetStatus(), orDash(r.GetAgentType()), joinRepos(r.GetRepos()), when(r.GetStartedAt()))
	}
	if here, err := repoOfDir("."); err == nil {
		fmt.Fprintf(&b, "Current folder: %s\n", here)
	} else if kids := childRepos("."); len(kids) > 0 {
		fmt.Fprintf(&b, "Repo folders here: %s\n", strings.Join(kids, ", "))
	}
	return b.String(), nil
}

func cancelBackgroundRun(id string) (string, error) {
	conn, _, err := bffConn()
	if err != nil {
		return "", err
	}
	defer conn.Close()
	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()
	if _, err := conn.Client.CancelAgentRun(ctx, &pb.CancelAgentRunRequest{Id: id}); err != nil {
		return "", agentRPCError("cancel the run", err)
	}
	return "Cancelling " + id + ": runs stop and nothing more is pushed.", nil
}

// registerAgentRunsPack adds the background run tools to an interactive bai
// session. Never in headless runs: bai inside bai-runner must not start runs.
func registerAgentRunsPack() {
	if app.Current().Name != "bai" || codePrint || !isTerminal() || app.Getenv("TOKEN_COMMAND") != "" {
		return
	}
	_, _ = tools.RegisterPack(agentRunsPack())
}

// ── /agent ───────────────────────────────────────────────────────────────────

// agentRequestPrefix starts every /agent request; it is how the session
// knows a background run was asked for.
const agentRequestPrefix = "Background agent run request:"

// backgroundAllowed is set per message: true only while the model answers
// an /agent request.
var backgroundAllowed atomic.Bool

func allowBackgroundRuns(ok bool) { backgroundAllowed.Store(ok) }

func isAgentRequest(input string) bool {
	return strings.HasPrefix(strings.TrimSpace(input), agentRequestPrefix)
}

// agentSlashPrompt turns `/agent <anything>` into a request the model
// carries out with the background run tools: the user says what they want
// in plain words, the model works out repos, agent type and goal, and the
// approval prompt confirms before anything starts.
const agentSlashPrompt = agentRequestPrefix + ` $ARGUMENTS

Do this on BlueFunda's servers with the background_agent_* tools, not locally.
- Work out the repos: none named → this folder's repo; "all repos here" or
  names of sub-folders → list the folders (background_agent_status shows the
  repo folders here) and pass their names.
- README/AGENTS.md → agent docs-writer; tests or coverage → agent test-writer
  with coverage_goal; anything else → no agent, pass the request as the prompt.
- Status, list or cancel → background_agent_status / background_agent_cancel.
- Never invent a task: start only what the request asks for.
Before starting, say in one line what will run on which repos.`

// agentSlashCommand is /agent: background runs in plain words.
func agentSlashCommand() tui.SlashCommand {
	return tui.SlashCommand{
		Name:        "/agent",
		Description: "Run in the background on the server, one PR per repo: /agent update the docs in all repos here",
		Prompt:      agentSlashPrompt,
		// Without a request: show the runs and how to ask, start nothing.
		Run: func(string) (string, error) {
			runs, err := agentStatusText("")
			if err != nil {
				return agentSlashHelp, err
			}
			return runs + "\n" + agentSlashHelp, nil
		},
	}
}

const agentSlashHelp = `Ask in plain words, e.g.:
  /agent refresh README.md and AGENTS.md
  /agent raise unit-test coverage to 90%
  /agent update the docs in cai-gw and trm-bff   (from a folder of repos)
  /agent status · /agent cancel <id>`
