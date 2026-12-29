package tui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/memory"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
)

// ──────────────────────────────────────────────
//  Tea messages (events sent to the BubbleTea loop)
// ──────────────────────────────────────────────

type StreamChunkMsg struct{ Chunk string }
type StreamToolCallMsg struct {
	ID   string
	Name string
	Args string
}
type StreamToolExecMsg struct {
	Name       string
	Status     string
	DurationMs int64
	Summary    string
}
type StreamProgressMsg struct {
	Iteration int
	Tools     []string
}
type StreamHeartbeatMsg struct{}
type StreamDoneMsg struct{ Err error }

// InterruptedMsg is sent when the user presses Ctrl+C during a streaming turn.
type InterruptedMsg struct{}
type StreamErrorMsg struct{ Msg string }
type ApprovalRequestMsg struct {
	ToolID      string
	ToolName    string
	Args        string
	ReplyCh     chan ApprovalDecision
	AlwaysLabel string // option 2's scope, e.g. "`gh api` commands"; "" = this exact call
}
type ApprovalResponseMsg struct{ Approved bool }

// ApprovalDecision is the user's response to a tool-approval prompt.
type ApprovalDecision struct {
	Approved    bool
	AlwaysAllow bool   // don't ask again this session for the scope in AlwaysLabel
	Feedback    string // on decline: what the user wants done instead (option 3)
}

// SessionsLoadedMsg is the async result of listing sessions for /sessions.
type SessionsLoadedMsg struct {
	Sessions []SessionInfo
	Err      error
}

// AccountLoadedMsg is the async result of /account.
type AccountLoadedMsg struct {
	Info *AccountInfo
	Err  error
}

// UsageLoadedMsg is the async result of /usage.
type UsageLoadedMsg struct {
	Info *UsageInfo
	Err  error
}

// UsageAutoCheckMsg is the async result of the post-response background usage check.
type UsageAutoCheckMsg struct {
	Info *UsageInfo
	Err  error
}

// MCPListLoadedMsg is the async result of listing MCP servers for /mcp.
type MCPListLoadedMsg struct {
	Items []MCPInfo
	Err   error
}

// MCPActivatedMsg is the async result of activating an MCP server via /mcp <name>.
type MCPActivatedMsg struct {
	Name string
	Err  error
}

// ModelsLoadedMsg is the async result of listing models for /model.
type ModelsLoadedMsg struct {
	Items []ModelInfo
	Err   error
}

// tickMsg drives the spinner animation.
type tickMsg time.Time

// updateExecDoneMsg is sent when the bai update subprocess exits.
type updateExecDoneMsg struct{ err error }

// noticesMsg carries what NoticesFn returned.
type noticesMsg []string

// noticePoll is how often NoticesFn is asked for news.
var noticePoll = 20 * time.Second

func pollNoticesCmd(fn func() []string) tea.Cmd {
	if fn == nil {
		return nil
	}
	return tea.Tick(noticePoll, func(time.Time) tea.Msg { return noticesMsg(fn()) })
}

// slashRunDoneMsg carries the output of a Go-handler slash command (SlashCommand.Run).
type slashRunDoneMsg struct {
	name   string
	output string
	err    error
}

// ──────────────────────────────────────────────
//  SessionConfig is passed from cmd to the TUI
// ──────────────────────────────────────────────

type SessionConfig struct {
	ChatID         string
	Model          string
	IsCode         bool   // code session (has local tools)
	WorkDir        string // working directory shown in header
	Version        string // bai version shown in header
	AutoApply      bool
	PlanMode       bool
	InitialPrompt  string                        // auto-submitted as the first message
	RepoName       string                        // git repo name shown in header
	ResumeTitle    string                        // set when auto-resuming a past session
	IsResume       bool                          // true = resuming; isNewChat starts false
	PriorTurns     []PriorTurn                   // a resumed session's earlier prompts and answers, shown on open
	ResumeNote     string                        // a resumed session's opening line ("Resumed session … · N earlier prompts")
	ListSessionsFn func() ([]SessionInfo, error) // nil = listing not available
	AccountFn      func() (*AccountInfo, error)  // nil = account info not available
	UsageFn        func() (*UsageInfo, error)    // nil = usage not available
	MCPListFn      func() ([]MCPInfo, error)     // nil = MCP listing not available
	MCPActivateFn  func(name string) error       // nil = MCP activation not available
	// MCPIncludeFn switches an included agent on or off for the session
	// (/mcp on|off <name>); it reports false if name isn't included.
	MCPIncludeFn   func(name string, on bool) bool
	ListModelsFn   func() ([]ModelInfo, error) // nil = model listing not available
	SetAutoApplyFn func(enabled bool)          // nil = auto-apply not available (non-code sessions)
	MaxTurns       int                         // current agentic step limit per request (shown by /max-turns)
	SetMaxTurnsFn  func(n int)                 // nil = /max-turns not available
	SetPlanModeFn  func(enabled bool)          // nil = plan mode not available (non-code sessions)
	// AcceptEdits auto-approves file edits (Claude Code's accept-edits
	// mode); SetAcceptEditsFn applies a change. nil = not available.
	AcceptEdits      bool
	SetAcceptEditsFn func(enabled bool)
	SetCodeModeFn    func(enabled bool) // nil = mode switch not supported in this session
	// ShellFn runs a command typed as "!<command>" in the user's shell and
	// returns its output; the session passes it to the model with the next
	// message. nil = no shell mode (chat sessions).
	ShellFn func(command string) (string, error)
	// RememberFn gives a note just saved with /remember to the running
	// session, so the model has it from the next request on. nil = new
	// sessions only.
	RememberFn func(note string)
	// NoticesFn returns messages from outside the conversation, e.g.
	// background agent runs that finished; polled every noticePoll off the
	// UI goroutine. nil = none.
	NoticesFn func() []string
	// FilesFn lists the workspace's files and directories (directories end
	// in "/") for the @ picker. nil = no picker.
	FilesFn func() []string
	// RewindPointsFn lists the messages /rewind can go back to, oldest
	// first; RewindFn restores code and/or conversation to before one and
	// says what it did. nil = no rewind.
	RewindPointsFn func() []RewindPoint
	RewindFn       func(turn int, code, chat bool) (string, error)
	// StatusFn adds the session's own lines to /status (context size,
	// settings files, MCP servers…). Called on the UI goroutine.
	StatusFn       func() []string
	CustomCommands []SlashCommand // loaded from .bai/commands/*.md

	// DisableUpdateCheck skips the background update-staleness check (#287)
	// entirely. Zero-value (false) means enabled — every existing
	// construction site that doesn't explicitly set this keeps checking.
	DisableUpdateCheck bool

	// RetryFn resends the last user turn, dropping the prior response so the
	// new one replaces it in place (#289). Returns the stream channel to pump
	// (same shape submitFn returns), the retried prompt text (so the TUI can
	// show a fresh user bubble with the exact resent content), and an error
	// if there is no previous turn to retry. modelOverride, if non-empty, is
	// used for this one retry instead of Model — raw passthrough, matching
	// /model's existing behavior (no alias resolution here).
	// nil = retry not available in this session (e.g. the legacy plain-chat
	// path) — /retry reports that rather than silently no-op'ing.
	RetryFn func(modelOverride string) (ch <-chan StreamEvent, prompt string, err error)

	// Theme is the configured color theme ("auto", "light", "dark"; empty
	// means auto). The <PREFIX>THEME env var overrides it.
	Theme string
	// ImagePreviews is tui.image_previews: auto (also empty), blocks or off.
	ImagePreviews string
	// SetThemeFn persists a /theme choice. nil = the choice lasts only for
	// this session.
	SetThemeFn func(mode string) error
	// Notifications is how a finished turn or a waiting prompt gets the
	// user's attention while the terminal isn't focused: "off", "bell" or
	// "desktop" ("" = desktop). See attention.go.
	Notifications string
	// BtwFn answers a /btw side question about the conversation with no
	// tools and without adding to it; called off the UI goroutine, possibly
	// while a turn runs. nil = /btw not available.
	BtwFn func(model, question string) (string, error)
	// ContextFn reports the estimated context size and the size at which it
	// is auto-compacted, for the footer's "context N% left". Called on every
	// render, so it must be cheap. nil = not shown.
	ContextFn func() (used, limit int)
}

// SessionInfo is one entry returned by ListSessionsFn for /sessions display.
type SessionInfo struct {
	ID    string
	Title string
	Model string
}

// AccountInfo holds the data shown by /account.
type AccountInfo struct {
	Name     string
	Email    string
	Username string
}

// ModelInfo is one model entry shown by /model.
type ModelInfo struct {
	Name    string
	OwnedBy string
}

// MCPInfo is one MCP server entry shown by /mcp.
type MCPInfo struct {
	Name        string
	Type        string
	Available   bool
	Description string
	// Included marks an agent with nothing to connect that is on in every
	// chat; Off means the user switched it off for this session.
	Included bool
	Off      bool
}

// UsageInfo holds the data shown by /usage.
type UsageInfo struct {
	PlanType       string
	RPMUsed        int32
	RPMLimit       int32
	RPMPercent     float64
	DailyPercent   float64 // the 5-hour window (proto name predates it)
	MonthlyPercent float64 // the weekly window
	// Limits and usage behind the percentages, in usage units; 0 when the
	// server doesn't report them.
	HourlyLimit  int64
	WeeklyLimit  int64
	HourlyUsed   int64
	WeeklyUsed   int64
	InputTokens  int64
	OutputTokens int64
	TotalTokens  int64
	RetryAfter   int // seconds to wait when rate limited (future: populated by cai-bff)
}

// StreamEvent is a discriminated union of all events that can arrive from a
// gRPC stream. The BubbleTea cmd reads one event from the channel per tick.
type StreamEvent struct {
	Kind string // "steered"|"chunk"|"tool_call"|"tool_start"|"tool_progress"|"tool_exec"|"progress"|"heartbeat"|"approval"|"done"|"error"|"rate_limited"|"usage_warning"|"live_usage_pct"|"model_switch"|"tool_writing"
	// chunk
	Chunk string
	// tool_call / tool_exec / approval
	ToolID   string
	ToolName string
	ToolArgs string
	// tool_exec
	Status     string
	DurationMs int64
	Summary    string
	Diff       string // unified diff an edit's result carries, shown under its row
	// progress
	Iteration int
	Tools     []string
	// approval: reply channel, and what option 2 ("don't ask again") covers
	ReplyCh     chan ApprovalDecision
	AlwaysLabel string
	// question (ask_user): the question, its options and where the answer goes
	// ("" = skipped)
	Question string
	Options  []string
	AnswerCh chan string
	// done / error
	Err    error
	ErrMsg string
	// token usage — set on "done" events when the backend provides usage data
	UsagePromptTokens     int32
	UsageCompletionTokens int32
	// live_usage_pct — live usage percentage during streaming (0-100)
	LivePct float64
	// steered: the ids of the queued messages the running turn took
	SteerIDs []int
	// model_switch: the model the session now uses (Summary is the notice)
	Model string
}

// SubmitFn opens a gRPC stream for the given input and pumps events into the
// returned channel. The channel is closed when the stream ends.
// model may be updated at runtime by /model — submitInput always passes m.cfg.Model.
type SubmitFn func(chatID, model, input string, isNew bool) <-chan StreamEvent

// ──────────────────────────────────────────────
//  Model
// ──────────────────────────────────────────────

const (
	headerHeight   = 2
	footerHeight   = 1
	inputMinLines  = 1
	inputMaxLines  = 10 // max textarea rows before internal scroll
	countThreshold = 80 // show char/line count when input exceeds this many runes
)

type Model struct {
	// Layout
	width, height int

	// Session
	cfg       SessionConfig
	isNewChat bool
	submitFn  SubmitFn
	theme     Theme
	themeMode ThemeMode // auto, light or dark (/theme)
	// imagePreviews is how pasted images preview in their pills (SessionConfig.ImagePreviews).
	imagePreviews string

	// Messages
	messages []ChatMessage

	// ready is set by the first WindowSizeMsg; nothing renders before it.
	ready bool

	// printing is true while a scrollback write is in flight (see
	// flushScrollback); later writes wait so they stay in order.
	printing bool

	// showNarration expands assistant narration that preceded tool calls
	// (toggled with Ctrl+O, #330). Collapsed by default.
	showNarration bool

	// Input area
	textarea     textarea.Model
	inputHistory []string
	historyIdx   int
	historyDraft string
	input        inputState // persistent history, Ctrl+R, stash, $EDITOR (history.go)

	// Streaming
	streaming    bool
	streamCh     <-chan StreamEvent
	streamStop   chan struct{} // closed to interrupt the current turn without quitting
	spinnerIdx   int
	liveUsagePct float64 // live usage % updated every ~25 tokens during streaming (0 = inactive)
	turnStart    time.Time
	turnFailed   bool // the turn ended in an error; queued messages go back to the input

	// toolWriting is the status of a tool call the model is still writing
	// ("writing · edit_file app.js (2.1 KB)"); "" when none is.
	toolWriting string

	// queued holds messages sent with Enter while a turn runs. The running turn
	// reads them at its next step (steer.go); what it doesn't take (slash and
	// shell commands, or everything when it ends first) is sent when it finishes.
	queued []queuedMsg

	// images are attached to the next message (Ctrl+V, Cmd+V, /paste); they show as pills in
	// a row above the input (image_paste.go, image_chips.go).
	images []Image
	// pillHover is the image pill under the mouse (1-based; 0 none): it shows a remove "×",
	// and a click removes that image (mouse.go).
	pillHover int

	lastCtrlC time.Time // Ctrl+C on an empty input: a second press within exitConfirm quits

	// Approval prompt (tool confirmation)
	pendingApproval  *ApprovalRequestMsg
	approvalIdx      approvalChoice // highlighted option in the permission dialog
	approvalFeedback bool           // option 3 chosen: input box collects the note

	// Question box (ask_user)
	pendingQuestion *questionRequest
	questionIdx     int  // highlighted option; len(options) = "type your own answer"
	questionTyping  bool // typing an own answer in the input box

	// Slash command menu
	showSlash    bool
	slashMatches []SlashCommand
	slashIdx     int
	slashTop     int // first visible slash-menu row (keepMenusInView)

	// @ picker (mentions.go)
	showMention    bool
	mentionMatches []string
	mentionIdx     int
	mentionFiles   []string // loaded on the first "@"

	rewind  *rewindPicker // open /rewind dialog (rewind.go)
	lastEsc time.Time     // for Esc Esc

	// Model picker (shown when /model is typed with no argument)
	showModelPicker  bool
	modelPickerItems []ModelInfo
	modelPickerIdx   int
	modelPickerTop   int // first visible model row (keepMenusInView)

	// mouseOn is set while mouse reporting is on (a menu is open, mouse.go);
	// place is where the view sits on the screen, for mapping clicks.
	mouseOn bool
	place   viewPlace

	// Token usage (cumulative across turns, updated on each "done" event)
	totalPromptTokens     int32
	totalCompletionTokens int32

	// Update notification
	updateAvailable string // non-empty when a newer version is found on startup

	focus      focusState // terminal focus, for attention notifications (attention.go)
	btwPending []string   // /btw questions awaiting an answer (btw.go)

	// Misc
	quit              bool
	initialPromptSent bool
	recentSessions    []SessionInfo
}

// New creates a new TUI model.
func New(cfg SessionConfig, submit SubmitFn) Model {
	// Query the terminal background now, before the Bubble Tea program takes
	// the terminal; /theme auto reuses the cached answer later.
	detectDarkBackground()
	mode := resolveThemeMode(cfg.Theme)
	th := themeFor(mode)

	ta := textarea.New()
	ta.Placeholder = app.Current().Placeholder
	ta.ShowLineNumbers = false
	ta.CharLimit = 0
	ta.SetWidth(80)
	ta.SetHeight(inputMinLines)
	ta.Focus()
	// Style the textarea
	styleTextarea(&ta, th)
	ta.KeyMap.InsertNewline.SetKeys("shift+enter", "ctrl+j")

	m := Model{
		cfg:           cfg,
		isNewChat:     !cfg.IsResume,
		submitFn:      submit,
		theme:         th,
		themeMode:     mode,
		imagePreviews: cfg.ImagePreviews,
		textarea:      ta,
		historyIdx:    -1,
	}

	// Show the welcome system message
	var welcome string
	if cfg.IsResume {
		welcome = "Resuming session " + cfg.ChatID[:8]
		if cfg.ResumeTitle != "" {
			welcome += "  ·  " + cfg.ResumeTitle
		}
	} else {
		welcome = fmt.Sprintf("Session %s  ·  model: %s", cfg.ChatID[:8], m.modelName())
	}
	if cfg.RepoName != "" {
		welcome += "  ·  " + cfg.RepoName
	}
	if cfg.IsCode {
		welcome += fmt.Sprintf("  ·  code  ·  dir: %s", cfg.WorkDir)
	}
	m.messages = append(m.messages, newSystemMessage(welcome))
	if cfg.ResumeNote != "" {
		m.messages = append(m.messages, newSystemMessage(cfg.ResumeNote))
	}
	for _, t := range cfg.PriorTurns {
		if t.User {
			m.messages = append(m.messages, newUserMessage(t.Content))
		} else {
			m.messages = append(m.messages, ChatMessage{Role: RoleAssistant, Content: t.Content, Timestamp: time.Now()})
		}
	}
	return m
}

// PriorTurn is one earlier prompt (User) or answer of a resumed session, shown when it opens.
type PriorTurn struct {
	User    bool
	Content string
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
		tickCmd(),
		tea.EnableBracketedPaste,
		checkForUpdateCmd(m.cfg.Version, m.cfg.DisableUpdateCheck),
		pollNoticesCmd(m.cfg.NoticesFn),
	)
}

func tickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// ──────────────────────────────────────────────
//  Update
// ──────────────────────────────────────────────

// Update implements tea.Model. After each update, messages that finished are
// written to the terminal scrollback (see flushScrollback).
// The input box is kept as tall as its wrapped text (up to inputMaxLines) whatever changed
// it (typing, paste, history, the editor), so a long line wraps onto more rows instead of
// scrolling out of view.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(scrollbackDoneMsg); ok {
		m.printing = false
		return m.flushScrollback()
	}
	if fm, ok := m.handleFocus(msg); ok {
		return fm.syncInput(), nil
	}
	m = m.keyMeansFocused(msg)
	if done, ok := msg.(btwDoneMsg); ok {
		return m.btwDone(done).flushScrollback()
	}
	wasStreaming := m.streaming
	next, cmd := m.update(msg)
	nm, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	cmd = tea.Batch(cmd, nm.attention(m, msg))
	if wasStreaming && !nm.streaming && len(nm.queued) > 0 && nm.pendingApproval == nil && nm.pendingQuestion == nil {
		var sendCmd tea.Cmd
		nm, sendCmd = nm.releaseQueue()
		cmd = tea.Batch(cmd, sendCmd)
	}
	nm = nm.syncInput()
	if nm.ready && nm.effectiveInputRows() != nm.textarea.Height() {
		nm = nm.handleResize()
	}
	nm = nm.keepMenusInView()
	nm, mouseCmd := nm.syncMouse()
	nm, printCmd := nm.flushScrollback()
	return nm, tea.Batch(cmd, mouseCmd, printCmd)
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	if row, ok := cursorRow(msg); ok {
		return m.placeFromCursor(row), nil
	}

	switch msg := msg.(type) {
	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		newM := m.handleResize()
		if newM.cfg.InitialPrompt != "" && !newM.initialPromptSent {
			newM.initialPromptSent = true
			newM.textarea.SetValue(newM.cfg.InitialPrompt)
			return newM.submitInput()
		}
		return newM, nil

	case tickMsg:
		if m.streaming {
			m.spinnerIdx++
			// Redraw so the spinner and the live "Thinking… Ns" timer move
			// between stream events (rendered markdown is cached per message).
		}
		cmds = append(cmds, tickCmd())

	// ── Stream events (channel-based) ──────────

	case StreamEvent:
		cmds = append(cmds, m.handleStreamEvent(msg)...)

	case InterruptedMsg:
		// Ctrl+C already handled in handleKey; nothing more to do here.
		return m, nil

	case rewindDoneMsg:
		return m.rewound(msg), nil

	case editorDoneMsg:
		return m.editorDone(msg)

	case shellDoneMsg:
		m.messages = append(m.messages, newSystemMessage(formatShellOutput(msg.output, msg.err)))
		return m, nil

	case noticesMsg:
		for _, text := range msg {
			m.messages = append(m.messages, newSystemMessage(text))
		}
		return m, pollNoticesCmd(m.cfg.NoticesFn)

	case slashRunDoneMsg:
		text := msg.output
		if msg.err != nil {
			text = msg.name + " failed: " + msg.err.Error()
		} else if text == "" {
			text = msg.name + " done"
		}
		m.messages = append(m.messages, newSystemMessage(text))
		return m, nil

	case StreamDoneMsg:
		m.streaming = false
		m.toolWriting = ""
		for i := len(m.messages) - 1; i >= 0; i-- {
			if m.messages[i].Role == RoleAssistant && m.messages[i].Streaming {
				m.messages[i].finishStreaming()
				break
			}
		}
		if msg.Err != nil {
			m.turnFailed = true
			m.messages = append(m.messages, newSystemMessage("Error: "+ui.ProviderError(msg.Err.Error())))
		}
		m.textarea.Focus()
		cmds = append(cmds, textarea.Blink)

	// ── Approval ──────────────────────────────

	case ApprovalRequestMsg:
		m.pendingApproval = &msg

	case SessionsLoadedMsg:
		// Remove the "Loading sessions…" placeholder
		if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == RoleSystem {
			m.messages = m.messages[:len(m.messages)-1]
		}
		if msg.Err != nil {
			m.messages = append(m.messages, newSystemMessage("Error: "+msg.Err.Error()))
		} else {
			m.recentSessions = msg.Sessions
			m.messages = append(m.messages, newSystemMessage(m.formatSessions(msg.Sessions)))
		}

	case AccountLoadedMsg:
		if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == RoleSystem {
			m.messages = m.messages[:len(m.messages)-1]
		}
		if msg.Err != nil {
			m.messages = append(m.messages, newSystemMessage("Error: "+msg.Err.Error()))
		} else {
			m.messages = append(m.messages, newSystemMessage(formatAccount(msg.Info)))
		}

	case UsageLoadedMsg:
		if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == RoleSystem {
			m.messages = m.messages[:len(m.messages)-1]
		}
		if msg.Err != nil {
			m.messages = append(m.messages, newSystemMessage("Error: "+msg.Err.Error()))
		} else {
			m.messages = append(m.messages, newSystemMessage(formatUsage(msg.Info)))
		}

	case UsageAutoCheckMsg:
		if msg.Err == nil && msg.Info != nil {
			if line := formatUsageCompact(msg.Info); line != "" {
				m.messages = append(m.messages, newSystemMessage(line))
			}
		}

	case MCPListLoadedMsg:
		if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == RoleSystem {
			m.messages = m.messages[:len(m.messages)-1]
		}
		if msg.Err != nil {
			m.messages = append(m.messages, newSystemMessage("Error: "+msg.Err.Error()))
		} else {
			m.messages = append(m.messages, newSystemMessage(formatMCPList(msg.Items)))
		}

	case MCPActivatedMsg:
		if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == RoleSystem {
			m.messages = m.messages[:len(m.messages)-1]
		}
		if msg.Err != nil {
			m.messages = append(m.messages, newSystemMessage("Error activating "+msg.Name+": "+msg.Err.Error()))
		} else {
			m.messages = append(m.messages, newSystemMessage("Activated MCP server: "+msg.Name))
		}

	case ModelsLoadedMsg:
		if len(m.messages) > 0 && m.messages[len(m.messages)-1].Role == RoleSystem {
			m.messages = m.messages[:len(m.messages)-1]
		}
		if msg.Err != nil {
			m.messages = append(m.messages, newSystemMessage("Error loading models: "+msg.Err.Error()))
		} else {
			m.modelPickerItems = msg.Items
			m.modelPickerIdx = 0
			for i, item := range msg.Items {
				if item.Name == m.cfg.Model {
					m.modelPickerIdx = i
					break
				}
			}
			m.showModelPicker = true
		}

	case UpdateAvailableMsg:
		m.updateAvailable = msg.Version

	case clipboardImageMsg:
		if msg.silent && msg.err != nil {
			return m, nil // an empty Cmd+V with no image on the clipboard: nothing to do
		}
		if msg.fromKey && errors.Is(msg.err, errNoClipboardImage) {
			// No image: Ctrl+V keeps its usual text paste.
			var cmd tea.Cmd
			m.textarea, cmd = m.textarea.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
			return m, cmd
		}
		if msg.err != nil {
			m.setNotice(msg.err.Error(), !errors.Is(msg.err, errNoClipboardImage))
			return m, nil
		}
		return m.addImage(msg.img), nil

	case updateExecDoneMsg:
		// After `bai update` exits (success or failure), quit rather than
		// resuming — the binary on disk may have changed.
		return m, tea.Quit

	// ── Keyboard ──────────────────────────────

	case tea.KeyMsg:
		if m.pendingApproval != nil {
			return m.handleApprovalKey(msg)
		}
		if m.pendingQuestion != nil {
			return m.handleQuestionKey(msg)
		}
		if m.showModelPicker {
			return m.handleModelPickerKey(msg)
		}
		if m.rewind != nil {
			return m.handleRewindKey(msg)
		}
		if m.input.search != nil {
			return m.handleHistorySearchKey(msg)
		}
		return m.handleKey(msg)
	}

	// Route all remaining events to the textarea.
	// Textarea stays active even while streaming so the user can type ahead.
	{
		prevRows := m.effectiveInputRows()
		prevCount := m.showInputCount()

		var taCmd tea.Cmd
		m.textarea, taCmd = m.textarea.Update(msg)
		cmds = append(cmds, taCmd)

		// Relayout when the textarea grows/shrinks or the count indicator
		// appears/disappears.
		if m.effectiveInputRows() != prevRows || m.showInputCount() != prevCount {
			m = m.handleResize()
		}

		// Update slash menu whenever text changes
		m.updateSlashMenu()
	}

	return m, tea.Batch(cmds...)
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	m.input.notice = ""

	// Cmd+V on macOS is the terminal's own paste of the clipboard's text: with only an image on
	// the clipboard it arrives empty. A paste with text (even with an image also on the
	// clipboard, like a browser's Copy Image URL) stays a text paste.
	if isEmptyPaste(msg) {
		return m, emptyPasteImageCmd()
	}

	switch msg.String() {

	case "ctrl+r":
		return m.openHistorySearch(), nil

	case "backspace":
		// At the start of the input, Backspace removes the last attached image (its pill).
		if len(m.images) > 0 && m.cursorAtStart() {
			return m.removeLastImage(), nil
		}

	case "ctrl+v":
		// Paste an image from the clipboard (text paste arrives as a bracketed paste,
		// not as this key, so it is unaffected; with no image the key falls back to
		// the textarea's own Ctrl+V text paste).
		return m, pasteImageCmd(true)

	case "ctrl+s":
		return m.toggleStash(), nil

	case "ctrl+g":
		return m.openEditor()

	case "ctrl+c":
		if m.streaming && m.streamStop != nil {
			// Cancel current turn without quitting; drain remaining events in background.
			close(m.streamStop)
			m.streamStop = nil
			m.streaming = false
			m.toolWriting = ""
			m.messages = append(m.messages, newSystemMessage("Interrupted."))
			go func(ch <-chan StreamEvent) {
				for range ch {
				}
			}(m.streamCh)
			m.restoreQueue()
			m.textarea.Focus()
			return m.handleResize(), nil
		}
		// As in Claude Code: the first press clears the input, a second
		// press on an empty input within exitConfirm quits.
		if m.textarea.Value() != "" || len(m.images) > 0 {
			m.textarea.Reset()
			m.images = nil
			m.showSlash, m.showMention = false, false
			m.historyIdx = -1
			m.lastCtrlC = time.Time{}
			return m.handleResize(), nil
		}
		if time.Since(m.lastCtrlC) < exitConfirm {
			m.quit = true
			return m, tea.Quit
		}
		m.lastCtrlC = time.Now()
		return m, nil

	case "ctrl+d":
		if m.textarea.Value() == "" {
			m.quit = true
			return m, tea.Quit
		}

	case "ctrl+l":
		// Clear conversation display
		m.messages = m.messages[:0]
		m.messages = append(m.messages, newSystemMessage("Screen cleared."))
		return m, tea.ClearScreen

	case "shift+tab":
		// Cycle the permission mode, as in Claude Code.
		if m.cfg.IsCode && !m.showSlash {
			m.setMode(m.mode().next())
		}
		return m, nil

	case "ctrl+o":
		// Toggle collapsed thinking, narration and tool calls (#330), like
		// Claude Code's Ctrl+O. Printed messages can't be redrawn, so when
		// idle, expanding reprints the last response in full.
		m.showNarration = !m.showNarration
		if m.showNarration && !m.streaming {
			return m, m.printDetails()
		}
		return m, nil

	case "ctrl+y":
		// Copy last response (#288) — same target as bare /copy.
		if msg, ok := nthMessageFromEnd(m.messages, 1); ok {
			if method, err := copyToClipboardFn(msg.Content); err != nil {
				m.messages = append(m.messages, newSystemMessage("Copy failed: "+err.Error()))
			} else {
				m.messages = append(m.messages, newSystemMessage(fmt.Sprintf("Copied (%s).", method)))
			}
		}
		return m, nil

	case "enter":
		if m.showMention {
			m.acceptMention()
			return m, nil
		}
		// /btw runs now, even while a turn streams (btw.go).
		if q, ok := btwQuestion(m.textarea.Value()); ok {
			return m.startBtw(q)
		}
		if m.showSlash && len(m.slashMatches) > 0 {
			// Enter runs the command on the first press: the one typed exactly,
			// else the highlighted suggestion. A command that needs an argument
			// is filled in with a space to type it after.
			return m.runSlashSelection()
		}
		if m.streaming {
			// Enter on an empty input with messages queued sends them now.
			if strings.TrimSpace(m.textarea.Value()) == "" && len(m.images) == 0 && len(m.queued) > 0 {
				return m.sendQueuedNow(), nil
			}
			return m.queueInput(), nil
		}
		return m.submitInput()

	case "up":
		if m.showMention {
			m.mentionIdx = max(m.mentionIdx-1, 0)
			return m, nil
		}
		if m.showSlash {
			if m.slashIdx > 0 {
				m.slashIdx--
			}
			return m, nil
		}
		// History navigation
		if !m.textarea.Focused() {
			break
		}
		if m.historyIdx == -1 && len(m.inputHistory) > 0 {
			m.historyDraft = m.textarea.Value()
			m.historyIdx = len(m.inputHistory) - 1
			m.textarea.SetValue(m.inputHistory[m.historyIdx])
			m.textarea.CursorEnd()
			return m, nil
		} else if m.historyIdx > 0 {
			m.historyIdx--
			m.textarea.SetValue(m.inputHistory[m.historyIdx])
			m.textarea.CursorEnd()
			return m, nil
		}

	case "down":
		if m.showMention {
			m.mentionIdx = min(m.mentionIdx+1, len(m.mentionMatches)-1)
			return m, nil
		}
		if m.showSlash {
			if m.slashIdx < len(m.slashMatches)-1 {
				m.slashIdx++
			}
			return m, nil
		}
		// History navigation
		if m.historyIdx != -1 {
			if m.historyIdx < len(m.inputHistory)-1 {
				m.historyIdx++
				m.textarea.SetValue(m.inputHistory[m.historyIdx])
			} else {
				m.historyIdx = -1
				m.textarea.SetValue(m.historyDraft)
			}
			m.textarea.CursorEnd()
			return m, nil
		}

	case "esc":
		if m.showMention {
			m.showMention = false
			return m, nil
		}
		if m.showSlash {
			m.showSlash = false
			return m, nil
		}
		// Esc on an empty input takes the last queued message back to edit,
		// unless the running turn has already taken it.
		if m.streaming && m.textarea.Value() == "" && len(m.queued) > 0 {
			last := len(m.queued) - 1
			q := m.queued[last]
			if q.id != 0 && !unqueueSteer(q.id) {
				return m, nil
			}
			m.textarea.SetValue(q.text)
			m.textarea.CursorEnd()
			m.images = append(m.images, q.images...)
			m.queued = m.queued[:last]
			return m.handleResize(), nil
		}
		// Esc Esc on an empty input opens /rewind, as in Claude Code.
		if !m.streaming && m.textarea.Value() == "" && m.cfg.RewindFn != nil {
			if time.Since(m.lastEsc) < doubleEsc {
				m.lastEsc = time.Time{}
				return m.openRewind(), nil
			}
			m.lastEsc = time.Now()
			return m, nil
		}

	case "tab":
		if m.showMention {
			m.acceptMention()
			return m, nil
		}
		if m.showSlash && len(m.slashMatches) > 0 {
			// Tab only completes; Enter runs.
			return m.completeSlashCommand(), nil
		}
	}

	var taCmd tea.Cmd
	m.textarea, taCmd = m.textarea.Update(msg)
	cmds = append(cmds, taCmd)
	m.updateSlashMenu()
	m.updateMentionMenu()

	return m, tea.Batch(cmds...)
}

func (m Model) handleModelPickerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "ctrl+p":
		if m.modelPickerIdx > 0 {
			m.modelPickerIdx--
		}
	case "down", "ctrl+n":
		if m.modelPickerIdx < len(m.modelPickerItems)-1 {
			m.modelPickerIdx++
		}
	case "enter":
		if len(m.modelPickerItems) > 0 {
			selected := m.modelPickerItems[m.modelPickerIdx]
			m.cfg.Model = selected.Name
			m.showModelPicker = false
			m.messages = append(m.messages, newSystemMessage("Switched to model: "+selected.Name))
		}
	case "esc", "ctrl+c":
		m.showModelPicker = false
	}
	return m, nil
}

func (m Model) submitInput() (tea.Model, tea.Cmd) {
	input := strings.TrimSpace(m.textarea.Value())
	if input == "" && len(m.images) == 0 {
		return m, nil
	}

	// Handle slash commands
	if strings.HasPrefix(input, "/") {
		return m.handleSlashCommand(input)
	}
	// "!<command>" runs it in the shell, as in Claude Code.
	if command, ok := shellCommand(input); ok && m.cfg.ShellFn != nil {
		return m.runShell(input, command)
	}

	m.textarea.Reset()
	m.showSlash = false
	m.showMention = false
	if input != "" {
		m.recordHistory(input) // dedupes consecutive repeats, caps, persists
	}

	// The user message goes to scrollback with the rest of the conversation.
	sent := m.images
	userMsg := newUserMessage(input)
	userMsg.Images = chipsOf(sent)
	m.messages = append(m.messages, userMsg)
	m.streaming = true
	m.turnStart, m.turnFailed = time.Now(), false

	isNew := m.isNewChat
	m.isNewChat = false

	// Open the stream and start pumping events via cmd chaining.
	handOffImages(sent)
	m.images = nil
	m.streamStop = make(chan struct{})
	prompt := input
	if prompt == "" { // images only
		prompt = imageOnlyPrompt
	}
	m.streamCh = m.submitFn(m.cfg.ChatID, m.cfg.Model, prompt, isNew)
	return m, waitForStreamEvent(m.streamCh, m.streamStop)
}

// exitConfirm is how soon a second Ctrl+C on an empty input must follow the
// first to quit.
const exitConfirm = 2 * time.Second

// queuedMsg is a message typed while a turn runs. id is its place in the
// steering queue the running turn reads (0: not for the turn, e.g. a slash
// command); images are the ones attached when it was queued.
type queuedMsg struct {
	text   string
	id     int
	images []Image
}

// steerable reports whether a queued input can go to the running turn: slash
// commands and "!" shell commands run on their own when the turn ends.
func steerable(input string) bool {
	return !strings.HasPrefix(input, "/") && !strings.HasPrefix(input, "!")
}

// queueInput takes what is typed while a turn runs (Enter while streaming)
// and the images attached to it. The running turn reads it at its next step;
// a slash or shell command waits for the turn to end.
func (m Model) queueInput() Model {
	input := strings.TrimSpace(m.textarea.Value())
	if input == "" && len(m.images) == 0 {
		return m
	}
	q := queuedMsg{text: input, images: m.images}
	if steerable(input) {
		text := input
		if text == "" {
			text = imageOnlyPrompt
		}
		q.id = queueSteer(text, m.images)
	}
	m.images = nil
	m.queued = append(m.queued, q)
	m.textarea.Reset()
	m.showSlash, m.showMention = false, false
	m.historyIdx = -1
	return m.handleResize()
}

// restoreQueue puts queued messages back into the input, ahead of anything
// typed since, so nothing is lost when the turn is interrupted or fails.
func (m *Model) restoreQueue() {
	clearSteer()
	if len(m.queued) == 0 {
		return
	}
	parts := make([]string, 0, len(m.queued)+1)
	for _, q := range m.queued {
		parts = append(parts, q.text)
		m.images = append(m.images, q.images...)
	}
	parts = append(parts, m.textarea.Value())
	m.queued = nil
	m.textarea.SetValue(strings.TrimSpace(strings.Join(parts, "\n")))
	m.textarea.CursorEnd()
}

// releaseQueue runs when a turn ends with messages queued: after a clean
// finish they are sent together as the next turn, keeping any draft in the
// input; after a failure they go back into the input instead.
func (m Model) releaseQueue() (Model, tea.Cmd) {
	if m.turnFailed {
		m.restoreQueue()
		return m.handleResize(), nil
	}
	clearSteer()
	draft := m.textarea.Value()
	draftImages := m.images
	texts := make([]string, 0, len(m.queued))
	var images []Image
	for _, q := range m.queued {
		if q.text != "" {
			texts = append(texts, q.text)
		}
		images = append(images, q.images...)
	}
	m.textarea.SetValue(strings.Join(texts, "\n\n"))
	m.images = images
	m.queued = nil
	next, cmd := m.submitInput()
	nm := next.(Model)
	nm.textarea.SetValue(draft)
	nm.textarea.CursorEnd()
	nm.images = draftImages
	return nm.handleResize(), cmd
}

// sendQueuedNow asks the running turn to read the queued messages now
// (Enter on an empty input): the model request in flight is cut short; a
// running tool finishes first. With only slash or shell commands queued there
// is nothing for the turn to take, and it says so.
func (m Model) sendQueuedNow() Model {
	if !requestSendNow() {
		m.setNotice("Queued commands run when the turn ends.", false)
		return m
	}
	m.setNotice("Sending your message now…", false)
	return m
}

// steered records that the running turn took queued messages ids: they leave
// the queue and appear in the conversation where the model read them.
func (m Model) steered(ids []int) Model {
	taken := make(map[int]bool, len(ids))
	for _, id := range ids {
		taken[id] = true
	}
	if i := m.streamingAssistant(); i >= 0 {
		m.messages[i].finishStreaming()
	}
	kept := m.queued[:0]
	for _, q := range m.queued {
		if q.id != 0 && taken[q.id] {
			msg := newUserMessage(q.text)
			msg.Images = chipsOf(q.images)
			msg.steered = true
			m.messages = append(m.messages, msg)
			continue
		}
		kept = append(kept, q)
	}
	m.queued = kept
	return m.handleResize()
}

func (m Model) handleSlashCommand(input string) (tea.Model, tea.Cmd) {
	m.textarea.Reset()
	m.showSlash = false
	m.showMention = false

	switch {
	case input == "/update":
		exe, err := os.Executable()
		if err != nil {
			m.messages = append(m.messages, newSystemMessage("Could not locate "+app.Current().Name+" binary: "+err.Error()))
			break
		}
		cmd := exec.Command(exe, "update")
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
			return updateExecDoneMsg{err: err}
		})

	case input == btwCommand || strings.HasPrefix(input, btwCommand+" "):
		q, _ := btwQuestion(input)
		return m.startBtw(q)

	case input == "/exit" || input == "/quit":
		m.quit = true
		return m, tea.Quit

	case input == "/paste":
		return m, pasteImageCmd(false)

	case input == "/clear":
		m.messages = m.messages[:0]
		m.messages = append(m.messages, newSystemMessage("Conversation cleared."))
		return m, tea.ClearScreen

	case input == "/reset":
		m.messages = m.messages[:0]
		m.isNewChat = true
		m.messages = append(m.messages, newSystemMessage(
			fmt.Sprintf("New session started  ·  model: %s", m.modelName())))
		return m, tea.ClearScreen

	case input == "/help":
		m.messages = append(m.messages, newSystemMessage(helpText()))

	case input == "/new":
		m.cfg.ChatID = uuid.New().String()
		m.isNewChat = true
		m.messages = m.messages[:0]
		m.messages = append(m.messages, newSystemMessage(
			fmt.Sprintf("New session  ·  %s  ·  model: %s", m.cfg.ChatID[:8], m.modelName())))

	case input == "/model" || strings.HasPrefix(input, "/model "):
		arg := strings.TrimSpace(strings.TrimPrefix(input, "/model"))
		if arg == "" {
			if m.cfg.ListModelsFn != nil {
				m.messages = append(m.messages, newSystemMessage("Loading models…"))
				fn := m.cfg.ListModelsFn
				return m, func() tea.Msg {
					items, err := fn()
					return ModelsLoadedMsg{Items: items, Err: err}
				}
			}
			m.messages = append(m.messages, newSystemMessage("Model: "+m.cfg.Model))
		} else {
			m.cfg.Model = strings.TrimSpace(arg)
			m.messages = append(m.messages, newSystemMessage("Switched to model: "+m.cfg.Model))
		}

	case input == "/copy" || strings.HasPrefix(input, "/copy"):
		arg := strings.TrimSpace(strings.TrimPrefix(input, "/copy"))
		var text string
		switch {
		case arg == "":
			if msg, ok := nthMessageFromEnd(m.messages, 1); ok {
				text = msg.Content
			}
		case arg == "code" || strings.HasPrefix(arg, "code "):
			if msg, ok := nthMessageFromEnd(m.messages, 1); ok {
				blocks := codeBlocksIn(msg.Content)
				idxArg := strings.TrimSpace(strings.TrimPrefix(arg, "code"))
				n := len(blocks)
				if idxArg != "" {
					if parsed, convErr := strconv.Atoi(idxArg); convErr == nil {
						n = parsed
					} else {
						n = 0 // forces the "nothing to copy" message below
					}
				}
				if n >= 1 && n <= len(blocks) {
					text = blocks[n-1]
				}
			}
		default:
			if n, convErr := strconv.Atoi(arg); convErr == nil {
				if msg, ok := nthMessageFromEnd(m.messages, n); ok {
					text = msg.Content
				}
			}
		}
		if text == "" {
			m.messages = append(m.messages, newSystemMessage("Nothing to copy."))
		} else if method, err := copyToClipboardFn(text); err != nil {
			m.messages = append(m.messages, newSystemMessage("Copy failed: "+err.Error()))
		} else {
			m.messages = append(m.messages, newSystemMessage(fmt.Sprintf("Copied (%s).", method)))
		}

	case input == "/retry" || strings.HasPrefix(input, "/retry "):
		if m.cfg.RetryFn == nil {
			m.messages = append(m.messages, newSystemMessage("Retry is not available in this session."))
			break
		}
		arg := strings.TrimSpace(strings.TrimPrefix(input, "/retry"))
		var modelOverride string
		if arg != "" {
			if !strings.HasPrefix(arg, "--model ") {
				m.messages = append(m.messages, newSystemMessage("Usage: /retry [--model <name>]"))
				break
			}
			modelOverride = strings.TrimSpace(strings.TrimPrefix(arg, "--model "))
		}
		ch, prompt, err := m.cfg.RetryFn(modelOverride)
		if err != nil {
			m.messages = append(m.messages, newSystemMessage(err.Error()))
			break
		}
		if idx := lastUserMessageIndex(m.messages); idx >= 0 {
			m.messages = m.messages[:idx] // drop the old turn — new one replaces it in place
		}
		if modelOverride != "" {
			m.messages = append(m.messages, newSystemMessage("Retrying with model: "+modelOverride))
		}
		m.messages = append(m.messages, newUserMessage(prompt))
		m.streaming = true
		m.turnStart, m.turnFailed = time.Now(), false
		m.streamStop = make(chan struct{})
		m.streamCh = ch
		return m, waitForStreamEvent(m.streamCh, m.streamStop)

	case input == "/sessions":
		if m.cfg.ListSessionsFn != nil {
			m.messages = append(m.messages, newSystemMessage("Loading sessions…"))
			fn := m.cfg.ListSessionsFn
			return m, func() tea.Msg {
				sessions, err := fn()
				return SessionsLoadedMsg{Sessions: sessions, Err: err}
			}
		}
		m.messages = append(m.messages, newSystemMessage("Session listing not available"))

	case strings.HasPrefix(input, "/resume "):
		id := strings.TrimSpace(strings.TrimPrefix(input, "/resume "))
		if n, err := strconv.Atoi(id); err == nil && n >= 1 && n <= len(m.recentSessions) {
			s := m.recentSessions[n-1]
			m.cfg.ChatID = s.ID
			m.isNewChat = false
			label := s.ID
			if len(label) > 8 {
				label = label[:8]
			}
			if s.Title != "" {
				label += "  " + s.Title
			}
			m.messages = append(m.messages, newSystemMessage("Resumed: "+label))
		} else {
			m.cfg.ChatID = id
			m.isNewChat = false
			m.messages = append(m.messages, newSystemMessage("Resumed: "+id))
		}

	case input == "/mcp" || strings.HasPrefix(input, "/mcp "):
		arg := strings.TrimSpace(strings.TrimPrefix(input, "/mcp"))
		if arg == "" {
			if m.cfg.MCPListFn != nil {
				m.messages = append(m.messages, newSystemMessage("Loading MCP servers…"))
				fn := m.cfg.MCPListFn
				return m, func() tea.Msg {
					items, err := fn()
					return MCPListLoadedMsg{Items: items, Err: err}
				}
			}
			m.messages = append(m.messages, newSystemMessage("MCP listing not available"))
		} else if verb, name, ok := strings.Cut(arg, " "); ok && (verb == "on" || verb == "off") && m.cfg.MCPIncludeFn != nil {
			name = strings.TrimSpace(name)
			if m.cfg.MCPIncludeFn(name, verb == "on") {
				m.messages = append(m.messages, newSystemMessage(name+" is "+verb+" for this session."))
			} else {
				m.messages = append(m.messages, newSystemMessage(name+" isn't an included agent; /mcp lists them."))
			}
		} else {
			if m.cfg.MCPActivateFn != nil {
				name := strings.TrimSpace(arg)
				m.messages = append(m.messages, newSystemMessage("Activating "+name+"…"))
				fn := m.cfg.MCPActivateFn
				return m, func() tea.Msg {
					err := fn(name)
					return MCPActivatedMsg{Name: name, Err: err}
				}
			}
			m.messages = append(m.messages, newSystemMessage("MCP activation not available"))
		}

	case input == "/chat":
		if !m.cfg.IsCode {
			m.messages = append(m.messages, newSystemMessage("Already in chat mode"))
			break
		}
		m.cfg.IsCode = false
		if m.cfg.SetCodeModeFn != nil {
			m.cfg.SetCodeModeFn(false)
		}
		m.messages = append(m.messages, newSystemMessage("Switched to chat mode — file tools unloaded"))

	case input == "/code":
		if m.cfg.IsCode {
			m.messages = append(m.messages, newSystemMessage("Already in code mode — use /auto to toggle tool approval"))
			break
		}
		if m.cfg.SetCodeModeFn != nil {
			m.cfg.IsCode = true
			m.cfg.SetCodeModeFn(true)
			m.messages = append(m.messages, newSystemMessage("Switched to code mode — file tools loaded"))
		} else {
			m.messages = append(m.messages, newSystemMessage(
				"File tools are not available in this session.\nStart with `"+app.Current().Name+" code [prompt]` for the full agentic experience."))
		}

	case input == "/auto":
		if !m.cfg.IsCode {
			m.messages = append(m.messages, newSystemMessage("/auto is only available in code sessions (bai code)"))
			break
		}
		m.cfg.AutoApply = !m.cfg.AutoApply
		if m.cfg.SetAutoApplyFn != nil {
			m.cfg.SetAutoApplyFn(m.cfg.AutoApply)
		}
		state := "disabled — tools will prompt for approval"
		if m.cfg.AutoApply {
			state = "enabled — tools will execute without prompting"
		}
		m.messages = append(m.messages, newSystemMessage("Auto-apply "+state))

	case input == "/max-turns" || strings.HasPrefix(input, "/max-turns "):
		arg := strings.TrimSpace(strings.TrimPrefix(input, "/max-turns"))
		switch n, err := strconv.Atoi(arg); {
		case m.cfg.SetMaxTurnsFn == nil:
			m.messages = append(m.messages, newSystemMessage("/max-turns is only available in code sessions"))
		case arg == "" && m.cfg.MaxTurns <= 0:
			m.messages = append(m.messages, newSystemMessage("Max turns: no limit. Set one with /max-turns <n>."))
		case arg == "":
			m.messages = append(m.messages, newSystemMessage(fmt.Sprintf("Max turns: %d agentic steps per request. Set with /max-turns <n> (0 = no limit).", m.cfg.MaxTurns)))
		case err != nil || n < 0:
			m.messages = append(m.messages, newSystemMessage("Usage: /max-turns <n>  (0 = no limit)"))
		case n == 0:
			m.cfg.MaxTurns = 0
			m.cfg.SetMaxTurnsFn(0)
			m.messages = append(m.messages, newSystemMessage("Max turns: no limit for this session. Type \"continue\" to resume a paused request."))
		default:
			m.cfg.MaxTurns = n
			m.cfg.SetMaxTurnsFn(n)
			m.messages = append(m.messages, newSystemMessage(fmt.Sprintf("Max turns set to %d for this session. Type \"continue\" to resume a paused request.", n)))
		}

	case input == "/theme" || strings.HasPrefix(input, "/theme "):
		m.handleThemeCommand(strings.TrimSpace(strings.TrimPrefix(input, "/theme")))

	case input == "/plan":
		if !m.cfg.IsCode {
			m.messages = append(m.messages, newSystemMessage("/plan is only available in code sessions (bai code)"))
			break
		}
		m.cfg.PlanMode = !m.cfg.PlanMode
		if m.cfg.SetPlanModeFn != nil {
			m.cfg.SetPlanModeFn(m.cfg.PlanMode)
		}
		state := "disabled — tools can modify files and run commands again"
		if m.cfg.PlanMode {
			state = "enabled — read-only tools only until you type /plan again"
		}
		m.messages = append(m.messages, newSystemMessage("Plan mode "+state))

	case input == "/account":
		if m.cfg.AccountFn != nil {
			m.messages = append(m.messages, newSystemMessage("Loading account…"))
			fn := m.cfg.AccountFn
			return m, func() tea.Msg {
				info, err := fn()
				return AccountLoadedMsg{Info: info, Err: err}
			}
		}
		m.messages = append(m.messages, newSystemMessage("Account info not available"))

	case input == "/usage":
		if m.cfg.UsageFn != nil {
			m.messages = append(m.messages, newSystemMessage("Loading usage…"))
			fn := m.cfg.UsageFn
			return m, func() tea.Msg {
				info, err := fn()
				return UsageLoadedMsg{Info: info, Err: err}
			}
		}
		m.messages = append(m.messages, newSystemMessage("Usage info not available"))

	case input == "/tools" && m.cfg.IsCode:
		m.messages = append(m.messages, newSystemMessage(
			"Available tools: read_file · edit_file · write_file · list_dir · search_files · search_content · bash · web_fetch · web_search\n"+
				"MCP tools: mcp__<server>__<tool>  (configure in .bai/settings.yaml)"))

	case input == "/rewind":
		return m.openRewind(), nil

	case input == "/status":
		m.messages = append(m.messages, newSystemMessage(m.statusText()))

	case input == "/context":
		m.messages = append(m.messages, newSystemMessage(
			fmt.Sprintf("Chat ID: %s  ·  Messages: %d", m.cfg.ChatID, len(m.messages))))

	case input == "/remember" || strings.HasPrefix(input, "/remember "):
		reply, note := runRememberCommand(strings.TrimSpace(strings.TrimPrefix(input, "/remember")), time.Now(), m.cfg.RememberFn != nil)
		if note != "" && m.cfg.RememberFn != nil {
			m.cfg.RememberFn(note)
		}
		m.messages = append(m.messages, newSystemMessage(reply))

	case input == "/memory" || strings.HasPrefix(input, "/memory "):
		m.messages = append(m.messages, newSystemMessage(runMemoryCommand(strings.TrimSpace(strings.TrimPrefix(input, "/memory")))))

	default:
		// Check custom commands loaded from .bai/commands/*.md and
		// ~/.bai/commands/*.md.
		cmdName := strings.Fields(input)[0] // e.g. "/review"
		cmdArgs := strings.TrimSpace(strings.TrimPrefix(input, cmdName))
		for _, c := range m.cfg.CustomCommands {
			if c.Name == cmdName && c.Run != nil && c.Prompt != "" && cmdArgs != "" {
				c.Run = nil // text follows: send the prompt (below)
			}
			if c.Name == cmdName && c.Run != nil && c.Instant {
				out, err := c.Run(cmdArgs)
				if err != nil {
					out = cmdName + " failed: " + err.Error()
				}
				m.messages = append(m.messages, newSystemMessage(out))
				return m, nil
			}
			if c.Name == cmdName && c.Run != nil {
				run := c.Run
				m.messages = append(m.messages, newSystemMessage(cmdName+" …"))
				return m, func() tea.Msg {
					out, err := run(cmdArgs)
					return slashRunDoneMsg{name: cmdName, output: out, err: err}
				}
			}
			if c.Name == cmdName && c.Prompt != "" {
				prompt := expandArguments(c.Prompt, cmdArgs)
				// Show what was typed, as Claude Code does; the model gets
				// the expanded prompt.
				m.messages = append(m.messages, newUserMessage(input))
				m.streaming = true
				m.turnStart, m.turnFailed = time.Now(), false
				isNew := m.isNewChat
				m.isNewChat = false
				m.streamCh = m.submitFn(m.cfg.ChatID, m.cfg.Model, prompt, isNew)
				return m, waitForStreamEvent(m.streamCh, m.streamStop)
			}
		}
		m.messages = append(m.messages, newSystemMessage("Unknown command: "+input))
	}

	return m, nil
}

// slashCommandNeedsArg lists commands that can't run without an argument:
// Enter fills them in with a trailing space and waits for it. Commands that
// also work bare (/model lists models, /mcp and /memory list entries) run on
// the first Enter.
var slashCommandNeedsArg = map[string]bool{
	"/resume":   true,
	"/btw":      true,
	"/remember": true,
}

// runMemoryCommand handles the /memory slash command: bare shows the notes
// files (/remember) and lists active entries, a key shows one, and
// "delete <key>" removes one. All memory I/O is
// local-filesystem-only (no network), so this runs synchronously like /tools
// and /context rather than needing the async cfg.XxxFn + tea.Cmd pattern
// /mcp, /account, and /usage use for backend calls.
func runMemoryCommand(arg string) string {
	mgr := memory.New(".")

	switch {
	case arg == "":
		notes := notesListing(".")
		entries, err := mgr.List()
		if err != nil {
			return notes + "Error listing memory: " + err.Error()
		}
		if len(entries) == 0 {
			return notes + "No memory entries — see docs for memory_write, or `" + app.Current().Name + " memory list`"
		}
		noun := "entries"
		if len(entries) == 1 {
			noun = "entry"
		}
		lines := make([]string, 0, len(entries)+1)
		lines = append(lines, fmt.Sprintf("%d memory %s:", len(entries), noun))
		for _, e := range entries {
			lines = append(lines, fmt.Sprintf("  %s [%s] — %s", e.Key, e.Scope, e.Preview()))
		}
		return notes + strings.Join(lines, "\n")

	case strings.HasPrefix(arg, "delete "):
		key := strings.TrimSpace(strings.TrimPrefix(arg, "delete "))
		if err := mgr.Delete(key); err != nil {
			return fmt.Sprintf("Error deleting %s: %v", key, err)
		}
		return "Deleted memory entry: " + key

	default:
		key := arg
		entry, err := mgr.Read(key)
		if err != nil {
			return fmt.Sprintf("Error reading %s: %v", key, err)
		}
		return fmt.Sprintf("%s [%s]\n\n%s", entry.Key, entry.Scope, entry.Content)
	}
}

// runRememberCommand handles /remember <text> (saved to ~/.bai/memory.md)
// and /remember --project <text> (saved to .bai/memory.md at the repo root).
// It returns the reply to show and, once saved, the note for the running
// session (live: the session takes it).
func runRememberCommand(arg string, now time.Time, live bool) (reply, note string) {
	path, where := memory.UserNotesPath(), "your notes"
	if rest, ok := strings.CutPrefix(arg, "--project"); ok && (rest == "" || rest[0] == ' ') {
		arg = strings.TrimSpace(rest)
		path, where = memory.ProjectNotesPath("."), "this project's notes"
	}
	if arg == "" {
		return "Usage: /remember <text>  ·  /remember --project <text>", ""
	}
	if err := memory.AppendNote(path, arg, now); err != nil {
		return "Could not remember that: " + err.Error(), ""
	}
	note = strings.Join(strings.Fields(arg), " ")
	if live {
		return fmt.Sprintf("Remembered in %s (%s). This session and new ones use it; /memory shows the notes.", where, path), note
	}
	return fmt.Sprintf("Remembered in %s (%s). New sessions load it; /memory shows the notes.", where, path), note
}

// notesListing is the /memory section for the two notes files: each path and
// its contents, followed by a blank line.
func notesListing(cwd string) string {
	var b strings.Builder
	for _, f := range []struct{ label, path string }{
		{"Your notes", memory.UserNotesPath()},
		{"Project notes", memory.ProjectNotesPath(cwd)},
	} {
		if f.path == "" {
			continue
		}
		fmt.Fprintf(&b, "%s (%s):\n", f.label, f.path)
		if n := memory.ReadNotes(f.path, 0); n != "" {
			b.WriteString(n + "\n\n")
		} else {
			b.WriteString("  (none yet: /remember <text>)\n\n")
		}
	}
	return b.String()
}

// slashSelection is the command Enter or Tab acts on: the one whose name was
// typed exactly, else the highlighted suggestion.
func (m *Model) slashSelection() (SlashCommand, bool) {
	if len(m.slashMatches) == 0 {
		return SlashCommand{}, false
	}
	typed := strings.TrimSpace(m.textarea.Value())
	for _, c := range m.slashMatches {
		if c.Name == typed {
			return c, true
		}
	}
	return m.slashMatches[min(m.slashIdx, len(m.slashMatches)-1)], true
}

// runSlashSelection fills in the selected command and runs it in one step;
// a command that needs an argument is filled in with a trailing space and
// waits for it.
func (m *Model) runSlashSelection() (tea.Model, tea.Cmd) {
	cmd, ok := m.slashSelection()
	if !ok {
		return *m, nil
	}
	return m.runSlash(cmd)
}

// runSlash fills in cmd and runs it; a command that needs an argument is
// filled in with a trailing space and waits for it.
func (m *Model) runSlash(cmd SlashCommand) (tea.Model, tea.Cmd) {
	m.showSlash = false
	if slashCommandNeedsArg[cmd.Name] {
		m.textarea.SetValue(cmd.Name + " ")
		m.textarea.CursorEnd()
		return *m, nil
	}
	m.textarea.SetValue(cmd.Name)
	m.textarea.CursorEnd()
	return m.submitInput()
}

// completeSlashCommand fills in the selected command without running it
// (Tab), with a trailing space when it needs an argument.
func (m Model) completeSlashCommand() Model {
	cmd, ok := m.slashSelection()
	if !ok {
		return m
	}
	m.showSlash = false
	name := cmd.Name
	if slashCommandNeedsArg[name] {
		name += " "
	}
	m.textarea.SetValue(name)
	m.textarea.CursorEnd()
	return m
}

func (m *Model) updateSlashMenu() {
	val := m.textarea.Value()
	if strings.HasPrefix(val, "/") && !strings.Contains(val, "\n") {
		m.slashMatches = matchSlashCommands(val, m.cfg.CustomCommands)
		m.showSlash = len(m.slashMatches) > 0
		if m.slashIdx >= len(m.slashMatches) {
			m.slashIdx = 0
		}
	} else {
		m.showSlash = false
	}
}

// ensureAssistantMsg returns the index of the response being streamed,
// starting one if there is none. Notes added after it (a usage warning)
// don't split the response: events keep going to the same message.
func (m *Model) ensureAssistantMsg() int {
	if i := m.streamingAssistant(); i >= 0 {
		return i
	}
	m.messages = append(m.messages, newAssistantMessage())
	return len(m.messages) - 1
}

// streamingAssistant returns the index of the assistant message still
// streaming in the current turn, or -1.
func (m *Model) streamingAssistant() int {
	for i := len(m.messages) - 1; i >= 0; i-- {
		switch {
		case m.messages[i].Role == RoleUser:
			return -1
		case m.messages[i].Role == RoleAssistant && m.messages[i].Streaming:
			return i
		}
	}
	return -1
}

// effectiveInputRows computes the visual row count for the current textarea
// value, accounting for both explicit newlines and word-wrap at the current
// terminal width. The result is clamped to [inputMinLines, inputMaxLines].
func (m Model) effectiveInputRows() int {
	w := m.width - 4 // textarea inner width (border + padding)
	if w <= 0 {
		w = 80
	}
	total := 0
	for _, line := range strings.Split(m.textarea.Value(), "\n") {
		// The box wraps at word boundaries, so count rows the same way (a character count
		// under-counts and the last row scrolled out of sight). One column is kept for the
		// cursor at the end of a full row.
		total += strings.Count(ansi.Wrap(line, max(w-1, 1), " "), "\n") + 1
	}
	if total < inputMinLines {
		return inputMinLines
	}
	if total > inputMaxLines {
		return inputMaxLines
	}
	return total
}

// showInputCount returns true when the char/line indicator should be shown.
func (m Model) showInputCount() bool {
	val := m.textarea.Value()
	return len([]rune(val)) > countThreshold || strings.ContainsRune(val, '\n')
}

func (m Model) handleResize() Model {
	m.width = max(m.width, 40)
	m.height = max(m.height, 10)
	m.textarea.SetWidth(m.width - 4)
	m.textarea.SetHeight(m.effectiveInputRows())
	m.ready = true
	return m
}

func helpText() string {
	return strings.Join([]string{
		"",
		"  Keyboard shortcuts",
		"  ─────────────────────────────────",
		"  Enter          Send message (while a turn runs: read at its next step; Enter on an empty input sends it now; Esc edits the last one)",
		"  Shift+Enter    New line",
		"  Up/Down        Navigate input history (saved per project)",
		"  Ctrl+R          Search history; Ctrl+R again for older, Enter/Tab to accept, Esc to cancel",
		"  Ctrl+S          Stash the input; on an empty input, restore the last stash",
		"  Ctrl+G          Edit the input in $VISUAL / $EDITOR",
		"  Ctrl+L         Clear screen",
		"  Ctrl+C          Interrupt turn, else clear the input; twice on an empty input quits",
		"  Ctrl+D          Quit",
		"  Ctrl+Y          Copy last response",
		"  Ctrl+V / Cmd+V  Paste an image from the clipboard (Cmd+V on macOS); /paste also works; Backspace at the start removes the last one",
		"  Ctrl+O          Show/hide thinking and narration between tool calls",
		"  Shift+Tab       Cycle mode: default → accept edits → plan (code sessions)",
		"  !<command>      Run a command in your shell; the model sees its output",
		"  Esc Esc         Rewind code and/or conversation to an earlier message",
		"  @path           Attach a file or folder (Tab/Enter picks from the list)",
		"  Scroll/select  The conversation is in your terminal's scrollback: scroll and select as usual",
		"",
		"  Slash commands",
		"  ─────────────────────────────────",
		"  /new             Start a fresh session",
		"  /model [name]    Show or switch model (aliases: auto, fast, think, opus — strongest, slowest)",
		"  /copy [n|code [n]]  Copy last response, an earlier one, or a code block",
		"  /retry [--model <name>]  Resend the last message, replacing the response",
		"  /btw <question>  Ask a quick side question; no tools, not added to the conversation",
		"  /max-turns [n]   Show or set the agentic step limit (0 = no limit)",
		"  /sessions        List recent sessions",
		"  /resume <id|n>   Resume a session",
		"  /code            Switch to code mode (file tools)",
		"  /chat            Switch to chat mode (no tools)",
		"  /auto            Toggle auto-apply for code tools",
		"  /plan            Toggle plan mode (read-only tools until exited)",
		"  /mcp [name]      List or activate MCP servers; /mcp on|off <name> for included ones",
		"  /remember [--project] <text>  Save a note that every new session loads",
		"  /memory [key]    Show remembered notes and memory entries; show or `delete <key>` an entry",
		"  /account         Show account info",
		"  /usage           Show token usage",
		"  /theme [mode]    Show or switch the color theme: light, dark or auto",
		"  /fix-pr <n|url>  Fix a pull request's failing CI and update the PR",
		"  /pr [notes]      Commit the current changes on a branch and open a PR",
		"  /update          Check for a newer version and upgrade",
		"  /clear  /reset  /context  /exit",
		"",
	}, "\n")
}

func (m *Model) formatSessions(sessions []SessionInfo) string {
	if len(sessions) == 0 {
		return "No sessions found. Use /new to start one."
	}
	var sb strings.Builder
	sb.WriteString("\n  Recent sessions:\n")
	for i, s := range sessions {
		id8 := s.ID
		if len(id8) > 8 {
			id8 = id8[:8]
		}
		title := s.Title
		if title == "" {
			title = "(untitled)"
		}
		if len(title) > 40 {
			title = title[:37] + "..."
		}
		fmt.Fprintf(&sb, "  %2d.  %s  %s\n", i+1, id8, title)
	}
	sb.WriteString("\n  /resume <number> to switch")
	return sb.String()
}

func formatAccount(info *AccountInfo) string {
	if info == nil {
		return "No account info available."
	}
	return strings.Join([]string{
		"",
		"  Account",
		"  ─────────────────────────────────",
		"  Name:      " + info.Name,
		"  Email:     " + info.Email,
		"  Username:  " + info.Username,
		"",
	}, "\n")
}

// usageBar renders a fixed-width block progress bar, e.g. "████░░░░░░".
func usageBar(pct float64, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int(pct / 100 * float64(width))
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

// usageAlert returns an inline suffix based on consumption level.
func usageAlert(pct float64) string {
	switch {
	case pct >= 100:
		return "  ✗ limit reached"
	case pct >= 95:
		return "  ⚠ almost out"
	case pct >= 90:
		return "  ⚠ running low"
	case pct >= 80:
		return "  ⚠ warning"
	default:
		return ""
	}
}

// formatUsageCompact returns a one-liner shown after each response.
// Returns "" when consumption is below 70% (quiet path).
func formatUsageCompact(info *UsageInfo) string {
	if info == nil {
		return ""
	}
	// Pick the highest-usage window that is actively enforced.
	type window struct {
		pct    float64
		period string
	}
	windows := []window{
		{info.RPMPercent, "rpm"},
		{info.DailyPercent, "5-hour"},
		{info.MonthlyPercent, "weekly"},
	}
	best := window{}
	for _, w := range windows {
		if w.pct > best.pct {
			best = w
		}
	}
	if best.pct < 80 {
		return ""
	}
	displayPct := best.pct
	if displayPct > 100 {
		displayPct = 100
	}
	suffix := usageAlert(best.pct)
	if best.pct >= 100 && info.RetryAfter > 0 {
		s := info.RetryAfter
		d := s / 86400
		h := (s % 86400) / 3600
		m := (s % 3600) / 60
		switch {
		case d > 0 && h > 0:
			suffix = fmt.Sprintf("  ✗ resets in %dd %dh", d, h)
		case d > 0:
			suffix = fmt.Sprintf("  ✗ resets in %dd", d)
		case h > 0 && m > 0:
			suffix = fmt.Sprintf("  ✗ resets in %dh %dm", h, m)
		case h > 0:
			suffix = fmt.Sprintf("  ✗ resets in %dh", h)
		case m > 0:
			suffix = fmt.Sprintf("  ✗ resets in %dm", m)
		default:
			suffix = fmt.Sprintf("  ✗ resets in %ds", s)
		}
	}
	return fmt.Sprintf("  [%s] %.0f%% %s%s", usageBar(best.pct, 10), displayPct, best.period, suffix)
}

func formatUsage(info *UsageInfo) string {
	if info == nil {
		return "No usage info available."
	}

	lines := []string{
		"",
		"  Usage  ·  plan: " + ui.PlanLabel(info.PlanType),
		"  ─────────────────────────────────",
	}

	addRow := func(label string, pct float64, used, limit int64) {
		displayPct := pct
		if displayPct > 100 {
			displayPct = 100
		}
		amount := ""
		if limit > 0 {
			amount = "  " + ui.Units(used) + " / " + ui.Units(limit)
		}
		lines = append(lines, fmt.Sprintf("  %-8s [%s] %5.1f%%%s%s",
			label, usageBar(pct, 10), displayPct, amount, usageAlert(pct)))
	}

	rpmDisplayPct := info.RPMPercent
	if rpmDisplayPct > 100 {
		rpmDisplayPct = 100
	}
	lines = append(lines, fmt.Sprintf("  RPM      %d/%d [%s] %5.1f%%%s",
		info.RPMUsed, info.RPMLimit, usageBar(info.RPMPercent, 10), rpmDisplayPct, usageAlert(info.RPMPercent)))
	addRow("5-hour", info.DailyPercent, info.HourlyUsed, info.HourlyLimit)
	addRow("Weekly", info.MonthlyPercent, info.WeeklyUsed, info.WeeklyLimit)

	if info.RetryAfter > 0 {
		s := info.RetryAfter
		d := s / 86400
		h := (s % 86400) / 3600
		m := (s % 3600) / 60
		var retryStr string
		switch {
		case d > 0 && h > 0:
			retryStr = fmt.Sprintf("%dd %dh", d, h)
		case d > 0:
			retryStr = fmt.Sprintf("%dd", d)
		case h > 0 && m > 0:
			retryStr = fmt.Sprintf("%dh %dm", h, m)
		case h > 0:
			retryStr = fmt.Sprintf("%dh", h)
		case m > 0:
			retryStr = fmt.Sprintf("%dm", m)
		default:
			retryStr = fmt.Sprintf("%ds", s)
		}
		switch {
		case info.MonthlyPercent >= 100:
			lines = append(lines, "  ✗ "+ui.LimitReachedMessage(info.PlanType, "", "weekly", retryStr))
		case info.DailyPercent >= 100:
			lines = append(lines, "  ✗ "+ui.LimitReachedMessage(info.PlanType, "", "5-hour", retryStr))
		default:
			lines = append(lines, fmt.Sprintf("  ✗ Rate limited — retry in %s", retryStr))
		}
	}

	if info.TotalTokens > 0 {
		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf("  Input:   %d tokens", info.InputTokens))
		lines = append(lines, fmt.Sprintf("  Output:  %d tokens", info.OutputTokens))
		lines = append(lines, fmt.Sprintf("  Total:   %d tokens", info.TotalTokens))
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

func formatMCPList(items []MCPInfo) string {
	if len(items) == 0 {
		return "No MCP servers available. Visit your account to configure integrations."
	}
	var sb strings.Builder
	sb.WriteString("\n  MCP servers:\n")
	for _, s := range items {
		status := "○"
		if s.Available {
			status = "●"
		}
		desc := s.Description
		if len(desc) > 45 {
			desc = desc[:42] + "..."
		}
		line := fmt.Sprintf("  %s  %-20s  %s", status, s.Name, desc)
		switch {
		case s.Included && s.Off:
			line += "  (included, off this session: /mcp on " + s.Name + ")"
		case s.Included:
			line += "  (included)"
		}
		sb.WriteString(line + "\n")
	}
	sb.WriteString("\n  /mcp <name> to activate  ·  /mcp off <name> to leave an included one out  ·  ● = available")
	return sb.String()
}

// handleStreamEvent processes one StreamEvent from the channel and returns any
// follow-on cmds (always includes the next read unless the stream is done).
func (m *Model) handleStreamEvent(ev StreamEvent) []tea.Cmd {
	var cmds []tea.Cmd

	switch ev.Kind {
	case "steered":
		*m = m.steered(ev.SteerIDs)
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "chunk":
		last := m.ensureAssistantMsg()
		m.messages[last].appendChunk(ev.Chunk)
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "tool_call":
		m.toolWriting = ""
		last := m.ensureAssistantMsg()
		m.messages[last].addToolEvent(ToolEvent{
			Kind: ToolCall,
			ID:   ev.ToolID,
			Name: ev.ToolName,
			Args: ev.ToolArgs,
		})
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "tool_start":
		last := m.ensureAssistantMsg()
		m.messages[last].addToolEvent(ToolEvent{Kind: ToolStart, ID: ev.ToolID, Name: ev.ToolName})
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "tool_progress":
		last := m.ensureAssistantMsg()
		m.messages[last].addToolEvent(ToolEvent{Kind: ToolActivity, ID: ev.ToolID, Name: ev.ToolName, Summary: ev.Summary})
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "tool_exec":
		last := m.ensureAssistantMsg()
		m.messages[last].addToolEvent(ToolEvent{
			Kind:       ToolExec,
			ID:         ev.ToolID,
			Name:       ev.ToolName,
			Status:     ev.Status,
			DurationMs: ev.DurationMs,
			Summary:    ev.Summary,
			Diff:       ev.Diff,
		})
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "progress":
		last := m.ensureAssistantMsg()
		m.messages[last].addToolEvent(ToolEvent{
			Kind:      ToolProgress,
			Iteration: ev.Iteration,
			Tools:     ev.Tools,
		})
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "thinking":
		last := m.ensureAssistantMsg()
		m.messages[last].appendThinking(ev.Chunk)
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "heartbeat":
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "tool_writing":
		// Progress of a tool call the model is still writing, for the status line.
		m.toolWriting = ev.Summary
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "model_switch":
		// The session moved to a stronger model; later turns use it too.
		m.cfg.Model = ev.Model
		m.messages = append(m.messages, newSystemMessage(ev.Summary))
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "approval":
		// The stream goroutine already created a reply channel; store it.
		// The stream pump is suspended until handleApprovalKey sends the answer.
		ap := ApprovalRequestMsg{ToolID: ev.ToolID, ToolName: ev.ToolName, Args: ev.ToolArgs, ReplyCh: ev.ReplyCh, AlwaysLabel: ev.AlwaysLabel}
		m.pendingApproval = &ap
		m.approvalIdx = 0
		*m = m.handleResize()
		// No next-read cmd here — handleApprovalKey will resume the stream pump.

	case "question":
		// Like approval: the stream pump stays suspended until the answer.
		m.pendingQuestion = &questionRequest{ToolID: ev.ToolID, Question: ev.Question, Options: ev.Options, AnswerCh: ev.AnswerCh}
		m.questionIdx = 0
		*m = m.handleResize()

	case "rate_limited":
		// Rate limit hit — shown as a styled system notice, not an AI chat bubble.
		// Finish any in-flight assistant message; if it has no content (pre-block),
		// remove it so there's no blank bubble.
		m.streaming = false
		m.turnFailed = true
		if last := len(m.messages) - 1; last >= 0 && m.messages[last].Role == RoleAssistant {
			m.messages[last].finishStreaming()
			if m.messages[last].Content == "" && len(m.messages[last].ToolEvents) == 0 {
				m.messages = m.messages[:last]
			}
		}
		m.messages = append(m.messages, newSystemMessage("⚠ "+ev.ErrMsg))
		m.textarea.Focus()
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "live_usage_pct":
		// Live usage tick during streaming — update the header bar and continue.
		// Do NOT drain the stream; the response is still in progress.
		m.liveUsagePct = ev.LivePct
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "usage_warning":
		// Show a non-blocking warning and continue reading the stream.
		// The response is still in progress; the done event follows shortly.
		m.messages = append(m.messages, newSystemMessage("⚠ "+ev.ErrMsg))
		cmds = append(cmds, waitForStreamEvent(m.streamCh, m.streamStop))

	case "error":
		m.streaming = false
		m.toolWriting = ""
		m.turnFailed = true
		m.messages = append(m.messages, newSystemMessage("Error: "+ui.ProviderError(ev.ErrMsg)))
		m.textarea.Focus()

	case "done":
		m.streaming = false
		m.toolWriting = ""
		m.liveUsagePct = 0
		// Search backwards: a usage_warning system message may have been appended
		// after the assistant message, so the last entry might not be the assistant.
		for i := len(m.messages) - 1; i >= 0; i-- {
			if m.messages[i].Role == RoleAssistant && m.messages[i].Streaming {
				m.messages[i].finishStreaming()
				break
			}
		}
		if ev.UsagePromptTokens > 0 || ev.UsageCompletionTokens > 0 {
			m.totalPromptTokens += ev.UsagePromptTokens
			m.totalCompletionTokens += ev.UsageCompletionTokens
		}
		m.textarea.Focus()
		cmds = append(cmds, textarea.Blink)
		// Silently check usage after each response; shows alert only when >= 80%.
		// Wait 600ms so cai-mcp-go has time to record stream_end tokens to KV
		// before we query — avoids showing stale pre-response percentage.
		if m.cfg.UsageFn != nil {
			fn := m.cfg.UsageFn
			cmds = append(cmds, func() tea.Msg {
				time.Sleep(600 * time.Millisecond)
				info, err := fn()
				return UsageAutoCheckMsg{Info: info, Err: err}
			})
		}
	}

	return cmds
}

// waitForStreamEvent returns a tea.Cmd that blocks until the next StreamEvent
// arrives on ch or the stop channel is closed (Ctrl+C interrupt).
func waitForStreamEvent(ch <-chan StreamEvent, stop <-chan struct{}) tea.Cmd {
	return func() tea.Msg {
		select {
		case ev, ok := <-ch:
			if !ok {
				return StreamDoneMsg{}
			}
			return ev
		case <-stop:
			return InterruptedMsg{}
		}
	}
}
