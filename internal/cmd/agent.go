package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
)

// Background agent runs: the work happens on the server (an agents node,
// orchestrated by Temporal), so the laptop can sleep. Each repo gets a
// pull request; merging stays with a person.

var (
	agentRepos     []string
	agentType      string
	agentModel     string
	agentBase      string
	agentBranch    string
	agentAllowed   []string
	agentCheck     string
	agentTitle     string
	agentBody      string
	agentTimeout   int
	agentCoverage  float64
	agentMaxRounds int
	agentWait      bool
	agentNoPR      bool
	agentLimit     int
	agentDocs      bool
)

// agentPollEvery is how often --wait and --watch ask for progress.
var agentPollEvery = 20 * time.Second

var agentCmd = &cobra.Command{
	Use:   "agent [prompt]",
	Short: "Run agents in the background on the server: one pull request per repo",
	Long: `Background agent runs work on the server, not on this machine: start one and
close the laptop. Each repo gets a branch and a pull request for you to review
and merge. Runs act for you: you need your GitHub account connected in the CAI
app, and write access to each repo.

bai agent "<task>" is short for bai agent run "<task>" and takes the same flags.`,
	Example: `  bai agent "fix the flaky test"            # same as: bai agent run "fix the flaky test"
  bai agent --no-pr "try a fix"             # a branch only
  bai agent list                            # your runs
  bai agent status <id> --watch             # follow one`,
	Args:         cobra.ArbitraryArgs,
	SilenceUsage: true,
	RunE:         runAgentShortcut,
}

// runAgentShortcut makes `bai agent "<task>"` start a run like `bai agent run "<task>"`.
// With no task and no run flag it shows the help, and a mistyped subcommand
// (`bai agent lst`) gets a suggestion instead of starting a run named "lst".
func runAgentShortcut(cmd *cobra.Command, args []string) error {
	if len(args) == 0 && !agentRunFlagSet() {
		return cmd.Help()
	}
	if err := mistypedCommand(cmd, args); err != nil {
		return err
	}
	return runAgentRun(cmd, args)
}

// agentRunFlagSet reports whether any of `bai agent run`'s flags was given (they are shared
// with `bai agent`), so `bai agent --docs` starts a run though it has no prompt.
func agentRunFlagSet() bool {
	set := false
	agentRunCmd.Flags().Visit(func(*pflag.Flag) { set = true })
	return set
}

var agentRunCmd = &cobra.Command{
	Use:   "run [prompt]",
	Short: "Start a background agent run on one or more repos",
	Long: `Start a background agent run: one pull request per repo.

Without --repo it runs on the repo of the current folder. --repo takes
owner/name or a repo folder under the current folder. --docs and --coverage
need no prompt: they use the docs-writer and test-writer standard tasks.`,
	Example: `  cd ~/src/trm-worker
  bai agent run --docs                     # README.md and AGENTS.md
  bai agent run --coverage 90              # tests in rounds until 90%

  cd ~/src                                 # a folder with several repos
  bai agent run --docs --repo cai-gw --repo odata-mcp

  bai agent run --repo bluefunda/cai-gw "Rename the env var FOO to BAR everywhere"
  bai agent run --no-pr "Try a fix for the flaky test"   # a branch only; bai teleport <id> to continue`,
	Args: cobra.ArbitraryArgs,
	RunE: runAgentRun,
}

var agentListCmd = &cobra.Command{
	Use:   "list",
	Short: "List your background agent runs",
	Args:  cobra.NoArgs,
	RunE:  runAgentList,
}

var agentStatusCmd = &cobra.Command{
	Use:   "status <id>",
	Short: "Show a run's progress per repo: round, coverage, pull request",
	Args:  cobra.ExactArgs(1),
	RunE:  runAgentStatus,
}

var agentCancelCmd = &cobra.Command{
	Use:   "cancel <id>",
	Short: "Cancel a background agent run",
	Args:  cobra.ExactArgs(1),
	RunE:  runAgentCancel,
}

func init() {
	f := agentRunCmd.Flags()
	f.StringArrayVar(&agentRepos, "repo", nil, "owner/name or a repo folder here (repeat; default: this folder's repo)")
	f.BoolVar(&agentDocs, "docs", false, "update README.md and AGENTS.md (docs-writer, standard task)")
	f.StringVar(&agentType, "agent", "", "agent type: docs-writer, test-writer, or empty for the default agent")
	f.StringVar(&agentModel, "model", "", "model alias")
	f.StringVar(&agentBase, "base", "", "branch to start from and target (default main)")
	f.StringVar(&agentBranch, "branch", "", "branch to push, must start with bai/ (default bai/<agent>-<id>)")
	f.StringArrayVar(&agentAllowed, "allow", nil, "path glob the run may change (repeat; default: the agent type's)")
	f.StringVar(&agentCheck, "check", "", `command that must pass before pushing, e.g. "go test ./..."`)
	f.StringVar(&agentTitle, "title", "", "pull request title")
	f.StringVar(&agentBody, "body", "", "note at the top of the pull request")
	f.IntVar(&agentTimeout, "timeout", 0, "minutes per round (default 45, max 180)")
	f.Float64Var(&agentCoverage, "coverage", 0, "Go test coverage goal in percent; the run goes in rounds until it is met")
	f.IntVar(&agentMaxRounds, "max-rounds", 0, "most rounds per repo (default 3, or 8 with --coverage)")
	f.BoolVar(&agentWait, "wait", false, "wait and show progress until the run ends")
	f.BoolVar(&agentNoPR, "no-pr", false, "push each repo's branch and stop there, no pull request (continue it with bai teleport <id>)")

	agentListCmd.Flags().IntVar(&agentLimit, "limit", 20, "most runs to show")
	agentStatusCmd.Flags().BoolVarP(&agentWait, "watch", "w", false, "keep showing progress until the run ends")

	// `bai agent "<task>"` takes the same flags as `bai agent run`: the same flag objects, so
	// a flag given either way sets the same variable.
	agentCmd.Flags().AddFlagSet(agentRunCmd.Flags())

	agentCmd.AddCommand(agentRunCmd, agentListCmd, agentStatusCmd, agentCancelCmd)
	// Errors here are messages for the user, not misuse: no usage dump.
	for _, c := range agentCmd.Commands() {
		c.SilenceUsage = true
	}
}

func runAgentRun(cmd *cobra.Command, args []string) error {
	agent := agentType
	if agentDocs {
		if agent != "" && agent != "docs-writer" {
			return fmt.Errorf("--docs uses the docs-writer agent, not %s", agent)
		}
		agent = "docs-writer"
	}
	start, err := backgroundRequest(agentRepos, agent, strings.Join(args, " "), agentCoverage)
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
	start.Model, start.Base, start.Branch, start.Allowed, start.Check = agentModel, agentBase, agentBranch, agentAllowed, agentCheck
	start.Title, start.Body, start.TimeoutMinutes, start.MaxRounds = agentTitle, agentBody, int32(agentTimeout), int32(agentMaxRounds)
	start.NoPullRequest = agentNoPR
	resp, err := conn.Client.StartAgentRun(ctx, start)
	if err != nil {
		return agentRPCError("start the run", err)
	}

	p := printer(cfg)
	if p.Format == ui.FormatJSON && !agentWait {
		p.ProtoJSON(resp)
		return nil
	}
	p.Success(fmt.Sprintf("Started %s on %s, branch %s", resp.GetId(), strings.Join(start.GetRepos(), ", "), resp.GetBranch()))
	if !agentWait {
		p.Info("It runs on the server; you can close this machine. Follow it with: bai agent status " + resp.GetId())
		return nil
	}
	return watchAgentRun(cmd.Context(), conn, p, resp.GetId())
}

func runAgentList(cmd *cobra.Command, _ []string) error {
	conn, cfg, err := bffConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()
	resp, err := conn.Client.ListAgentRuns(ctx, &pb.ListAgentRunsRequest{Limit: int32(agentLimit)})
	if err != nil {
		return agentRPCError("list runs", err)
	}
	p := printer(cfg)
	if p.Format == ui.FormatJSON {
		p.ProtoJSON(resp)
		return nil
	}
	if len(resp.GetRuns()) == 0 {
		p.Info("No background agent runs yet. Start one with: bai agent run --repo owner/name \"<prompt>\"")
		return nil
	}
	rows := make([][]string, 0, len(resp.GetRuns()))
	for _, r := range resp.GetRuns() {
		rows = append(rows, []string{r.GetId(), r.GetStatus(), orDash(r.GetAgentType()),
			joinRepos(r.GetRepos()), when(r.GetStartedAt())})
	}
	p.Table([]string{"ID", "STATUS", "AGENT", "REPOS", "STARTED"}, rows)
	return nil
}

func runAgentStatus(cmd *cobra.Command, args []string) error {
	conn, cfg, err := bffConn()
	if err != nil {
		return err
	}
	defer conn.Close()
	p := printer(cfg)
	if agentWait {
		return watchAgentRun(cmd.Context(), conn, p, args[0])
	}
	resp, err := getAgentRun(conn, args[0])
	if err != nil {
		return err
	}
	if p.Format == ui.FormatJSON {
		p.ProtoJSON(resp)
		return nil
	}
	printAgentRun(p.Out, resp)
	return nil
}

func runAgentCancel(cmd *cobra.Command, args []string) error {
	conn, cfg, err := bffConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()
	if _, err := conn.Client.CancelAgentRun(ctx, &pb.CancelAgentRunRequest{Id: args[0]}); err != nil {
		return agentRPCError("cancel the run", err)
	}
	printer(cfg).Success("Cancelling " + args[0] + ": runs stop and nothing more is pushed.")
	return nil
}

func getAgentRun(conn *caigrpc.Conn, id string) (*pb.GetAgentRunResponse, error) {
	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()
	resp, err := conn.Client.GetAgentRun(ctx, &pb.GetAgentRunRequest{Id: id})
	if err != nil {
		return nil, agentRPCError("read the run", err)
	}
	return resp, nil
}

// watchAgentRun prints the run whenever it changes, until it ends.
func watchAgentRun(ctx context.Context, conn *caigrpc.Conn, p *ui.Printer, id string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	last := ""
	for {
		resp, err := getAgentRun(conn, id)
		if err != nil {
			return err
		}
		var b strings.Builder
		printAgentRun(&b, resp)
		if out := b.String(); out != last {
			_, _ = io.WriteString(p.Out, out+"\n")
			last = out
		}
		if resp.GetRun().GetStatus() != "running" {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(agentPollEvery):
		}
	}
}

// printAgentRun writes a run and one line per repo.
func printAgentRun(w io.Writer, r *pb.GetAgentRunResponse) {
	run := r.GetRun()
	fmt.Fprintf(w, "%s  %s  %s\n", run.GetId(), run.GetStatus(), orDash(run.GetAgentType()))
	if run.GetPrompt() != "" {
		fmt.Fprintf(w, "  %s\n", run.GetPrompt())
	}
	pushed := false
	for _, repo := range r.GetRepos() {
		fmt.Fprintf(w, "  %s\n", agentRepoLine(repo))
		pushed = pushed || repo.GetStatus() == "pushed"
	}
	if pushed && run.GetStatus() != "running" {
		fmt.Fprintf(w, "  Branch %s is pushed. Continue here: bai teleport %s\n", run.GetBranch(), run.GetId())
	}
	if run.GetStatus() == "running" && len(r.GetRepos()) == 0 {
		fmt.Fprintln(w, "  starting…")
	}
}

// agentRepoLine is one repo: status, round, coverage, then the PR or why not.
func agentRepoLine(r *pb.AgentRepoRun) string {
	parts := []string{r.GetRepo(), r.GetStatus()}
	if r.GetRound() > 0 {
		round := fmt.Sprintf("round %d", r.GetRound())
		if r.GetMaxRounds() > 0 {
			round += fmt.Sprintf("/%d", r.GetMaxRounds())
		}
		parts = append(parts, round)
	}
	if c := r.GetCoverage(); c > 0 {
		cov := fmt.Sprintf("coverage %.1f%%", c)
		if b := r.GetCoverageBefore(); b > 0 && b != c {
			cov = fmt.Sprintf("coverage %.1f%% → %.1f%%", b, c)
		}
		parts = append(parts, cov)
	}
	switch {
	case r.GetUrl() != "":
		parts = append(parts, r.GetUrl())
	case r.GetError() != "":
		parts = append(parts, "error: "+clipLine(rootError(r.GetError()), 200))
	case r.GetSummary() != "":
		parts = append(parts, clipLine(r.GetSummary(), 120))
	}
	return strings.Join(parts, "  ")
}

// agentRPCError turns a server error into something the user can act on.
func agentRPCError(op string, err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return fmt.Errorf("%s: %w", op, err)
	}
	switch st.Code() {
	case codes.Unavailable:
		if strings.Contains(st.Message(), "not enabled") {
			return errors.New("background agent runs are not enabled on this server")
		}
	case codes.Unimplemented:
		return errors.New("this server does not support background agent runs yet")
	case codes.Unauthenticated:
		return errors.New("not signed in or the session expired — run `bai login`")
	case codes.FailedPrecondition:
		if strings.Contains(st.Message(), "GitHub") {
			return errors.New(st.Message() + ", or run: bai github connect")
		}
		return errors.New(st.Message())
	case codes.InvalidArgument, codes.NotFound:
		return errors.New(st.Message())
	}
	return fmt.Errorf("%s: %s", op, st.Message())
}

// rootError drops Temporal's wrappers from a run error ("child workflow
// execution error (…): activity error (…): <reason> (type: …)") and keeps
// the reason.
func rootError(s string) string {
	for _, wrapper := range []string{"child workflow execution error", "activity error"} {
		for strings.HasPrefix(s, wrapper) {
			_, rest, ok := strings.Cut(s, "): ")
			if !ok {
				return s
			}
			s = rest
		}
	}
	if i := strings.Index(s, " (type: "); i > 0 {
		s = s[:i]
	}
	return s
}

func joinRepos(repos []string) string {
	if len(repos) <= 3 {
		return strings.Join(repos, ", ")
	}
	return fmt.Sprintf("%s +%d more", strings.Join(repos[:2], ", "), len(repos)-2)
}

func when(unix int64) string {
	if unix == 0 {
		return "-"
	}
	return time.Unix(unix, 0).Local().Format("Jan 2 15:04")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func clipLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
