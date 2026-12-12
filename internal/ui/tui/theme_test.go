package tui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"

	"github.com/bluefunda/bluefunda-ai/internal/app"
)

// stubBackground makes terminal-background detection report dark and
// restores the real detector (and lipgloss's background flag) afterwards.
func stubBackground(t *testing.T, dark bool) {
	t.Helper()
	orig := detectDarkBackground
	detectDarkBackground = func() bool { return dark }
	t.Cleanup(func() {
		detectDarkBackground = orig
		lipgloss.SetHasDarkBackground(true)
	})
}

func TestResolveThemeMode(t *testing.T) {
	cases := []struct {
		env, configured string
		want            ThemeMode
	}{
		{"", "", ThemeAuto},
		{"", "light", ThemeLight},
		{"", "DARK", ThemeDark},
		{"", "sepia", ThemeAuto},
		{"light", "dark", ThemeLight}, // env wins over config
		{"dark", "", ThemeDark},
		{"auto", "light", ThemeAuto},
		{"bogus", "light", ThemeLight}, // invalid env is ignored
	}
	for _, c := range cases {
		t.Setenv("BAI_THEME", c.env)
		if got := resolveThemeMode(c.configured); got != c.want {
			t.Errorf("env %q config %q: got %q, want %q", c.env, c.configured, got, c.want)
		}
	}
}

func TestResolveThemeMode_UsesProductEnvPrefix(t *testing.T) {
	withIdentity(t, app.Identity{Name: "abaper", EnvPrefix: "ABAPER_"})
	t.Setenv("BAI_THEME", "dark")
	t.Setenv("ABAPER_THEME", "light")
	if got := resolveThemeMode(""); got != ThemeLight {
		t.Errorf("got %q, want light from ABAPER_THEME", got)
	}
}

func TestIsDarkMode(t *testing.T) {
	stubBackground(t, false)
	if isDarkMode(ThemeAuto) {
		t.Error("auto should follow the detected (light) background")
	}
	if !isDarkMode(ThemeDark) || isDarkMode(ThemeLight) {
		t.Error("explicit modes must ignore detection")
	}
}

func TestNew_PicksThemeFromEnvAndConfig(t *testing.T) {
	stubBackground(t, true)
	t.Setenv("BAI_THEME", "")
	m := New(SessionConfig{ChatID: "test-0000-0000", Model: "test", Theme: "light"}, nil)
	if m.theme.Dark || m.theme.Foreground != LightPalette().Text {
		t.Errorf("config theme light not applied: dark=%v fg=%q", m.theme.Dark, m.theme.Foreground)
	}
	t.Setenv("BAI_THEME", "dark")
	m = New(SessionConfig{ChatID: "test-0000-0000", Model: "test", Theme: "light"}, nil)
	if !m.theme.Dark {
		t.Error("BAI_THEME=dark should override the configured light theme")
	}
}

// Every role must have a color in both palettes, for bai and for a product
// with its own accent.
func TestPalettesDefineEveryRole(t *testing.T) {
	check := func(name string, p Palette) {
		v := reflect.ValueOf(p)
		for i := 0; i < v.NumField(); i++ {
			if v.Field(i).String() == "" {
				t.Errorf("%s palette: %s is empty", name, v.Type().Field(i).Name)
			}
		}
		for _, dark := range []bool{true, false} {
			th := NewTheme(dark)
			tv := reflect.ValueOf(th)
			for i := 0; i < tv.NumField(); i++ {
				f := tv.Field(i)
				if f.Type() == reflect.TypeOf(lipgloss.Color("")) && f.String() == "" {
					t.Errorf("%s theme (dark=%v): %s is empty", name, dark, tv.Type().Field(i).Name)
				}
			}
			if th.GlamourStyle == "" || th.ChromaStyle == "" {
				t.Errorf("%s theme (dark=%v): missing glamour/chroma style", name, dark)
			}
		}
	}
	check("dark", DarkPalette())
	check("light", LightPalette())

	withIdentity(t, app.Identity{Accent: "#FF5F1F", AccentBold: "#FF8C42", AccentLight: "#D9480F"})
	check("brand dark", DarkPalette())
	check("brand light", LightPalette())
	if got := DarkPalette().Accent; got != "#FF5F1F" {
		t.Errorf("dark brand accent = %q", got)
	}
	if got := LightPalette(); got.Accent != "#D9480F" || got.AccentBold != "#D9480F" {
		t.Errorf("light brand accent = %q / %q, want the light variant for both", got.Accent, got.AccentBold)
	}
}

func TestLightPalette_BrandWithoutLightVariantUsesBaseAccent(t *testing.T) {
	withIdentity(t, app.Identity{Accent: "#FF5F1F", AccentBold: "#FF8C42"})
	if p := LightPalette(); p.Accent != "#FF5F1F" || p.AccentBold != "#FF5F1F" {
		t.Errorf("got %q / %q, want the base accent for both", p.Accent, p.AccentBold)
	}
}

func TestGlamourCacheKeyedByStyle(t *testing.T) {
	const md = "# Title\n\nSome **bold** text and `code`.\n"
	const width = 63 // a width no other test uses
	dark, err := glamourRender(md, width, "dark")
	if err != nil {
		t.Fatal(err)
	}
	light, err := glamourRender(md, width, "light")
	if err != nil {
		t.Fatal(err)
	}
	rd := glamourRendererCache[glamourKey{style: "dark", width: width}]
	rl := glamourRendererCache[glamourKey{style: "light", width: width}]
	if rd == nil || rl == nil || rd == rl {
		t.Fatalf("want one cached renderer per style, got dark=%p light=%p", rd, rl)
	}
	if dark == light {
		t.Error("dark and light renders should differ")
	}
}

func TestCodeBlockUsesThemeChromaStyle(t *testing.T) {
	code := "func main() { x := 1 }"
	dark := renderCodeBlock("go", code, 80, NewTheme(true), 1)
	light := renderCodeBlock("go", code, 80, NewTheme(false), 1)
	if dark == light {
		t.Error("code blocks should be highlighted differently for light and dark themes")
	}
}

func TestThemeSlashCommandSwitchesPalette(t *testing.T) {
	stubBackground(t, true)
	t.Setenv("BAI_THEME", "")
	m := newTestModel("")
	if !m.theme.Dark {
		t.Fatal("expected the dark theme on a dark background")
	}
	var saved []string
	m.cfg.SetThemeFn = func(mode string) error { saved = append(saved, mode); return nil }
	m.messages[0].rendered = "stale"

	m = runSlash(t, m, "/theme light")
	if m.theme.Dark || m.theme.Foreground != LightPalette().Text || m.theme.GlamourStyle != "light" || m.theme.ChromaStyle != "github" {
		t.Errorf("/theme light did not switch the palette: %+v", m.theme)
	}
	if m.themeMode != ThemeLight || m.messages[0].rendered != "" {
		t.Errorf("mode = %q, render cache = %q", m.themeMode, m.messages[0].rendered)
	}

	m = runSlash(t, m, "/theme")
	if got := lastSystem(m); got == "" || !strings.Contains(got, "light") {
		t.Errorf("bare /theme should show the theme, got %q", got)
	}

	m = runSlash(t, m, "/theme auto")
	if !m.theme.Dark || m.themeMode != ThemeAuto || !strings.Contains(lastSystem(m), "auto (dark)") {
		t.Errorf("/theme auto should follow the dark background, got %q", lastSystem(m))
	}

	m = runSlash(t, m, "/theme sepia")
	if !strings.Contains(lastSystem(m), "Usage") || m.themeMode != ThemeAuto {
		t.Errorf("invalid mode should show usage and keep the theme, got %q", lastSystem(m))
	}

	if !reflect.DeepEqual(saved, []string{"light", "auto"}) {
		t.Errorf("persisted = %v, want [light auto]", saved)
	}
}

// Inline code in answers is blue, not glamour's red, in both themes, and
// glamour's shared styles are left as they were.
func TestInlineCodeIsBlue(t *testing.T) {
	for style, want := range map[string]string{"dark": "38;5;" + inlineCodeDark, "light": "38;5;" + inlineCodeLight} {
		out, err := glamourRender("run `go test ./...` first", 80, style)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "38;5;203") {
			t.Errorf("%s: inline code still red:\n%q", style, out)
		}
		if !strings.Contains(out, want) {
			t.Errorf("%s: inline code not drawn with %s:\n%q", style, want, out)
		}
	}
	if c := styles.DarkStyleConfig.Code.Color; c == nil || *c != "203" {
		t.Errorf("glamour's DarkStyleConfig was modified: %v", c)
	}
}
