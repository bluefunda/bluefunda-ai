package tools

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// The child parses --disallowed-tools as a pflag StringSlice. Every forwarded
// rule must reach it intact, including ones with commas or quotes, and the
// prompt must stay positional even when it starts with "-".
func TestTaskArgs_ForwardsDenyRulesIntact(t *testing.T) {
	rules := []string{"write_file", "bash:echo a,b", `bash:grep "x"`}
	SetTaskDisallowedTools(rules)
	t.Cleanup(func() { SetTaskDisallowedTools(nil) })

	args := taskArgs(AgentType{}, "-v looks like a flag", 7, true)

	fs := pflag.NewFlagSet("child", pflag.ContinueOnError)
	var deny []string
	fs.StringSliceVar(&deny, "disallowed-tools", nil, "")
	fs.Bool("print", false, "")
	fs.String("output-format", "", "")
	fs.Bool("auto", false, "")
	fs.Int("max-turns", 0, "")
	fs.Bool("worktree", false, "")
	if err := fs.Parse(args); err != nil {
		t.Fatalf("child parse %q: %v", args, err)
	}
	if !reflect.DeepEqual(deny, rules) {
		t.Errorf("child deny = %q, want %q", deny, rules)
	}
	if got := fs.Args(); !reflect.DeepEqual(got, []string{"-v looks like a flag"}) {
		t.Errorf("positional = %q, want the prompt only", got)
	}
	if n, _ := fs.GetInt("max-turns"); n != 7 {
		t.Errorf("max-turns = %d, want 7", n)
	}
	if w, _ := fs.GetBool("worktree"); !w {
		t.Error("worktree flag lost")
	}
}

func TestTaskArgs_NoDenyRules(t *testing.T) {
	SetTaskDisallowedTools(nil)
	want := []string{"--print", "--output-format", "stream-json", "--auto", "--", "do it"}
	if got := taskArgs(AgentType{}, "do it", 0, false); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
}

func TestTaskArgs_InheritsParentModel(t *testing.T) {
	defer SetTaskModel("")
	SetTaskModel("openai")
	has := func(args []string, model string) bool {
		for i := range args[:len(args)-1] {
			if args[i] == "--model" && args[i+1] == model {
				return true
			}
		}
		return false
	}
	if args := taskArgs(AgentType{Name: "docs-writer"}, "p", 0, false); !has(args, "openai") {
		t.Errorf("a child with no model of its own should use the parent's: %q", args)
	}
	if args := taskArgs(AgentType{Name: "x", Model: "fast"}, "p", 0, false); !has(args, "fast") || has(args, "openai") {
		t.Errorf("an agent type's own model wins: %q", args)
	}
}

func TestChildError_PrefersErrorLineOverUsage(t *testing.T) {
	stderr := "Error: unknown flag: --bogus\nUsage:\n  bai [flags]\n\nFlags:\n      --disallowed-tools strings   Tool rules to block\n"
	if got := childError(stderr); got != "unknown flag: --bogus" {
		t.Errorf("childError() = %q", got)
	}
	if got := childError("  plain failure \n"); got != "plain failure" {
		t.Errorf("childError() = %q", got)
	}
}

func TestAgentCommandArgs(t *testing.T) {
	args, err := AgentCommandArgs("docs-writer", "openai", "Update the docs", 30)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"--print", "--output-format stream-json", "--auto", "--model openai", "--max-turns 25", "--tools="} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q are missing %q", args, want)
		}
	}
	// docs-writer's own cap (25) wins over a larger caller cap; a smaller one stays.
	if small, _ := AgentCommandArgs("docs-writer", "", "x", 10); !strings.Contains(strings.Join(small, " "), "--max-turns 10") {
		t.Errorf("a caller cap below the agent's should stay: %q", small)
	}
	if last := args[len(args)-1]; !strings.HasSuffix(last, "## Task\n\nUpdate the docs") || args[len(args)-2] != "--" {
		t.Errorf("the prompt should follow --, after the agent's instructions: %q", last)
	}
	if _, err := AgentCommandArgs("nope", "", "x", 0); err == nil {
		t.Error("an unknown agent type should be an error")
	}
}
