package tui

import (
	"fmt"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// renderCodeBlock renders a fenced code block as a tinted panel under a
// dim "lang · n" header, n being the block's number in its message (what
// /copy code n copies from the latest answer). The tint is background
// color only and the header is a line of its own, so selecting the code
// lines copies the code. Long lines wrap at word boundaries, each
// continuation marked with ↪ and indented past the line's own indent.
// Streaming-safe (works on partial/unclosed fences).
func renderCodeBlock(lang, code string, width int, th Theme, n int) string {
	code = strings.TrimRight(code, "\n")
	// A tab is one column to the wrapper but up to eight on screen.
	code = strings.ReplaceAll(code, "\t", "    ")
	label := lang
	if label == "" {
		label = "code"
	}
	header := codeIndent + th.ToolDim.Render(fmt.Sprintf("%s · %d", label, n))

	// The panel spans the width after the indent, with one column of
	// padding on each side.
	panel := max(width-len(codeIndent), 12)
	inner := panel - 2
	bg := bgSequence(th.CodePanel)

	var sb strings.Builder
	sb.WriteString(header)
	for _, line := range strings.Split(highlight(lang, code, th.ChromaStyle), "\n") {
		for _, row := range wrapCodeLine(line, inner) {
			pad := max(inner-ansi.StringWidth(row), 0)
			sb.WriteString("\n" + codeIndent)
			if bg == "" {
				sb.WriteString(" " + row)
				continue
			}
			// Highlighting resets colors after each token; put the tint
			// back after every reset so it runs the whole row.
			row = strings.ReplaceAll(row, "\x1b[0m", "\x1b[0m"+bg)
			sb.WriteString(bg + " " + row + strings.Repeat(" ", pad+1) + "\x1b[0m")
		}
	}
	return sb.String()
}

// wrapCodeLine wraps one highlighted line to limit columns: at word
// boundaries where possible, each continuation prefixed with "↪ " and
// indented two past the line's own indentation.
func wrapCodeLine(line string, limit int) []string {
	if ansi.StringWidth(line) <= limit {
		return []string{line}
	}
	plain := ansi.Strip(line)
	lead := len(plain) - len(strings.TrimLeft(plain, " "))
	cont := strings.Repeat(" ", min(lead+2, limit/2)) + "↪ "
	rest := max(limit-ansi.StringWidth(cont), 10)
	first := ansi.Wrap(line, limit, " ")
	head, tail, _ := strings.Cut(first, "\n")
	rows := []string{head}
	if tail == "" {
		return rows
	}
	for _, r := range strings.Split(ansi.Wrap(strings.ReplaceAll(tail, "\n", " "), rest, " "), "\n") {
		rows = append(rows, cont+strings.TrimLeft(r, " "))
	}
	return rows
}

// bgSequence is the escape sequence that sets c as the background in the
// terminal's color profile, or "" when the terminal shows no color.
func bgSequence(c lipgloss.Color) string {
	if c == "" {
		return ""
	}
	out := lipgloss.NewStyle().Background(c).Render("x")
	seq, _, ok := strings.Cut(out, "x")
	if !ok {
		return ""
	}
	return seq
}

// codeIndent lines code up with glamour's paragraph margin.
const codeIndent = "  "

// highlight applies chroma syntax highlighting and returns the result with
// ANSI color codes in the named chroma style (Theme.ChromaStyle: "monokai"
// on dark backgrounds, "github" on light ones). Falls back to plain text if
// the language is unknown.
func highlight(lang, code, styleName string) string {
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)

	if styleName == "" {
		styleName = "monokai"
	}
	style := styles.Get(styleName)
	if style == nil {
		style = styles.Fallback
	}

	formatter := formatters.Get("terminal256")
	if formatter == nil {
		return code
	}

	iter, err := lexer.Tokenise(nil, code)
	if err != nil {
		return code
	}

	var buf strings.Builder
	if err := formatter.Format(&buf, style, iter); err != nil {
		return code
	}

	result := buf.String()
	// chroma terminal256 appends a trailing reset + newline; trim it
	result = strings.TrimRight(result, "\n")
	return result
}

// ─── Markdown splitter ───────────────────────────────────────────────────────

// segment is one piece of a markdown document: either prose or a code block.
type segment struct {
	isCode bool
	lang   string
	body   string
}

// splitMarkdown splits markdown text into alternating prose and fenced code
// block segments. Handles streaming: an unclosed fence is treated as an
// in-progress code block (so it renders rather than leaking raw markdown).
func splitMarkdown(md string) []segment {
	var segs []segment
	lines := strings.Split(md, "\n")

	var proseBuf, codeBuf strings.Builder
	inCode := false
	lang := ""

	flushProse := func() {
		if proseBuf.Len() > 0 {
			segs = append(segs, segment{body: proseBuf.String()})
			proseBuf.Reset()
		}
	}
	flushCode := func() {
		segs = append(segs, segment{isCode: true, lang: lang, body: codeBuf.String()})
		codeBuf.Reset()
		lang = ""
	}

	for _, line := range lines {
		if !inCode {
			if strings.HasPrefix(line, "```") {
				flushProse()
				lang = strings.TrimSpace(strings.TrimPrefix(line, "```"))
				inCode = true
			} else {
				proseBuf.WriteString(line)
				proseBuf.WriteByte('\n')
			}
		} else {
			if strings.TrimSpace(line) == "```" {
				flushCode()
				inCode = false
			} else {
				codeBuf.WriteString(line)
				codeBuf.WriteByte('\n')
			}
		}
	}

	// Flush remaining — an open fence is an in-progress streaming block
	flushProse()
	if codeBuf.Len() > 0 {
		flushCode()
	}

	return segs
}

// codeBlocksIn returns the body of every fenced code block in content, in
// document order, trimmed of the trailing newline splitMarkdown's line
// accumulation leaves (same trim renderCodeBlock already applies). Used by
// /copy code [n] (#288).
func codeBlocksIn(content string) []string {
	segs := splitMarkdown(content)
	var blocks []string
	for _, s := range segs {
		if s.isCode {
			blocks = append(blocks, strings.TrimRight(s.body, "\n"))
		}
	}
	return blocks
}
