package tui

import "regexp"

// urlPattern matches http(s) URLs in rendered text; it stops at whitespace
// and at escape sequences, so styling around a URL is left alone.
var urlPattern = regexp.MustCompile(`https?://[^\s\x1b<>"'` + "`" + `]+[^\s\x1b<>"'.,;:!?)\]` + "`" + `]`)

// linkURLs makes every URL in s a terminal hyperlink (OSC 8), so it can be
// Cmd/Ctrl-clicked even where the terminal does not detect URLs itself, as
// in styled notices (e.g. a background run's pull request). Terminals
// without OSC 8 ignore the sequences and show the URL as before.
func linkURLs(s string) string {
	return urlPattern.ReplaceAllStringFunc(s, func(u string) string {
		return "\x1b]8;;" + u + "\x1b\\" + u + "\x1b]8;;\x1b\\"
	})
}
