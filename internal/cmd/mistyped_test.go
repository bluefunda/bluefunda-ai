package cmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func mistypedRoot() *cobra.Command {
	root := &cobra.Command{Use: "bai"}
	for _, name := range []string{"agent", "teleport", "sessions", "login", "help", "history"} {
		root.AddCommand(&cobra.Command{Use: name, Run: func(*cobra.Command, []string) {}})
	}
	return root
}

func TestMistypedCommand(t *testing.T) {
	root := mistypedRoot()
	for _, tc := range []struct {
		args []string
		want string // "" = treated as a prompt
	}{
		{[]string{"agnet", "list"}, "bai agent list"},
		{[]string{"agen"}, "bai agent"},
		{[]string{"teleprot", "abc"}, "bai teleport abc"},
		{[]string{"sesions"}, "bai sessions"},
		{[]string{"loign"}, "bai login"},
		// Prompts.
		{[]string{"agnet list"}, ""}, // quoted: one argument with a space
		{[]string{"hello"}, ""},      // two edits from "help"
		{[]string{"hi"}, ""},         // prefix of "history", too short
		{[]string{"fix", "the", "agnet", "loop"}, ""},
		{[]string{"explain", "x.go"}, ""},
		{[]string{"./agnet"}, ""},
		{nil, ""},
	} {
		err := mistypedCommand(root, tc.args)
		if tc.want == "" {
			if err != nil {
				t.Errorf("%q: want a prompt, got %v", tc.args, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Did you mean") {
			t.Errorf("%q: want a suggestion of %q, got %v", tc.args, tc.want, err)
		}
	}
}

func TestEditDistance(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{{"agnet", "agent", 1}, {"agen", "agent", 1}, {"hello", "help", 2}, {"agent", "agent", 0}, {"", "ab", 2}} {
		if got := editDistance(tc.a, tc.b); got != tc.want {
			t.Errorf("editDistance(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestErrNoRepoHere(t *testing.T) {
	msg := errNoRepoHere(errors.New(". is not a git repo with an origin remote")).Error()
	for _, want := range []string{"needs a GitHub repo", "isn't a git repo", "--repo owner/name", "bai \"…\""} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in:\n%s", want, msg)
		}
	}
	gitlab := errNoRepoHere(errors.New(`.: origin "git@gitlab.com:x/y.git" is not a GitHub repo`)).Error()
	if !strings.Contains(gitlab, "isn't on GitHub") {
		t.Errorf("non-GitHub origin not explained:\n%s", gitlab)
	}
}
