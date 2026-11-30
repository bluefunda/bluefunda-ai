package grpc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// tokenCommandTimeout bounds one run of the token command.
const tokenCommandTimeout = 30 * time.Second

// tokenRefreshBefore is how long before a token's expiry the command is run
// again; tokens without an exp claim are re-fetched after tokenUnknownTTL.
const (
	tokenRefreshBefore = time.Minute
	tokenUnknownTTL    = 5 * time.Minute
)

// CommandTokens returns a token function backed by a shell command that
// prints an access token (BAI_TOKEN_COMMAND, like Claude Code's
// apiKeyHelper). It is for headless runs that outlive one token, e.g. a
// server runner whose service token lasts minutes: the command is run again
// shortly before the token's exp. Use it with NewFuncTokenSource.
func CommandTokens(command string) func() (string, error) {
	t := &commandTokens{command: command, now: time.Now, run: runTokenCommand}
	return t.get
}

type commandTokens struct {
	command string
	now     func() time.Time
	run     func(command string) (string, error)

	mu     sync.Mutex
	token  string
	expiry time.Time
}

func (t *commandTokens) get() (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token != "" && t.now().Before(t.expiry.Add(-tokenRefreshBefore)) {
		return t.token, nil
	}
	tok, err := t.run(t.command)
	if err != nil {
		return "", err
	}
	t.token = tok
	if exp, ok := jwtExpiry(tok); ok {
		t.expiry = exp
	} else {
		t.expiry = t.now().Add(tokenUnknownTTL + tokenRefreshBefore)
	}
	return t.token, nil
}

func runTokenCommand(command string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), tokenCommandTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "sh", "-c", command).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("token command failed: %v: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("token command failed: %w", err)
	}
	tok := strings.TrimSpace(string(out))
	if tok == "" {
		return "", errors.New("token command printed no token")
	}
	return tok, nil
}

// jwtExpiry reads the exp claim of a JWT without verifying it; the server
// verifies the token, this only decides when to fetch the next one.
func jwtExpiry(tok string) (time.Time, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(payload, &claims) != nil || claims.Exp == 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.Exp, 0), true
}
