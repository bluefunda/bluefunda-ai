package tools

import (
	"strings"
	"testing"
)

func TestParseAskUser(t *testing.T) {
	a, err := ParseAskUser(`{"question":" Which? ","options":["a"," ","b","c","d","e"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if a.Question != "Which?" || strings.Join(a.Options, ",") != "a,b,c,d" {
		t.Errorf("got %+v", a)
	}
	if _, err := ParseAskUser(`{"options":["a"]}`); err == nil {
		t.Error("missing question: want error")
	}
}

func TestAskUser_HeadlessAndResult(t *testing.T) {
	if got, _ := Execute(AskUserTool, `{"question":"q?","options":["a","b"]}`); got != NoUserAnswer {
		t.Errorf("Execute = %q, want NoUserAnswer", got)
	}
	if got := AskUserResult("cai-gw"); got != "The user answered: cai-gw" {
		t.Errorf("AskUserResult = %q", got)
	}
	if got := AskUserResult(""); !strings.Contains(got, "skipped") {
		t.Errorf("skipped result = %q", got)
	}
	if !IsReadOnlyTool(AskUserTool) || NeedsApproval(AskUserTool) {
		t.Error("ask_user must be read-only and need no approval")
	}
}
