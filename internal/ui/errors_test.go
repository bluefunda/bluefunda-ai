package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func grpcErr(code codes.Code, msg string) error {
	return status.Error(code, msg)
}

func TestRewriteError_Nil(t *testing.T) {
	if got := RewriteError(nil); got != "" {
		t.Errorf("expected empty string for nil error, got %q", got)
	}
}

func TestRewriteError_NonGRPC(t *testing.T) {
	err := errors.New("plain error")
	got := RewriteError(err)
	if got != "plain error" {
		t.Errorf("expected 'plain error', got %q", got)
	}
}

func TestRewriteError_Unauthenticated(t *testing.T) {
	got := RewriteError(grpcErr(codes.Unauthenticated, "token expired"))
	if !strings.Contains(got, "bai login") {
		t.Errorf("expected login hint, got %q", got)
	}
}

func TestRewriteError_PermissionDenied(t *testing.T) {
	got := RewriteError(grpcErr(codes.PermissionDenied, "forbidden"))
	if !strings.Contains(got, "subscription") {
		t.Errorf("expected subscription message, got %q", got)
	}
}

func TestRewriteError_Unavailable(t *testing.T) {
	got := RewriteError(grpcErr(codes.Unavailable, "connection refused"))
	if !strings.Contains(got, "bai doctor") {
		t.Errorf("expected doctor hint, got %q", got)
	}
}

func TestRewriteError_ResourceExhausted(t *testing.T) {
	got := RewriteError(grpcErr(codes.ResourceExhausted, "too many requests"))
	if !strings.Contains(got, "Rate limited") {
		t.Errorf("expected rate limit message, got %q", got)
	}
}

func TestRewriteError_DeadlineExceeded(t *testing.T) {
	got := RewriteError(grpcErr(codes.DeadlineExceeded, "timeout"))
	if !strings.Contains(got, "timed out") {
		t.Errorf("expected timeout message, got %q", got)
	}
}

func TestRewriteError_Internal_ContextLength(t *testing.T) {
	got := RewriteError(grpcErr(codes.Internal, "context length exceeded"))
	if !strings.Contains(got, "Context window") {
		t.Errorf("expected context window message, got %q", got)
	}
}

func TestRewriteError_Internal_Generic(t *testing.T) {
	got := RewriteError(grpcErr(codes.Internal, "something went wrong"))
	if !strings.Contains(got, "Internal server error") {
		t.Errorf("expected internal server error message, got %q", got)
	}
}

func TestRewriteError_Canceled(t *testing.T) {
	got := RewriteError(grpcErr(codes.Canceled, "request canceled"))
	if !strings.Contains(got, "canceled") {
		t.Errorf("expected canceled message, got %q", got)
	}
}

func TestRewriteError_Unknown_WithMessage(t *testing.T) {
	got := RewriteError(grpcErr(codes.NotFound, "resource not found"))
	if !strings.Contains(got, "resource not found") {
		t.Errorf("expected message passthrough, got %q", got)
	}
}

// The Anthropic spend-limit error as bai showed it (cai-bff passes the cause).
const spendLimitErr = `LLM error: anthropic: POST "https://api.anthropic.com/v1/messages": 400 Bad Request (Request-ID: req_011ChYqjBQ1eaC7TVsoFViDk) (Workspace-ID: wrkspc_0177dhpHKgNiV9JqCTjqhMDj) {"type":"error","error":{"type":"invalid_request_error","message":"You have reached your specified API usage limits. You will regain access on 2026-12-01 at 00:00 UTC."},"request_id":"req_011ChYqjBQ1eaC7TVsoFViDk"}: invalid request`

func TestProviderError_UsageLimitSaysWhenToRetry(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+30*60)
	cases := []struct {
		now  time.Time
		when string
	}{
		{time.Date(2026, 11, 30, 14, 46, 0, 0, ist), "tomorrow 5:30 AM"},
		{time.Date(2026, 12, 1, 2, 0, 0, 0, ist), "today 5:30 AM"},
		{time.Date(2026, 11, 28, 9, 0, 0, 0, ist), "Dec 1, 5:30 AM"},
	}
	for _, c := range cases {
		want := "API usage limit reached · try again " + c.when + " · or switch model with /model"
		got := providerError(spendLimitErr, c.now)
		if got != want {
			t.Errorf("now %s:\n got  %q\n want %q", c.now, got, want)
		}
		if again := providerError(got, c.now); again != got {
			t.Errorf("rewriting twice changed it: %q", again)
		}
	}
}

func TestProviderError_OtherProviderErrorsAreShort(t *testing.T) {
	cases := map[string]string{
		`LLM error: anthropic: 529 {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`:                                         "The model is overloaded · try again in a moment, or switch with /model",
		`LLM error: openai: 429 Too Many Requests`:                                                                                                      "Rate limited by the model provider · try again shortly",
		`LLM error: openai: POST "https://api.openai.com/v1/chat": 400 {"error":{"message":"Invalid \"tools\" schema","type":"invalid_request_error"}}`: `openai: Invalid "tools" schema`,
		"plain error": "plain error",
	}
	for raw, want := range cases {
		if got := providerError(raw, time.Now()); got != want {
			t.Errorf("providerError(%q)\n got  %q\n want %q", raw, got, want)
		}
	}
	long := strings.Repeat("x", 500)
	if got := providerError(long, time.Now()); len([]rune(got)) != maxErrorLen {
		t.Errorf("long errors should be cut to %d runes, got %d", maxErrorLen, len([]rune(got)))
	}
}

func TestRewriteError_NonGRPCProviderError(t *testing.T) {
	got := RewriteError(errors.New(spendLimitErr))
	if !strings.HasPrefix(got, "API usage limit reached · try again ") {
		t.Errorf("got %q", got)
	}
}
