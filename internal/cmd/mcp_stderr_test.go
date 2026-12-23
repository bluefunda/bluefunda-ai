package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bluefunda/bluefunda-ai/internal/mcp"
)

// While the TUI is up, MCP server stderr goes to ~/.bai/logs/mcp.log, not the terminal; the
// previous sink comes back afterwards.
func TestRouteMCPStderrToLog(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	restore := routeMCPStderrToLog()
	probe := mcp.SetStderr(nil) // read the current sink, then put it back
	mcp.SetStderr(probe)
	if _, err := probe.Write([]byte("noisy server line\n")); err != nil {
		t.Fatal(err)
	}
	restore()

	data, err := os.ReadFile(filepath.Join(home, ".bai", "logs", "mcp.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "noisy server line") {
		t.Fatalf("log = %q", data)
	}
	if after := mcp.SetStderr(nil); after != os.Stderr {
		t.Errorf("sink after restore = %v, want os.Stderr", after)
	}
	mcp.SetStderr(os.Stderr)
}
