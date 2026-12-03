package cmd

import (
	"strings"
	"testing"
	"time"
)

func TestResetLabel(t *testing.T) {
	now := time.Now()
	if got := resetLabel(0, now); got != "" {
		t.Errorf("unknown reset = %q, want empty", got)
	}
	if got := resetLabel(now.Add(-time.Minute).Unix(), now); got != "" {
		t.Errorf("past reset = %q, want empty", got)
	}
	at := now.Add(2*time.Hour + 14*time.Minute)
	got := resetLabel(at.Unix(), now)
	if !strings.HasPrefix(got, "in 2h 14m (at ") {
		t.Errorf("reset = %q, want prefix %q", got, "in 2h 14m (at ")
	}
	if got := resetLabel(now.Add(9*time.Minute).Unix(), now); !strings.HasPrefix(got, "in 9m (at ") {
		t.Errorf("short reset = %q", got)
	}
}
