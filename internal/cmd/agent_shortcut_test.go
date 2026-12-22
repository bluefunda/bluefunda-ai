package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestAgentShortcut(t *testing.T) {
	// No task, no flag: the help, which shows the shortcut.
	var out bytes.Buffer
	agentCmd.SetOut(&out)
	defer agentCmd.SetOut(nil)
	if err := runAgentShortcut(agentCmd, nil); err != nil {
		t.Fatalf("help: %v", err)
	}
	if !strings.Contains(out.String(), `bai agent "fix the flaky test"`) {
		t.Errorf("help doesn't show the shortcut:\n%s", out.String())
	}

	// A mistyped subcommand is caught, not started as a run.
	err := runAgentShortcut(agentCmd, []string{"lst"})
	if err == nil || !strings.Contains(err.Error(), "bai agent list") {
		t.Errorf("lst: want a suggestion of bai agent list, got %v", err)
	}
	if err := runAgentShortcut(agentCmd, []string{"stats", "abc"}); err == nil || !strings.Contains(err.Error(), "bai agent status abc") {
		t.Errorf("stats: want bai agent status abc, got %v", err)
	}

	// The run flags are shared with `bai agent`.
	for _, name := range []string{"repo", "no-pr", "docs", "coverage", "check"} {
		if agentCmd.Flags().Lookup(name) == nil {
			t.Errorf("bai agent is missing --%s", name)
		}
	}
	if agentRunFlagSet() {
		t.Error("no flag given, but agentRunFlagSet is true")
	}
}
