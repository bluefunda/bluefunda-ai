package mcp

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A server's stderr follows the current sink, including for a process started before the
// switch — nothing it logs may reach the terminal while the TUI is drawing.
func TestStderrFollowsSink(t *testing.T) {
	var buf bytes.Buffer
	prev := SetStderr(&buf)
	t.Cleanup(func() { SetStderr(prev) })

	cmd := exec.Command("sh", "-c", "echo server log line >&2")
	cmd.Stderr = stderrWriter{}
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "server log line") {
		t.Fatalf("stderr not routed to the sink: %q", buf.String())
	}
}

func TestSetStderrRestoreAndDiscard(t *testing.T) {
	var a bytes.Buffer
	prev := SetStderr(&a)
	if got := SetStderr(nil); got != &a {
		t.Fatalf("SetStderr returned %v, want the previous sink", got)
	}
	if _, err := (stderrWriter{}).Write([]byte("dropped")); err != nil {
		t.Fatalf("nil sink must discard without error: %v", err)
	}
	if a.Len() != 0 {
		t.Fatal("write after SetStderr(nil) reached the old sink")
	}
	SetStderr(prev)
	if prev != os.Stderr {
		t.Skip("default sink changed by another test")
	}
}
