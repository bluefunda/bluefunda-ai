package cmd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoFromRemote(t *testing.T) {
	for url, want := range map[string]string{
		"https://github.com/bluefunda/trm-worker.git":    "bluefunda/trm-worker",
		"https://github.com/bluefunda/trm-worker":        "bluefunda/trm-worker",
		"git@github.com:bluefunda/cai-gw.git":            "bluefunda/cai-gw",
		"git@github-devops:bluefunda/infra.git\n":        "bluefunda/infra",
		"ssh://git@ssh.github.com:443/bluefunda/x.y.git": "bluefunda/x.y",
		"https://gitlab.com/acme/api.git":                "",
		"not a url":                                      "",
	} {
		if got := repoFromRemote(url); got != want {
			t.Errorf("repoFromRemote(%q) = %q, want %q", url, got, want)
		}
	}
}

// gitRepo makes dir/name a git repo with an origin remote.
func gitRepo(t *testing.T, dir, name, origin string) {
	t.Helper()
	p := filepath.Join(dir, name)
	for _, args := range [][]string{{"init", "-q", p}, {"-C", p, "remote", "add", "origin", origin}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}

func TestResolveRepos(t *testing.T) {
	parent := t.TempDir()
	gitRepo(t, parent, "trm-worker", "git@github.com:bluefunda/trm-worker.git")
	gitRepo(t, parent, "web", "https://github.com/acme/web.git")
	if err := os.Mkdir(filepath.Join(parent, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)

	if _, err := resolveRepos(nil); err == nil || !strings.Contains(err.Error(), "needs a GitHub repo") {
		t.Errorf("parent folder without names: err = %v", err)
	}
	got, err := resolveRepos([]string{"trm-worker", "acme/other"})
	if err != nil || strings.Join(got, ",") != "bluefunda/trm-worker,acme/other" {
		t.Errorf("folder + owner/name = %v, %v", got, err)
	}
	if _, err := resolveRepos([]string{"notes"}); err == nil {
		t.Error("a folder that is not a git repo should fail")
	}
	if _, err := resolveRepos([]string{"nope"}); err == nil {
		t.Error("a bare name that is no folder should fail")
	}
	if kids := strings.Join(childRepos("."), ","); kids != "trm-worker (bluefunda/trm-worker),web (acme/web)" {
		t.Errorf("childRepos = %q", kids)
	}

	t.Chdir(filepath.Join(parent, "web"))
	if got, err := resolveRepos(nil); err != nil || got[0] != "acme/web" {
		t.Errorf("inside a repo = %v, %v", got, err)
	}
}

func TestBackgroundRequestDefaults(t *testing.T) {
	parent := t.TempDir()
	gitRepo(t, parent, "api", "https://github.com/acme/api.git")
	t.Chdir(filepath.Join(parent, "api"))

	req, err := backgroundRequest(nil, "docs-writer", "", 0)
	if err != nil || req.GetPrompt() != docsPrompt || req.GetRepos()[0] != "acme/api" {
		t.Errorf("docs = %+v, %v", req, err)
	}
	req, err = backgroundRequest(nil, "", "", 90)
	if err != nil || req.GetAgentType() != "test-writer" || req.GetPrompt() != coveragePrompt || req.GetCoverageGoal() != 90 {
		t.Errorf("coverage = %+v, %v", req, err)
	}
	req, err = backgroundRequest(nil, "", "rename FOO to BAR", 0)
	if err != nil || req.GetAgentType() != "" || req.GetPrompt() != "rename FOO to BAR" {
		t.Errorf("free task = %+v, %v", req, err)
	}
	if _, err := backgroundRequest(nil, "", " ", 0); err == nil {
		t.Error("no prompt, no docs, no goal should fail")
	}
}

func TestAgentSlashIsPlainWords(t *testing.T) {
	c := agentSlashCommand()
	if c.Name != "/agent" || !strings.Contains(c.Prompt, "$ARGUMENTS") ||
		!strings.Contains(c.Prompt, "background_agent_run") && !strings.Contains(c.Prompt, "background_agent_*") {
		t.Errorf("/agent = %+v; want a prompt for the model with the background tools", c)
	}
}

func TestAgentRunsPack(t *testing.T) {
	p := agentRunsPack()
	byName := map[string]bool{}
	for _, tool := range p.Tools {
		byName[tool.Name] = tool.ReadOnly
	}
	if ro, ok := byName["background_agent_run"]; !ok || ro {
		t.Error("background_agent_run must exist and ask for approval (not read-only)")
	}
	if ro, ok := byName["background_agent_cancel"]; !ok || ro {
		t.Error("background_agent_cancel must exist and ask for approval")
	}
	if ro := byName["background_agent_status"]; !ro {
		t.Error("background_agent_status should be read-only")
	}
	if !strings.Contains(p.Instructions, "background_agent_run") {
		t.Error("instructions should explain when to use the tool")
	}
}

func TestBackgroundRunAlwaysAsks(t *testing.T) {
	p := agentRunsPack()
	for _, tool := range p.Tools {
		want := tool.Name == "background_agent_run" || tool.Name == "background_agent_cancel"
		if tool.AlwaysAsk != want {
			t.Errorf("%s AlwaysAsk = %v, want %v", tool.Name, tool.AlwaysAsk, want)
		}
	}
	c := agentSlashCommand()
	if c.Run == nil || c.Prompt == "" {
		t.Error("/agent needs a prompt (with text) and a handler (without)")
	}
}

func TestBackgroundRunOnlyFromAgent(t *testing.T) {
	var run func(context.Context, string) (string, error)
	for _, tool := range agentRunsPack().Tools {
		if tool.Name == "background_agent_run" {
			run = tool.Handler
		}
	}
	allowBackgroundRuns(isAgentRequest("update the readme and agents md file in this repo"))
	if _, err := run(context.Background(), `{"agent":"docs-writer"}`); err == nil || !strings.Contains(err.Error(), "/agent") {
		t.Fatalf("a normal request must not start a run: err = %v", err)
	}
	if !isAgentRequest(strings.Replace(agentSlashPrompt, "$ARGUMENTS", "refresh the docs", 1)) {
		t.Error("an /agent request should allow background runs")
	}
	allowBackgroundRuns(false)
}

func TestResolveReposCurrentFolderByName(t *testing.T) {
	parent := t.TempDir()
	gitRepo(t, parent, "cai-ios", "https://github.com/bluefunda/cai-ios.git")
	t.Chdir(filepath.Join(parent, "cai-ios"))
	if got, err := resolveRepos([]string{"cai-ios"}); err != nil || len(got) != 1 || got[0] != "bluefunda/cai-ios" {
		t.Errorf("current folder by name = %v, %v", got, err)
	}
}
