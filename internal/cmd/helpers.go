package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/auth"
	"github.com/bluefunda/bluefunda-ai/internal/config"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/memory"
	"github.com/bluefunda/bluefunda-ai/internal/tools"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
)

// loadContextFiles returns the combined contents of .bai/context.md (searching
// upward from cwd to the git root) and ~/.bai/instructions.md (user-level).
// Also checks AGENTS.md at each level for backward compatibility.
// Returns an empty string if no context files are found.
func loadContextFiles(cwd string) string {
	var parts []string

	if project := findContextFile(cwd); project != "" {
		parts = append(parts, project)
	}

	if home, err := os.UserHomeDir(); err == nil {
		if b, err := os.ReadFile(filepath.Join(home, app.Current().Dir, "instructions.md")); err == nil && len(b) > 0 {
			parts = append(parts, string(b))
		}
	}

	return strings.Join(parts, "\n\n---\n\n")
}

// loadMemoryIndex returns the bounded persistent-memory index (see
// internal/memory) for cwd, or "" if there are no memory entries or none can
// be read. This is deliberately just key + one-line preview per entry, not
// full file contents — see memory.Manager.Index for why.
func loadMemoryIndex(cwd string) string {
	idx, err := memory.New(cwd).Index()
	if err != nil {
		return ""
	}
	return idx
}

// buildContextHistory returns the leading system messages for a new agentic
// session: project/user context first, then the persistent-memory index.
// Order is the precedence invariant from #273 — non-memory context must
// always precede memory in history, so an agent's own past notes can never
// gain positional precedence over the user's current instructions or repo
// context.
func buildContextHistory(cwd string) []codeMessage {
	var history []codeMessage
	if packs := tools.PackInstructions(); packs != "" {
		history = append(history, codeMessage{Role: "system", Content: packs})
	}
	if ctx := loadContextFiles(cwd); ctx != "" {
		history = append(history, codeMessage{Role: "system", Content: ctx})
	}
	// The user's /remember notes are their own words: they go with the
	// instructions, ahead of the agent's memory index.
	if notes := memory.NotesContext(cwd); notes != "" {
		history = append(history, codeMessage{Role: "system", Content: notes})
	}
	if ctx := addedDirsContext(tools.ExtraRoots()); ctx != "" {
		history = append(history, codeMessage{Role: "system", Content: ctx})
	}
	if idx := loadMemoryIndex(cwd); idx != "" {
		history = append(history, codeMessage{Role: "system", Content: idx})
	}
	return history
}

// findContextFile walks upward from dir until a git root, returning the contents
// of the first .bai/context.md, AGENTS.md or CLAUDE.md it finds, or "" if none exist.
func findContextFile(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		if b, err := os.ReadFile(filepath.Join(abs, app.Current().Dir, "context.md")); err == nil && len(b) > 0 {
			return string(b)
		}
		if b, err := os.ReadFile(filepath.Join(abs, "AGENTS.md")); err == nil && len(b) > 0 {
			return string(b)
		}
		// Repositories set up for Claude Code keep the same instructions in CLAUDE.md.
		if b, err := os.ReadFile(filepath.Join(abs, "CLAUDE.md")); err == nil && len(b) > 0 {
			return string(b)
		}
		if _, err := os.Stat(filepath.Join(abs, ".git")); err == nil {
			break // stop at git root
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			break // filesystem root
		}
		abs = parent
	}
	return ""
}

// saveAuthTokens persists the token response into cfg and saves to disk.
func saveAuthTokens(cfg *config.Config, tok *auth.TokenResponse) error {
	cfg.Auth.AccessToken = tok.AccessToken
	cfg.Auth.RefreshToken = tok.RefreshToken
	cfg.Auth.TokenExpiry = tok.Expiry()
	return config.Save(cfg)
}

// reAuthenticate performs an inline device-code login, updating cfg in place.
// Because cfg is shared with the TokenSource, the existing gRPC connection
// picks up the new tokens automatically — no reconnection needed.
func reAuthenticate(cfg *config.Config, p *ui.Printer) error {
	p.Warn("Session expired. Starting re-authentication...")
	p.Info("You will need to approve login in your browser.")

	tok, err := auth.LoginWithDevice(cfg.EffectiveDomain(), cfg.Realm)
	if err != nil {
		return fmt.Errorf("re-authentication failed: %w", err)
	}

	if err := saveAuthTokens(cfg, tok); err != nil {
		return fmt.Errorf("save tokens: %w", err)
	}

	p.Success("Re-authenticated successfully. Resuming chat.")
	return nil
}

// bffConn establishes an authenticated gRPC connection to the BFF.
// Caller must defer conn.Close().
func bffConn() (*caigrpc.Conn, *config.Config, error) {
	return bffConnTo((*config.Config).EffectiveBFFURL)
}

// bffConnTo is bffConn for the backend that target picks from the config.
func bffConnTo(target func(*config.Config) string) (*caigrpc.Conn, *config.Config, error) {
	ts, cfg, err := userTokens()
	if err != nil {
		return nil, cfg, err
	}
	conn, err := caigrpc.Dial(target(cfg), ts)
	if err != nil {
		return nil, cfg, err
	}
	return conn, cfg, nil
}

// userTokens returns the signed-in user's access tokens, refreshed as
// needed: for gRPC (bffConnTo) and for the HTTP API (apiRequest).
func userTokens() (*caigrpc.TokenSource, *config.Config, error) {
	cfg := loadConfig()
	// BAI_TOKEN_COMMAND prints an access token on demand, for headless runs
	// that outlive one token (e.g. bai-runner's short-lived service tokens).
	if command := app.Getenv("TOKEN_COMMAND"); command != "" {
		return caigrpc.NewFuncTokenSource(caigrpc.CommandTokens(command)), cfg, nil
	}
	if cfg.Auth.AccessToken == "" {
		return nil, cfg, fmt.Errorf("not signed in — run `%s login`", app.Current().Name)
	}

	refreshFunc := func() (string, error) {
		tok, err := auth.Refresh(cfg.EffectiveDomain(), cfg.Realm, cfg.Auth.RefreshToken)
		if err != nil {
			return "", fmt.Errorf("token refresh failed — run `%s login`: %w", app.Current().Name, err)
		}
		if err := saveAuthTokens(cfg, tok); err != nil {
			return "", fmt.Errorf("save tokens: %w", err)
		}
		return tok.AccessToken, nil
	}
	return caigrpc.NewTokenSource(cfg, refreshFunc), cfg, nil
}

// formatVersion returns "v<ver>" for release builds, or the raw string (e.g. "dev") otherwise.
func formatVersion(ver string) string {
	if ver == "" || ver == "dev" || strings.HasPrefix(ver, "v") {
		return ver // git describe builds already start with "v"
	}
	return "v" + ver
}

// gitRepoName returns the basename of the git repository root, or "" if not in a git repo.
func gitRepoName() string {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return ""
	}
	return filepath.Base(strings.TrimSpace(string(out)))
}

// printer returns a Printer configured from flags and config.
func printer(cfg *config.Config) *ui.Printer {
	return &ui.Printer{
		Out:    os.Stdout,
		Err:    os.Stderr,
		Format: outputFormat(cfg),
	}
}
