package cmd

import (
	"io"
	"strings"
	"testing"
	"time"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

func TestPartialJSONString(t *testing.T) {
	cases := []struct {
		name, in string
		keys     []string
		want     string
	}{
		{"complete", `{"path":"src/a.js","content":"x"}`, []string{"path"}, "src/a.js"},
		{"cut inside value", `{"path":"src/compo`, []string{"path"}, "src/compo"},
		{"cut before value", `{"path":`, []string{"path"}, ""},
		{"cut after key", `{"pa`, []string{"path"}, ""},
		{"spaces", "{ \"file_path\" :\n \"a/b.go\" }", []string{"path", "file_path"}, "a/b.go"},
		{"escapes", `{"command":"echo \"hi\"\\n","x":1}`, []string{"command"}, `echo "hi"\n`},
		{"newline escape", `{"command":"go vet\nmake"}`, []string{"command"}, "go vet\nmake"},
		{"unicode escape", `{"path":"café.txt"}`, []string{"path"}, "café.txt"},
		{"cut escape", `{"path":"a\`, []string{"path"}, "a"},
		{"cut unicode escape", `{"path":"a\u00`, []string{"path"}, "a"},
		{"value reading like a key", `{"content":"\"path\" is here","path":"x.go"}`, []string{"path"}, "x.go"},
		{"non-string value", `{"path":42}`, []string{"path"}, ""},
		{"empty", ``, []string{"path"}, ""},
		{"not json", `garbage "path"`, []string{"path"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := partialJSONString(c.in, c.keys...); got != c.want {
				t.Errorf("partialJSONString(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestDescribeToolCallProgress(t *testing.T) {
	big := `{"path":"src/components/ProjectDetail.js","content":"` + strings.Repeat("x", 2100) + `"`
	cases := []struct {
		name, tool, args, want string
	}{
		{"edit with path and size", "edit_file", big, "writing · edit_file src/components/ProjectDetail.js (2.1 KB)"},
		{"bash command", "bash", `{"command":"go test ./...`, "running · bash: go test ./..."},
		{"multi-line command", "bash", `{"command":"make fmt\nmake test"}`, "running · bash: make fmt …"},
		{"path not streamed yet", "write_file", `{"pa`, "writing · write_file (4 B)"},
		{"no args yet", "read_file", ``, "writing · read_file"},
		{"file_path key", "notebook_edit", `{"file_path":"n.ipynb"}`, "writing · notebook_edit n.ipynb (23 B)"},
		{"no name, no command", "", `{"x":`, "writing"},
		{"command without name", "", `{"command":"ls"}`, "running · bash: ls"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := describeToolCallProgress(c.tool, c.args); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestToolCallProgressThrottles(t *testing.T) {
	clock := time.Unix(0, 0)
	p := newToolCallProgress()
	p.now = func() time.Time { return clock }

	status, ok := p.add(`{"index":0,"id":"c1","name":"edit_file","arguments":"{\"path\":\"a.go\",\"content\":\""}`)
	if !ok || status != "writing · edit_file a.go (26 B)" {
		t.Fatalf("first fragment: %q %v", status, ok)
	}
	if _, ok := p.add(`{"index":0,"arguments":"more text"}`); ok {
		t.Fatal("a size-only change inside the interval should not redraw")
	}
	clock = clock.Add(toolCallProgressInterval)
	if status, ok := p.add(`{"index":0,"arguments":"!"}`); !ok || !strings.Contains(status, "(36 B)") {
		t.Fatalf("after the interval the size should update: %q %v", status, ok)
	}
	// A new call shows at once.
	if status, ok := p.add(`{"index":1,"id":"c2","name":"bash","arguments":"{\"command\":\"go vet"}`); !ok || status != "running · bash: go vet" {
		t.Fatalf("new call: %q %v", status, ok)
	}
	// A new id at a used index starts a fresh call.
	clock = clock.Add(time.Second)
	if status, ok := p.add(`{"index":0,"id":"c3","name":"read_file","arguments":""}`); !ok || status != "writing · read_file" {
		t.Fatalf("reused index: %q %v", status, ok)
	}
	if _, ok := p.add(`not json`); ok {
		t.Fatal("bad data should be ignored")
	}
}

// eventStream replays events, then io.EOF.
type eventStream struct{ events []*pb.ChatEvent }

func (s *eventStream) Recv() (*pb.ChatEvent, error) {
	if len(s.events) == 0 {
		return nil, io.EOF
	}
	ev := s.events[0]
	s.events = s.events[1:]
	return ev, nil
}

func TestPumpCodeStreamReportsToolCallsBeingWritten(t *testing.T) {
	stream := &eventStream{events: []*pb.ChatEvent{
		{Type: "tool_call_delta", Data: `{"index":0,"id":"c1","name":"bash","arguments":"{\"command\":\"go te"}`},
		{Type: "tool_call_delta", Data: `{"index":0,"arguments":"st ./...\"}"}`},
		{Type: "tool_call", Data: `{"id":"c1","name":"bash","arguments":"{\"command\":\"go test ./...\"}"}`},
		{Type: "done"},
	}}
	ch := make(chan tui.StreamEvent, 16)
	calls, _, _, err := pumpCodeStream(stream, func() {}, ch)
	close(ch)
	if err != nil || len(calls) != 1 {
		t.Fatalf("calls %v, err %v", calls, err)
	}
	var writing []string
	for ev := range ch {
		if ev.Kind == "tool_writing" {
			writing = append(writing, ev.Summary)
		}
	}
	if len(writing) != 2 || writing[0] != "running · bash: go te" || writing[1] != "running · bash: go test ./..." {
		t.Fatalf("tool_writing events = %q", writing)
	}
}
