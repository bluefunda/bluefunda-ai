package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

// /btw asks the model a quick side question about the conversation so far,
// as in Claude Code: no tools, nothing added to the session's history, and it
// may run while a turn is streaming.
//
// It never touches the session's history: the question goes out with a copy
// of the last published snapshot (historySnapshot) and the answer comes back
// only as a TUI notice, so neither later turns, the session file nor /retry
// see it. On the wire it uses a fresh chat ID per question with
// is_new_chat=false: the BFF keys anything it records (titles, chat list,
// per-chat state) by chat_id, so a throwaway ID keeps the side question out
// of the session's server-side chat, and not flagging it new keeps it from
// being started as a chat of its own (which would get a title and show in
// the chat list). The CLI sends the full history in every request, so the
// server needs nothing stored under the ID to answer.

// btwInstruction frames the side question for the model.
const btwInstruction = "[Side question from the user — answer it and nothing else.]\n" +
	"Answer briefly (a few sentences at most) from what you already know of this conversation. " +
	"You have no tools in this reply and must not take, plan or offer any actions; " +
	"don't continue the main task. If the conversation doesn't tell you, say so.\n\nQuestion: "

// btwPendingReply stands in for the reply to a request still being worked
// on, so the side question doesn't follow another user message directly.
const btwPendingReply = "[Still working on the request above; no reply yet.]"

// btwTimeout bounds one side question.
const btwTimeout = 2 * time.Minute

// btwHistory is what a side question sends: a copy of history plus the
// framed question. history itself is never modified.
func btwHistory(history []codeMessage, question string) []codeMessage {
	out := make([]codeMessage, 0, len(history)+2)
	out = append(out, history...)
	if n := len(out); n > 0 && out[n-1].Role == "user" {
		out = append(out, codeMessage{Role: "assistant", Content: btwPendingReply})
	}
	return append(out, codeMessage{Role: "user", Content: btwInstruction + strings.TrimSpace(question)})
}

// askBtw sends one side question with no tool schemas under a throwaway
// chat ID and returns the model's answer.
func askBtw(conn *caigrpc.Conn, model string, history []codeMessage, question string) (string, error) {
	req := buildCodeRequest(uuid.New().String(), model, "", btwHistory(history, question), false)
	ctx, cancel := context.WithTimeout(context.Background(), btwTimeout)
	defer cancel()
	stream, err := conn.Client.Chat(ctx, req)
	if err != nil {
		return "", err
	}
	var buf strings.Builder
	tf := &tui.ExportedThinkFilter{}
	for {
		ev, recvErr := stream.Recv()
		if recvErr != nil {
			if !errors.Is(recvErr, io.EOF) {
				return "", fmt.Errorf("btw: %w", recvErr)
			}
			break
		}
		switch ev.GetType() {
		case "content", "stream_chunk":
			buf.WriteString(tf.Filter(ev.GetContent()))
		case "done", "stream_end":
			buf.WriteString(tf.Flush())
			return finishBtw(buf.String())
		case "error", "stream_error":
			return "", fmt.Errorf("btw: %s", ev.GetError())
		case "rate_limited":
			msg := ev.GetContent()
			if msg == "" {
				msg = "you've reached your usage limit"
			}
			return "", errors.New(msg)
		}
	}
	buf.WriteString(tf.Flush())
	return finishBtw(buf.String())
}

func finishBtw(answer string) (string, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return "", errors.New("no answer")
	}
	return answer, nil
}

// historySnapshot is a copy of the session's history that other goroutines
// can read while a turn owns the live one: /btw reads it, and the footer
// reads its token estimate. The turn publishes it when the history changes
// at a turn's start and end, after /compact and after /rewind.
type historySnapshot struct {
	mu      sync.Mutex
	history []codeMessage
	tokens  int
}

func (s *historySnapshot) publish(history []codeMessage) {
	cp := append([]codeMessage(nil), history...)
	tokens := estimateTokens(cp)
	s.mu.Lock()
	s.history, s.tokens = cp, tokens
	s.mu.Unlock()
}

func (s *historySnapshot) get() []codeMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.history
}

func (s *historySnapshot) estimate() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokens
}
