package tui

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Diffs are drawn in two places from one renderer: the permission dialog
// previews an edit before it runs, and the transcript shows what an applied
// edit changed under its tool row (as Claude Code's "Update(path) ⎿ Updated
// with 3 additions and 1 removal" does).

// editDiffLines is how many diff lines a finished edit shows while collapsed;
// Ctrl+O shows all of them.
const editDiffLines = 12

// writePreviewLines is how many lines of a written file are shown while
// collapsed: a new file is all additions, so its head is enough.
const writePreviewLines = 6

// diffLine is one line of a rendered diff.
type diffLine struct {
	kind byte // '-', '+', ' ' (context) or '~' (gap between hunks/edits)
	num  int  // line number in the old (for '-') or new file; 0 = unknown
	text string
}

// diffStats counts added and removed lines.
func diffStats(lines []diffLine) (adds, dels int) {
	for _, l := range lines {
		switch l.kind {
		case '+':
			adds++
		case '-':
			dels++
		}
	}
	return adds, dels
}

// splitContent splits file content into lines; "" has none.
func splitContent(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// pairDiffLines turns old/new string replacements into diff lines. Lines the
// two sides share at the start and end are context, not a removal and
// re-addition, so the counts match what changed.
func pairDiffLines(pairs [][2]string) []diffLine {
	var out []diffLine
	for i, p := range pairs {
		if i > 0 {
			out = append(out, diffLine{kind: '~'})
		}
		o, n := splitContent(p[0]), splitContent(p[1])
		pre := 0
		for pre < len(o) && pre < len(n) && o[pre] == n[pre] {
			pre++
		}
		suf := 0
		for suf < len(o)-pre && suf < len(n)-pre && o[len(o)-1-suf] == n[len(n)-1-suf] {
			suf++
		}
		for _, l := range o[:pre] {
			out = append(out, diffLine{kind: ' ', text: l})
		}
		for _, l := range o[pre : len(o)-suf] {
			out = append(out, diffLine{kind: '-', text: l})
		}
		for _, l := range n[pre : len(n)-suf] {
			out = append(out, diffLine{kind: '+', text: l})
		}
		for _, l := range o[len(o)-suf:] {
			out = append(out, diffLine{kind: ' ', text: l})
		}
	}
	return out
}

// parseUnifiedDiff reads diff -u output into diff lines with line numbers
// taken from the hunk headers. File headers and "\ No newline" markers are
// dropped.
func parseUnifiedDiff(s string) []diffLine {
	var out []diffLine
	oldN, newN := 0, 0
	inHunk := false
	for _, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
		if strings.HasPrefix(l, "@@") {
			o, n, ok := parseHunkHeader(l)
			if !ok {
				continue
			}
			if inHunk {
				out = append(out, diffLine{kind: '~'})
			}
			oldN, newN, inHunk = o, n, true
			continue
		}
		if !inHunk {
			continue
		}
		if l == "" { // a blank context line whose leading space was stripped
			l = " "
		}
		switch l[0] {
		case '-':
			out = append(out, diffLine{kind: '-', num: oldN, text: l[1:]})
			oldN++
		case '+':
			out = append(out, diffLine{kind: '+', num: newN, text: l[1:]})
			newN++
		case ' ':
			out = append(out, diffLine{kind: ' ', num: newN, text: l[1:]})
			oldN++
			newN++
		}
	}
	return out
}

// parseHunkHeader reads the start lines of "@@ -a,b +c,d @@".
func parseHunkHeader(h string) (oldStart, newStart int, ok bool) {
	f := strings.Fields(h)
	if len(f) < 3 || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
		return 0, 0, false
	}
	start := func(s string) (int, bool) {
		s, _, _ = strings.Cut(s[1:], ",")
		n, err := strconv.Atoi(s)
		return n, err == nil
	}
	o, ok1 := start(f[1])
	n, ok2 := start(f[2])
	return o, n, ok1 && ok2
}

// ResultDiff returns the unified diff a tool result carries (patch_file
// appends one after its summary line), or "" when there is none.
func ResultDiff(result string) string {
	for i := 0; i < len(result); {
		if strings.HasPrefix(result[i:], "--- ") {
			if nl := strings.IndexByte(result[i:], '\n'); nl > 0 && strings.HasPrefix(result[i+nl+1:], "+++ ") {
				return result[i:]
			}
		}
		nl := strings.IndexByte(result[i:], '\n')
		if nl < 0 {
			break
		}
		i += nl + 1
	}
	return ""
}

// renderDiff draws diff lines, each prefixed by indent and fitted to width
// display cells: red removals, green additions, dim context, with a line
// number gutter when the numbers are known. Past maxLines (0 = no cap) the
// rest is replaced by "… N more lines" plus moreHint.
func renderDiff(lines []diffLine, indent string, width, maxLines int, moreHint string, th Theme) string {
	del := lipgloss.NewStyle().Foreground(th.ErrorColor)
	add := lipgloss.NewStyle().Foreground(th.Success)
	more := 0
	if maxLines > 0 && len(lines) > maxLines {
		more = len(lines) - maxLines
		lines = lines[:maxLines]
	}
	gutter := 0
	for _, l := range lines {
		if l.num > 0 {
			gutter = max(gutter, len(strconv.Itoa(l.num)))
		}
	}
	room := max(width-ansi.StringWidth(indent)-2, 4) // 2: marker and space
	if gutter > 0 {
		room = max(room-gutter-1, 4)
	}
	out := make([]string, 0, len(lines)+1)
	for _, l := range lines {
		num := ""
		if gutter > 0 {
			num = strings.Repeat(" ", gutter+1)
			if l.num > 0 {
				num = fmt.Sprintf("%*d ", gutter, l.num)
			}
		}
		if l.kind == '~' {
			out = append(out, indent+th.ToolDim.Render(num+"⋯"))
			continue
		}
		text := ansi.Truncate(strings.ReplaceAll(l.text, "\t", "    "), room, "…")
		body := string(l.kind) + " " + text
		switch l.kind {
		case '-':
			body = del.Render(body)
		case '+':
			body = add.Render(body)
		default:
			body = th.ToolDim.Render(body)
		}
		out = append(out, indent+th.ToolDim.Render(num)+body)
	}
	if more > 0 {
		out = append(out, indent+th.ToolDim.Render(fmt.Sprintf("… %d more lines%s", more, moreHint)))
	}
	return strings.Join(out, "\n")
}

// diffPreview renders old/new string pairs as -/+ lines, capped overall.
func diffPreview(pairs [][2]string, width, maxLines int, th Theme) string {
	return renderDiff(pairDiffLines(pairs), "  ", width, maxLines, "", th)
}

// patchPairs reads patch_file's edits argument as old/new pairs.
func patchPairs(args map[string]any) [][2]string {
	var pairs [][2]string
	if edits, ok := args["edits"].([]any); ok {
		for _, e := range edits {
			if em, ok := e.(map[string]any); ok {
				o, _ := em["old_string"].(string)
				n, _ := em["new_string"].(string)
				pairs = append(pairs, [2]string{o, n})
			}
		}
	}
	return pairs
}

// renderEditDiff draws what a finished, successful edit changed, under its
// tool row: a summary line, then the diff, capped unless expanded. It
// returns "" for other tools and for calls whose change can't be shown.
func renderEditDiff(r toolRow, expanded bool, width int, th Theme) string {
	if !r.done || !r.ok || !IsEditTool(r.name) {
		return ""
	}
	var args map[string]any
	_ = json.Unmarshal([]byte(r.args), &args) // nil args: nothing to show
	str := func(k string) string { s, _ := args[k].(string); return s }

	var lines []diffLine
	limit := editDiffLines
	switch {
	case r.diff != "" && r.name != "write_file":
		lines = parseUnifiedDiff(r.diff)
	case r.name == "edit_file":
		lines = pairDiffLines([][2]string{{str("old_string"), str("new_string")}})
	case r.name == "patch_file":
		lines = pairDiffLines(patchPairs(args))
	case r.name == "write_file":
		for i, l := range splitContent(str("content")) {
			lines = append(lines, diffLine{kind: '+', num: i + 1, text: l})
		}
		limit = writePreviewLines
	}
	if len(lines) == 0 {
		return ""
	}
	if expanded {
		limit = 0
	}

	adds, dels := diffStats(lines)
	const indent = "    "
	var head string
	if r.name == "write_file" {
		head = th.ToolDim.Render("⎿ Wrote ") + th.ToolSuccess.Render("+"+plural(adds, "line"))
	} else {
		head = th.ToolDim.Render("⎿ ") + th.ToolSuccess.Render(fmt.Sprintf("+%d", adds)) + " " +
			th.ToolError.Render(fmt.Sprintf("−%d", dels)) +
			th.ToolDim.Render(" · "+plural(adds, "addition")+", "+plural(dels, "removal"))
	}
	if ansi.StringWidth(indent+head) > width {
		head = ansi.Truncate(head, max(width-len(indent), 10), "…")
	}
	return indent + head + "\n" + renderDiff(lines, indent+"  ", width, limit, " (ctrl+o to expand)", th) + "\n"
}

// IsEditTool reports whether a tool changes a file, so its finished calls
// show the change under their row.
func IsEditTool(name string) bool {
	switch name {
	case "edit_file", "patch_file", "write_file":
		return true
	}
	return false
}
