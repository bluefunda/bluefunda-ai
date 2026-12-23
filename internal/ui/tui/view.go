package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/glamour"
	glamouransi "github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// View implements tea.Model — the top-level render function.
func (m Model) View() string {
	if !m.ready || m.width == 0 || m.input.editing {
		return ""
	}

	var b strings.Builder

	// @ picker / slash menu (shown above input when active)
	if m.showMention {
		b.WriteString(m.renderMentionMenu())
		b.WriteByte('\n')
	} else if m.showSlash && len(m.slashMatches) > 0 {
		b.WriteString(m.renderSlashMenu())
		b.WriteByte('\n')
	}

	if m.rewind != nil {
		b.WriteString(m.renderRewind())
		b.WriteByte('\n')
	}

	// Model picker (shown above input when /model is invoked with no arg)
	if m.showModelPicker && len(m.modelPickerItems) > 0 {
		b.WriteString(m.renderModelPicker())
		b.WriteByte('\n')
	}

	// Permission dialog replaces the input box while a tool call waits for
	// approval; the input comes back only to collect a decline note.
	if m.pendingApproval != nil {
		b.WriteString(m.renderApproval())
		b.WriteByte('\n')
	}
	if m.pendingQuestion != nil {
		b.WriteString(m.renderQuestion())
		b.WriteByte('\n')
	}
	if (m.pendingApproval == nil || m.approvalFeedback) && (m.pendingQuestion == nil || m.questionTyping) {
		if s := m.renderActivity(); s != "" {
			b.WriteString(s)
			b.WriteByte('\n')
		}
		if s := m.renderBtwPending(); s != "" {
			b.WriteString(s)
			b.WriteByte('\n')
		}
		if q := m.renderQueued(); q != "" {
			b.WriteString(q)
			b.WriteByte('\n')
		}
		if x := m.renderInputExtras(); x != "" {
			b.WriteString(x)
			b.WriteByte('\n')
		}
		b.WriteString(m.renderInput())
		b.WriteByte('\n')
	}

	// Status line and footer hints
	b.WriteString(m.renderHeader())
	b.WriteByte('\n')
	b.WriteString(m.renderFooter())
	bottom := b.String()

	// Above it, only what is still live: the streaming response and any
	// messages after it. Finished messages are already in the terminal
	// scrollback (flushScrollback), where they can be scrolled and selected.
	// The live part is clipped to its last lines so the input and dialog
	// always stay on screen; it is printed in full once it finishes.
	live := m.fitWidth(m.renderLive())
	if live == "" {
		return bottom
	}
	budget := m.height - lipgloss.Height(bottom)
	if budget <= 0 {
		return bottom
	}
	lines := strings.Split(live, "\n")
	if len(lines) > budget {
		lines = lines[len(lines)-budget:]
	}
	return strings.Join(lines, "\n") + "\n" + bottom
}

// ──────────────────────────────────────────────
//  Header
// ──────────────────────────────────────────────

func (m Model) renderHeader() string {
	th := m.theme
	left := th.AssistantLabel.Render(app.Current().DisplayName)
	if m.cfg.Version != "" {
		left += th.ToolDim.Render("  " + m.cfg.Version)
	}
	left += th.ToolDim.Render("  ·  ") + th.ToolDim.Render(m.modelName())

	// Show working folder: prefer WorkDir (shortened), fall back to RepoName.
	folder := ""
	if m.cfg.WorkDir != "" {
		folder = shortPath(m.cfg.WorkDir)
	} else if m.cfg.RepoName != "" {
		folder = m.cfg.RepoName
	}
	if folder != "" {
		left += th.ToolDim.Render("  ·  " + folder)
	}

	right := th.ToolDim.Render(m.cfg.ChatID[:8])
	// Show live usage % while streaming, or cumulative prompt token count when idle.
	if m.streaming && m.liveUsagePct > 0 {
		right = th.ToolDim.Render(fmt.Sprintf("%.0f%% used  ·  ", m.liveUsagePct)) + right
	} else if m.totalPromptTokens > 0 {
		right = th.ToolDim.Render(formatTokenCount(m.totalPromptTokens)+"  ·  ") + right
	}

	spacer := strings.Repeat(" ", max(0, m.width-lipgloss.Width(left)-lipgloss.Width(right)-2))
	line := " " + left + spacer + right

	return th.Header.BorderBottom(false).Width(m.width).Render(line)
}

// shortPath returns the last 2 path segments for compact display.
func shortPath(p string) string {
	p = strings.TrimRight(p, "/")
	if p == "" {
		return ""
	}
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return p
	}
	base := p[i+1:]
	j := strings.LastIndex(p[:i], "/")
	if j < 0 {
		return p[:]
	}
	return p[j+1:i] + "/" + base
}

// formatTokenCount formats a token count as "1.2k", "45k", "150k", etc.
func formatTokenCount(n int32) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return fmt.Sprintf("%.0fk", float64(n)/1000)
}

// ──────────────────────────────────────────────
//  Messages
// ──────────────────────────────────────────────

func (m *Model) renderMessageAt(idx, width int) string {
	msg := m.messages[idx]
	th := m.theme

	switch msg.Role {
	case RoleSystem:
		if msg.aside != "" {
			return m.renderAside(msg, width)
		}
		// Wrapped to the width first: lipgloss pads every line to the
		// longest, so one over-wide line would make every line wrap. Every
		// line is indented, so multi-line notices (/status) line up.
		body := ansi.Wordwrap(msg.Content, max(width-2, 20), "")
		return linkURLs(indentLines(th.SystemMsg.Render(body), "  "))

	case RoleUser:
		label := th.UserLabel.Render("You")
		if msg.steered {
			label += th.ToolDim.Render(" · sent while working")
		}
		lines := strings.Split(msg.Content, "\n")
		for i, line := range lines {
			if i == 0 {
				lines[i] = "  " + line
			} else {
				lines[i] = "     " + line
			}
		}
		out := "\n" + "  " + label + "\n"
		if len(msg.Images) > 0 {
			for _, line := range strings.Split(renderImageChips(msg.Images, width-4, th), "\n") {
				out += "  " + line + "\n"
			}
		}
		return out + th.UserContent.Render(strings.Join(lines, "\n"))

	case RoleAssistant:
		var sb strings.Builder
		label := th.AssistantLabel.Render("Assistant")
		if msg.Streaming {
			frame := spinnerFrames[m.spinnerIdx%len(spinnerFrames)]
			label = th.AssistantLabel.Render("Assistant") + " " +
				th.Spinner.Render(frame)
		}
		sb.WriteString("\n  " + label + "\n")

		if msg.Thinking != "" {
			sb.WriteString(m.renderThinking(&msg, width))
		}

		sb.WriteString(renderToolRows(msg.ToolEvents, m.showNarration, width, th))

		narration, answer := msg.splitNarration()
		if narration != "" && !m.showNarration {
			sb.WriteString("  " + th.ToolDim.Render(narrationSummary(narration)) + "\n")
		}

		if (m.showNarration && msg.Content != "") || answer != "" {
			sb.WriteString(m.renderMarkdownAt(idx, width))
		} else if msg.Content == "" && msg.Streaming && len(msg.ToolEvents) == 0 && msg.Thinking == "" {
			sb.WriteString("  " + th.ToolDim.Render("working..."))
		}

		return sb.String()
	}
	return ""
}

// renderThinking draws a message's thinking: one line while collapsed
// ("Thinking… 12s" live, "Thought for 12s" after), or the dimmed text under
// a header when expanded with Ctrl+O.
func (m *Model) renderThinking(msg *ChatMessage, width int) string {
	th := m.theme
	dur := formatThinkDuration(msg.thinkingDuration())
	style := lipgloss.NewStyle().Foreground(th.Secondary).Italic(true)
	if msg.isThinking() {
		frame := spinnerFrames[m.spinnerIdx%len(spinnerFrames)]
		return "  " + th.Spinner.Render(frame) + " " + style.Render("Thinking… "+dur) + "\n"
	}
	if !m.showNarration {
		return "  " + style.Render("✻ Thought for "+dur) + th.ToolDim.Render(" "+expandArrow) + "\n"
	}
	var sb strings.Builder
	sb.WriteString("  " + style.Render("✻ Thinking ("+dur+")") + "\n")
	for _, line := range wrapText(strings.TrimSpace(msg.Thinking), max(width-6, 20)) {
		sb.WriteString("    " + style.Render(line) + "\n")
	}
	return sb.String()
}

// renderMarkdownAt renders message i with prose via glamour and code blocks
// via our custom syntax-highlighted renderer. Results are cached by (content,
// width) so we don't re-render on every spinner tick.
func (m *Model) renderMarkdownAt(i, width int) string {
	msg := &m.messages[i]
	full := m.showNarration
	if msg.rendered != "" && msg.renderWidth == width && msg.renderFull == full {
		return msg.rendered
	}

	narration, content := msg.splitNarration()
	if full && narration != "" {
		// Keep narration and answer as separate paragraphs: a single newline
		// between them would be joined into one by markdown rendering.
		content = strings.TrimRight(narration, "\n") + "\n\n" + strings.TrimLeft(content, "\n")
	}
	rendered := renderMixed(content, width, m.theme)

	msg.rendered = rendered
	msg.renderWidth = width
	msg.renderFull = full
	return rendered
}

// renderMixed splits the content into prose and fenced code segments, renders
// each appropriately, and joins them back.
func renderMixed(content string, width int, th Theme) string {
	segs := splitMarkdown(content)
	var sb strings.Builder

	block := 0
	for _, seg := range segs {
		if seg.isCode {
			block++ // numbered as /copy code counts them
			sb.WriteString(renderCodeBlock(seg.lang, seg.body, width, th, block))
			sb.WriteByte('\n')
		} else {
			body := seg.body
			if strings.TrimSpace(body) == "" {
				sb.WriteString(body)
				continue
			}
			rendered, err := glamourRender(body, width, th.GlamourStyle)
			if err != nil || rendered == "" {
				rendered = indentLines(body, "  ")
			}
			sb.WriteString(rendered)
		}
	}
	return sb.String()
}

// ──────────────────────────────────────────────
//  Input area
// ──────────────────────────────────────────────

func (m Model) renderInput() string {
	th := m.theme

	inner := m.textarea.View()
	// Attached images as pills in a row above the text, with a divider under it, like a chat
	// composer's attachment row. Backspace at the start of the input removes the last one.
	if chips := chipsOf(m.images); len(chips) > 0 {
		inner = renderInputChipRow(chips, m.width-6, th) + "\n" + inner
	}
	if m.showInputCount() && !m.streaming {
		val := m.textarea.Value()
		lineCount := strings.Count(val, "\n") + 1
		charCount := len([]rune(val))
		countStr := fmt.Sprintf("%d lines · %d chars", lineCount, charCount)
		inner += "\n" + th.ToolDim.Render(countStr)
	}

	return th.InputBorder.
		Width(m.width - 2).
		Render(inner)
}

// renderActivity is the one-line status above the input while a turn runs,
// so what the agent is doing shows without Ctrl+O: elapsed time, how many
// tool calls are done, running and queued, and the latest step of the one
// running ("⠋ Working 4m12s · 5 done · 1 running · 3 queued · task: 47
// tool calls · read_file x.go").
func (m Model) renderActivity() string {
	if !m.streaming {
		return ""
	}
	th := m.theme
	parts := []string{"Working"}
	if !m.turnStart.IsZero() {
		parts[0] += " " + formatElapsed(time.Since(m.turnStart))
	}
	var msg *ChatMessage
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].Role == RoleAssistant {
			msg = &m.messages[i]
			break
		}
	}
	current := ""
	if msg != nil {
		rows, _ := splitTodoRows(toolRows(msg.ToolEvents))
		var done, running, waiting int
		for _, r := range rows {
			switch {
			case r.done:
				done++
			case r.queued:
				waiting++
			default:
				running++
				if current == "" {
					// A subagent's latest step says more than its (long) prompt.
					switch a := toolArgSummary(r.args); {
					case r.activity != "":
						current = r.name + ": " + r.activity
					case a != "":
						current = r.name + ": " + a
					default:
						current = r.name
					}
				}
			}
		}
		for _, c := range []struct {
			n    int
			what string
		}{{done, "done"}, {running, "running"}, {waiting, "queued"}} {
			if c.n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", c.n, c.what))
			}
		}
		if current == "" {
			switch {
			case msg.isThinking():
				current = "thinking"
			case msg.Content != "":
				current = "writing"
			}
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	frame := spinnerFrames[m.spinnerIdx%len(spinnerFrames)]
	return "  " + th.Spinner.Render(frame) + " " + th.ToolDim.Render(truncate(strings.Join(parts, " · "), max(m.width-6, 20)))
}

// formatElapsed renders a duration as "8s", "4m12s" or "1h05m".
func formatElapsed(d time.Duration) string {
	s := int(d.Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	default:
		return fmt.Sprintf("%dh%02dm", s/3600, s/60%60)
	}
}

// renderQueued lists messages waiting for the current turn to end.
func (m Model) renderQueued() string {
	if len(m.queued) == 0 {
		return ""
	}
	th := m.theme
	lines := make([]string, len(m.queued))
	for i, q := range m.queued {
		shown := q.text
		if len(q.images) > 0 {
			shown = strings.TrimSpace(fmt.Sprintf("%s [%d image(s)]", shown, len(q.images)))
		}
		text := "↳ queued: " + strings.Join(strings.Fields(shown), " ")
		if i == len(m.queued)-1 {
			text += "  (esc to edit)"
		}
		lines[i] = "  " + th.ToolDim.Render(truncate(text, max(m.width-4, 20)))
	}
	return strings.Join(lines, "\n")
}

// ──────────────────────────────────────────────
//  Slash command menu
// ──────────────────────────────────────────────

func (m Model) renderSlashMenu() string {
	th := m.theme

	var rows []string
	for i, cmd := range m.slashMatches {
		name := lipgloss.NewStyle().Foreground(th.AccentBold).Render(cmd.Name)
		desc := lipgloss.NewStyle().Foreground(th.Secondary).Render("  " + cmd.Description)
		line := "  " + name + desc
		if i == m.slashIdx {
			line = th.SlashSelected.Width(m.width - 6).Render(line)
		}
		rows = append(rows, line)
	}

	// Show at most 6 entries
	if len(rows) > 6 {
		start := m.slashIdx - 2
		if start < 0 {
			start = 0
		}
		end := start + 6
		if end > len(rows) {
			end = len(rows)
			start = end - 6
		}
		rows = rows[start:end]
	}

	content := strings.Join(rows, "\n")
	return th.SlashMenu.Width(m.width - 4).Render(content)
}

// ──────────────────────────────────────────────
//  Model picker
// ──────────────────────────────────────────────

func (m Model) renderModelPicker() string {
	th := m.theme

	header := "  " + th.ToolDim.Render("Select model  ·  ↑↓ navigate  ·  Enter select  ·  Esc cancel")

	const maxVisible = 8
	items := m.modelPickerItems
	start := m.modelPickerIdx - maxVisible/2
	if start < 0 {
		start = 0
	}
	end := start + maxVisible
	if end > len(items) {
		end = len(items)
		start = end - maxVisible
		if start < 0 {
			start = 0
		}
	}

	var rows []string
	for i := start; i < end; i++ {
		item := items[i]
		check := "  "
		if item.Name == m.cfg.Model {
			check = th.ToolSuccess.Render("✓ ")
		}
		name := lipgloss.NewStyle().Foreground(th.AccentBold).Render(item.Name)
		owner := ""
		if item.OwnedBy != "" {
			owner = lipgloss.NewStyle().Foreground(th.Secondary).Render("  " + item.OwnedBy)
		}
		line := "  " + check + name + owner
		if i == m.modelPickerIdx {
			line = th.SlashSelected.Width(m.width - 6).Render(line)
		}
		rows = append(rows, line)
	}

	content := header + "\n" + strings.Join(rows, "\n")
	return th.SlashMenu.Width(m.width - 4).Render(content)
}

// ──────────────────────────────────────────────
//  Footer
// ──────────────────────────────────────────────

// renderFooter is the key hints on the left and, right-aligned, the
// context gauge and the update badge. When they don't all fit, the hints
// shrink first, then the badge goes, then the gauge.
func (m Model) renderFooter() string {
	th := m.theme
	var right []string
	if c := m.renderContextLeft(); c != "" {
		right = append(right, c)
	}
	if m.updateAvailable != "" {
		right = append(right, lipgloss.NewStyle().Foreground(th.Warning).Render("↑ "+m.updateAvailable+"  run: "+app.Current().Name+" update"))
	}
	for {
		if len(right) == 0 {
			return m.footerLeft(m.width - 4)
		}
		r := strings.Join(right, th.Footer.Render("  ·  "))
		rw := lipgloss.Width(r)
		left := m.footerLeft(m.width - 4 - rw - 2)
		if lw := lipgloss.Width(left); lw+rw+2 <= m.width {
			return left + strings.Repeat(" ", m.width-lw-rw-2) + r + "  "
		}
		right = right[:len(right)-1]
	}
}

// footerLeft is the footer's left part: the key hints fitted to width, the
// permission mode, or the Ctrl+C exit prompt.
func (m Model) footerLeft(width int) string {
	th := m.theme
	if !m.lastCtrlC.IsZero() && time.Since(m.lastCtrlC) < exitConfirm {
		return "  " + lipgloss.NewStyle().Foreground(th.Warning).Render("Press Ctrl+C again to exit")
	}
	if label := m.mode().label(); label != "" {
		return "  " + lipgloss.NewStyle().Foreground(th.Warning).Render(label) + th.Footer.Render("  (shift+tab to cycle)")
	}
	parts := []string{"Enter send", "/help commands", "Ctrl+O details", "Shift+Enter newline", "Ctrl+C quit"}
	if m.cfg.IsCode {
		parts = append(parts[:3], append([]string{"Shift+Tab mode"}, parts[3:]...)...)
	}
	if m.streaming {
		parts = []string{"Enter to queue a message", "Ctrl+C to interrupt turn", "Ctrl+O show/hide details", "Ctrl+D to quit"}
		if len(m.queued) > 0 {
			parts = []string{"Enter (empty) send now", "Esc edit", "Ctrl+C to interrupt turn", "Ctrl+O show/hide details"}
		}
	}
	return "  " + th.Footer.Render(fitHints(parts, width))
}

// ──────────────────────────────────────────────
//  Markdown rendering
// ──────────────────────────────────────────────

// glamourKey identifies a cached renderer: one per style and width.
type glamourKey struct {
	style string
	width int
}

// glamourRendererCache is a lazily-initialised renderer cache.
var glamourRendererCache = map[glamourKey]*glamour.TermRenderer{}

// glamourRender renders markdown with the named glamour style ("dark" or
// "light", from Theme.GlamourStyle).
func glamourRender(content string, width int, style string) (string, error) {
	if style == "" {
		style = "dark"
	}
	key := glamourKey{style: style, width: width}
	r, ok := glamourRendererCache[key]
	if !ok {
		var err error
		r, err = glamour.NewTermRenderer(
			glamour.WithStyles(markdownStyle(style)),
			glamour.WithWordWrap(width),
			glamour.WithEmoji(),
		)
		if err != nil {
			return "", err
		}
		glamourRendererCache[key] = r
	}
	return r.Render(content)
}

// Inline code colors: glamour's own styles draw `code` spans in red (203),
// which reads like an error in an answer. Blue, light on dark backgrounds
// and dark on light ones.
const (
	inlineCodeDark  = "75" // #5fafff
	inlineCodeLight = "25" // #005faf
)

// markdownStyle is glamour's dark or light style with inline code in blue.
func markdownStyle(style string) glamouransi.StyleConfig {
	cfg, color := styles.DarkStyleConfig, inlineCodeDark
	if style == "light" {
		cfg, color = styles.LightStyleConfig, inlineCodeLight
	}
	// cfg is a copy, but Color is a pointer into the shared style: replace
	// the pointer, never write through it.
	cfg.Code.Color = &color
	return cfg
}

// indentLines is a fallback plain-text renderer used when glamour fails.
func indentLines(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

// fitHints joins as many hints, in order of importance, as fit in width.
func fitHints(parts []string, width int) string {
	out := ""
	for _, p := range parts {
		next := p
		if out != "" {
			next = out + "  ·  " + p
		}
		if lipgloss.Width(next) > width && out != "" {
			break
		}
		out = next
	}
	return out
}
