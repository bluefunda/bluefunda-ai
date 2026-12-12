package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func plainLines(s string) []string { return strings.Split(ansi.Strip(s), "\n") }

// Blocks are numbered in order, as /copy code counts them, under a
// "lang · n" header; a block without a language is labelled "code".
func TestCodeBlockHeadersNumbered(t *testing.T) {
	md := "a\n\n```go\nx := 1\n```\n\nb\n\n```\nplain\n```\n\nc\n\n```bash\nls\n```\n"
	out := ansi.Strip(renderMixed(md, 60, NewTheme(true)))
	for _, want := range []string{"go · 1", "code · 2", "bash · 3"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing header %q in:\n%s", want, out)
		}
	}
	if blocks := codeBlocksIn(md); len(blocks) != 3 || blocks[1] != "plain" {
		t.Errorf("/copy code numbering differs: %q", blocks)
	}
}

// A long line wraps at a word boundary; continuations carry ↪ and are
// indented past the line's own indentation; no row is wider than width.
func TestCodeBlockWrapsAtWordsWithMarker(t *testing.T) {
	code := "func f() {\n\treturn errors.New(\"one two three four five six seven eight nine ten eleven twelve\")\n}"
	width := 40
	lines := plainLines(renderCodeBlock("go", code, width, NewTheme(true), 1))
	var conts []string
	for _, l := range lines {
		if w := ansi.StringWidth(l); w > width {
			t.Errorf("row wider than %d (%d): %q", width, w, l)
		}
		if strings.Contains(l, "↪") {
			conts = append(conts, l)
		}
	}
	if len(conts) == 0 {
		t.Fatalf("no continuation rows:\n%s", strings.Join(lines, "\n"))
	}
	for _, c := range conts {
		// codeIndent + panel padding + the line's 4-space indent + 2.
		if !strings.HasPrefix(c, "  "+" "+"      ↪ ") {
			t.Errorf("continuation not indented past the line: %q", c)
		}
	}
	for _, l := range lines {
		if strings.Contains(l, "eleve") && !strings.Contains(l, "eleven") {
			t.Errorf("word split across rows: %q", l)
		}
	}
}

// The tint covers every code row from edge to edge: it is set at the
// start of each row and again after every color reset inside it.
func TestCodeBlockPanelTint(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	th := NewTheme(true)
	bg := bgSequence(th.CodePanel)
	if bg == "" {
		t.Fatal("no background sequence for the panel color")
	}
	out := renderCodeBlock("go", "x := 1\ny := \"two\"", 50, th, 1)
	rows := strings.Split(out, "\n")[1:] // skip the header
	for _, r := range rows {
		if !strings.HasPrefix(r, codeIndent+bg) {
			t.Errorf("row does not start the tint: %q", r)
		}
		for i := strings.Index(r, "\x1b[0m"); i >= 0 && i < len(r)-len("\x1b[0m"); {
			if !strings.HasPrefix(r[i+len("\x1b[0m"):], bg) {
				t.Errorf("tint not restored after a reset in %q", r)
				break
			}
			next := strings.Index(r[i+1:], "\x1b[0m")
			if next < 0 {
				break
			}
			i += 1 + next
		}
		if w := ansi.StringWidth(r); w != 50 {
			t.Errorf("row width %d, want the panel to span 50: %q", w, ansi.Strip(r))
		}
	}
}
