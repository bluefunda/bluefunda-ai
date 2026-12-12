package tui

import (
	"strings"
	"sync"

	"github.com/charmbracelet/lipgloss"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// Palette is the set of colors the TUI uses, by semantic role. There is one
// palette for dark terminal backgrounds and one for light ones; Theme is
// built from whichever applies (NewTheme).
type Palette struct {
	Background     lipgloss.Color
	Text           lipgloss.Color
	Secondary      lipgloss.Color // dimmed text
	Muted          lipgloss.Color // very dim text: hints, footer, tool args
	Border         lipgloss.Color
	Accent         lipgloss.Color
	AccentBold     lipgloss.Color
	Success        lipgloss.Color
	Warning        lipgloss.Color
	Error          lipgloss.Color
	Tool           lipgloss.Color
	CodeBg         lipgloss.Color
	CodePanel      lipgloss.Color // background tint behind code blocks in answers
	MenuBg         lipgloss.Color
	MenuSelectedBg lipgloss.Color
	DiffAdd        lipgloss.Color
	DiffRemove     lipgloss.Color
}

// DarkPalette is the Claude Code–inspired palette for dark backgrounds.
func DarkPalette() Palette {
	p := Palette{
		Background:     "#0d0d0d",
		Text:           "#e8e8e8",
		Secondary:      "#888888",
		Muted:          "#3a3a3a",
		Border:         "#3a3a3a",
		Accent:         "#4a9eff",
		AccentBold:     "#6ab8ff",
		Success:        "#4caf72",
		Warning:        "#d4a54a",
		Error:          "#e05c5c",
		Tool:           "#9d7cd8",
		CodeBg:         "#1a1a1a",
		CodePanel:      "#24272f",
		MenuBg:         "#1e1e1e",
		MenuSelectedBg: "#2a2a2a",
		DiffAdd:        "#4caf72",
		DiffRemove:     "#e05c5c",
	}
	id := app.Current()
	p.Accent, p.AccentBold = brandAccent(id.Accent, id.AccentBold, p.Accent, p.AccentBold)
	return p
}

// LightPalette is the palette for light backgrounds: darker foregrounds and
// pale fills so text keeps its contrast on white.
func LightPalette() Palette {
	p := Palette{
		Background:     "#ffffff",
		Text:           "#1f2328",
		Secondary:      "#57606a",
		Muted:          "#8c959f",
		Border:         "#d0d7de",
		Accent:         "#0969da",
		AccentBold:     "#0550ae",
		Success:        "#1a7f37",
		Warning:        "#9a6700",
		Error:          "#cf222e",
		Tool:           "#8250df",
		CodeBg:         "#f6f8fa",
		CodePanel:      "#eef1f5",
		MenuBg:         "#f6f8fa",
		MenuSelectedBg: "#eaeef2",
		DiffAdd:        "#1a7f37",
		DiffRemove:     "#cf222e",
	}
	id := app.Current()
	accent, bold := id.AccentLight, id.AccentBoldLight
	if accent == "" {
		// No light variant: the base brand accent is the darker of the
		// pair, so use it for both rather than a lighter bold shade.
		accent, bold = id.Accent, id.Accent
	}
	p.Accent, p.AccentBold = brandAccent(accent, bold, p.Accent, p.AccentBold)
	return p
}

// brandAccent applies a product's accent colours over the palette defaults.
func brandAccent(accent, bold string, defAccent, defBold lipgloss.Color) (lipgloss.Color, lipgloss.Color) {
	if accent == "" {
		return defAccent, defBold
	}
	if bold == "" {
		bold = accent
	}
	return lipgloss.Color(accent), lipgloss.Color(bold)
}

// ThemeMode is the user's theme choice.
type ThemeMode string

const (
	ThemeAuto  ThemeMode = "auto" // follow the terminal's background
	ThemeLight ThemeMode = "light"
	ThemeDark  ThemeMode = "dark"
)

// ParseThemeMode parses "auto", "light" or "dark" (any case).
func ParseThemeMode(s string) (ThemeMode, bool) {
	switch m := ThemeMode(strings.ToLower(strings.TrimSpace(s))); m {
	case ThemeAuto, ThemeLight, ThemeDark:
		return m, true
	}
	return "", false
}

// resolveThemeMode picks the theme mode: the <PREFIX>THEME env var
// (BAI_THEME, ABAPER_THEME) wins over the configured value; anything
// missing or invalid means auto.
func resolveThemeMode(configured string) ThemeMode {
	if m, ok := ParseThemeMode(app.Getenv("THEME")); ok {
		return m
	}
	if m, ok := ParseThemeMode(configured); ok {
		return m
	}
	return ThemeAuto
}

// detectDarkBackground reports whether the terminal background is dark. It
// queries the terminal, so it must first run before the Bubble Tea program
// owns the terminal; New calls it, and the result is cached. Tests replace it.
var detectDarkBackground = sync.OnceValue(lipgloss.HasDarkBackground)

// isDarkMode reports whether mode uses the dark palette.
func isDarkMode(mode ThemeMode) bool {
	switch mode {
	case ThemeLight:
		return false
	case ThemeDark:
		return true
	}
	return detectDarkBackground()
}

// themeFor builds the theme for mode and points lipgloss's own adaptive
// colours (used by bubbles components) at the same background.
func themeFor(mode ThemeMode) Theme {
	dark := isDarkMode(mode)
	lipgloss.SetHasDarkBackground(dark)
	return NewTheme(dark)
}
