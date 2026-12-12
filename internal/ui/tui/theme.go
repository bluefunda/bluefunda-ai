package tui

import (
	"github.com/charmbracelet/lipgloss"
)

// Theme holds every color and style used in the TUI so all rendering goes
// through a single source of truth. It is built from a dark or a light
// Palette (palette.go) so it stays readable on either terminal background.
type Theme struct {
	// Dark is true when the theme was built from the dark palette.
	Dark bool
	// GlamourStyle and ChromaStyle name the markdown and syntax-highlighting
	// styles that go with the palette.
	GlamourStyle string
	ChromaStyle  string

	// Base colors
	Background lipgloss.Color
	Foreground lipgloss.Color
	Secondary  lipgloss.Color // dimmed text
	Muted      lipgloss.Color // very dim text
	Border     lipgloss.Color // box, header and divider borders
	Accent     lipgloss.Color // muted blue highlight
	AccentBold lipgloss.Color // brighter blue for active elements
	Success    lipgloss.Color
	Warning    lipgloss.Color
	ErrorColor lipgloss.Color
	ToolColor  lipgloss.Color // purple-ish for tool calls
	DiffAdd    lipgloss.Color // added lines in diffs
	DiffRemove lipgloss.Color // removed lines in diffs

	// Composed styles
	UserLabel      lipgloss.Style
	UserContent    lipgloss.Style
	AssistantLabel lipgloss.Style
	AssistantText  lipgloss.Style
	SystemMsg      lipgloss.Style

	// Tool rendering
	ToolIcon    lipgloss.Style
	ToolName    lipgloss.Style
	ToolArg     lipgloss.Style
	ToolSuccess lipgloss.Style
	ToolError   lipgloss.Style
	ToolDim     lipgloss.Style

	// Code blocks
	CodeBg    lipgloss.Color
	CodePanel lipgloss.Color // tint behind code blocks in answers
	CodeLang  lipgloss.Style
	CodeBlock lipgloss.Style

	// Input area
	InputBorder   lipgloss.Style
	InputPrompt   lipgloss.Style
	InputHint     lipgloss.Style
	SlashMenu     lipgloss.Style
	SlashSelected lipgloss.Style

	// Header / footer
	Header  lipgloss.Style
	Footer  lipgloss.Style
	Divider lipgloss.Style

	// Spinner
	Spinner lipgloss.Style
}

// DefaultTheme returns the dark theme. New picks the theme that suits the
// user's terminal and settings (resolveThemeMode); DefaultTheme is for
// callers that just need a Theme value.
func DefaultTheme() Theme {
	return NewTheme(true)
}

// NewTheme builds the TUI theme from the dark or the light palette.
func NewTheme(dark bool) Theme {
	p := LightPalette()
	glamourStyle, chromaStyle := "light", "github"
	if dark {
		p = DarkPalette()
		glamourStyle, chromaStyle = "dark", "monokai"
	}
	fg := p.Text
	secondary := p.Secondary
	muted := p.Muted
	border := p.Border
	accent := p.Accent
	accentBold := p.AccentBold
	success := p.Success
	errColor := p.Error
	toolColor := p.Tool
	codeBg := p.CodeBg

	t := Theme{
		Dark:         dark,
		GlamourStyle: glamourStyle,
		ChromaStyle:  chromaStyle,

		Background: p.Background,
		Foreground: fg,
		Secondary:  secondary,
		Muted:      muted,
		Border:     border,
		Accent:     accent,
		AccentBold: accentBold,
		Success:    success,
		Warning:    p.Warning,
		ErrorColor: errColor,
		ToolColor:  toolColor,
		DiffAdd:    p.DiffAdd,
		DiffRemove: p.DiffRemove,
		CodeBg:     codeBg,
		CodePanel:  p.CodePanel,
	}

	t.UserLabel = lipgloss.NewStyle().
		Foreground(accentBold).
		Bold(true)

	t.UserContent = lipgloss.NewStyle().
		Foreground(fg).
		PaddingLeft(2)

	t.AssistantLabel = lipgloss.NewStyle().
		Foreground(success).
		Bold(true)

	t.AssistantText = lipgloss.NewStyle().
		Foreground(fg)

	t.SystemMsg = lipgloss.NewStyle().
		Foreground(secondary).
		Italic(true)

	t.ToolIcon = lipgloss.NewStyle().
		Foreground(toolColor)

	t.ToolName = lipgloss.NewStyle().
		Foreground(secondary)

	t.ToolArg = lipgloss.NewStyle().
		Foreground(muted)

	t.ToolSuccess = lipgloss.NewStyle().
		Foreground(success)

	t.ToolError = lipgloss.NewStyle().
		Foreground(errColor)

	t.ToolDim = lipgloss.NewStyle().
		Foreground(secondary)

	t.CodeLang = lipgloss.NewStyle().
		Foreground(secondary).
		Background(codeBg).
		PaddingLeft(1).
		PaddingRight(1)

	t.CodeBlock = lipgloss.NewStyle().
		Background(codeBg).
		Foreground(fg).
		PaddingLeft(2).
		PaddingRight(2).
		PaddingTop(0).
		PaddingBottom(0)

	t.InputBorder = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		PaddingLeft(1).
		PaddingRight(1)

	t.InputPrompt = lipgloss.NewStyle().
		Foreground(secondary)

	t.InputHint = lipgloss.NewStyle().
		Foreground(muted)

	t.SlashMenu = lipgloss.NewStyle().
		Background(p.MenuBg).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		PaddingLeft(1).
		PaddingRight(1)

	t.SlashSelected = lipgloss.NewStyle().
		Background(p.MenuSelectedBg).
		Foreground(accentBold)

	t.Header = lipgloss.NewStyle().
		Foreground(secondary).
		BorderBottom(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(border)

	t.Footer = lipgloss.NewStyle().
		Foreground(muted)

	t.Divider = lipgloss.NewStyle().
		Foreground(border)

	t.Spinner = lipgloss.NewStyle().
		Foreground(accent)

	return t
}
