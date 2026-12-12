package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func editArgs(t *testing.T, v map[string]any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func renderEdit(events []ToolEvent, expanded bool, width int) string {
	return ansi.Strip(renderToolRows(events, expanded, width, DefaultTheme()))
}

func TestEditDiff_EditFile(t *testing.T) {
	args := editArgs(t, map[string]any{
		"path":       "main.go",
		"old_string": "func f() error {\n\treturn nil\n}",
		"new_string": "func f() error {\n\tlog()\n\treturn err\n}",
	})
	out := renderEdit([]ToolEvent{
		{Kind: ToolCall, ID: "1", Name: "edit_file", Args: args},
		{Kind: ToolExec, ID: "1", Name: "edit_file", Status: "ok"},
	}, false, 80)
	for _, want := range []string{"+2 −1 · 2 additions, 1 removal", "- " + "    return nil", "+     log()", "+     return err", "  func f() error {"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestEditDiff_PatchFilePrefersUnifiedDiff(t *testing.T) {
	args := editArgs(t, map[string]any{
		"path":  "a.go",
		"edits": []any{map[string]any{"old_string": "x := 1", "new_string": "x := 2"}},
	})
	diff := "--- a/a.go\n+++ b/a.go\n@@ -40,3 +40,3 @@\n ctx\n-x := 1\n+x := 2\n tail\n"
	result := "patched a.go (1 replacement(s))\n\n" + diff
	if got := ResultDiff(result); got != diff {
		t.Fatalf("ResultDiff = %q, want %q", got, diff)
	}
	m := newTestModel("")
	m.handleStreamEvent(StreamEvent{Kind: "tool_call", ToolID: "p", ToolName: "patch_file", ToolArgs: args})
	m.handleStreamEvent(StreamEvent{Kind: "tool_exec", ToolID: "p", ToolName: "patch_file", Status: "ok", Diff: ResultDiff(result)})
	out := ansi.Strip(m.renderLive())
	for _, want := range []string{"+1 −1", "40   ctx", "41 - x := 1", "41 + x := 2", "42   tail"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "+++") || strings.Contains(out, "@@") {
		t.Errorf("diff headers should not be shown:\n%s", out)
	}
}

func TestEditDiff_PatchFileFromArgs(t *testing.T) {
	args := editArgs(t, map[string]any{
		"path": "a.go",
		"edits": []any{
			map[string]any{"old_string": "one", "new_string": "uno"},
			map[string]any{"old_string": "two", "new_string": "dos"},
		},
	})
	out := renderEdit([]ToolEvent{
		{Kind: ToolCall, Name: "patch_file", Args: args},
		{Kind: ToolExec, Name: "patch_file", Status: "ok"},
	}, false, 80)
	for _, want := range []string{"+2 −2", "- one", "+ uno", "⋯", "- two", "+ dos"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestEditDiff_WriteFileShowsHeadOnly(t *testing.T) {
	var lines []string
	for i := 1; i <= 40; i++ {
		lines = append(lines, fmt.Sprintf("line%02d", i))
	}
	events := []ToolEvent{
		{Kind: ToolCall, Name: "write_file", Args: editArgs(t, map[string]any{"path": "new.txt", "content": strings.Join(lines, "\n") + "\n"})},
		{Kind: ToolExec, Name: "write_file", Status: "ok"},
	}
	out := renderEdit(events, false, 80)
	if !strings.Contains(out, "Wrote +40 lines") || !strings.Contains(out, " 1 + line01") {
		t.Errorf("want a +40 lines summary and the first lines:\n%s", out)
	}
	if strings.Contains(out, "line07") || !strings.Contains(out, "… 34 more lines (ctrl+o to expand)") {
		t.Errorf("only the first %d lines should show:\n%s", writePreviewLines, out)
	}
	if out := renderEdit(events, true, 80); !strings.Contains(out, "40 + line40") || strings.Contains(out, "more lines") {
		t.Errorf("expanded should show the whole file:\n%s", out)
	}
}

func TestEditDiff_CapAndCtrlOExpands(t *testing.T) {
	var old, nw []string
	for i := range 20 {
		old = append(old, fmt.Sprintf("old%02d", i))
		nw = append(nw, fmt.Sprintf("new%02d", i))
	}
	m := newTestModel("")
	m.handleStreamEvent(StreamEvent{Kind: "tool_call", ToolID: "e", ToolName: "edit_file", ToolArgs: editArgs(t, map[string]any{
		"path": "big.go", "old_string": strings.Join(old, "\n"), "new_string": strings.Join(nw, "\n"),
	})})
	m.handleStreamEvent(StreamEvent{Kind: "tool_exec", ToolID: "e", ToolName: "edit_file", Status: "ok"})

	out := ansi.Strip(m.renderLive())
	if n := strings.Count(out, "- old") + strings.Count(out, "+ new"); n != editDiffLines {
		t.Errorf("collapsed should show %d diff lines, got %d:\n%s", editDiffLines, n, out)
	}
	if !strings.Contains(out, "… 28 more lines (ctrl+o to expand)") || !strings.Contains(out, "+20 −20") {
		t.Errorf("want the more-lines note and full counts:\n%s", out)
	}

	m, _ = update(m, tea.KeyMsg{Type: tea.KeyCtrlO})
	out = ansi.Strip(m.renderLive())
	if n := strings.Count(out, "- old") + strings.Count(out, "+ new"); n != 40 || strings.Contains(out, "more lines") {
		t.Errorf("ctrl+o should show all 40 diff lines, got %d:\n%s", n, out)
	}
}

func TestEditDiff_FailedEditShowsErrorOnly(t *testing.T) {
	out := renderEdit([]ToolEvent{
		{Kind: ToolCall, Name: "edit_file", Args: editArgs(t, map[string]any{"path": "x.go", "old_string": "aaa", "new_string": "bbb"})},
		{Kind: ToolExec, Name: "edit_file", Status: "error", Summary: "old_string not found in x.go"},
	}, false, 80)
	if !strings.Contains(out, "old_string not found") {
		t.Errorf("the error should be shown:\n%s", out)
	}
	if strings.Contains(out, "- aaa") || strings.Contains(out, "+ bbb") || strings.Contains(out, "⎿") {
		t.Errorf("a failed edit should show no diff:\n%s", out)
	}
}

func TestEditDiff_EditsStayListedWhenCallsFold(t *testing.T) {
	events := []ToolEvent{}
	for i := range 4 {
		events = append(events,
			ToolEvent{Kind: ToolCall, Name: "bash", Args: fmt.Sprintf(`{"command":"step-%d"}`, i)},
			ToolEvent{Kind: ToolExec, Name: "bash", Status: "ok"})
	}
	events = append(events,
		ToolEvent{Kind: ToolCall, Name: "edit_file", Args: editArgs(t, map[string]any{"path": "x.go", "old_string": "aaa", "new_string": "bbb"})},
		ToolEvent{Kind: ToolExec, Name: "edit_file", Status: "ok"})
	out := renderEdit(events, false, 80)
	if !strings.Contains(out, "Ran 4 commands, edited 1 file") || strings.Contains(out, "step-") {
		t.Errorf("finished commands should fold:\n%s", out)
	}
	if !strings.Contains(out, "- aaa") || !strings.Contains(out, "+ bbb") {
		t.Errorf("the edit's diff should stay visible:\n%s", out)
	}
}

func TestEditDiff_RespectsWidth(t *testing.T) {
	long := strings.Repeat("x", 300)
	diff := "--- a/w.go\n+++ b/w.go\n@@ -9998,2 +9998,2 @@\n-\t" + long + "\n+\t" + long + "y\n 界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界界\n"
	for _, width := range []int{30, 40, 76} {
		out := renderToolRows([]ToolEvent{
			{Kind: ToolCall, ID: "w", Name: "patch_file", Args: `{"path":"w.go"}`},
			{Kind: ToolExec, ID: "w", Name: "patch_file", Status: "ok", Diff: diff},
			{Kind: ToolCall, ID: "v", Name: "edit_file", Args: editArgs(t, map[string]any{"path": "v.go", "old_string": long, "new_string": "\t" + long})},
			{Kind: ToolExec, ID: "v", Name: "edit_file", Status: "ok"},
		}, true, width, DefaultTheme())
		for _, l := range strings.Split(out, "\n") {
			if w := ansi.StringWidth(l); w > width {
				t.Errorf("width %d: line is %d wide: %q", width, w, ansi.Strip(l))
			}
		}
	}
}

func TestDiffPreview_ContextLinesNotCountedAsChanges(t *testing.T) {
	lines := pairDiffLines([][2]string{{"a\nb\nc", "a\nB\nc"}})
	if adds, dels := diffStats(lines); adds != 1 || dels != 1 {
		t.Errorf("want +1 -1, got +%d -%d: %+v", adds, dels, lines)
	}
}
