package runner

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"github.com/bluefunda/bluefunda-ai/internal/tools"
)

const (
	// heartbeatEvery is how often RunAgent reports progress; trm-worker's
	// heartbeat timeout (2m) must be well above it.
	heartbeatEvery = 20 * time.Second
	// agentMaxTurns bounds the agent's loop.
	agentMaxTurns = 60
	// checkTimeout bounds the Check command.
	checkTimeout = 20 * time.Minute
	// pausedNotice starts bai's message when it stops at --max-turns.
	pausedNotice = "⚠  Paused after"
	// maxSummary caps the agent summary returned (it goes into the PR).
	maxSummary  = 4000
	commitName  = "bai-runner"
	commitEmail = "bai-runner@users.noreply.github.com"
)

// Runner runs agents. Register its RunAgent method as ActivityName.
type Runner struct {
	// WorkDir holds one temporary directory per run, removed afterwards.
	WorkDir string
	// Bai is the bai binary.
	Bai string
	// GitHubURL is where repos are cloned from (https://github.com; a local
	// directory in tests).
	GitHubURL string
	// Env is bai's environment: PATH, HOME and bai's own settings (BAI_BFF,
	// BAI_DOMAIN...). Never the GitHub token, and never a long-lived secret:
	// whatever the agent runs can read it.
	Env []string
	// Token returns a fresh BlueFunda access token for bai. Each run keeps it
	// in a file that bai reads through BAI_TOKEN_COMMAND, refreshed while the
	// run lasts, so the service user's credentials never reach bai.
	Token func(ctx context.Context) (string, error)
	// Coverage measures Go test coverage in percent (-1: unknown). Nil:
	// go test -coverprofile. Tests replace it.
	Coverage func(ctx context.Context, repo string) float64
	// TokenRefresh is how often a run's token file is refreshed.
	TokenRefresh time.Duration
	// SessionDir is where bai saved its session for a run in repo (nil:
	// under Env's HOME, as bai does). Tests replace it.
	SessionDir func(repo string) string
}

// RunAgent clones in.Repo at in.Base, creates in.Branch, runs bai on
// in.Prompt, checks the changes against in.Allowed and in.Check, commits and
// pushes in.Branch. It never force-pushes and pushes nothing else.
func (r *Runner) RunAgent(ctx context.Context, in Input) (Result, error) {
	if err := validate(in); err != nil {
		return Result{}, err
	}
	dir, err := os.MkdirTemp(r.WorkDir, "run-*")
	if err != nil {
		return Result{}, fmt.Errorf("workspace: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	repo := filepath.Join(dir, "repo")
	g := git{token: in.Token}

	heartbeat(ctx, "cloning "+in.Repo)
	url := strings.TrimRight(r.GitHubURL, "/") + "/" + in.Repo + ".git"
	if in.Continue {
		// A later round: the branch holds the earlier rounds; add to it.
		if out, err := g.run(ctx, dir, "clone", "--depth", "50", "--branch", in.Branch, "--single-branch", url, repo); err != nil {
			return Result{}, fail(ErrCloneFailed, "clone "+in.Repo+"@"+in.Branch+" to continue", err, out)
		}
	} else {
		if out, err := g.run(ctx, dir, "clone", "--depth", "50", "--branch", in.Base, "--single-branch", url, repo); err != nil {
			return Result{}, fail(ErrCloneFailed, "clone "+in.Repo+"@"+in.Base, err, out)
		}
		if out, err := g.run(ctx, repo, "checkout", "-b", in.Branch); err != nil {
			return Result{}, fail(ErrCloneFailed, "create branch "+in.Branch, err, out)
		}
	}

	// From here on bai, the check and coverage run with r.Env plus what
	// private Go modules need (no secrets).
	r = r.forRepo(ctx, repo, in)

	var res Result
	if in.MeasureCoverage {
		heartbeat(ctx, "measuring coverage")
		res.CoverageBefore = r.measureCoverage(ctx, dir, repo)
		res.Coverage = res.CoverageBefore
	}

	summary, outOfTurns, err := r.runBai(ctx, dir, repo, in)
	if err != nil {
		return Result{}, err
	}
	res.Summary, res.Partial = summary, outOfTurns

	changed, err := g.changed(ctx, repo)
	if err != nil {
		return Result{}, err
	}
	if len(changed) == 0 && strings.TrimSpace(summary) == "" && !outOfTurns {
		// No changes and no reply: the agent stopped without finishing
		// (seen with weak models), which is not "nothing to change".
		return Result{}, temporal.NewNonRetryableApplicationError(
			"the agent stopped without changing anything or saying why; try a stronger model", ErrAgentFailed, nil)
	}
	if len(changed) == 0 {
		return res, nil
	}
	if dropped, err := g.dropStray(ctx, repo, changed, in.Allowed); err != nil {
		return Result{}, err
	} else if len(dropped) > 0 {
		// Scratch files the agent left (coverage profiles, test binaries)
		// are not its work: drop them rather than fail the run over them.
		if activity.IsActivity(ctx) {
			activity.GetLogger(ctx).Info("dropped new files outside the allowed paths", "repo", in.Repo, "files", dropped)
		}
		if changed, err = g.changed(ctx, repo); err != nil {
			return Result{}, err
		}
		if len(changed) == 0 {
			return res, nil
		}
	}
	if bad := outside(changed, in.Allowed); len(bad) > 0 {
		return Result{}, temporal.NewNonRetryableApplicationError(
			fmt.Sprintf("the agent changed %s, outside the allowed paths %v; nothing was pushed", strings.Join(bad, ", "), in.Allowed),
			ErrDisallowedChange, nil)
	}
	if in.Check != "" {
		heartbeat(ctx, "checking: "+in.Check)
		if out, err := r.check(ctx, repo, in.Check); err != nil {
			return Result{}, fail(ErrCheckFailed, "check "+in.Check, err, out)
		}
	}

	heartbeat(ctx, "pushing "+in.Branch)
	if out, err := g.run(ctx, repo, "add", "-A"); err != nil {
		return Result{}, fail(ErrPushFailed, "stage changes", err, out)
	}
	if out, err := g.run(ctx, repo, "-c", "user.name="+commitName, "-c", "user.email="+commitEmail,
		"commit", "-q", "-m", in.CommitMessage); err != nil {
		return Result{}, fail(ErrPushFailed, "commit", err, out)
	}
	if in.MeasureCoverage {
		heartbeat(ctx, "measuring coverage")
		res.Coverage = r.measureCoverage(ctx, dir, repo)
	}
	if out, err := g.run(ctx, repo, "push", "origin", "HEAD:refs/heads/"+in.Branch); err != nil {
		return Result{}, fail(ErrPushFailed, "push "+in.Branch+" (it may already exist)", err, out)
	}
	res.Pushed, res.Changed = true, changed
	// The conversation, for bai teleport. Best effort: the branch is pushed
	// either way, and teleport falls back to the run's summary.
	heartbeat(ctx, "saving the conversation")
	if err := r.saveTranscript(ctx, g, dir, repo, in.Branch); err != nil && activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Warn("transcript not saved", "repo", in.Repo, "branch", in.Branch, "error", err)
	}
	return res, nil
}

// forRepo returns a copy of r for one run. In a Go repo it downloads the
// modules first with in.ReadToken, so private ones (github.com/<owner>/…) are
// in the module cache before the agent starts, and marks them private so the
// agent, the check and coverage use the cache instead of the public proxy
// and checksum database. The read token goes only to this download, through
// the environment of the git it runs, never to the agent or onto disk.
func (r *Runner) forRepo(ctx context.Context, repo string, in Input) *Runner {
	rr := *r
	if _, err := os.Stat(filepath.Join(repo, "go.mod")); err != nil {
		return &rr
	}
	owner, _, _ := strings.Cut(in.Repo, "/")
	private := "github.com/" + owner + "/*"
	rr.Env = append(append([]string(nil), r.Env...), "GOPRIVATE="+private, "GONOSUMDB="+private)
	if in.ReadToken == "" {
		return &rr
	}
	heartbeat(ctx, "downloading Go modules")
	dctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	cmd := exec.CommandContext(dctx, "go", "mod", "download")
	cmd.Dir = repo
	cmd.Env = append(append([]string(nil), rr.Env...),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=url.https://x-access-token:"+in.ReadToken+"@github.com/"+owner+"/.insteadOf",
		"GIT_CONFIG_VALUE_0=https://github.com/"+owner+"/",
	)
	if out, err := cmd.CombinedOutput(); err != nil && activity.IsActivity(ctx) {
		// Not fatal: the check reports what is missing.
		activity.GetLogger(ctx).Warn("go mod download failed", "repo", in.Repo, "error", err,
			"output", tail(strings.ReplaceAll(string(out), in.ReadToken, "***"), 800))
	}
	return &rr
}

// measureCoverage is the Go test coverage of repo in percent of
// statements, or -1 when it cannot be measured. dir (outside the clone)
// holds the profile.
func (r *Runner) measureCoverage(ctx context.Context, dir, repo string) float64 {
	if r.Coverage != nil {
		return r.Coverage(ctx, repo)
	}
	return goCoverage(ctx, r.Env, repo, filepath.Join(dir, "cover.out"))
}

// goCoverage runs go test -coverprofile ./... in repo and returns the total
// from go tool cover -func. Failing tests still leave the profile of the
// packages that ran, so it is measured anyway; no profile gives -1.
func goCoverage(ctx context.Context, env []string, repo, profile string) float64 {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	_ = os.Remove(profile)
	test := exec.CommandContext(ctx, "go", "test", "-count=1", "-coverprofile="+profile, "./...")
	test.Dir, test.Env = repo, env
	_ = test.Run()
	if _, err := os.Stat(profile); err != nil {
		return -1
	}
	report := exec.CommandContext(ctx, "go", "tool", "cover", "-func="+profile)
	report.Dir, report.Env = repo, env
	out, err := report.Output()
	if err != nil {
		return -1
	}
	return coverTotal(string(out))
}

// coverTotal parses the "total:" line of go tool cover -func, or -1.
func coverTotal(report string) float64 {
	for _, line := range strings.Split(report, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 && f[0] == "total:" {
			if v, err := strconv.ParseFloat(strings.TrimSuffix(f[len(f)-1], "%"), 64); err == nil {
				return v
			}
		}
	}
	return -1
}

func validate(in Input) error {
	owner, name, ok := strings.Cut(in.Repo, "/")
	switch {
	case !ok || owner == "" || name == "" || strings.Contains(name, "/") || strings.Contains(in.Repo, ".."):
		return invalid("repo %q must be owner/name", in.Repo)
	case !strings.HasPrefix(in.Branch, BranchPrefix) || len(in.Branch) == len(BranchPrefix):
		return invalid("branch %q must start with %s", in.Branch, BranchPrefix)
	case in.Base == "" || in.Base == in.Branch:
		return invalid("base %q must be set and differ from the branch", in.Base)
	case strings.TrimSpace(in.Prompt) == "" || strings.TrimSpace(in.CommitMessage) == "":
		return invalid("prompt and commit message are required")
	case in.Token == "":
		return invalid("no repo token")
	}
	return nil
}

func invalid(format string, a ...any) error {
	return temporal.NewNonRetryableApplicationError(fmt.Sprintf(format, a...), ErrInvalidInput, nil)
}

// fail is a non-retryable error carrying the tail of a command's output.
func fail(typ, op string, err error, out string) error {
	msg := op + ": " + err.Error()
	if t := tail(out, 800); t != "" {
		msg += ": " + t
	}
	return temporal.NewNonRetryableApplicationError(msg, typ, err)
}

// runBai runs the agent in repo and returns its final text. dir (outside the
// clone) holds the token file bai reads its BlueFunda token from.
func (r *Runner) runBai(ctx context.Context, dir, repo string, in Input) (summary string, outOfTurns bool, err error) {
	args, err := tools.AgentCommandArgs(in.AgentType, in.Model, in.Prompt, agentMaxTurns)
	if err != nil {
		return "", false, temporal.NewNonRetryableApplicationError(err.Error(), ErrInvalidInput, err)
	}
	tokenFile := filepath.Join(dir, "bai-token")
	stopTokens, err := r.keepToken(ctx, tokenFile)
	if err != nil {
		return "", false, fail(ErrAgentFailed, "get a BlueFunda token", err, "")
	}
	defer stopTokens()

	cmd := exec.CommandContext(ctx, r.Bai, args...)
	cmd.Dir = repo
	cmd.Env = append(append([]string(nil), r.Env...), "BAI_TOKEN_COMMAND=cat "+tokenFile)
	if activity.IsActivity(ctx) {
		// The run workflow this round belongs to: bai sends it with every call
		// (x-bf-agent-run), and cai-bff charges the calls to the run's starter.
		cmd.Env = append(cmd.Env, "BAI_AGENT_RUN="+activity.GetInfo(ctx).WorkflowExecution.ID)
	}
	stderr := &capBuffer{max: 4096}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", false, err
	}
	heartbeat(ctx, "running bai")
	if err := cmd.Start(); err != nil {
		return "", false, fail(ErrAgentFailed, "start bai", err, "")
	}

	var (
		mu       sync.Mutex
		calls    int
		last     string
		text     []string
		agentErr string
		events   int
		denied   int
		stop     string
		// other is what bai printed that is not stream-json, e.g. "Not
		// signed in": the only clue when it gives up before the agent starts.
		other = &capBuffer{max: 2048}
	)
	done := make(chan struct{})
	go func() { // heartbeat while the agent works
		t := time.NewTicker(heartbeatEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				mu.Lock()
				msg := fmt.Sprintf("bai: %d tool calls · %s", calls, last)
				mu.Unlock()
				heartbeat(ctx, msg)
			}
		}
	}()
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 4<<20), 4<<20)
	for sc.Scan() {
		var ev struct {
			Type  string `json:"type"`
			Text  string `json:"text"`
			Name  string `json:"name"`
			Error string `json:"error"`
			Stop  string `json:"stop_reason"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			_, _ = other.Write(append(sc.Bytes(), '\n'))
			continue
		}
		mu.Lock()
		events++
		switch ev.Type {
		case "text":
			text = append(text, ev.Text)
		case "tool_use":
			calls++
			last = ev.Name
			// The summary is the agent's final reply, not its thinking
			// aloud between tool calls.
			text = text[:0]
		case "permission_denied":
			denied++
		case "result":
			stop = ev.Stop
		case "error":
			agentErr = ev.Error
		}
		mu.Unlock()
	}
	scanErr := sc.Err()
	if scanErr != nil {
		// Keep draining so bai is not blocked writing and Wait returns.
		_, _ = io.Copy(io.Discard, stdout)
	}
	waitErr := cmd.Wait()
	close(done)

	summary = tail(strings.TrimSpace(strings.Join(text, "")), maxSummary)
	// One line per run: without it a run that changed nothing says nothing
	// about why (denied tools, an early stop, bai's own complaints).
	if activity.IsActivity(ctx) {
		activity.GetLogger(ctx).Info("bai finished", "repo", in.Repo, "branch", in.Branch,
			"events", events, "toolCalls", calls, "denied", denied, "textChars", len(summary),
			"stopReason", stop, "exitErr", fmt.Sprint(waitErr), "agentErr", agentErr,
			"other", tail(strings.TrimSpace(other.String()), 500), "stderr", tail(strings.TrimSpace(stderr.String()), 500))
	}
	if scanErr != nil {
		return "", false, fail(ErrAgentFailed, "read bai output", scanErr, "")
	}
	// Out of turns, the work is half done: fail rather than push it, unless
	// the workflow goes on in rounds (PushPartial) and the next round
	// continues from here.
	if stop == "max_turns" {
		if !in.PushPartial {
			return "", false, temporal.NewNonRetryableApplicationError(
				fmt.Sprintf("bai stopped at its turn limit after %d tool calls, before finishing", calls), ErrAgentFailed, nil)
		}
		if i := strings.Index(summary, pausedNotice); i >= 0 {
			summary = strings.TrimSpace(summary[:i]) // bai's notice is for people, not the PR
		}
		return summary, true, nil
	}
	if ctx.Err() != nil {
		return "", false, ctx.Err() // timed out or cancelled: Temporal reports it
	}
	if agentErr != "" && summary == "" {
		return "", false, temporal.NewNonRetryableApplicationError("bai: "+agentErr, ErrAgentFailed, nil)
	}
	if waitErr != nil && summary == "" {
		return "", false, fail(ErrAgentFailed, "bai", waitErr, stderr.String())
	}
	// bai can exit 0 without running the agent at all (not signed in, a bad
	// flag): no stream-json means no agent ran, which is not "no changes".
	if events == 0 {
		return "", false, fail(ErrAgentFailed, "bai", errors.New("the agent did not run"),
			strings.TrimSpace(other.String()+"\n"+stderr.String()))
	}
	return summary, false, nil
}

// keepToken writes a fresh token to file now and every TokenRefresh until
// the returned stop is called.
func (r *Runner) keepToken(ctx context.Context, file string) (stop func(), err error) {
	write := func() error {
		tok, err := r.Token(ctx)
		if err != nil {
			return err
		}
		tmp := file + ".tmp"
		if err := os.WriteFile(tmp, []byte(tok), 0o600); err != nil {
			return err
		}
		return os.Rename(tmp, file)
	}
	if err := write(); err != nil {
		return nil, err
	}
	every := r.TokenRefresh
	if every <= 0 {
		every = time.Minute
	}
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				if err := write(); err != nil {
					activity.GetLogger(ctx).Warn("token refresh failed; bai keeps the last one", "error", err)
				}
			}
		}
	}()
	return func() { close(done) }, nil
}

func (r *Runner) check(ctx context.Context, repo, command string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = repo
	cmd.Env = r.Env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// heartbeat records progress when running as an activity (tests call
// RunAgent directly too).
func heartbeat(ctx context.Context, details string) {
	if activity.IsActivity(ctx) {
		activity.RecordHeartbeat(ctx, details)
	}
}

// outside returns the changed paths no Allowed glob matches; nil Allowed
// allows everything. A glob without "/" matches a file name at any depth
// ("*.md", "README.md"); one with "/" matches the path from the repo root
// ("docs/*.md"); a leading "**/" matches at any depth ("**/*_test.go").
func outside(changed, allowed []string) []string {
	if len(allowed) == 0 {
		return nil
	}
	var bad []string
	for _, p := range changed {
		if !allowedPath(p, allowed) {
			bad = append(bad, p)
		}
	}
	return bad
}

func allowedPath(p string, allowed []string) bool {
	for _, g := range allowed {
		g = strings.TrimPrefix(g, "./")
		if rest, ok := strings.CutPrefix(g, "**/"); ok {
			if !strings.Contains(rest, "/") {
				if m, _ := path.Match(rest, path.Base(p)); m {
					return true
				}
				continue
			}
			for sub := p; ; {
				if m, _ := path.Match(rest, sub); m {
					return true
				}
				i := strings.Index(sub, "/")
				if i < 0 {
					break
				}
				sub = sub[i+1:]
			}
			continue
		}
		target := p
		if !strings.Contains(g, "/") {
			target = path.Base(p)
		}
		if m, _ := path.Match(g, target); m {
			return true
		}
	}
	return false
}

// git runs git with the run's token as an HTTP header, never in a URL or in
// the clone's config, so the agent cannot read it from the repo.
type git struct{ token string }

func (g git) run(ctx context.Context, dir string, args ...string) (string, error) {
	return g.runEnv(ctx, dir, nil, args...)
}

// runEnv is run with env added to git's environment (e.g. GIT_INDEX_FILE).
func (g git) runEnv(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	auth := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + g.token))
	full := append([]string{"-c", "http.extraHeader=Authorization: Basic " + auth}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0"), env...)
	out, err := cmd.CombinedOutput()
	return strings.ReplaceAll(string(out), g.token, "***"), err
}

// dropStray deletes the new, untracked files among changed that no allowed
// glob matches, and returns them. Changes to tracked files are left for the
// allowed check to reject.
func (g git) dropStray(ctx context.Context, repo string, changed, allowed []string) ([]string, error) {
	bad := outside(changed, allowed)
	if len(bad) == 0 {
		return nil, nil
	}
	out, err := g.run(ctx, repo, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, fail(ErrAgentFailed, "list untracked files", err, out)
	}
	untracked := map[string]bool{}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			untracked[p] = true
		}
	}
	var dropped []string
	for _, p := range bad {
		if !untracked[p] || !filepath.IsLocal(p) {
			continue
		}
		if err := os.Remove(filepath.Join(repo, p)); err != nil {
			return nil, fmt.Errorf("remove %s: %w", p, err)
		}
		dropped = append(dropped, p)
	}
	return dropped, nil
}

// changed lists the paths that differ from HEAD, untracked files included.
func (g git) changed(ctx context.Context, repo string) ([]string, error) {
	out, err := g.run(ctx, repo, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return nil, fail(ErrAgentFailed, "list changes", err, out)
	}
	var paths []string
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		paths = append(paths, f[3:])
		if f[0] == 'R' || f[0] == 'C' { // rename/copy: the next field is the source
			if i+1 < len(fields) {
				paths = append(paths, fields[i+1])
				i++
			}
		}
	}
	return paths, nil
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

// capBuffer keeps the last max bytes written.
type capBuffer struct {
	mu  sync.Mutex
	max int
	b   []byte
}

func (c *capBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.b = append(c.b, p...)
	if over := len(c.b) - c.max; over > 0 {
		c.b = append([]byte(nil), c.b[over:]...)
	}
	return len(p), nil
}

func (c *capBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return string(c.b)
}
