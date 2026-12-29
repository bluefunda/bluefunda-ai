package cmd

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// toolCallDelta is one "tool_call_delta" stream event: a fragment of a tool
// call the model is still writing. id and name come with the first fragment
// of a call (index tells calls apart when several stream at once); arguments
// is the next piece of the call's JSON arguments.
type toolCallDelta struct {
	Index     int    `json:"index"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// partialToolCall is a tool call as far as it has streamed.
type partialToolCall struct {
	id, name string
	args     strings.Builder
}

// toolCallProgressInterval is the least time between two progress updates
// for the same target: the byte count changes with every fragment, and a
// redraw per fragment would cost more than it shows.
const toolCallProgressInterval = 150 * time.Millisecond

// toolCallProgress turns a streaming tool call into the status line text
// ("writing · edit_file src/app.js (2.1 KB)", "running · bash: go test ./...")
// and throttles how often it changes.
type toolCallProgress struct {
	calls    map[int]*partialToolCall
	lastKey  string // the status without its byte count, as last emitted
	lastEmit time.Time
	now      func() time.Time
}

func newToolCallProgress() *toolCallProgress {
	return &toolCallProgress{calls: map[int]*partialToolCall{}, now: time.Now}
}

// add records a "tool_call_delta" event's data and returns the status text to
// show, with ok false when nothing should be redrawn yet (or data is not a
// delta).
func (p *toolCallProgress) add(data string) (status string, ok bool) {
	var d toolCallDelta
	if json.Unmarshal([]byte(data), &d) != nil {
		return "", false
	}
	c := p.calls[d.Index]
	if c == nil || (d.ID != "" && c.id != "" && d.ID != c.id) {
		c = &partialToolCall{}
		p.calls[d.Index] = c
	}
	if d.ID != "" {
		c.id = d.ID
	}
	if d.Name != "" {
		c.name = d.Name
	}
	c.args.WriteString(d.Arguments)

	status, key := describeToolCallProgress(c.name, c.args.String())
	now := p.now()
	if key == p.lastKey && now.Sub(p.lastEmit) < toolCallProgressInterval {
		return "", false
	}
	p.lastKey, p.lastEmit = key, now
	return status, true
}

// describeToolCallProgress is the status for a tool call whose (possibly
// incomplete) JSON arguments are args so far, and the same text without the
// byte count, which only changes the status within the throttle interval.
// A command shows as "running · bash: <command>", a path as
// "writing · <tool> <path> (<size>)"; with neither it falls back to the tool
// name, then to plain "writing".
func describeToolCallProgress(name, args string) (status, key string) {
	name = strings.TrimSpace(name)
	if cmd := partialJSONString(args, "command"); cmd != "" && partialJSONString(args, "path", "file_path") == "" {
		if name == "" {
			name = "bash"
		}
		s := "running · " + name + ": " + firstLine(cmd, 60)
		return s, s
	}
	if name == "" {
		return "writing", "writing"
	}
	key = "writing · " + name
	if path := partialJSONString(args, "path", "file_path"); path != "" {
		key += " " + firstLine(path, 80)
	}
	if len(args) == 0 {
		return key, key
	}
	return key + " (" + formatBytes(len(args)) + ")", key
}

// partialJSONString finds the first of keys in a JSON object that may be cut
// off anywhere and returns its string value as far as it goes (unescaped),
// or "". It is a tolerant scan, not a parser: good enough for a status line.
func partialJSONString(s string, keys ...string) string {
	for _, k := range keys {
		needle := `"` + k + `"`
		from := 0
		for {
			i := strings.Index(s[from:], needle)
			if i < 0 {
				break
			}
			j := from + i + len(needle)
			from = j
			j = skipSpace(s, j)
			if j >= len(s) || s[j] != ':' {
				continue // a value that happens to read "path", not a key
			}
			j = skipSpace(s, j+1)
			if j >= len(s) || s[j] != '"' {
				break // not a string (or not streamed yet)
			}
			if v := scanJSONString(s[j+1:]); v != "" {
				return v
			}
			break
		}
	}
	return ""
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	return i
}

// scanJSONString reads a JSON string body up to its closing quote or the end
// of s, decoding the common escapes; a cut-off escape at the end is dropped.
func scanJSONString(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			return b.String()
		case c == '\\':
			if i+1 >= len(s) {
				return b.String()
			}
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
			case 'u':
				if i+4 >= len(s) {
					return b.String()
				}
				var r rune
				if _, err := fmt.Sscanf(s[i+1:i+5], "%04x", &r); err == nil {
					b.WriteRune(r)
				}
				i += 4
			default: // \" \\ \/
				b.WriteByte(s[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// firstLine is s's first non-empty line, cut to max runes.
func firstLine(s string, max int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i]) + " …"
	}
	if utf8.RuneCountInString(s) > max {
		r := []rune(s)
		s = string(r[:max-1]) + "…"
	}
	return s
}

// formatBytes shows a size as "512 B", "2.1 KB" or "1.4 MB".
func formatBytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
