package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/auth"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
)

// defaultAPIURL is the BlueFunda API gateway (cai-gw) for the AI app; the
// GitHub connection lives there, shared with the web and mobile apps.
// BAI_API_URL overrides it.
const defaultAPIURL = "https://api.bluefunda.com/ai"

// githubConnectWait is how long `bai github connect` waits for the browser.
var githubConnectWait = 5 * time.Minute

var githubCmd = &cobra.Command{
	Use:   "github",
	Short: "Connect your GitHub account (used by background agent runs)",
	Long: `Your GitHub account is connected to your BlueFunda account once, here or in
the CAI app; it is the same connection. Background agent runs (bai agent run)
act as this account: they reach only repos it can push to.`,
}

var githubConnectCmd = &cobra.Command{
	Use:   "connect",
	Short: "Connect your GitHub account in the browser",
	Args:  cobra.NoArgs,
	RunE:  runGitHubConnect,
}

var githubStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show which GitHub account is connected",
	Args:  cobra.NoArgs,
	RunE:  runGitHubStatus,
}

func init() {
	githubCmd.AddCommand(githubConnectCmd, githubStatusCmd)
	for _, c := range githubCmd.Commands() {
		c.SilenceUsage = true
	}
}

type githubStatus struct {
	Connected bool   `json:"connected"`
	Username  string `json:"username"`
}

func runGitHubStatus(cmd *cobra.Command, _ []string) error {
	st, p, err := fetchGitHubStatus(cmd.Context())
	if err != nil {
		return err
	}
	if p.Format == ui.FormatJSON {
		p.JSON(st)
		return nil
	}
	if !st.Connected {
		p.Info("GitHub is not connected. Connect it with: " + app.Current().Name + " github connect")
		return nil
	}
	p.Success("GitHub connected as " + st.Username)
	return nil
}

func runGitHubConnect(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if st, p, err := fetchGitHubStatus(ctx); err == nil && st.Connected {
		p.Success("GitHub already connected as " + st.Username)
		return nil
	}
	var start struct {
		AuthorizeURL string `json:"authorizeUrl"`
	}
	p, err := apiGet(ctx, "/oauth/github/authorize", &start)
	if err != nil {
		return err
	}
	if start.AuthorizeURL == "" {
		return errors.New("the server did not return a GitHub sign-in link")
	}
	if err := auth.OpenBrowser(start.AuthorizeURL); err != nil {
		p.Info("Open this link to connect GitHub:\n  " + start.AuthorizeURL)
	} else {
		p.Info("Approve BlueFunda in the browser window that opened. If none did, open:\n  " + start.AuthorizeURL)
	}

	deadline := time.Now().Add(githubConnectWait)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
		st, _, err := fetchGitHubStatus(ctx)
		if err == nil && st.Connected {
			p.Success("GitHub connected as " + st.Username)
			return nil
		}
	}
	return fmt.Errorf("GitHub was not connected within %s; run `%s github connect` again", githubConnectWait, app.Current().Name)
}

func fetchGitHubStatus(ctx context.Context) (githubStatus, *ui.Printer, error) {
	var st githubStatus
	p, err := apiGet(ctx, "/oauth/github/status", &st)
	return st, p, err
}

// apiGet GETs path on the API gateway as the signed-in user and decodes the
// JSON answer into out.
func apiGet(ctx context.Context, path string, out any) (*ui.Printer, error) {
	ts, cfg, err := userTokens()
	p := printer(cfg)
	if err != nil {
		return p, err
	}
	token, err := ts.Token()
	if err != nil {
		return p, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	base := strings.TrimRight(app.Getenv("API_URL"), "/")
	if base == "" {
		base = defaultAPIURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return p, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return p, fmt.Errorf("reach %s: %w", base, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return p, fmt.Errorf("not signed in or the session expired — run `%s login`", app.Current().Name)
	case resp.StatusCode >= 300:
		return p, fmt.Errorf("%s: HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return p, fmt.Errorf("%s: unexpected answer: %w", path, err)
	}
	return p, nil
}
