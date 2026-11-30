package ui

import (
	"regexp"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// RewriteError converts raw gRPC status errors into user-actionable messages.
// Non-gRPC errors pass through unchanged.
func RewriteError(err error) string {
	if err == nil {
		return ""
	}
	st, ok := status.FromError(err)
	if !ok {
		return ProviderError(err.Error())
	}
	switch st.Code() {
	case codes.Unauthenticated:
		return "Not authenticated. Run: " + app.Current().Name + " login"
	case codes.PermissionDenied:
		return "Access denied. Your subscription may not include this feature."
	case codes.Unavailable:
		return "Cannot reach BlueFunda. Check your network or run: bai doctor"
	case codes.ResourceExhausted:
		return "Rate limited by the server. Wait a moment and try again."
	case codes.DeadlineExceeded:
		return "Request timed out. The server may be busy — try again shortly."
	case codes.Internal:
		msg := st.Message()
		if strings.Contains(strings.ToLower(msg), "context length") ||
			strings.Contains(strings.ToLower(msg), "context window") ||
			strings.Contains(strings.ToLower(msg), "token") {
			return "Context window exceeded. Start a new session with: bai --new"
		}
		return "Internal server error: " + ProviderError(msg)
	case codes.Canceled:
		return "Request canceled."
	default:
		if msg := st.Message(); msg != "" {
			return ProviderError(msg)
		}
		return err.Error()
	}
}

var (
	// "...You will regain access on 2026-12-01 at 00:00 UTC."
	regainAccessRE = regexp.MustCompile(`regain access on (\d{4}-\d{2}-\d{2}) at (\d{2}:\d{2}) UTC`)
	// The "message" field of a provider's JSON error body.
	providerMessageRE = regexp.MustCompile(`"message"\s*:\s*"((?:[^"\\]|\\.)*)"`)
	// "LLM error: anthropic: POST ..." → "anthropic"
	providerNameRE = regexp.MustCompile(`(?i)llm error:\s*([a-z0-9_-]+):`)
)

const usageLimitMsg = "API usage limit reached"

// maxErrorLen caps the one-line error shown for an unrecognised provider error.
const maxErrorLen = 200

// ProviderError turns a model provider's raw error (often an HTTP dump with
// a JSON body) into one short line, as Claude Code does: a usage or spend
// limit says when to try again, overload and rate limits say to wait, and
// anything else is cut to the provider's own message.
func ProviderError(raw string) string {
	return providerError(raw, time.Now())
}

// providerError formats times in now's location, relative to now's day.
func providerError(raw string, now time.Time) string {
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(raw, usageLimitMsg): // already rewritten
		return raw
	case strings.Contains(lower, "usage limit") || strings.Contains(lower, "spend limit") ||
		strings.Contains(lower, "credit balance is too low"):
		msg := usageLimitMsg
		if m := regainAccessRE.FindStringSubmatch(raw); m != nil {
			if t, err := time.Parse("2006-01-02 15:04", m[1]+" "+m[2]); err == nil {
				msg += " · try again " + retryWhen(t, now)
			}
		}
		return msg + " · or switch model with /model"
	case strings.Contains(lower, "overloaded"):
		return "The model is overloaded · try again in a moment, or switch with /model"
	case strings.Contains(lower, "rate_limit") || strings.Contains(lower, "429"):
		return "Rate limited by the model provider · try again shortly"
	}
	m := providerMessageRE.FindStringSubmatch(raw)
	if m == nil {
		return truncateError(raw)
	}
	msg := strings.ReplaceAll(m[1], `\"`, `"`)
	if p := providerNameRE.FindStringSubmatch(raw); p != nil {
		msg = p[1] + ": " + msg
	}
	return truncateError(msg)
}

// retryWhen says when to try again as Claude Code does: "today 5:30 PM",
// "tomorrow 5:30 AM", or "Dec 3, 5:30 AM" further out.
func retryWhen(t, now time.Time) string {
	t = t.In(now.Location())
	clock := t.Format("3:04 PM")
	ty, tm, td := t.Date()
	day := time.Date(ty, tm, td, 0, 0, 0, 0, now.Location())
	ny, nm, nd := now.Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, now.Location())
	switch {
	case day.Equal(today):
		return "today " + clock
	case day.Equal(today.AddDate(0, 0, 1)): // not +24h: DST days differ
		return "tomorrow " + clock
	default:
		return t.Format("Jan 2, ") + clock
	}
}

func truncateError(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxErrorLen {
		return string(r[:maxErrorLen-1]) + "…"
	}
	return s
}
