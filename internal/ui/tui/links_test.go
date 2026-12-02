package tui

import "testing"

func TestLinkURLs(t *testing.T) {
	const u = "https://github.com/bluefunda/cai-gw/pull/107"
	for in, want := range map[string]string{
		"pr_opened  round 1  " + u: "pr_opened  round 1  \x1b]8;;" + u + "\x1b\\" + u + "\x1b]8;;\x1b\\",
		"see " + u + ".":           "see \x1b]8;;" + u + "\x1b\\" + u + "\x1b]8;;\x1b\\.",
		"\x1b[3m" + u + "\x1b[0m":  "\x1b[3m\x1b]8;;" + u + "\x1b\\" + u + "\x1b]8;;\x1b\\\x1b[0m",
		"no links here":            "no links here",
	} {
		if got := linkURLs(in); got != want {
			t.Errorf("linkURLs(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}
