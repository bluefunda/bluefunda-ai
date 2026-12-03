package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/config"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/hooks"
	"github.com/bluefunda/bluefunda-ai/internal/mcp"
	"github.com/bluefunda/bluefunda-ai/internal/memory"
	"github.com/bluefunda/bluefunda-ai/internal/plugins"
	"github.com/bluefunda/bluefunda-ai/internal/session"
)

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Diagnose your environment",
	RunE:  runDoctor,
}

type checkResult struct {
	label  string
	status string // "ok" | "warn" | "error" | "info"
	detail string
}

func runDoctor(cmd *cobra.Command, args []string) error {
	var checks []checkResult
	warnings := 0
	errors := 0

	out := cmd.OutOrStdout()
	fmt.Fprintln(out)

	// 1. Config file
	cfg, err := config.Load()
	if err != nil {
		checks = append(checks, checkResult{"Config file", "error", err.Error()})
		errors++
	} else if !config.FileExists() {
		checks = append(checks, checkResult{"Config file", "info", "~/" + app.Current().Dir + "/config.yaml not created yet — using defaults"})
	} else {
		checks = append(checks, checkResult{"Config file", "ok", "~/" + app.Current().Dir + "/config.yaml"})
	}

	// 2. Authentication
	if cfg.Auth.AccessToken == "" {
		checks = append(checks, checkResult{"Authentication", "error", "not signed in — run `bai login`"})
		errors++
		printChecks(out, checks, warnings, errors)
		return nil
	}
	if !cfg.TokenValid() {
		checks = append(checks, checkResult{"Authentication", "warn", "token expired — run `bai login`"})
		warnings++
	} else {
		dur := time.Until(cfg.Auth.TokenExpiry).Round(time.Minute)
		checks = append(checks, checkResult{"Authentication", "ok", fmt.Sprintf("token valid (expires in %v)", dur)})
	}

	// 3. Backend reachable
	start := time.Now()
	bffURL := cfg.EffectiveBFFURL()
	if err := caigrpc.Ping(bffURL); err != nil {
		checks = append(checks, checkResult{"Backend reachable", "error", bffURL + " — " + err.Error()})
		errors++
	} else {
		latency := time.Since(start).Round(time.Millisecond)
		checks = append(checks, checkResult{"Backend reachable", "ok", fmt.Sprintf("%s  (%v)", bffURL, latency)})
	}

	// 4. Account info — validates auth end-to-end
	conn, _, connErr := bffConn()
	if connErr == nil {
		defer conn.Close()
		ctx, cancel := caigrpc.ContextWithTimeout()
		defer cancel()

		resp, err := conn.Client.GetUserInfo(ctx, &pb.GetUserInfoRequest{})
		if err != nil {
			checks = append(checks, checkResult{"Account", "error", "could not fetch account info"})
			errors++
		} else {
			checks = append(checks, checkResult{"Account", "ok", resp.GetEmail()})
		}
	}

	// 5. Default model
	if model := cfg.EffectiveModel(); model == "" || model == "openai" {
		checks = append(checks, checkResult{"Model default", "warn", `not configured — run: bai config set model=claude-sonnet`})
		warnings++
	} else {
		checks = append(checks, checkResult{"Model default", "ok", model})
	}

	// 5b. Active profile (#174)
	if cfg.DefaultProfile != "" {
		checks = append(checks, checkResult{"Profile", "ok", fmt.Sprintf("%s (endpoint: %s)", cfg.DefaultProfile, bffURL)})
	}

	// 6. ripgrep — used by search_content for fast code search
	if _, err := exec.LookPath("rg"); err != nil {
		checks = append(checks, checkResult{"ripgrep (rg)", "warn",
			"not found — search_content falls back to pure-Go (slower); install via package manager"})
		warnings++
	} else {
		checks = append(checks, checkResult{"ripgrep (rg)", "ok", "available"})
	}

	// 7. Local MCP servers (.bai/settings.yaml mcp_servers) — distinct from the
	// remote/hosted catalog `bai mcp list`/`add`/`remove` manage over the BFF;
	// this is the local stdio/Streamable-HTTP subsystem `bai code` starts via
	// internal/mcp.Manager.
	cwd, _ := os.Getwd()
	var mcpStatuses []mcp.ServerStatus
	if projCfg := config.FindProjectConfig(cwd); projCfg != nil && len(projCfg.MCPServers) > 0 {
		mcpCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		mgr := mcp.NewManager(mcpCtx, projCfg)
		cancel()
		mcpStatuses = mgr.Status()
		mgr.Close()
	}
	mcpStatus, mcpDetail := summarizeMCPStatus(mcpStatuses)
	checks = append(checks, checkResult{"MCP servers", mcpStatus, mcpDetail})
	switch mcpStatus {
	case "warn":
		warnings++
	case "error":
		errors++
	}

	// 8. Context limit (auto-compaction threshold)
	contextLimit := defaultCompactionThreshold
	limitSource := "default"
	if v := app.Getenv("MAX_CONTEXT_TOKENS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			contextLimit = n
			limitSource = "BAI_MAX_CONTEXT_TOKENS"
		}
	}
	checks = append(checks, checkResult{"Context limit", "info",
		fmt.Sprintf("%s tokens (%s)", formatInt(contextLimit), limitSource)})

	// 9. Budget limit
	budgetDetail := "no limit (--max-budget-usd / BAI_MAX_BUDGET_USD)"
	if v := app.Getenv("MAX_BUDGET_USD"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			budgetDetail = fmt.Sprintf("%s per session (BAI_MAX_BUDGET_USD)", formatUSD(f))
		}
	}
	checks = append(checks, checkResult{"Budget limit", "info", budgetDetail})

	// 10. git available
	if _, err := exec.LookPath("git"); err != nil {
		checks = append(checks, checkResult{"git", "warn", "not found — worktree isolation and git tools unavailable"})
		warnings++
	} else {
		checks = append(checks, checkResult{"git", "ok", "available"})
	}

	// 11. Project context files
	hasContext := false
	for _, name := range []string{".bai/context.md", "AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Stat(filepath.Join(cwd, name)); err == nil {
			checks = append(checks, checkResult{"Project context", "ok", name})
			hasContext = true
			break
		}
	}
	if !hasContext {
		checks = append(checks, checkResult{"Project context", "info", "no .bai/context.md or AGENTS.md found — create one to give the agent project context"})
	}

	// 11b. Persistent memory (#144)
	if entries, err := memory.New(cwd).List(); err != nil {
		checks = append(checks, checkResult{"Memory", "warn", err.Error()})
		warnings++
	} else if len(entries) == 0 {
		checks = append(checks, checkResult{"Memory", "info", "none loaded — run `bai memory list` or see docs for memory_write"})
	} else {
		noun := "entries"
		if len(entries) == 1 {
			noun = "entry"
		}
		checks = append(checks, checkResult{"Memory", "ok", fmt.Sprintf("%d %s loaded — run `bai memory list` to view", len(entries), noun)})
	}

	// 12. Hooks
	hooksDir := filepath.Join(cwd, app.Current().Dir, "hooks")
	hookCount := countHookScripts(hooksDir, hooks.Phases)
	if hookCount == 0 {
		checks = append(checks, checkResult{"Hooks", "info", "none configured — see docs for session/tool hooks"})
	} else {
		checks = append(checks, checkResult{"Hooks", "ok", fmt.Sprintf("%d hook script(s) in .bai/hooks/", hookCount)})
	}

	// 13. Plugins loaded
	pm := plugins.NewManager(cwd)
	pluginList := pm.All()
	if len(pluginList) == 0 {
		checks = append(checks, checkResult{"Plugins", "info", "none loaded — see docs for plugin.yaml"})
	} else {
		names := make([]string, 0, len(pluginList))
		for _, p := range pluginList {
			names = append(names, p.Manifest.Name)
		}
		checks = append(checks, checkResult{"Plugins", "ok", fmt.Sprintf("%d plugin(s): %s", len(names), joinStrings(names, ", "))})
	}

	// 14. Local sessions
	codeSessions, _ := session.List(cwd)
	if len(codeSessions) == 0 {
		checks = append(checks, checkResult{"Local sessions", "info", "none for this directory"})
	} else {
		checks = append(checks, checkResult{"Local sessions", "ok", fmt.Sprintf("%d session(s) — run `bai sessions` to list", len(codeSessions))})
	}

	// 15. bai version / update check
	if latest, err := fetchLatestTag("bluefunda", "bluefunda-ai"); err != nil {
		// Offline or rate-limited — just show installed version.
		checks = append(checks, checkResult{"bai version", "ok", Version})
	} else if isNewerVersion(latest, Version) {
		checks = append(checks, checkResult{"bai version", "warn",
			fmt.Sprintf("%s installed, %s available — run `bai update`", Version, latest)})
		warnings++
	} else {
		checks = append(checks, checkResult{"bai version", "ok", fmt.Sprintf("%s (up to date)", Version)})
	}

	printChecks(out, checks, warnings, errors)
	return nil
}

func joinStrings(ss []string, sep string) string {
	return strings.Join(ss, sep)
}

// formatInt formats n with comma thousands separators (e.g. 100000 → "100,000").
func formatInt(n int) string {
	s := strconv.Itoa(n)
	// Insert commas from the right.
	out := make([]byte, 0, len(s)+len(s)/3)
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(ch))
	}
	return string(out)
}

// fetchLatestTag returns the latest GitHub release tag for the given repo.
func fetchLatestTag(owner, repo string) (string, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", owner, repo)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "bai-doctor/1.0")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var r struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", err
	}
	return r.TagName, nil
}

// isNewerVersion returns true if candidate is strictly newer than installed.
func isNewerVersion(candidate, installed string) bool {
	normalize := func(v string) string {
		v = strings.TrimSpace(v)
		if !strings.HasPrefix(v, "v") {
			return "v" + v
		}
		return v
	}
	c, b := normalize(candidate), normalize(installed)
	if c == b || b == "dev" || b == "v" {
		return false
	}
	parse := func(v string) [3]int {
		v = strings.TrimPrefix(v, "v")
		parts := strings.SplitN(v, ".", 3)
		var out [3]int
		for i, p := range parts {
			if i >= 3 {
				break
			}
			p, _, _ = strings.Cut(p, "-")
			n := 0
			for _, ch := range p {
				if ch < '0' || ch > '9' {
					break
				}
				n = n*10 + int(ch-'0')
			}
			out[i] = n
		}
		return out
	}
	cv, bv := parse(c), parse(b)
	for i := range cv {
		if cv[i] != bv[i] {
			return cv[i] > bv[i]
		}
	}
	return false
}

func printChecks(out interface{ Write([]byte) (int, error) }, checks []checkResult, warnings, errors int) {
	okStyle := color.New(color.FgGreen)
	warnStyle := color.New(color.FgYellow)
	errStyle := color.New(color.FgRed)
	infoStyle := color.New(color.Faint)
	dimStyle := color.New(color.Faint)

	for _, c := range checks {
		var icon string
		switch c.status {
		case "ok":
			icon = okStyle.Sprint("✓")
		case "warn":
			icon = warnStyle.Sprint("!")
		case "error":
			icon = errStyle.Sprint("✗")
		default:
			icon = infoStyle.Sprint("ℹ")
		}
		label := dimStyle.Sprintf("%-20s", c.label)
		fmt.Fprintf(out, "  %s  %s %s\n", icon, label, c.detail)
	}

	fmt.Fprintln(out)
	switch {
	case errors > 0:
		_, _ = errStyle.Fprintf(out, "  %d error(s)", errors)
		if warnings > 0 {
			fmt.Fprintf(out, ", %d warning(s)", warnings) //nolint:errcheck
		}
		fmt.Fprintln(out)
	case warnings > 0:
		_, _ = warnStyle.Fprintf(out, "  %d warning(s)\n", warnings)
	default:
		_, _ = okStyle.Fprintln(out, "  All checks passed")
	}
	fmt.Fprintln(out)
}

// summarizeMCPStatus reduces per-server MCP statuses into one doctor check
// result. Extracted so the aggregation logic is independently testable
// without actually starting any MCP server.
func summarizeMCPStatus(statuses []mcp.ServerStatus) (status, detail string) {
	if len(statuses) == 0 {
		return "info", "none configured — add mcp_servers to .bai/settings.yaml"
	}
	var failed []string
	totalTools, totalResources, totalPrompts := 0, 0, 0
	for _, s := range statuses {
		if s.Started {
			totalTools += s.Tools
			totalResources += s.Resources
			totalPrompts += s.Prompts
		} else {
			failed = append(failed, s.Name)
		}
	}
	if len(failed) == 0 {
		return "ok", fmt.Sprintf("%d server(s) connected (%d tools, %d resources, %d prompts)",
			len(statuses), totalTools, totalResources, totalPrompts)
	}
	return "warn", fmt.Sprintf("%d/%d server(s) failed to start: %s",
		len(failed), len(statuses), strings.Join(failed, ", "))
}

// countHookScripts sums the number of script files across each phase
// subdirectory of hooksDir (e.g. hooksDir/pre-tool/, hooksDir/stop/).
// Extracted so the recursion-into-subdirectories behavior is independently
// testable without the rest of runDoctor's backend/gRPC dependencies.
func countHookScripts(hooksDir string, phases []string) int {
	var count int
	for _, phase := range phases {
		entries, err := os.ReadDir(filepath.Join(hooksDir, phase))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				count++
			}
		}
	}
	return count
}
