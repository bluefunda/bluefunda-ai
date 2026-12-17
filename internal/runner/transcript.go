package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/session"
)

// A run's conversation goes next to its branch, in the hidden ref
// session.RemoteRef(branch), one round-<n>.jsonl per round, so bai teleport
// can resume it on a laptop: the same access as the code, no other storage.

const (
	// maxTranscriptMessage caps one message's content and tool arguments.
	maxTranscriptMessage = 16 << 10
	// maxTranscript caps one round's file; the oldest lines go first.
	maxTranscript = 4 << 20
)

// secretPatterns are masked in a transcript before it leaves the runner:
// command output the agent read may hold credentials.
var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})`),
	regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}`),
	regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{16,}`),
	regexp.MustCompile(`(?i)\b(api[_-]?key|secret|password|passwd|token)("?\s*[:=]\s*"?)[^\s"',]{6,}`),
}

// redact masks the secretPatterns in s.
func redact(s string) string {
	for i, re := range secretPatterns {
		if i == len(secretPatterns)-1 {
			s = re.ReplaceAllString(s, "${1}${2}***")
			continue
		}
		s = re.ReplaceAllString(s, "***")
	}
	return s
}

// clip shortens s to n bytes, keeping its start.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "\n[…trimmed by bai-runner…]"
}

// cleanTranscript returns raw (session JSONL) with secrets masked, long
// messages trimmed and the file capped at maxTranscript, oldest lines
// dropped first. Lines that are not session messages are dropped.
func cleanTranscript(raw []byte) []byte {
	var lines [][]byte
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var m session.Message
		if json.Unmarshal(sc.Bytes(), &m) != nil || m.Role == "" {
			continue
		}
		m.Content = clip(redact(m.Content), maxTranscriptMessage)
		for i := range m.ToolCalls {
			m.ToolCalls[i].Function.Arguments = clip(redact(m.ToolCalls[i].Function.Arguments), maxTranscriptMessage)
		}
		b, err := json.Marshal(m)
		if err != nil {
			continue
		}
		lines = append(lines, b)
	}
	total := 0
	for _, l := range lines {
		total += len(l) + 1
	}
	for len(lines) > 1 && total > maxTranscript {
		total -= len(lines[0]) + 1
		lines = lines[1:]
	}
	var out bytes.Buffer
	for _, l := range lines {
		out.Write(l)
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// sessionDir is where bai, run in repo with r.Env's HOME, saved its session.
func (r *Runner) sessionDir(repo string) string {
	if r.SessionDir != nil {
		return r.SessionDir(repo)
	}
	home := ""
	for _, kv := range r.Env {
		if v, ok := strings.CutPrefix(kv, "HOME="); ok {
			home = v
		}
	}
	// bai saves under its working directory as the OS reports it.
	if real, err := filepath.EvalSymlinks(repo); err == nil {
		repo = real
	}
	return session.DirFor(home, app.Bai.Dir, repo)
}

// latestSession is the newest session file in dir.
func latestSession(dir string) ([]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []os.FileInfo
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			files = append(files, info)
		}
	}
	if len(files) == 0 {
		return nil, errors.New("bai saved no session")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime().After(files[j].ModTime()) })
	return os.ReadFile(filepath.Join(dir, files[0].Name()))
}

// saveTranscript adds this round's conversation to session.RemoteRef(branch)
// on origin as round-<n>.jsonl, in a commit on that ref's last one. It
// writes through a scratch index in dir, so the clone's own index and
// working tree are untouched.
func (r *Runner) saveTranscript(ctx context.Context, g git, dir, repo, branch string) error {
	raw, err := latestSession(r.sessionDir(repo))
	if err != nil {
		return err
	}
	data := cleanTranscript(raw)
	if len(data) == 0 {
		return errors.New("the session has no messages")
	}
	ref := session.RemoteRef(branch)
	var parent string
	if _, err := g.run(ctx, repo, "fetch", "-q", "origin", "+"+ref+":"+ref); err == nil {
		if out, err := g.run(ctx, repo, "rev-parse", "--verify", "-q", ref); err == nil {
			parent = strings.TrimSpace(out)
		}
	}
	round := 1
	if parent != "" {
		out, err := g.run(ctx, repo, "ls-tree", "--name-only", parent)
		if err != nil {
			return fmt.Errorf("list %s: %s", ref, out)
		}
		for _, name := range strings.Fields(out) {
			if strings.HasPrefix(name, "round-") && strings.HasSuffix(name, ".jsonl") {
				round++
			}
		}
	}
	file := filepath.Join(dir, "transcript.jsonl")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return err
	}
	blob, err := g.run(ctx, repo, "hash-object", "-w", file)
	if err != nil {
		return fmt.Errorf("store the transcript: %s", blob)
	}
	index := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "transcript-index")}
	if parent != "" {
		if out, err := g.runEnv(ctx, repo, index, "read-tree", parent); err != nil {
			return fmt.Errorf("read %s: %s", ref, out)
		}
	}
	name := fmt.Sprintf("round-%d.jsonl", round)
	if out, err := g.runEnv(ctx, repo, index, "update-index", "--add", "--cacheinfo",
		"100644,"+strings.TrimSpace(blob)+","+name); err != nil {
		return fmt.Errorf("add %s: %s", name, out)
	}
	tree, err := g.runEnv(ctx, repo, index, "write-tree")
	if err != nil {
		return fmt.Errorf("write the transcript tree: %s", tree)
	}
	args := []string{"-c", "user.name=" + commitName, "-c", "user.email=" + commitEmail,
		"commit-tree", strings.TrimSpace(tree), "-m", fmt.Sprintf("bai transcript of %s, round %d", branch, round)}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	commit, err := g.run(ctx, repo, args...)
	if err != nil {
		return fmt.Errorf("commit the transcript: %s", commit)
	}
	if out, err := g.run(ctx, repo, "push", "-q", "origin", strings.TrimSpace(commit)+":"+ref); err != nil {
		return fmt.Errorf("push %s: %s", ref, out)
	}
	return nil
}
