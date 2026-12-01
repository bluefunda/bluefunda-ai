package grpc

import (
	"encoding/base64"
	"fmt"
	"testing"
	"time"
)

func jwtWithExp(exp time.Time) string {
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"sub":"svc","exp":%d}`, exp.Unix())))
	return "eyJhbGciOiJSUzI1NiJ9." + payload + ".sig"
}

func TestCommandTokens_RefetchesShortlyBeforeExpiry(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	runs := 0
	ct := &commandTokens{
		command: "x",
		now:     func() time.Time { return now },
		run: func(string) (string, error) {
			runs++
			return jwtWithExp(now.Add(5 * time.Minute)), nil
		},
	}
	first, err := ct.get()
	if err != nil || runs != 1 {
		t.Fatalf("token() = %v, runs = %d", err, runs)
	}
	now = now.Add(3 * time.Minute)
	if tok, _ := ct.get(); tok != first || runs != 1 {
		t.Errorf("a token with 2m left should be reused (runs = %d)", runs)
	}
	now = now.Add(90 * time.Second) // 30s before exp: inside tokenRefreshBefore
	if _, _ = ct.get(); runs != 2 {
		t.Errorf("a token within a minute of expiry should be re-fetched (runs = %d)", runs)
	}
}

func TestCommandTokens_RunsTheCommand(t *testing.T) {
	tok, err := CommandTokens("printf ' abc.def \\n'")()
	if err != nil || tok != "abc.def" {
		t.Errorf("token = %q, err = %v", tok, err)
	}
	if _, err := CommandTokens("true")(); err == nil {
		t.Error("an empty output should be an error")
	}
	if _, err := CommandTokens("echo nope >&2; exit 3")(); err == nil {
		t.Error("a failing command should be an error")
	}
}
