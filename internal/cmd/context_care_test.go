package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

func TestEstimateTokensCountsImagesStillSent(t *testing.T) {
	text := []codeMessage{{Role: "user", Content: strings.Repeat("a", 400)}} // ~100 tokens
	withImage := []codeMessage{{Role: "user", Content: strings.Repeat("a", 400), Images: []codeImage{{MediaType: "image/png", Data: "x"}}}}
	if got := estimateTokens(withImage) - estimateTokens(text); got != imageTokenEstimate {
		t.Fatalf("an image adds %d tokens to the estimate, want %d", got, imageTokenEstimate)
	}
}

func TestKeepTaskWhileTrimmingKeepsTheFirstRequest(t *testing.T) {
	history := []codeMessage{{Role: "system", Content: "rules"}, {Role: "user", Content: "Add a pie chart to the project page"}}
	for i := 0; i < 40; i++ {
		history = append(history,
			codeMessage{Role: "assistant", Content: strings.Repeat("x", 4000)},
			codeMessage{Role: "user", Content: "still not visible"})
	}
	out := keepTaskWhileTrimming(history, 5_000)
	joined := ""
	for _, m := range out {
		joined += m.Content + "\n"
	}
	if !strings.Contains(joined, "Add a pie chart to the project page") {
		t.Fatal("the summary input lost the session's first request")
	}
	if estimateTokens(out) > 5_000+500 {
		t.Fatalf("trimmed input is %d tokens, want about 5000", estimateTokens(out))
	}
	if out[0].Content != "rules" {
		t.Fatal("system messages stay first")
	}
}

// stalledStream sends one chunk, then nothing until its context is cancelled.
type stalledStream struct {
	ctx  context.Context
	sent bool
}

func (s *stalledStream) Recv() (*pb.ChatEvent, error) {
	if !s.sent {
		s.sent = true
		return &pb.ChatEvent{Type: "content", Content: "working on it"}, nil
	}
	<-s.ctx.Done()
	return nil, s.ctx.Err()
}

func TestPumpCodeStreamStopsAStalledStream(t *testing.T) {
	t.Setenv("BAI_STREAM_IDLE_TIMEOUT", "50ms")
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan tui.StreamEvent, 16)
	done := make(chan error, 1)
	go func() {
		_, text, _, err := pumpCodeStream(&stalledStream{ctx: ctx}, cancel, ch)
		if text != "working on it" {
			err = errors.New("lost the text streamed before the stall: " + text)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errStreamIdle) {
			t.Fatalf("want errStreamIdle, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a stalled stream was not stopped")
	}
}

func TestStreamIdleTimeoutDefault(t *testing.T) {
	t.Setenv("BAI_STREAM_IDLE_TIMEOUT", "")
	if got := streamIdleTimeout(); got != 2*time.Minute {
		t.Fatalf("default idle timeout = %v, want 2m", got)
	}
	t.Setenv("BAI_STREAM_IDLE_TIMEOUT", "nonsense")
	if got := streamIdleTimeout(); got != 2*time.Minute {
		t.Fatalf("a bad value falls back to 2m, got %v", got)
	}
}
