// Command bai-runner runs background agent runs for trm-worker's
// AgentRunWorkflow: it polls the RunAgent activity on task queue
// cai-agents-run (namespace cai-agents) and, for each run, clones the repo,
// runs bai, checks the changes and pushes a bai/ branch. It runs on its own
// node, without trm-worker's secrets; see internal/runner.
//
// Configuration (environment):
//
//	TEMPORAL_HOST_PORT    Temporal frontend, e.g. 10.0.0.2:7233 (required)
//	TEMPORAL_NAMESPACE    default cai-agents
//	TASK_QUEUE            default cai-agents-run
//	MAX_CONCURRENT_RUNS   runs at once on this node, default 2
//	WORK_DIR              per-run clones, removed after each run, default /work
//	BAI_PATH              the bai binary, default bai
//	KEYCLOAK_TOKEN_URL    the service user's realm token endpoint (required)
//	BAI_CLIENT_ID         confidential client of the service user, default bai-runner
//	BAI_CLIENT_SECRET     its secret (required); never passed to bai
//	BAI_BFF, BAI_DOMAIN, BAI_REALM, BAI_MODEL
//	                      passed to bai as they are
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	tlog "go.temporal.io/sdk/log"
	"go.temporal.io/sdk/worker"

	"github.com/bluefunda/bluefunda-ai/internal/runner"
)

// Version is set at build time.
var Version = "dev"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("bai-runner stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	env := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}
	hostPort := env("TEMPORAL_HOST_PORT", "")
	tokenURL := env("KEYCLOAK_TOKEN_URL", "")
	secret := os.Getenv("BAI_CLIENT_SECRET")
	if hostPort == "" || tokenURL == "" || secret == "" {
		return fmt.Errorf("TEMPORAL_HOST_PORT, KEYCLOAK_TOKEN_URL and BAI_CLIENT_SECRET are required")
	}
	maxRuns, err := strconv.Atoi(env("MAX_CONCURRENT_RUNS", "2"))
	if err != nil || maxRuns < 1 {
		return fmt.Errorf("MAX_CONCURRENT_RUNS must be a positive number")
	}
	workDir := env("WORK_DIR", "/work")
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return fmt.Errorf("work dir: %w", err)
	}

	tokens := &runner.ServiceTokens{TokenURL: tokenURL, ClientID: env("BAI_CLIENT_ID", "bai-runner"), ClientSecret: secret}
	r := &runner.Runner{
		WorkDir:      workDir,
		Bai:          env("BAI_PATH", "bai"),
		GitHubURL:    "https://github.com",
		Env:          baiEnv(),
		Token:        tokens.Token,
		TokenRefresh: time.Minute,
	}

	c, err := client.Dial(client.Options{
		HostPort:  hostPort,
		Namespace: env("TEMPORAL_NAMESPACE", "cai-agents"),
		Logger:    tlog.NewStructuredLogger(logger),
	})
	if err != nil {
		return fmt.Errorf("temporal: %w", err)
	}
	defer c.Close()

	queue := env("TASK_QUEUE", "cai-agents-run")
	w := worker.New(c, queue, worker.Options{
		MaxConcurrentActivityExecutionSize: maxRuns,
		// Runs are long; let one finish on shutdown rather than cutting it.
		WorkerStopTimeout: 2 * time.Minute,
	})
	w.RegisterActivityWithOptions(r.RunAgent, activity.RegisterOptions{Name: runner.ActivityName})
	logger.Info("bai-runner polling", "version", Version, "queue", queue, "maxRuns", maxRuns)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := w.Start(); err != nil {
		return err
	}
	<-ctx.Done()
	w.Stop()
	return nil
}

// baiEnv is the environment bai runs with: just enough to work, nothing
// secret. The BlueFunda token reaches bai through BAI_TOKEN_COMMAND (a file
// per run), and the GitHub token never does.
func baiEnv() []string {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	for _, k := range []string{"BAI_BFF", "BAI_DOMAIN", "BAI_REALM", "BAI_MODEL", "LANG", "TZ"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}
