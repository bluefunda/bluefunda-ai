package cmd

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
)

func TestAgentRepoLine(t *testing.T) {
	for _, tc := range []struct {
		repo *pb.AgentRepoRun
		want string
	}{
		{&pb.AgentRepoRun{Repo: "a/b", Status: "running", Round: 2, MaxRounds: 8, CoverageBefore: 61, Coverage: 74.5},
			"a/b  running  round 2/8  coverage 61.0% → 74.5%"},
		{&pb.AgentRepoRun{Repo: "a/b", Status: "pr_opened", Round: 1, Url: "https://github.com/a/b/pull/7"},
			"a/b  pr_opened  round 1  https://github.com/a/b/pull/7"},
		{&pb.AgentRepoRun{Repo: "a/b", Status: "failed", Error: "the GitHub App is not installed on a/b"},
			"a/b  failed  error: the GitHub App is not installed on a/b"},
		{&pb.AgentRepoRun{Repo: "a/b", Status: "no_changes", Summary: "Docs already\nmatch"},
			"a/b  no_changes  Docs already match"},
	} {
		if got := agentRepoLine(tc.repo); got != tc.want {
			t.Errorf("agentRepoLine = %q\n want %q", got, tc.want)
		}
	}
}

func TestPrintAgentRun(t *testing.T) {
	var b strings.Builder
	printAgentRun(&b, &pb.GetAgentRunResponse{
		Run:   &pb.AgentRunSummary{Id: "agent-batch-1", Status: "running", AgentType: "docs-writer", Prompt: "Update docs"},
		Repos: []*pb.AgentRepoRun{{Repo: "a/b", Status: "running"}, {Repo: "a/c", Status: "pr_opened", Url: "u"}},
	})
	out := b.String()
	for _, want := range []string{"agent-batch-1  running  docs-writer", "  Update docs", "  a/b  running", "  a/c  pr_opened  u"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestAgentRPCError(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{status.Error(codes.FailedPrecondition, "connect your GitHub account in the CAI app first"), "connect your GitHub account in the CAI app first"},
		{status.Error(codes.Unavailable, "agent runs are not enabled on this server"), "not enabled"},
		{status.Error(codes.Unimplemented, "unknown method"), "does not support"},
		{status.Error(codes.Unauthenticated, "unauthenticated"), "bai login"},
		{status.Error(codes.NotFound, "agent run not found"), "agent run not found"},
		{status.Error(codes.Internal, "boom"), "start: boom"},
	} {
		if got := agentRPCError("start", tc.err).Error(); !strings.Contains(got, tc.want) {
			t.Errorf("agentRPCError(%v) = %q, want it to contain %q", tc.err, got, tc.want)
		}
	}
}

func TestJoinRepos(t *testing.T) {
	if got := joinRepos([]string{"a/1", "a/2", "a/3", "a/4", "a/5"}); got != "a/1, a/2 +3 more" {
		t.Errorf("joinRepos = %q", got)
	}
}

func TestRootError(t *testing.T) {
	in := "child workflow execution error (type: AgentRunWorkflow, workflowID: agent-run-trm-x, runID: 01a2, initiatedEventID: 5, startedEventID: 6): " +
		"activity error (type: Authorize, scheduledEventID: 5, startedEventID: 6, identity: 1@73ca7cf1bd7d@): " +
		"the GitHub App is not installed on bluefunda/trm-worker (type: repo_not_installed, retryable: false): GET https://api.github.com/x: 404 Not Found [] (type: ErrorResponse, retryable: true)"
	if got := rootError(in); got != "the GitHub App is not installed on bluefunda/trm-worker" {
		t.Errorf("rootError = %q", got)
	}
	if got := rootError("plain reason"); got != "plain reason" {
		t.Errorf("rootError(plain) = %q", got)
	}
}
