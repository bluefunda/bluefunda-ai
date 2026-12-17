package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/session"
)

func TestRemoteRequestPushesABranchOnly(t *testing.T) {
	dir := t.TempDir()
	gitT(t, dir, "init", "-q")
	gitT(t, dir, "remote", "add", "origin", "git@github.com:acme/api.git")
	t.Chdir(dir)

	req, err := remoteRequest("Add tests for merge.go", "think", false)
	if err != nil {
		t.Fatal(err)
	}
	if !req.GetNoPullRequest() || req.GetPrompt() != "Add tests for merge.go" || req.GetModel() != "think" ||
		len(req.GetRepos()) != 1 || req.GetRepos()[0] != "acme/api" {
		t.Errorf("request = %+v", req)
	}
	if req, _ := remoteRequest("x", "", true); req.GetNoPullRequest() {
		t.Error("--pr should ask for a pull request")
	}
	if _, err := remoteRequest("  ", "", false); err == nil {
		t.Error("an empty task should be refused")
	}
}

func TestTeleportTarget(t *testing.T) {
	run := func(status, branch string, repos ...*pb.AgentRepoRun) *pb.GetAgentRunResponse {
		names := []string{"acme/api", "acme/web"}
		return &pb.GetAgentRunResponse{
			Run:   &pb.AgentRunSummary{Id: "agent-batch-1", Status: status, Branch: branch, Repos: names},
			Repos: repos,
		}
	}
	pushed := &pb.AgentRepoRun{Repo: "acme/api", Status: "pushed", Summary: "Added tests"}

	branch, repo, err := teleportTarget(run("completed", "bai/agent-1", pushed), "acme/api")
	if err != nil || branch != "bai/agent-1" || repo != pushed {
		t.Errorf("got %q %v %v", branch, repo, err)
	}
	for name, tc := range map[string]struct {
		resp *pb.GetAgentRunResponse
		here string
		want string
	}{
		"still running": {run("running", "bai/agent-1"), "acme/api", "still running"},
		"no branch":     {run("completed", ""), "acme/api", "no branch recorded"},
		"other repo":    {run("completed", "bai/agent-1"), "acme/other", "not on acme/other"},
		"no changes":    {run("completed", "bai/agent-1", &pb.AgentRepoRun{Repo: "acme/api", Status: "no_changes"}), "acme/api", "changed nothing"},
	} {
		if _, _, err := teleportTarget(tc.resp, tc.here); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

func TestTeleportPrompt(t *testing.T) {
	p := teleportPrompt(&pb.AgentRunSummary{Id: "agent-batch-1", Branch: "bai/agent-1", Prompt: "Add tests"},
		&pb.AgentRepoRun{Summary: "Added tests for merge.go"})
	for _, want := range []string{"agent-batch-1", "bai/agent-1", "Its task was: Add tests", "It reported: Added tests for merge.go", "wait for what I want next"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt misses %q:\n%s", want, p)
		}
	}
}

// checkoutRunBranch: fetches the run's branch from origin, refuses
// uncommitted changes, and fast-forwards a copy left from an earlier teleport.
func TestCheckoutRunBranch(t *testing.T) {
	origin := t.TempDir()
	gitT(t, origin, "init", "-q", "-b", "main")
	commitT(t, origin, "a.txt", "one")
	gitT(t, origin, "switch", "-q", "-c", "bai/agent-1")
	commitT(t, origin, "b.txt", "by the run")
	gitT(t, origin, "switch", "-q", "main")

	clone := filepath.Join(t.TempDir(), "clone")
	gitT(t, "", "clone", "-q", origin, clone)

	if err := os.WriteFile(filepath.Join(clone, "a.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkoutRunBranch(clone, "bai/agent-1"); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("dirty tree: err = %v", err)
	}
	gitT(t, clone, "checkout", "--", "a.txt")

	if err := checkoutRunBranch(clone, "bai/agent-1"); err != nil {
		t.Fatal(err)
	}
	if got := gitT(t, clone, "branch", "--show-current"); got != "bai/agent-1" {
		t.Errorf("on %q", got)
	}
	if _, err := os.Stat(filepath.Join(clone, "b.txt")); err != nil {
		t.Errorf("the run's file is missing: %v", err)
	}

	// The run pushed more; a second teleport fast-forwards the local branch.
	gitT(t, origin, "switch", "-q", "bai/agent-1")
	commitT(t, origin, "c.txt", "round 2")
	gitT(t, origin, "switch", "-q", "main")
	gitT(t, clone, "switch", "-q", "main")
	if err := checkoutRunBranch(clone, "bai/agent-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(clone, "c.txt")); err != nil {
		t.Errorf("not fast-forwarded: %v", err)
	}
}

// loadRunTranscript reads the rounds bai-runner saved in the hidden ref, in
// order; resumeMessages keeps the conversation and names the tools used.
func TestLoadRunTranscriptAndResume(t *testing.T) {
	origin := t.TempDir()
	gitT(t, origin, "init", "-q", "-b", "main")
	commitT(t, origin, "a.txt", "one")
	// The ref as the runner writes it: a commit whose tree holds round files.
	ref := session.RemoteRef("bai/agent-1")
	writeRoundT(t, origin, ref, "round-1.jsonl", `{"role":"system","content":"workspace"}
{"role":"user","content":"Add tests"}
{"role":"assistant","content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"read_file","arguments":"{}"}}]}
{"role":"tool","content":"file body","tool_call_id":"c1"}
{"role":"assistant","content":"Added tests for merge.go"}
`)
	writeRoundT(t, origin, ref, "round-2.jsonl", `{"role":"user","content":"Continue: cover errors"}
{"role":"assistant","content":"Covered the error paths"}
`)
	clone := filepath.Join(t.TempDir(), "clone")
	gitT(t, "", "clone", "-q", origin, clone)

	msgs, err := loadRunTranscript(clone, "bai/agent-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 7 || msgs[1].Content != "Add tests" || msgs[6].Content != "Covered the error paths" {
		t.Fatalf("messages = %+v", msgs)
	}
	got := resumeMessages(msgs)
	want := []session.Message{
		{Role: "user", Content: "Add tests"},
		{Role: "assistant", Content: "[used: read_file]"},
		{Role: "assistant", Content: "Added tests for merge.go"},
		{Role: "user", Content: "Continue: cover errors"},
		{Role: "assistant", Content: "Covered the error paths"},
	}
	if len(got) != len(want) {
		t.Fatalf("resume = %+v", got)
	}
	for i := range want {
		if got[i].Role != want[i].Role || got[i].Content != want[i].Content || len(got[i].ToolCalls) != 0 {
			t.Errorf("resume[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	if _, err := loadRunTranscript(clone, "bai/none"); err == nil {
		t.Error("a branch without a saved conversation should be an error (teleport then uses the summary)")
	}
}

// writeRoundT adds file to ref in repo as a commit on the ref's last one.
func writeRoundT(t *testing.T, repo, ref, file, body string) {
	t.Helper()
	blobFile := filepath.Join(t.TempDir(), file)
	if err := os.WriteFile(blobFile, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	blob := gitT(t, repo, "hash-object", "-w", blobFile)
	index := filepath.Join(t.TempDir(), "index")
	parent, _ := exec.Command("git", "-C", repo, "rev-parse", "--verify", "-q", ref).Output()
	run := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	args := []string{}
	if p := strings.TrimSpace(string(parent)); p != "" {
		run("read-tree", p)
		args = append(args, "-p", p)
	}
	run("update-index", "--add", "--cacheinfo", "100644,"+blob+","+file)
	tree := run("write-tree")
	commit := run(append([]string{"commit-tree", tree, "-m", file}, args...)...)
	run("update-ref", ref, commit)
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commitT(t *testing.T, dir, file, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "add", file)
	gitT(t, dir, "commit", "-q", "-m", "add "+file)
}
