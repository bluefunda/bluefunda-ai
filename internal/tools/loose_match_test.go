package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f.md")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func readBack(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEditFileLooseMatch(t *testing.T) {
	cases := []struct{ name, file, old, new, want string }{
		{"trailing spaces", "# Title  \nbody\n", "# Title\nbody", "# New\nbody", "# New\nbody\n"},
		{"curly quotes", "It’s “fine”\nnext\n", `It's "fine"`, "ok", "ok\nnext\n"},
		{"indentation", "list:\n    - item one\n    - item two\n", "  - item one\n  - item two", "    - one\n    - two", "list:\n    - one\n    - two\n"},
		{"em dash", "a — b\n", "a - b", "c", "c\n"},
		{"crlf", "one\r\ntwo\r\n", "one\ntwo\n", "x\n", "x\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := writeTemp(t, c.file)
			msg, err := EditFile(p, c.old, c.new, false)
			if err != nil {
				t.Fatalf("EditFile: %v", err)
			}
			if !strings.Contains(msg, "ignoring whitespace") {
				t.Errorf("message %q should say the match was loose", msg)
			}
			if got := readBack(t, p); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEditFileLooseMatchAmbiguousOrMissing(t *testing.T) {
	p := writeTemp(t, "item  \nother\nitem\n")
	if _, err := EditFile(p, "item\t", "x", false); err == nil || !strings.Contains(err.Error(), "matches 2 places") {
		t.Errorf("ambiguous loose match: err = %v", err)
	}
	if _, err := EditFile(p, "missing", "x", false); err == nil || !strings.Contains(err.Error(), "read the file again") {
		t.Errorf("missing: err = %v", err)
	}
	if got := readBack(t, p); got != "item  \nother\nitem\n" {
		t.Errorf("file changed on a failed edit: %q", got)
	}
}

func TestEditFileExactMatchWins(t *testing.T) {
	// "a b" exists exactly once; the loose pass would also match "a  b".
	p := writeTemp(t, "a  b\na b\n")
	if _, err := EditFile(p, "a b", "c", false); err != nil {
		t.Fatal(err)
	}
	if got := readBack(t, p); got != "a  b\nc\n" {
		t.Errorf("got %q", got)
	}
}

func TestPatchFileLooseMatch(t *testing.T) {
	p := writeTemp(t, "## Setup  \nrun `make`\n\n## Usage\nIt’s easy\n")
	_, err := PatchFile(p, []PatchEdit{
		{OldString: "## Setup\nrun `make`", NewString: "## Setup\nrun `make build`"},
		{OldString: "It's easy", NewString: "It is easy"},
	})
	if err != nil {
		t.Fatalf("PatchFile: %v", err)
	}
	want := "## Setup\nrun `make build`\n\n## Usage\nIt is easy\n"
	if got := readBack(t, p); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDuplicateHeadingWarning(t *testing.T) {
	doc := "# Tool\n\n## Setup\nrun it\n\n```sh\n# not a heading\n```\n\n### Example\na\n\n### Example\nb\n"
	p := writeTemp(t, doc)

	msg, err := EditFile(p, "run it", "run it\n\n## Setup\nagain", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, `"## setup" (2 times)`) {
		t.Errorf("new duplicate not reported: %q", msg)
	}

	// Already-repeated headings and fenced "# comments" are not reported.
	p = writeTemp(t, doc)
	msg, err = PatchFile(p, []PatchEdit{{OldString: "run it", NewString: "run it now"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(msg, "warning") {
		t.Errorf("unexpected warning: %q", msg)
	}

	msg, err = WriteFile(p, doc+"\n## Setup\ncopy\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "merge the new text into the existing section") {
		t.Errorf("WriteFile did not warn: %q", msg)
	}

	// Not Markdown: no check.
	if w := duplicateHeadingWarning("main.go", "", "# a\n# a\n"); w != "" {
		t.Errorf("non-Markdown file warned: %q", w)
	}
}
