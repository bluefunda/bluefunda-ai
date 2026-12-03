package tools

import "testing"

func TestStripNamespace(t *testing.T) {
	cases := map[string]string{
		"repo_browser.list_dir": "list_dir",
		"functions.read_file":   "read_file",
		"list_dir":              "list_dir",
		"repo_browser.get_me":   "repo_browser.get_me", // not a bai tool: left for the error
		"mcp__github__get_me":   "mcp__github__get_me",
		"task":                  "task",
	}
	for in, want := range cases {
		if got := StripNamespace(in); got != want {
			t.Errorf("StripNamespace(%q) = %q, want %q", in, got, want)
		}
	}
}
