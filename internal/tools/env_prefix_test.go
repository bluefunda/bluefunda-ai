package tools

import (
	"encoding/json"
	"testing"
)

func bashArgs(cmd string) string {
	b, _ := json.Marshal(map[string]string{"command": cmd})
	return string(b)
}

func TestStripEnvPrefix(t *testing.T) {
	for _, tc := range []struct {
		in, strict, loose string
	}{
		{"go test ./...", "go test ./...", "go test ./..."},
		{"GOWORK=off go test ./...", "go test ./...", "go test ./..."},
		{"GOWORK=off GOTOOLCHAIN=go1.26.6 GOFLAGS=-mod=mod go build", "go build", "go build"},
		{`GOFLAGS="-mod=mod -v" go build`, "go build", "go build"},
		{"  CGO_ENABLED=0   go build", "go build", "go build"},
		// Risky names and expanded values are kept for allow rules...
		{"LD_PRELOAD=/tmp/x.so go test", "LD_PRELOAD=/tmp/x.so go test", "go test"},
		{"PATH=/tmp/evil:$PATH go test", "PATH=/tmp/evil:$PATH go test", "go test"},
		{"GIT_SSH_COMMAND=evil git push", "GIT_SSH_COMMAND=evil git push", "git push"},
		{"GOFLAGS=$EVIL go test", "GOFLAGS=$EVIL go test", "go test"},
		{"A=1 PATH=/x go test", "A=1 PATH=/x go test", "go test"},
		// Backslash escapes: an escaped quote or blank doesn't end the value
		// (literal text, so strict mode strips it too).
		{`FOO="a\"b c" go test`, "go test", "go test"},
		{`FOO=a\ b go test`, "go test", "go test"},
		{`FOO='a\' go test`, "go test", "go test"},
		// ...and an assignment with no command after it is not a command.
		{"GOWORK=off", "GOWORK=off", "GOWORK=off"},
		{"echo A=1", "echo A=1", "echo A=1"},
	} {
		if got := stripEnvPrefix(tc.in, true); got != tc.strict {
			t.Errorf("strict %q = %q, want %q", tc.in, got, tc.strict)
		}
		if got := stripEnvPrefix(tc.in, false); got != tc.loose {
			t.Errorf("loose %q = %q, want %q", tc.in, got, tc.loose)
		}
	}
}

// The rules written to ~/.bai/settings.yaml, checked against commands like
// the ones that kept prompting in the audit log.
func TestPermissions_EnvPrefixedCommands(t *testing.T) {
	allow := []string{"bash:go *", "bash:make *", "bash:mkdir -p *", "bash:git add *", "bash:git commit *", "edit_file"}
	deny := []string{"bash:git push --force*", "bash:git push -f*", "bash:git reset --hard*"}

	for _, cmd := range []string{
		"cd /home/u/src/btp-go && GOWORK=off go test ./...",
		"cd /home/u/src/btp-go && GOWORK=off GOTOOLCHAIN=go1.26.6 go build ./... 2>&1 | tail -5",
		"GOWORK=off GOFLAGS=-mod=mod go vet ./...",
		"cd x && go build ./... && go test ./... 2>&1 | head -30",
	} {
		if got := CheckPermissions(allow, deny, "bash", bashArgs(cmd)); got != PermitAuto {
			t.Errorf("%q: got %v, want auto-approved", cmd, got)
		}
	}
	for _, cmd := range []string{
		"LD_PRELOAD=/tmp/x.so go test ./...",      // risky name
		"PATH=/tmp/evil:$PATH go test",            // risky name, expanded value
		"GOWORK=off go test && curl -s https://x", // another segment isn't allowed
		"GOWORK=off python3 -c 'print(1)'",        // no rule for python3
	} {
		if got := CheckPermissions(allow, deny, "bash", bashArgs(cmd)); got != PermitDefault {
			t.Errorf("%q: got %v, want a prompt", cmd, got)
		}
	}
	for _, cmd := range []string{
		"git push --force origin main",
		"FOO=1 git push --force origin main",
		"cd repo && GIT_TRACE=1 git push -f",
		"A=1 B=2 git reset --hard HEAD~1",
		`FOO="a\" b" git push --force origin main`, // escaped quote in the value
		`FOO=a\ b git push -f`,                     // escaped blank in the value
	} {
		if got := CheckPermissions(allow, deny, "bash", bashArgs(cmd)); got != PermitDeny {
			t.Errorf("%q: got %v, want denied", cmd, got)
		}
	}
}
