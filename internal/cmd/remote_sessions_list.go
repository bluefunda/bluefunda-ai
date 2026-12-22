package cmd

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
)

// remoteSessionRows formats saved remote sessions for the sessions table:
// where each one was (repo and branch, or its folder), the machine, and when
// it was last saved.
func remoteSessionRows(sessions []*pb.CodeSessionInfo) [][]string {
	rows := make([][]string, 0, len(sessions))
	for _, s := range sessions {
		where := s.GetFolder()
		if s.GetRepo() != "" {
			where = s.GetRepo()
			if s.GetBranch() != "" {
				where += " @ " + s.GetBranch()
			}
		}
		updated := ""
		if s.GetUpdatedAt() > 0 {
			updated = time.Unix(s.GetUpdatedAt(), 0).Format("2006-01-02 15:04")
		}
		rows = append(rows, []string{s.GetId(), truncate(s.GetTitle(), 40), where, s.GetHost(), updated})
	}
	return rows
}

// runRemoteSessions is `bai sessions --remote`: saved remote sessions, then
// background agent runs. With --rm it deletes a saved session instead.
func runRemoteSessions(cmd *cobra.Command, args []string) error {
	store := bffSessionStore{}
	if sessionsRemoteRm != "" {
		return deleteRemoteSession(cmd.Context(), store, cmd.OutOrStdout(), sessionsRemoteRm)
	}
	ctx, cancel := caigrpc.ContextWithTimeout()
	sessions, err := store.List(ctx, 50)
	cancel()
	fmt.Println("Saved remote sessions (bai --remote; continue with bai teleport <id>):")
	switch {
	case err != nil:
		fmt.Println("  couldn't list them: " + remoteErr("list sessions", err).Error())
	case len(sessions) == 0:
		fmt.Println("  none yet — start one with: bai --remote")
	default:
		printer(loadConfig()).Table([]string{"ID", "TITLE", "WHERE", "HOST", "UPDATED"}, remoteSessionRows(sessions))
	}
	fmt.Println()
	fmt.Println("Background agent runs (bai agent run):")
	return runAgentList(cmd, args)
}

func deleteRemoteSession(ctx context.Context, store codeSessionStore, out io.Writer, id string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := store.Delete(ctx, id); err != nil {
		return remoteErr("delete the session", err)
	}
	_, _ = fmt.Fprintf(out, "✓ Deleted saved session %s\n", id)
	return nil
}
