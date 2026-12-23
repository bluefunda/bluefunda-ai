package cmd

import (
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

// takeSteering is how the agent loop reads messages typed while it works
// (tui.TakeSteering in the TUI). A variable so tests can feed it.
var takeSteering = tui.TakeSteering

// injectSteering appends the messages typed while the turn worked to history
// as user messages, at a step boundary (after a round's tool results, before
// the next model request, never while an approval prompt waits), and tells
// the TUI which ones it took. It reports whether any were added.
func injectSteering(history []codeMessage, ch chan<- tui.StreamEvent) ([]codeMessage, bool) {
	items := takeSteering()
	if len(items) == 0 {
		return history, false
	}
	ids := make([]int, 0, len(items))
	for _, it := range items {
		text, mentioned := expandMentions(it.Text)
		images, err := collectImages(it.Images, nil, mentioned)
		if err != nil {
			ch <- tui.StreamEvent{Kind: "usage_warning", ErrMsg: "image left out of your message: " + err.Error()}
			images = nil
		}
		history = append(history, codeMessage{Role: "user", Content: text, Images: images})
		ids = append(ids, it.ID)
	}
	ch <- tui.StreamEvent{Kind: "steered", SteerIDs: ids}
	return history, true
}
