package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	trmpb "github.com/bluefunda/bluefunda-ai/api/proto/trm"
	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/requests/mcpserver"
)

// newRequestsMCPCmd builds `bai requests mcp`: BlueRequests as an MCP server
// over stdio, for Claude Code and other MCP clients.
func newRequestsMCPCmd() *cobra.Command {
	var allowDelete bool
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run BlueRequests as an MCP server over stdio (for Claude Code and other MCP clients)",
		Long: `Runs an MCP (Model Context Protocol) server on stdin/stdout that lets an AI
assistant read and change BlueRequests change requests, comments, stages and
your A4H session, as the user signed in with ` + "`" + app.Current().Name + ` login` + "`" + `.

Tools that remove data (delete a change request or comment, terminate the A4H
session) are only offered with --allow-delete.

Register it with Claude Code:

  ` + app.Current().Name + ` login
  claude mcp add bluerequests -- ` + app.Current().Name + ` requests mcp`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			srv := mcpserver.New(func() (trmpb.BFFServiceClient, func() error, error) {
				conn, _, err := requestsConn()
				if err != nil {
					return nil, nil, err
				}
				return conn.Client, conn.Close, nil
			}, mcpserver.Options{
				Version:     Version,
				AllowDelete: allowDelete,
				LoginHint:   app.Current().Name + " login",
				API:         requestsAPI(),
			})
			defer func() { _ = srv.Close() }()

			// stdout carries the protocol: status goes to stderr only.
			_, _ = fmt.Fprintf(os.Stderr, "bluerequests MCP server on stdio (deletes %s)\n", map[bool]string{true: "enabled", false: "disabled"}[allowDelete])
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			return srv.Run(ctx, &mcp.StdioTransport{})
		},
	}
	cmd.Flags().BoolVar(&allowDelete, "allow-delete", false, "Also offer tools that delete change requests and comments and terminate the A4H session")
	return cmd
}
