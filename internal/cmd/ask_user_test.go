package cmd

import (
	"strings"
	"testing"

	"github.com/bluefunda/bluefunda-ai/internal/tools"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

// askUserWith runs askUser with a consumer that answers every question.
func askUserWith(t *testing.T, args, answer string) (string, tui.StreamEvent) {
	t.Helper()
	ch := make(chan tui.StreamEvent, 4)
	got := make(chan tui.StreamEvent, 1)
	go func() {
		for ev := range ch {
			if ev.Kind == "question" {
				got <- ev
				ev.AnswerCh <- answer
			}
		}
	}()
	res := askUser(ui.ToolCallEvent{ID: "t1", Name: tools.AskUserTool, Arguments: args}, ch)
	close(ch)
	return res, <-got
}

func TestAskUser_Answered(t *testing.T) {
	res, ev := askUserWith(t, `{"question":"Which repo?","options":["cai-gw","odata-mcp"]}`, "odata-mcp")
	if ev.Question != "Which repo?" || len(ev.Options) != 2 {
		t.Errorf("question event = %+v", ev)
	}
	if res != "The user answered: odata-mcp" {
		t.Errorf("result = %q", res)
	}
}

func TestAskUser_Unanswered(t *testing.T) {
	res, _ := askUserWith(t, `{"question":"Which?","options":["a","b"]}`, "")
	if !strings.Contains(res, "skipped") {
		t.Errorf("result = %q, want the skipped note", res)
	}
}
