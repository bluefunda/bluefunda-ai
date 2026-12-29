package cmd

import "github.com/bluefunda/bluefunda-ai/internal/ui/tui"

// opusModel is the strongest (and slowest) code model alias. bai sends it to
// the router as is; the default escalation target.
const opusModel = "opus"

// aliasModels are the aliases bai offers next to the server's model list
// (/model, bai model list), each with a short label.
var aliasModels = []tui.ModelInfo{
	{Name: opusModel, OwnedBy: "Opus — strongest, slowest"},
}

// withAliasModels appends the aliases the server list doesn't already have.
func withAliasModels(items []tui.ModelInfo) []tui.ModelInfo {
	have := make(map[string]bool, len(items))
	for _, it := range items {
		have[it.Name] = true
	}
	for _, a := range aliasModels {
		if !have[a.Name] {
			items = append(items, a)
		}
	}
	return items
}
