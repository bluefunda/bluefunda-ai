package cmd

import (
	"os"
	"path/filepath"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/mcp"
)

// mcpLogPath is where MCP server stderr goes while the TUI is on screen: ~/.bai/logs/mcp.log.
func mcpLogPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, app.Current().Dir, "logs", "mcp.log")
}

// routeMCPStderrToLog sends MCP server stderr to mcpLogPath (appending) and returns a func
// that restores the previous sink. If the log can't be opened, the output is discarded
// rather than written over the TUI.
func routeMCPStderrToLog() (restore func()) {
	var f *os.File
	if p := mcpLogPath(); p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err == nil {
			f, _ = os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		}
	}
	var prev = mcp.SetStderr(nil)
	if f != nil {
		mcp.SetStderr(f)
	}
	return func() {
		mcp.SetStderr(prev)
		if f != nil {
			_ = f.Close()
		}
	}
}
