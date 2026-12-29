package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/crypto"
	"github.com/bluefunda/bluefunda-ai/internal/keychain"
	"gopkg.in/yaml.v3"
)

// Platform defaults — no user input needed.
const (
	DefaultGatewayURL = "https://ai.bluefunda.com"
	DefaultBFFURL     = "cli.bluefunda.com:443"
	DefaultDomain     = "bluefunda.com"
	DefaultRealm      = "individual"
)

// ProductBFFURL is the running product's default BFF endpoint.
func ProductBFFURL() string {
	if v := app.Current().BFFURL; v != "" {
		return v
	}
	return DefaultBFFURL
}

// AuthURL returns the Keycloak OpenID Connect base URL for the given realm.
func AuthURL(domain, realm string) string {
	if realm == "" {
		realm = DefaultRealm
	}
	return fmt.Sprintf("https://auth.%s/realms/%s/protocol/openid-connect", domain, realm)
}

// Config represents the CLI configuration stored in ~/.bai/config.yaml.
type Config struct {
	GatewayURL     string             `yaml:"gateway"`  // was: gateway_url
	BFFURL         string             `yaml:"endpoint"` // was: bff_url
	Domain         string             `yaml:"domain"`
	Realm          string             `yaml:"realm"`
	Auth           Auth               `yaml:"auth"`
	Defaults       Defaults           `yaml:"defaults"`
	Profiles       map[string]Profile `yaml:"profiles,omitempty"`
	DefaultProfile string             `yaml:"default_profile,omitempty"`

	// UpdateCheck is a tri-state override for the background update-notice
	// check (#287): nil (unset, the default) means checks are enabled —
	// every config file written before this field existed keeps working with
	// no silent opt-out. Only an explicit `bai config set update.check
	// false` sets a non-nil false.
	UpdateCheck *bool `yaml:"update_check,omitempty"`

	// Theme is the chat TUI color theme: "auto" (follow the terminal
	// background; also the meaning of empty), "light" or "dark". Set by
	// /theme; the BAI_THEME env var overrides it.
	Theme string `yaml:"theme,omitempty"`
	// ImagePreviews is how pasted images preview in their pills in the input and on sent
	// messages: "auto" (also the meaning of empty; today the same as blocks), "blocks" (a
	// tiny colour thumbnail drawn with half blocks) or "off" (a glyph only). Key
	// tui.image_previews.
	ImagePreviews string `yaml:"image_previews,omitempty"`
	// Notifications says how the interactive session gets the user's
	// attention when the terminal is not focused and a turn finishes, fails
	// or waits for an answer: "off", "bell" (terminal bell only) or
	// "desktop" (bell plus an OSC 9 desktop notification). Empty means
	// desktop. <PREFIX>NOTIFICATIONS (e.g. BAI_NOTIFICATIONS) overrides it.
	Notifications string `yaml:"notifications,omitempty"`
	// Escalation controls the switch to a stronger model after repeated
	// failed attempts in an interactive session. A project's
	// .bai/settings.yaml escalation block overrides it.
	Escalation Escalation `yaml:"escalation,omitempty"`
}

// Escalation is the escalation block in ~/.bai/config.yaml and
// .bai/settings.yaml:
//
//	escalation:
//	  model: <alias>     # the stronger model to switch to
//	  enabled: false     # turn the automatic switch off
type Escalation struct {
	Model   string `yaml:"model,omitempty"`
	Enabled *bool  `yaml:"enabled,omitempty"`
}

// EscalationModel reports the configured model to switch to after repeated
// failures ("" = the built-in default) and whether escalation is on.
// <PREFIX>ESCALATION_MODEL (e.g. BAI_ESCALATION_MODEL) overrides the
// configured model; the value "off" in either place turns escalation off, as
// does enabled: false.
func (cfg *Config) EscalationModel() (model string, enabled bool) {
	if cfg.Escalation.Enabled != nil && !*cfg.Escalation.Enabled {
		return "", false
	}
	model = strings.TrimSpace(app.Getenv("ESCALATION_MODEL"))
	if model == "" {
		model = strings.TrimSpace(cfg.Escalation.Model)
	}
	if strings.EqualFold(model, "off") {
		return "", false
	}
	return model, true
}

// ValidTheme reports whether s is a theme value config accepts.
func ValidTheme(s string) bool {
	switch s {
	case "auto", "light", "dark":
		return true
	}
	return false
}

// SaveTheme sets the theme key in the config file and leaves everything
// else in it as written (no defaults, env or project values are folded in,
// and tokens are not re-encoded), creating the file if needed.
func SaveTheme(theme string) error {
	if !ValidTheme(theme) {
		return fmt.Errorf("invalid theme %q — want auto, light or dark", theme)
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	var doc yaml.Node
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("parse config: %w", err)
		}
	case !os.IsNotExist(err):
		return fmt.Errorf("read config: %w", err)
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("parse config: %s is not a mapping", path)
	}
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: theme}
	replaced := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "theme" {
			root.Content[i+1] = value
			replaced = true
			break
		}
	}
	if !replaced {
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "theme"}, value)
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(path, out, 0600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// UpdateCheckEnabled reports the effective update.check setting.
func (cfg *Config) UpdateCheckEnabled() bool {
	return cfg.UpdateCheck == nil || *cfg.UpdateCheck
}

// Notification modes accepted by the notifications setting.
const (
	NotificationsOff     = "off"
	NotificationsBell    = "bell"
	NotificationsDesktop = "desktop"
)

// ParseNotifications normalizes a notifications value. ok is false for a
// value that isn't one of off, bell or desktop ("" is desktop). Common
// boolean spellings are accepted: false/no/0 mean off, true/yes/1 desktop.
func ParseNotifications(v string) (mode string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", NotificationsDesktop, "on", "true", "yes", "1":
		return NotificationsDesktop, true
	case NotificationsBell:
		return NotificationsBell, true
	case NotificationsOff, "none", "false", "no", "0":
		return NotificationsOff, true
	}
	return "", false
}

// NotificationMode reports the effective notifications setting: the
// environment variable first, then the config file, then desktop. An
// unrecognized value falls back to the next source.
func (cfg *Config) NotificationMode() string {
	if v := app.Getenv("NOTIFICATIONS"); v != "" {
		if mode, ok := ParseNotifications(v); ok {
			return mode
		}
	}
	if mode, ok := ParseNotifications(cfg.Notifications); ok {
		return mode
	}
	return NotificationsDesktop
}

// Profile is one named backend environment under the top-level `profiles:`
// map (e.g. dev / staging / prod). Any field left empty falls back to the
// top-level Config value it would otherwise override.
type Profile struct {
	Endpoint string `yaml:"endpoint,omitempty"`
	Gateway  string `yaml:"gateway,omitempty"`
	Domain   string `yaml:"domain,omitempty"`
	Model    string `yaml:"model,omitempty"`
}

// profileOverride activates a profile for the current process, taking
// precedence over BAI_PROFILE and the YAML file's default_profile. Wired to
// the --profile CLI flag; set it (via SetProfileOverride) before calling
// Load().
var profileOverride string

// SetProfileOverride sets the profile Load will activate, overriding
// BAI_PROFILE and default_profile. Pass "" to clear it.
func SetProfileOverride(name string) {
	profileOverride = name
}

// ProfileNames returns the configured profile names, sorted.
func (cfg *Config) ProfileNames() []string {
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// activeProfile resolves which profile applies — profileOverride, then
// BAI_PROFILE, then cfg.DefaultProfile, in that order — and returns it, or
// nil if none is active. Returns an error if an explicitly named profile
// (from any of those three sources) doesn't exist.
//
// This never mutates cfg. Config's own persisted fields (GatewayURL, BFFURL,
// Domain, Defaults.Model) are always the plain base values from
// ~/.bai/config.yaml — Save writes them back untouched. A profile is instead
// an overlay applied at read time by the Effective* accessors below, so that
// an unrelated Save (e.g. a token refresh mid-session) can never bake a
// temporarily active profile's values into the persisted base config.
func (cfg *Config) activeProfile() (*Profile, error) {
	name := profileOverride
	if name == "" {
		name = app.Getenv("PROFILE")
	}
	if name == "" {
		name = cfg.DefaultProfile
	}
	if name == "" {
		return nil, nil
	}
	p, ok := cfg.Profiles[name]
	if !ok {
		available := cfg.ProfileNames()
		if len(available) == 0 {
			return nil, fmt.Errorf("profile %q requested but no profiles are configured in ~/.bai/config.yaml", name)
		}
		return nil, fmt.Errorf("unknown profile %q — available: %s", name, strings.Join(available, ", "))
	}
	return &p, nil
}

// EffectiveBFFURL returns the active profile's endpoint if set, else BFFURL.
func (cfg *Config) EffectiveBFFURL() string {
	if p, err := cfg.activeProfile(); err == nil && p != nil && p.Endpoint != "" {
		return p.Endpoint
	}
	return cfg.BFFURL
}

// EffectiveGatewayURL returns the active profile's gateway if set, else GatewayURL.
func (cfg *Config) EffectiveGatewayURL() string {
	if p, err := cfg.activeProfile(); err == nil && p != nil && p.Gateway != "" {
		return p.Gateway
	}
	return cfg.GatewayURL
}

// EffectiveDomain returns the active profile's domain if set, else Domain.
func (cfg *Config) EffectiveDomain() string {
	if p, err := cfg.activeProfile(); err == nil && p != nil && p.Domain != "" {
		return p.Domain
	}
	return cfg.Domain
}

// EffectiveModel returns the active profile's model if set, else Defaults.Model.
func (cfg *Config) EffectiveModel() string {
	if p, err := cfg.activeProfile(); err == nil && p != nil && p.Model != "" {
		return p.Model
	}
	return cfg.Defaults.Model
}

// legacyConfig holds the old YAML field names for one-time migration.
type legacyConfig struct {
	BFFURLOld  string `yaml:"bff_url"`
	GatewayOld string `yaml:"gateway_url"`
}

// Auth holds persisted tokens.
type Auth struct {
	AccessToken  string    `yaml:"access_token"`
	RefreshToken string    `yaml:"refresh_token"`
	TokenExpiry  time.Time `yaml:"token_expiry"`
}

// Defaults holds default CLI settings.
type Defaults struct {
	Model  string `yaml:"model"`
	Output string `yaml:"output"`
}

// configDir returns ~/.bai, creating it if needed.
func configDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home directory: %w", err)
	}
	dir := filepath.Join(home, app.Current().Dir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create config dir: %w", err)
	}
	return dir, nil
}

// FileExists reports whether the user config file has been written yet (it
// is created on first `login` or `config set`; until then defaults apply).
func FileExists() bool {
	path, err := configPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// configPath returns the full path to the config file.
func configPath() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// applyEnvOverrides copies BAI_* environment variables into cfg, overriding
// values read from the YAML file (including any profile already applied).
// CLI flags take precedence over these.
// Precedence order: CLI flags > BAI_* env vars > active profile > YAML file > compiled defaults.
func applyEnvOverrides(cfg *Config) {
	if v := app.Getenv("GATEWAY"); v != "" {
		cfg.GatewayURL = v
	}
	if v := app.Getenv("BFF"); v != "" {
		cfg.BFFURL = v
	}
	if v := app.Getenv("DOMAIN"); v != "" {
		cfg.Domain = v
	}
	if v := app.Getenv("REALM"); v != "" {
		cfg.Realm = v
	}
	if v := app.Getenv("MODEL"); v != "" {
		cfg.Defaults.Model = v
	}
	// BAI_ACCESS_TOKEN lets CI/CD authenticate without running `bai login`.
	// Set TokenExpiry far in the future so the token source does not attempt
	// a device-flow refresh on a token it didn't issue.
	if v := app.Getenv("ACCESS_TOKEN"); v != "" {
		cfg.Auth.AccessToken = v
		cfg.Auth.TokenExpiry = time.Now().Add(24 * time.Hour)
	}
}

// MCPServerConfig configures one MCP server, started via either the stdio or
// the Streamable HTTP transport.
type MCPServerConfig struct {
	// Type selects the transport: "stdio" (default) or "http". If empty, the
	// transport is inferred: URL set => "http", else "stdio".
	Type string `yaml:"type"`

	// stdio transport fields.
	Command string            `yaml:"command"`
	Args    []string          `yaml:"args"`
	Env     map[string]string `yaml:"env"`

	// http transport fields.
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers"`
}

// EffectiveTransport returns the resolved transport for srv: an explicit
// Type takes precedence, otherwise a bare URL implies "http" and anything
// else implies "stdio" (preserving behavior for existing command-only configs).
func (srv MCPServerConfig) EffectiveTransport() string {
	switch srv.Type {
	case "http", "stdio":
		return srv.Type
	}
	if srv.URL != "" {
		return "http"
	}
	return "stdio"
}

// ProjectConfig is the subset of Config that can be overridden per-project
// via .bai/settings.yaml at the git root.
type ProjectConfig struct {
	Model      string                     `yaml:"model"`
	MaxTurns   int                        `yaml:"max_turns"`
	Endpoint   string                     `yaml:"endpoint"`
	MCPServers map[string]MCPServerConfig `yaml:"mcp_servers"`
	ABAP       *ABAPSettings              `yaml:"abap,omitempty"`
	// Escalation overrides the user's escalation settings for this project.
	Escalation Escalation `yaml:"escalation,omitempty"`
	// AdditionalDirs are extra directories (repos) the session may work in,
	// like --add-dir. Relative paths are relative to Dir.
	AdditionalDirs []string `yaml:"additional_dirs"`
	// Dir is the project directory holding this .bai/settings.yaml (set by
	// FindProjectConfig, not read from the file).
	Dir         string `yaml:"-"`
	Permissions struct {
		Allow []string `yaml:"allow"`
		Deny  []string `yaml:"deny"`
		// PersistAlwaysAllow opts this project into writing "always allow"
		// approvals (the 'a' key in the TUI approval dialog) to
		// .bai/settings.local.yaml so they survive across sessions. Default
		// false: without it, 'a' behaves exactly as before — session-scoped
		// only, never written to disk.
		PersistAlwaysAllow bool `yaml:"persist_always_allow"`
	} `yaml:"permissions"`
}

// LocalConfig is the personal, local-only counterpart to ProjectConfig,
// stored at .bai/settings.local.yaml. Unlike settings.yaml, it is meant to be
// gitignored (see ensureGitignoreEntry in internal/cmd/init.go) — it holds
// per-developer "always allow" rules persisted via the approval dialog, not
// shared team configuration. Persisted rules only take effect once Trusted
// is set, via the one-time workspace trust prompt.
type LocalConfig struct {
	Trusted     bool `yaml:"trusted"`
	Permissions struct {
		Allow []string `yaml:"allow"`
		Deny  []string `yaml:"deny"`
	} `yaml:"permissions"`
}

// localConfigPath walks upward from cwd until a .git directory, returning
// the candidate path for .bai/settings.local.yaml at the first directory
// checked that contains a .bai directory or a .git directory — i.e. the same
// root FindProjectConfig would use.
func localConfigPath(cwd string) (string, bool) {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return "", false
	}
	for {
		candidate := filepath.Join(abs, app.Current().Dir, "settings.local.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, true
		}
		if _, err := os.Stat(filepath.Join(abs, ".git")); err == nil {
			return filepath.Join(abs, app.Current().Dir, "settings.local.yaml"), false
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return filepath.Join(abs, app.Current().Dir, "settings.local.yaml"), false
		}
		abs = parent
	}
}

// FindLocalConfig walks upward from cwd until a .git directory, looking for
// .bai/settings.local.yaml. It returns the parsed config (nil if not found or
// unparsable) and the path where it either was found, or should be created at
// the git root if one doesn't yet exist — the path is always returned so
// SaveLocalConfig can create the file on first write.
func FindLocalConfig(cwd string) (*LocalConfig, string) {
	path, found := localConfigPath(cwd)
	if !found {
		return nil, path
	}
	return loadLocalConfigFile(path), path
}

// loadLocalConfigFile reads and parses the local config at the exact path
// given (no directory walk), returning nil if it doesn't exist or doesn't parse.
func loadLocalConfigFile(path string) *LocalConfig {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var lc LocalConfig
	if yaml.Unmarshal(data, &lc) != nil {
		return nil
	}
	return &lc
}

// AddLocalAllowRule appends pattern to the allow list in the local config at
// path (deduped), creating the file if it doesn't exist yet. Used to persist
// an "always allow" approval (see LocalConfig).
func AddLocalAllowRule(path, pattern string) error {
	lc := loadLocalConfigFile(path)
	if lc == nil {
		lc = &LocalConfig{}
	}
	for _, existing := range lc.Permissions.Allow {
		if existing == pattern {
			return nil
		}
	}
	lc.Permissions.Allow = append(lc.Permissions.Allow, pattern)
	return SaveLocalConfig(path, lc)
}

// SaveLocalConfig writes cfg to path, creating .bai/ if needed. The file is
// mode 0600 since it's personal (not meant to be shared or committed).
func SaveLocalConfig(path string, cfg *LocalConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create .bai directory: %w", err)
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal local config: %w", err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write local config: %w", err)
	}
	return nil
}

// mergeProject applies non-zero values from p over cfg.
func (cfg *Config) mergeProject(p *ProjectConfig) {
	if p.Model != "" {
		cfg.Defaults.Model = p.Model
	}
	if p.Endpoint != "" {
		cfg.BFFURL = p.Endpoint
	}
	if p.Escalation.Model != "" {
		cfg.Escalation.Model = p.Escalation.Model
	}
	if p.Escalation.Enabled != nil {
		cfg.Escalation.Enabled = p.Escalation.Enabled
	}
}

// FindProjectConfig walks upward from cwd until a .git directory, returning
// the first .bai/settings.yaml found, or nil if none exists.
func FindProjectConfig(cwd string) *ProjectConfig {
	abs, err := filepath.Abs(cwd)
	if err != nil {
		return nil
	}
	for {
		candidate := filepath.Join(abs, app.Current().Dir, "settings.yaml")
		if data, err := os.ReadFile(candidate); err == nil {
			var p ProjectConfig
			if yaml.Unmarshal(data, &p) == nil {
				p.Dir = abs
				return &p
			}
		}
		if _, err := os.Stat(filepath.Join(abs, ".git")); err == nil {
			break
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			break
		}
		abs = parent
	}
	return nil
}

// UserSettings is the user-wide counterpart to the project settings: the
// permissions in ~/.bai/settings.yaml apply in every directory, like Claude
// Code's ~/.claude/settings.json. It is the user's own file, so unlike
// .bai/settings.local.yaml it needs no workspace trust prompt.
type UserSettings struct {
	ABAP        *ABAPSettings `yaml:"abap,omitempty"`
	Permissions struct {
		Allow []string `yaml:"allow"`
		Deny  []string `yaml:"deny"`
	} `yaml:"permissions"`
}

// ABAPSettings configures the optional ABAP workspace (docs/abap-pipeline-design.md).
// Absent or disabled means bai abap behaves as it always has.
type ABAPSettings struct {
	Workspace ABAPWorkspaceSettings `yaml:"workspace"`
}

// ABAPWorkspaceSettings: ABAP objects as local files.
type ABAPWorkspaceSettings struct {
	Enabled        *bool  `yaml:"enabled,omitempty"`
	Dir            string `yaml:"dir,omitempty"`              // relative to the project root; default abap-src
	InlineMaxLines int    `yaml:"inline_max_lines,omitempty"` // default 200
}

// DefaultABAPWorkspaceDir is the workspace directory when none is set.
const DefaultABAPWorkspaceDir = "abap-src"

// LoadABAPSettings merges the abap section of ~/.bai/settings.yaml with the
// project's .bai/settings.yaml (project fields win). The result is never nil.
func LoadABAPSettings(cwd string) (ABAPSettings, error) {
	var out ABAPSettings
	user, _, err := LoadUserSettings()
	if err != nil {
		return out, err
	}
	merge := func(s *ABAPSettings) {
		if s == nil {
			return
		}
		w := s.Workspace
		if w.Enabled != nil {
			out.Workspace.Enabled = w.Enabled
		}
		if w.Dir != "" {
			out.Workspace.Dir = w.Dir
		}
		if w.InlineMaxLines > 0 {
			out.Workspace.InlineMaxLines = w.InlineMaxLines
		}
	}
	merge(user.ABAP)
	if p := FindProjectConfig(cwd); p != nil {
		merge(p.ABAP)
	}
	return out, nil
}

// WorkspaceEnabled reports whether the ABAP workspace is switched on.
func (s ABAPSettings) WorkspaceEnabled() bool {
	return s.Workspace.Enabled != nil && *s.Workspace.Enabled
}

// LoadUserSettings reads ~/.bai/settings.yaml. A missing file yields empty
// settings and no error; a file that doesn't parse is an error, so a typo
// can't silently drop deny rules.
func LoadUserSettings() (*UserSettings, string, error) {
	dir, err := configDir()
	if err != nil {
		return nil, "", err
	}
	path := filepath.Join(dir, "settings.yaml")
	var s UserSettings
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &s, path, nil
	}
	if err != nil {
		return nil, path, err
	}
	if err := yaml.Unmarshal(data, &s); err != nil {
		return nil, path, fmt.Errorf("%s: %w", path, err)
	}
	return &s, path, nil
}

// Load reads the config from ~/.bai/config.yaml.
// Returns defaults if the file does not exist.
func Load() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := defaultConfig()
			if _, err := cfg.activeProfile(); err != nil {
				return nil, err
			}
			applyEnvOverrides(cfg)
			return cfg, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	// One-time migration: read old field names if new ones are absent.
	var needsSave bool
	var legacy legacyConfig
	if err := yaml.Unmarshal(data, &legacy); err == nil {
		if cfg.BFFURL == "" && legacy.BFFURLOld != "" {
			cfg.BFFURL = legacy.BFFURLOld
			needsSave = true
		}
		if cfg.GatewayURL == "" && legacy.GatewayOld != "" {
			cfg.GatewayURL = legacy.GatewayOld
			needsSave = true
		}
	}

	// Validate the active profile (--profile / BAI_PROFILE / default_profile)
	// exists. It's applied at read time by the Effective* accessors, not here
	// — see activeProfile's doc comment for why.
	if _, err := cfg.activeProfile(); err != nil {
		return nil, err
	}

	// Backfill defaults for missing fields.
	if cfg.GatewayURL == "" {
		cfg.GatewayURL = DefaultGatewayURL
	}
	if cfg.BFFURL == "" {
		cfg.BFFURL = ProductBFFURL()
	}
	if cfg.Domain == "" {
		cfg.Domain = DefaultDomain
	}
	if cfg.Realm == "" {
		cfg.Realm = DefaultRealm
	}
	if cfg.Defaults.Model == "" {
		cfg.Defaults.Model = "auto"
	}

	// Persist the migrated config so old field names are not re-read next time.
	if needsSave {
		_ = Save(&cfg)
	}

	// Load tokens: prefer OS keychain, fall back to file-based encryption.
	if keychain.Available() {
		// A token is read from the keychain when it's there; otherwise from
		// the YAML file, where Save keeps it whenever the keychain write
		// failed (e.g. a headless session with no unlocked keyring).
		fromFile := false
		cfg.Auth.AccessToken, fromFile = loadToken("access_token", cfg.Auth.AccessToken)
		var refreshFromFile bool
		cfg.Auth.RefreshToken, refreshFromFile = loadToken("refresh_token", cfg.Auth.RefreshToken)
		// Migrate file tokens into the keychain (Save leaves them in the file
		// if the keychain still can't take them).
		if fromFile || refreshFromFile {
			_ = Save(&cfg)
		}
	} else {
		// File-based path: decrypt enc: prefixed values.
		if cfg.Auth.AccessToken != "" {
			if dec, err := crypto.Decrypt(cfg.Auth.AccessToken); err == nil {
				cfg.Auth.AccessToken = dec
			}
		}
		if cfg.Auth.RefreshToken != "" {
			if dec, err := crypto.Decrypt(cfg.Auth.RefreshToken); err == nil {
				cfg.Auth.RefreshToken = dec
			}
		}
		// Migrate plaintext tokens to encrypted on first load.
		if cfg.Auth.AccessToken != "" && !crypto.IsEncrypted(rawAccessToken(&data)) {
			_ = Save(&cfg)
		}
	}

	applyEnvOverrides(&cfg)

	// Project config: walk cwd upward and merge .bai/settings.yaml.
	if cwd, err := os.Getwd(); err == nil {
		if p := FindProjectConfig(cwd); p != nil {
			cfg.mergeProject(p)
		}
	}

	return &cfg, nil
}

func defaultConfig() *Config {
	return &Config{
		GatewayURL: DefaultGatewayURL,
		BFFURL:     ProductBFFURL(),
		Domain:     DefaultDomain,
		Realm:      DefaultRealm,
		Defaults:   Defaults{Model: "auto", Output: "text"},
	}
}

// Save writes the config to ~/.bai/config.yaml.
// When the OS keychain is available, tokens are stored there and omitted from
// the YAML file. Otherwise, tokens are AES-256-GCM encrypted before writing.
func Save(cfg *Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}

	toSave := *cfg

	// Each token goes to the OS keychain when it's available and the write
	// verifiably took; otherwise it is encrypted into the YAML file. Never
	// drop a token just because the keychain exists: on a headless session
	// secret-tool can be installed with no usable keyring behind it.
	var err2 error
	if toSave.Auth.AccessToken, err2 = storeToken("access_token", cfg.Auth.AccessToken); err2 != nil {
		return err2
	}
	if toSave.Auth.RefreshToken, err2 = storeToken("refresh_token", cfg.Auth.RefreshToken); err2 != nil {
		return err2
	}

	data, err := yaml.Marshal(&toSave)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// storeToken returns the value to write to the YAML file for a token: "" when
// the token is empty or was stored in the keychain (and reads back intact),
// else the token encrypted.
func storeToken(key, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if keychain.Available() && keychain.Set(key, value) == nil {
		if got, err := keychain.Get(key); err == nil && got == value {
			return "", nil
		}
	}
	enc, err := crypto.Encrypt(value)
	if err != nil {
		return "", fmt.Errorf("encrypt %s: %w", key, err)
	}
	return enc, nil
}

// loadToken returns a token from the keychain, or else decrypted from its
// YAML value fileVal; fromFile reports the latter (so it can be migrated).
func loadToken(key, fileVal string) (tok string, fromFile bool) {
	if tok, err := keychain.Get(key); err == nil && tok != "" {
		return tok, false
	}
	if fileVal == "" {
		return "", false
	}
	if dec, err := crypto.Decrypt(fileVal); err == nil && dec != "" {
		return dec, true
	}
	return "", false
}

// rawAccessToken extracts the raw access_token value from YAML bytes
// without decryption, to detect whether migration is needed.
func rawAccessToken(data *[]byte) string {
	var raw struct {
		Auth struct {
			AccessToken string `yaml:"access_token"`
		} `yaml:"auth"`
	}
	if yaml.Unmarshal(*data, &raw) == nil {
		return raw.Auth.AccessToken
	}
	return ""
}

// TokenValid returns true if the access token exists and has not expired.
func (c *Config) TokenValid() bool {
	return c.Auth.AccessToken != "" && time.Now().Before(c.Auth.TokenExpiry)
}

// ClearTokens zeroes all auth fields. Call Save after this to persist.
func (c *Config) ClearTokens() {
	c.Auth.AccessToken = ""
	c.Auth.RefreshToken = ""
	c.Auth.TokenExpiry = time.Time{}
}
