package cmd

import (
	"fmt"
	"strings"

	"github.com/bluefunda/bluefunda-ai/internal/ui"
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

// allowFolderOption is the answer that lets bai work in a folder outside the workspace.
const allowFolderOption = "Allow for this session"

// outsideRootApprover asks, through the same question box as ask_user, whether bai may work in
// dir for the rest of the session. Headless runs answer "" at once, which declines.
func outsideRootApprover(tc ui.ToolCallEvent, ch chan<- tui.StreamEvent) func(dir string) bool {
	return func(dir string) bool {
		answerCh := make(chan string, 1)
		ch <- tui.StreamEvent{
			Kind:     "question",
			ToolID:   tc.ID,
			ToolName: tc.Name,
			Question: fmt.Sprintf("Allow bai to work in %s for this session?", dir),
			Options:  []string{allowFolderOption, "No"},
			AnswerCh: answerCh,
		}
		return isAllowFolderAnswer(<-answerCh)
	}
}

func isAllowFolderAnswer(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == strings.ToLower(allowFolderOption) || a == "y" || a == "yes" || strings.HasPrefix(a, "allow")
}
