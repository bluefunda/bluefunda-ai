package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/session"
)

// Remote sessions, as in Claude Code: `bai --remote "task"` runs the task on
// the server (a background agent run) and pushes a branch, with no pull
// request; `bai teleport <id>` checks that branch out here and continues in
// a normal local session. `bai sessions --remote` lists them.

var (
	rootRemote   bool
	rootRemotePR bool
	teleportChat bool
)

var teleportCmd = &cobra.Command{
	Use:   "teleport <id>",
	Short: "Continue a remote run here: check out its branch and open a session on it",
	Long: `Brings a remote run (bai --remote) to this machine: fetches its branch, checks
it out in the current repo, and opens a normal bai session that starts from
what the run did. Run it inside a clone of the run's repo, with no
uncommitted changes. Nothing is pushed; commit and push when you choose.`,
	Example: `  bai --remote "Add tests for merge.go"   # runs on the server; close the laptop
  bai sessions --remote                   # see it finished
  bai teleport agent-batch-20261217-ab12  # branch checked out, session open`,
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE:         runTeleport,
}

// sessionsRemote: `bai sessions --remote` lists remote runs instead of the
// local chat and code sessions.
var sessionsRemote bool

func init() {
	rootCmd.Flags().BoolVar(&rootRemote, "remote", false, "Run the prompt on the server and push a branch (no pull request); continue with: bai teleport <id>")
	rootCmd.Flags().BoolVar(&rootRemotePR, "pr", false, "With --remote: also open a pull request when the run ends")
	teleportCmd.Flags().BoolVar(&teleportChat, "chat", true, "Open a bai session on the branch (--chat=false only checks it out)")
	sessionsCmd.Flags().BoolVar(&sessionsRemote, "remote", false, "List remote runs (bai --remote) instead of local sessions")
	rootCmd.AddCommand(teleportCmd)
}

// remoteRequest is the run `bai --remote` starts: the current folder's repo,
// the prompt, and no pull request unless --pr.
func remoteRequest(prompt, model string, openPR bool) (*pb.StartAgentRunRequest, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, errors.New(`say what the remote run should do: bai --remote "<task>"`)
	}
	start, err := backgroundRequest(nil, "", prompt, 0)
	if err != nil {
		return nil, err
	}
	start.Model, start.NoPullRequest = model, !openPR
	return start, nil
}

// runRemote starts `bai --remote "<task>"`.
func runRemote(args []string) error {
	start, err := remoteRequest(strings.Join(args, " "), rootModel, rootRemotePR)
	if err != nil {
		return err
	}
	conn, cfg, err := bffConn()
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()
	resp, err := conn.Client.StartAgentRun(ctx, start)
	if err != nil {
		return agentRPCError("start the remote run", err)
	}
	p := printer(cfg)
	p.Success(fmt.Sprintf("Started %s on %s, branch %s", resp.GetId(), strings.Join(start.GetRepos(), ", "), resp.GetBranch()))
	p.Info("It runs on the server; you can close this machine.")
	p.Info("Follow it: bai sessions --remote   ·   continue here when it ends: bai teleport " + resp.GetId())
	return nil
}

// teleportTarget is the run's work for the repo of the current folder: its
// branch and the repo's progress. It refuses a run still going, one not on
// this repo, and a repo with nothing pushed.
func teleportTarget(resp *pb.GetAgentRunResponse, here string) (branch string, repo *pb.AgentRepoRun, err error) {
	run := resp.GetRun()
	if run.GetStatus() == "running" {
		return "", nil, fmt.Errorf("%s is still running; teleport when it ends (bai agent status %s --watch)", run.GetId(), run.GetId())
	}
	branch = run.GetBranch()
	if branch == "" {
		return "", nil, fmt.Errorf("%s has no branch recorded (it was started before teleport existed); see bai agent status %s", run.GetId(), run.GetId())
	}
	onRun := false
	for _, r := range run.GetRepos() {
		onRun = onRun || r == here
	}
	if !onRun {
		return "", nil, fmt.Errorf("%s ran on %s, not on %s: run bai teleport inside a clone of it", run.GetId(), strings.Join(run.GetRepos(), ", "), here)
	}
	for _, r := range resp.GetRepos() {
		if r.GetRepo() == here {
			repo = r
		}
	}
	if repo != nil && repo.GetStatus() == "no_changes" {
		return "", nil, fmt.Errorf("the run changed nothing on %s, so there is nothing to continue", here)
	}
	return branch, repo, nil
}

// teleportPrompt opens the local session: what the run was asked, what it
// reported, and to look at the branch before going on.
func teleportPrompt(run *pb.AgentRunSummary, repo *pb.AgentRepoRun) string {
	var b strings.Builder
	fmt.Fprintf(&b, "I'm continuing remote run %s here, on branch %s (now checked out).\n", run.GetId(), run.GetBranch())
	if p := strings.TrimSpace(run.GetPrompt()); p != "" {
		fmt.Fprintf(&b, "Its task was: %s\n", p)
	}
	if repo != nil {
		if s := strings.TrimSpace(repo.GetSummary()); s != "" {
			fmt.Fprintf(&b, "It reported: %s\n", s)
		}
		if e := strings.TrimSpace(repo.GetError()); e != "" {
			fmt.Fprintf(&b, "It ended with an error: %s\n", rootError(e))
		}
	}
	b.WriteString("Look at what it changed (git log and git diff against the base branch, usually main), " +
		"tell me briefly what was done and what may be left, then wait for what I want next.")
	return b.String()
}

func runTeleport(_ *cobra.Command, args []string) error {
	here, err := repoOfDir(".")
	if err != nil {
		return errors.New("run bai teleport inside a clone of the run's repo")
	}
	conn, _, err := bffConn()
	if err != nil {
		return err
	}
	resp, err := getAgentRun(conn, args[0])
	conn.Close()
	if err != nil {
		return err
	}
	branch, repo, err := teleportTarget(resp, here)
	if err != nil {
		return err
	}
	if err := checkoutRunBranch(".", branch); err != nil {
		return err
	}
	fmt.Printf("✓ On %s with the work of %s. Nothing is pushed until you push.\n", branch, resp.GetRun().GetId())
	if !teleportChat {
		return nil
	}
	// The run's own conversation, when bai-runner saved it: resume it as a
	// local session, as Claude Code's teleport does. Otherwise start from the
	// run's task and summary.
	if msgs, err := loadRunTranscript(".", branch); err == nil && len(msgs) > 0 {
		id, err := saveTeleportSession(resp.GetRun().GetId(), msgs)
		if err == nil {
			fmt.Printf("✓ Resuming the run's conversation (%d messages).\n", len(msgs))
			rootResume = id
			return runDefault(rootCmd, []string{fmt.Sprintf(
				"I'm continuing this conversation here, on branch %s (now checked out). "+
					"Tell me briefly where things stand and what may be left, then wait for what I want next.", branch)})
		}
	}
	rootNew = true
	return runDefault(rootCmd, []string{teleportPrompt(resp.GetRun(), repo)})
}

// loadRunTranscript fetches the conversation bai-runner saved for branch
// (session.RemoteRef: round-1.jsonl, round-2.jsonl, …) and returns its
// rounds in order, as one conversation.
func loadRunTranscript(dir, branch string) ([]session.Message, error) {
	ref := session.RemoteRef(branch)
	g := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		return string(out), err
	}
	if out, err := g("fetch", "-q", "origin", "+"+ref+":"+ref); err != nil {
		return nil, fmt.Errorf("no saved conversation: %s", strings.TrimSpace(out))
	}
	names, err := g("ls-tree", "--name-only", ref)
	if err != nil {
		return nil, fmt.Errorf("list %s: %s", ref, strings.TrimSpace(names))
	}
	rounds := map[int]string{}
	for _, name := range strings.Fields(names) {
		var n int
		if _, err := fmt.Sscanf(name, "round-%d.jsonl", &n); err == nil && n > 0 {
			rounds[n] = name
		}
	}
	var msgs []session.Message
	for n := 1; n <= len(rounds); n++ {
		name, ok := rounds[n]
		if !ok {
			break
		}
		body, err := g("show", ref+":"+name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %s", name, strings.TrimSpace(body))
		}
		for _, line := range strings.Split(body, "\n") {
			var m session.Message
			if json.Unmarshal([]byte(line), &m) == nil && m.Role != "" {
				msgs = append(msgs, m)
			}
		}
	}
	return msgs, nil
}

// resumeMessages turns a run's transcript into a session a local bai can
// resume: the user's and assistant's words, with each assistant turn's tool
// calls named in it. Tool results and system context are left out: the new
// session builds its own context, and the files are on the branch.
func resumeMessages(msgs []session.Message) []session.Message {
	var out []session.Message
	for _, m := range msgs {
		switch m.Role {
		case "user":
			if strings.TrimSpace(m.Content) != "" {
				out = append(out, session.Message{Role: "user", Content: m.Content})
			}
		case "assistant":
			content := strings.TrimSpace(m.Content)
			if len(m.ToolCalls) > 0 {
				names := make([]string, 0, len(m.ToolCalls))
				for _, c := range m.ToolCalls {
					names = append(names, c.Function.Name)
				}
				used := "[used: " + strings.Join(names, ", ") + "]"
				content = strings.TrimSpace(content + "\n" + used)
			}
			if content != "" {
				out = append(out, session.Message{Role: "assistant", Content: content})
			}
		}
	}
	return out
}

// saveTeleportSession stores the run's conversation as a local session of
// this folder, for --resume, and returns its ID.
func saveTeleportSession(runID string, msgs []session.Message) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	id := "teleport-" + runID
	path, err := session.Path(cwd, id)
	if err != nil {
		return "", err
	}
	return id, session.Save(path, resumeMessages(msgs))
}

// checkoutRunBranch fetches branch from origin and switches to it in dir,
// fast-forwarding a local copy left from an earlier teleport. It refuses a
// working tree with uncommitted changes, so nothing of the person's is moved.
func checkoutRunBranch(dir, branch string) error {
	g := func(args ...string) (string, error) {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := g("status", "--porcelain"); err != nil {
		return fmt.Errorf("git status: %s", out)
	} else if out != "" {
		return errors.New("this repo has uncommitted changes: commit or stash them first, then teleport")
	}
	if out, err := g("fetch", "origin", "refs/heads/"+branch+":refs/remotes/origin/"+branch); err != nil {
		return fmt.Errorf("fetch %s from origin: %s", branch, out)
	}
	if _, err := g("rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		if out, err := g("switch", branch); err != nil {
			return fmt.Errorf("switch to %s: %s", branch, out)
		}
		if out, err := g("merge", "--ff-only", "origin/"+branch); err != nil {
			return fmt.Errorf("%s here has commits the run's branch doesn't; fast-forward failed: %s", branch, out)
		}
		return nil
	}
	if out, err := g("switch", "-c", branch, "--track", "origin/"+branch); err != nil {
		return fmt.Errorf("check out %s: %s", branch, out)
	}
	return nil
}
