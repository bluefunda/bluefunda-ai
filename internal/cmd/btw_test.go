package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
)

// TestAskBtw_NoToolsThrowawayChatHistoryUntouched checks what a /btw side
// question sends: no tool schemas, a fresh chat ID that isn't flagged new,
// the conversation plus the framed question — and that the session's own
// history is left exactly as it was.
func TestAskBtw_NoToolsThrowawayChatHistoryUntouched(t *testing.T) {
	bff := &scriptedBFF{replies: [][]*pb.ChatEvent{
		{{Type: "content", Content: "<think>hmm</think>  It was "}, {Type: "content", Content: "42."}, {Type: "done"}},
	}}
	conn := startScriptedBFF(t, bff)

	history := make([]codeMessage, 2, 8) // spare capacity: an append would show
	history[0] = codeMessage{Role: "user", Content: "what is the answer?"}
	history[1] = codeMessage{Role: "assistant", Content: "It is 42."}
	before := append([]codeMessage(nil), history...)

	answer, err := askBtw(conn, "sonnet", history, "what did you say?")
	if err != nil {
		t.Fatalf("askBtw: %v", err)
	}
	if answer != "It was 42." {
		t.Errorf("answer = %q", answer)
	}

	if spare := history[:cap(history)][2]; len(history) != len(before) || spare.Role != "" || spare.Content != "" {
		t.Fatal("askBtw wrote into the session history")
	}
	for i := range before {
		if history[i].Content != before[i].Content || history[i].Role != before[i].Role {
			t.Fatalf("history[%d] changed: %+v", i, history[i])
		}
	}

	req := bff.reqs[0]
	if _, err := uuid.Parse(req.GetChatId()); err != nil {
		t.Errorf("chat ID %q should be a fresh UUID", req.GetChatId())
	}
	if req.GetIsNewChat() {
		t.Error("a side question must not start a new chat")
	}
	if req.GetModel() != "cli/sonnet" {
		t.Errorf("model = %q", req.GetModel())
	}
	var payload cliCodePayload
	if err := json.Unmarshal([]byte(req.GetPrompt()), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Tools != "" {
		t.Errorf("tools = %q, want none", payload.Tools)
	}
	sent := payload.History
	if len(sent) != 3 || sent[2].Role != "user" ||
		!strings.Contains(sent[2].Content, "what did you say?") || !strings.Contains(sent[2].Content, "no tools") {
		t.Errorf("sent history = %+v, want the conversation plus the framed question", sent)
	}
}

func TestAskBtw_ChatIDDiffersPerQuestion(t *testing.T) {
	bff := &scriptedBFF{replies: [][]*pb.ChatEvent{textReply("a"), textReply("b")}}
	conn := startScriptedBFF(t, bff)
	for range 2 {
		if _, err := askBtw(conn, "", nil, "q"); err != nil {
			t.Fatal(err)
		}
	}
	if bff.reqs[0].GetChatId() == bff.reqs[1].GetChatId() {
		t.Error("each side question should use its own chat ID")
	}
}

func TestAskBtw_Errors(t *testing.T) {
	bff := &scriptedBFF{replies: [][]*pb.ChatEvent{
		{{Type: "error", Error: "nope"}},
		{{Type: "done"}},
	}}
	conn := startScriptedBFF(t, bff)
	if _, err := askBtw(conn, "", nil, "q"); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("error event: err = %v", err)
	}
	if _, err := askBtw(conn, "", nil, "q"); err == nil {
		t.Error("an empty answer should be an error")
	}
}

func TestBtwHistory_MidTurn(t *testing.T) {
	// Mid-turn the snapshot ends with the user's prompt; a stand-in reply
	// keeps the side question from following it directly.
	history := []codeMessage{{Role: "user", Content: "fix the bug"}}
	got := btwHistory(history, "  which bug?  ")
	if len(got) != 3 || got[1].Role != "assistant" || got[1].Content != btwPendingReply || got[2].Role != "user" {
		t.Fatalf("btwHistory = %+v", got)
	}
	if !strings.HasSuffix(got[2].Content, "Question: which bug?") {
		t.Errorf("question = %q", got[2].Content)
	}
	if len(history) != 1 {
		t.Error("btwHistory modified its input")
	}
}

func TestHistorySnapshot(t *testing.T) {
	var s historySnapshot
	history := []codeMessage{{Role: "user", Content: strings.Repeat("x", 400)}}
	s.publish(history)
	history[0].Content = "changed"
	if got := s.get(); got[0].Content == "changed" {
		t.Error("snapshot should be a copy")
	}
	if s.estimate() != 100 {
		t.Errorf("estimate = %d, want 100", s.estimate())
	}
}
