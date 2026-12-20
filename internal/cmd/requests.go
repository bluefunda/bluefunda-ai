package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/config"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/requests"
)

// requestsDefaultBFF is the BlueRequests (TRM) BFF that `bai requests` talks to.
const requestsDefaultBFF = "requests.bluefunda.com:443"

// requestsTarget is the BlueRequests BFF for `bai requests`: it keeps bai's
// sign-in and talks to the BlueRequests BFF instead of bai's —
// BAI_REQUESTS_BFF, else requestsDefaultBFF.
func requestsTarget(cfg *config.Config) string {
	if v := app.Getenv("REQUESTS_BFF"); v != "" {
		return v
	}
	return requestsDefaultBFF
}

// requestsCmd is `bai requests`: the BlueRequests command set, signed in
// with the bai session — `bai login` covers it.
var requestsCmd = &cobra.Command{
	Use:   "requests",
	Short: "BlueRequests change and release management",
	Long: `Change requests, events, A4H sessions and more on the BlueRequests (TRM)
platform.

Uses your bai sign-in; run ` + "`bai login`" + ` if you aren't signed in.`,
}

func init() {
	// Kept so `bai requests login` keeps working for old breq users.
	login := &cobra.Command{
		Use:    "login",
		Short:  "Same as `bai login`",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE:   runLogin,
	}
	login.Flags().StringVar(&loginRealm, "realm", config.DefaultRealm, "Keycloak realm")
	logout := &cobra.Command{
		Use:    "logout",
		Short:  "Same as `bai logout`",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE:   runLogout,
	}
	requestsCmd.AddCommand(login, logout)
	requestsCmd.AddCommand(newRequestsCommands()...)
}

// newRequestsCommands returns the BlueRequests command set mounted under
// `bai requests`.
func newRequestsCommands() []*cobra.Command {
	return []*cobra.Command{
		newRequestsCRCmd(),
		newRequestsEventsCmd(),
		newRequestsRPCCmd(),
		newRequestsUserCmd(),
		newRequestsA4HCmd(),
		newRequestsHealthCmd(),
		newRequestsMCPCmd(),
	}
}

// requestsConn opens an authenticated connection to the TRM BFF with bai's
// config and sign-in. Caller must Close it.
// requestsAPI is the BlueRequests REST API client, signed in as the bai
// user (BAI_REQUESTS_API_URL overrides the gateway). Change requests are
// created through it, as the web and mobile apps create them.
func requestsAPI() *requests.API {
	return &requests.API{
		BaseURL: app.Getenv("REQUESTS_API_URL"),
		Token: func() (string, error) {
			ts, _, err := userTokens()
			if err != nil {
				return "", err
			}
			return ts.Token()
		},
	}
}

func requestsConn() (*requests.Conn, *config.Config, error) {
	conn, cfg, err := bffConnTo(requestsTarget)
	if err != nil {
		return nil, cfg, err
	}
	return requests.Wrap(conn), cfg, nil
}

func newRequestsHealthCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "health",
		Short: "Check connectivity to the BlueRequests BFF",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := loadConfig()
			target := requestsTarget(cfg)
			if err := caigrpc.Ping(target); err != nil {
				return fmt.Errorf("BFF unhealthy at %s: %w", target, err)
			}
			printer(cfg).Success("BFF reachable at " + target)
			return nil
		},
	}
}
