package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/keychain"
	"gopkg.in/yaml.v3"
)

func TestTokenValid_Valid(t *testing.T) {
	cfg := &Config{
		Auth: Auth{
			AccessToken: "token",
			TokenExpiry: time.Now().Add(1 * time.Hour),
		},
	}
	if !cfg.TokenValid() {
		t.Error("expected token to be valid")
	}
}

func TestTokenValid_Expired(t *testing.T) {
	cfg := &Config{
		Auth: Auth{
			AccessToken: "token",
			TokenExpiry: time.Now().Add(-1 * time.Hour),
		},
	}
	if cfg.TokenValid() {
		t.Error("expected token to be invalid (expired)")
	}
}

func TestTokenValid_Empty(t *testing.T) {
	cfg := &Config{}
	if cfg.TokenValid() {
		t.Error("expected token to be invalid (empty)")
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := defaultConfig()

	if cfg.GatewayURL != DefaultGatewayURL {
		t.Errorf("expected gateway %s, got %s", DefaultGatewayURL, cfg.GatewayURL)
	}
	if cfg.BFFURL != DefaultBFFURL {
		t.Errorf("expected bff %s, got %s", DefaultBFFURL, cfg.BFFURL)
	}
	if cfg.Domain != DefaultDomain {
		t.Errorf("expected domain %s, got %s", DefaultDomain, cfg.Domain)
	}
	if cfg.Defaults.Model != "auto" {
		t.Errorf("expected model auto, got %s", cfg.Defaults.Model)
	}
	if cfg.Defaults.Output != "text" {
		t.Errorf("expected output text, got %s", cfg.Defaults.Output)
	}
}

func TestAuthURL_DefaultRealm(t *testing.T) {
	url := AuthURL("example.com", "")
	expected := "https://auth.example.com/realms/individual/protocol/openid-connect"
	if url != expected {
		t.Errorf("expected %s, got %s", expected, url)
	}
}

func TestAuthURL_CustomRealm(t *testing.T) {
	url := AuthURL("example.com", "individual")
	expected := "https://auth.example.com/realms/individual/protocol/openid-connect"
	if url != expected {
		t.Errorf("expected %s, got %s", expected, url)
	}
}

func TestDefaultConfig_Realm(t *testing.T) {
	cfg := defaultConfig()
	if cfg.Realm != DefaultRealm {
		t.Errorf("expected realm %s, got %s", DefaultRealm, cfg.Realm)
	}
}

// ---- keychain integration tests ----

// mockKeychain is an in-memory keychain for config tests.
type mockKeychain struct {
	store     map[string]string
	available bool
}

func newMockKeychain(available bool) *mockKeychain {
	return &mockKeychain{store: make(map[string]string), available: available}
}

func (m *mockKeychain) Available() bool { return m.available }
func (m *mockKeychain) Set(k, v string) error {
	m.store[k] = v
	return nil
}
func (m *mockKeychain) Get(k string) (string, error) {
	v, ok := m.store[k]
	if !ok {
		return "", errors.New("not found")
	}
	return v, nil
}
func (m *mockKeychain) Delete(k string) error {
	delete(m.store, k)
	return nil
}

func withTempHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	return dir
}

func TestSave_KeychainAvailable(t *testing.T) {
	withTempHome(t)
	orig := keychain.Default
	mock := newMockKeychain(true)
	keychain.SetBackend(mock)
	defer keychain.SetBackend(orig)

	cfg := defaultConfig()
	cfg.Auth.AccessToken = "access-abc"
	cfg.Auth.RefreshToken = "refresh-xyz"

	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Tokens must be in keychain.
	if got, _ := mock.Get("access_token"); got != "access-abc" {
		t.Errorf("keychain access_token = %q, want %q", got, "access-abc")
	}
	if got, _ := mock.Get("refresh_token"); got != "refresh-xyz" {
		t.Errorf("keychain refresh_token = %q, want %q", got, "refresh-xyz")
	}

	// YAML file must not contain the tokens.
	home, _ := os.UserHomeDir()
	data, err := os.ReadFile(filepath.Join(home, ".bai", "config.yaml"))
	if err != nil {
		t.Fatalf("read config.yaml: %v", err)
	}
	if got := string(data); containsToken(got) {
		t.Errorf("config.yaml contains token data:\n%s", got)
	}
}

func TestSave_KeychainUnavailable(t *testing.T) {
	withTempHome(t)
	orig := keychain.Default
	mock := newMockKeychain(false)
	keychain.SetBackend(mock)
	defer keychain.SetBackend(orig)

	cfg := defaultConfig()
	cfg.Auth.AccessToken = "access-abc"

	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Keychain must be untouched.
	if _, err := mock.Get("access_token"); err == nil {
		t.Error("expected keychain to be empty, but found access_token")
	}

	// YAML must have the enc: prefixed token.
	home, _ := os.UserHomeDir()
	data, _ := os.ReadFile(filepath.Join(home, ".bai", "config.yaml"))
	if !containsEncPrefix(string(data)) {
		t.Errorf("config.yaml missing enc: prefix:\n%s", string(data))
	}
}

func TestClearTokens(t *testing.T) {
	cfg := &Config{
		Auth: Auth{
			AccessToken:  "tok",
			RefreshToken: "ref",
			TokenExpiry:  time.Now().Add(time.Hour),
		},
	}
	cfg.ClearTokens()
	if cfg.Auth.AccessToken != "" || cfg.Auth.RefreshToken != "" {
		t.Error("ClearTokens did not zero auth fields")
	}
	if !cfg.Auth.TokenExpiry.IsZero() {
		t.Error("ClearTokens did not zero TokenExpiry")
	}
}

func containsToken(s string) bool {
	return len(s) > 0 &&
		(contains(s, "access-abc") || contains(s, "refresh-xyz"))
}

func containsEncPrefix(s string) bool {
	return contains(s, "enc:")
}

func contains(s, sub string) bool {
	return len(sub) > 0 && len(s) >= len(sub) &&
		func() bool {
			for i := 0; i <= len(s)-len(sub); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
			return false
		}()
}

// --- applyEnvOverrides Tests ---

func TestApplyEnvOverrides_AllVars(t *testing.T) {
	t.Setenv("BAI_GATEWAY", "https://gw.test.com")
	t.Setenv("BAI_BFF", "bff.test.com:443")
	t.Setenv("BAI_DOMAIN", "test.com")
	t.Setenv("BAI_REALM", "testrealm")
	t.Setenv("BAI_MODEL", "testmodel")

	cfg := &Config{}
	applyEnvOverrides(cfg)

	if cfg.GatewayURL != "https://gw.test.com" {
		t.Errorf("GatewayURL = %q, want %q", cfg.GatewayURL, "https://gw.test.com")
	}
	if cfg.BFFURL != "bff.test.com:443" {
		t.Errorf("BFFURL = %q, want %q", cfg.BFFURL, "bff.test.com:443")
	}
	if cfg.Domain != "test.com" {
		t.Errorf("Domain = %q, want %q", cfg.Domain, "test.com")
	}
	if cfg.Realm != "testrealm" {
		t.Errorf("Realm = %q, want %q", cfg.Realm, "testrealm")
	}
	if cfg.Defaults.Model != "testmodel" {
		t.Errorf("Model = %q, want %q", cfg.Defaults.Model, "testmodel")
	}
}

func TestApplyEnvOverrides_AccessToken(t *testing.T) {
	t.Setenv("BAI_ACCESS_TOKEN", "mytoken")

	cfg := &Config{}
	applyEnvOverrides(cfg)

	if cfg.Auth.AccessToken != "mytoken" {
		t.Errorf("AccessToken = %q, want %q", cfg.Auth.AccessToken, "mytoken")
	}
	if cfg.Auth.TokenExpiry.IsZero() {
		t.Error("expected TokenExpiry to be set when BAI_ACCESS_TOKEN is provided")
	}
}

func TestApplyEnvOverrides_NoVarsSet(t *testing.T) {
	// Unset any lingering env vars that might be set by other tests.
	for _, k := range []string{"BAI_GATEWAY", "BAI_BFF", "BAI_DOMAIN", "BAI_REALM", "BAI_MODEL", "BAI_ACCESS_TOKEN"} {
		t.Setenv(k, "")
	}
	cfg := &Config{GatewayURL: "original"}
	applyEnvOverrides(cfg)
	if cfg.GatewayURL != "original" {
		t.Errorf("expected no override, GatewayURL = %q", cfg.GatewayURL)
	}
}

// --- MergeProject Tests ---

func TestMergeProject_ModelOverride(t *testing.T) {
	cfg := &Config{Defaults: Defaults{Model: "auto"}}
	p := &ProjectConfig{Model: "anthropic"}
	cfg.mergeProject(p)
	if cfg.Defaults.Model != "anthropic" {
		t.Errorf("expected model 'anthropic', got %q", cfg.Defaults.Model)
	}
}

func TestMergeProject_EndpointOverride(t *testing.T) {
	cfg := &Config{BFFURL: "default.com:443"}
	p := &ProjectConfig{Endpoint: "project.com:443"}
	cfg.mergeProject(p)
	if cfg.BFFURL != "project.com:443" {
		t.Errorf("expected endpoint 'project.com:443', got %q", cfg.BFFURL)
	}
}

func TestMergeProject_EmptyDoesNotOverride(t *testing.T) {
	cfg := &Config{Defaults: Defaults{Model: "auto"}, BFFURL: "orig.com:443"}
	p := &ProjectConfig{}
	cfg.mergeProject(p)
	if cfg.Defaults.Model != "auto" {
		t.Errorf("empty project model should not override, got %q", cfg.Defaults.Model)
	}
	if cfg.BFFURL != "orig.com:443" {
		t.Errorf("empty project endpoint should not override, got %q", cfg.BFFURL)
	}
}

// --- MCPServerConfig Tests ---

func TestEffectiveTransport_ExplicitType(t *testing.T) {
	srv := MCPServerConfig{Type: "http", Command: "ignored", URL: "https://example.com/mcp"}
	if got := srv.EffectiveTransport(); got != "http" {
		t.Errorf("expected http, got %q", got)
	}
}

func TestEffectiveTransport_InferredHTTPFromURL(t *testing.T) {
	srv := MCPServerConfig{URL: "https://example.com/mcp"}
	if got := srv.EffectiveTransport(); got != "http" {
		t.Errorf("expected http (inferred from URL), got %q", got)
	}
}

func TestEffectiveTransport_DefaultsToStdio(t *testing.T) {
	srv := MCPServerConfig{Command: "my-server"}
	if got := srv.EffectiveTransport(); got != "stdio" {
		t.Errorf("expected stdio, got %q", got)
	}
}

func TestEffectiveTransport_ExplicitStdioOverridesURL(t *testing.T) {
	srv := MCPServerConfig{Type: "stdio", URL: "https://example.com/mcp"}
	if got := srv.EffectiveTransport(); got != "stdio" {
		t.Errorf("expected explicit stdio to win over a bare URL, got %q", got)
	}
}

func TestMCPServerConfig_YAMLRoundTrip(t *testing.T) {
	src := `
mcp_servers:
  local:
    command: my-server
    args: ["--flag"]
    env:
      FOO: bar
  remote:
    type: http
    url: https://example.com/mcp
    headers:
      Authorization: "Bearer xyz"
`
	var p ProjectConfig
	if err := yaml.Unmarshal([]byte(src), &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	local, ok := p.MCPServers["local"]
	if !ok {
		t.Fatal("expected 'local' server entry")
	}
	if local.Command != "my-server" || local.EffectiveTransport() != "stdio" {
		t.Errorf("unexpected local server config: %+v", local)
	}

	remote, ok := p.MCPServers["remote"]
	if !ok {
		t.Fatal("expected 'remote' server entry")
	}
	if remote.URL != "https://example.com/mcp" || remote.EffectiveTransport() != "http" {
		t.Errorf("unexpected remote server config: %+v", remote)
	}
	if remote.Headers["Authorization"] != "Bearer xyz" {
		t.Errorf("expected Authorization header, got %+v", remote.Headers)
	}
}

// --- FindProjectConfig Tests ---

func TestFindProjectConfig_Found(t *testing.T) {
	root := t.TempDir()
	baiDir := filepath.Join(root, ".bai")
	if err := os.MkdirAll(baiDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := "model: gpt-4\nmax_turns: 10\n"
	if err := os.WriteFile(filepath.Join(baiDir, "settings.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	p := FindProjectConfig(root)
	if p == nil {
		t.Fatal("expected non-nil ProjectConfig")
	}
	if p.Model != "gpt-4" {
		t.Errorf("expected model 'gpt-4', got %q", p.Model)
	}
	if p.MaxTurns != 10 {
		t.Errorf("expected max_turns 10, got %d", p.MaxTurns)
	}
}

func TestFindProjectConfig_NotFound(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := FindProjectConfig(root)
	if p != nil {
		t.Errorf("expected nil ProjectConfig, got %+v", p)
	}
}

func TestFindProjectConfig_WalksUp(t *testing.T) {
	root := t.TempDir()
	baiDir := filepath.Join(root, ".bai")
	if err := os.MkdirAll(baiDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(baiDir, "settings.yaml"), []byte("model: parent-model\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "pkg", "mypackage")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	p := FindProjectConfig(sub)
	if p == nil {
		t.Fatal("expected non-nil ProjectConfig when walking up")
	}
	if p.Model != "parent-model" {
		t.Errorf("expected 'parent-model', got %q", p.Model)
	}
}

// --- LocalConfig Tests (#331) ---

func TestFindLocalConfig_NotFound(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	lc, path := FindLocalConfig(root)
	if lc != nil {
		t.Errorf("expected nil LocalConfig, got %+v", lc)
	}
	if path != filepath.Join(root, ".bai", "settings.local.yaml") {
		t.Errorf("expected path to point at the project root even when not found, got %q", path)
	}
}

func TestSaveLocalConfig_RoundTrip(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, path := FindLocalConfig(root)

	want := &LocalConfig{Trusted: true}
	want.Permissions.Allow = []string{"bash:go test ./..."}
	want.Permissions.Deny = []string{"bash:rm -rf *"}
	if err := SaveLocalConfig(path, want); err != nil {
		t.Fatalf("SaveLocalConfig: %v", err)
	}

	got, gotPath := FindLocalConfig(root)
	if got == nil {
		t.Fatal("expected non-nil LocalConfig after save")
	}
	if gotPath != path {
		t.Errorf("path mismatch: got %q, want %q", gotPath, path)
	}
	if !got.Trusted {
		t.Error("expected Trusted to round-trip as true")
	}
	if len(got.Permissions.Allow) != 1 || got.Permissions.Allow[0] != "bash:go test ./..." {
		t.Errorf("unexpected allow list: %+v", got.Permissions.Allow)
	}
	if len(got.Permissions.Deny) != 1 || got.Permissions.Deny[0] != "bash:rm -rf *" {
		t.Errorf("unexpected deny list: %+v", got.Permissions.Deny)
	}
}

func TestAddLocalAllowRule_CreatesFileAndDedupes(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, path := FindLocalConfig(root)

	if err := AddLocalAllowRule(path, "bash:go test ./..."); err != nil {
		t.Fatalf("AddLocalAllowRule: %v", err)
	}
	if err := AddLocalAllowRule(path, "bash:go test ./..."); err != nil {
		t.Fatalf("AddLocalAllowRule (dup): %v", err)
	}

	lc := loadLocalConfigFile(path)
	if lc == nil {
		t.Fatal("expected file to exist after AddLocalAllowRule")
	}
	if len(lc.Permissions.Allow) != 1 {
		t.Errorf("expected dedup to keep exactly one entry, got %+v", lc.Permissions.Allow)
	}
	if lc.Trusted {
		t.Error("expected AddLocalAllowRule to not implicitly trust the workspace")
	}
}

// --- Load Tests ---

func TestLoad_MissingFile_ReturnsDefaults(t *testing.T) {
	withTempHome(t)
	// Unset env overrides so we get pure defaults.
	for _, k := range []string{"BAI_GATEWAY", "BAI_BFF", "BAI_DOMAIN", "BAI_REALM", "BAI_MODEL", "BAI_ACCESS_TOKEN"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GatewayURL != DefaultGatewayURL {
		t.Errorf("GatewayURL = %q, want %q", cfg.GatewayURL, DefaultGatewayURL)
	}
	if cfg.BFFURL != DefaultBFFURL {
		t.Errorf("BFFURL = %q, want %q", cfg.BFFURL, DefaultBFFURL)
	}
}

func TestLoad_BackfillsMissingFields(t *testing.T) {
	withTempHome(t)
	for _, k := range []string{"BAI_GATEWAY", "BAI_BFF", "BAI_DOMAIN", "BAI_REALM", "BAI_MODEL", "BAI_ACCESS_TOKEN"} {
		t.Setenv(k, "")
	}
	home, _ := os.UserHomeDir()
	baiDir := filepath.Join(home, ".bai")
	if err := os.MkdirAll(baiDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Write a minimal config file with missing fields.
	if err := os.WriteFile(filepath.Join(baiDir, "config.yaml"), []byte("realm: myrealm\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	orig := keychain.Default
	keychain.SetBackend(newMockKeychain(false))
	defer keychain.SetBackend(orig)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.GatewayURL != DefaultGatewayURL {
		t.Errorf("GatewayURL not backfilled: %q", cfg.GatewayURL)
	}
	if cfg.BFFURL != DefaultBFFURL {
		t.Errorf("BFFURL not backfilled: %q", cfg.BFFURL)
	}
	if cfg.Domain != DefaultDomain {
		t.Errorf("Domain not backfilled: %q", cfg.Domain)
	}
	if cfg.Realm != "myrealm" {
		t.Errorf("Realm should be preserved: %q", cfg.Realm)
	}
}

// --- RawAccessToken Tests ---

func TestRawAccessToken_Present(t *testing.T) {
	data := []byte("auth:\n  access_token: enc:abc123\n")
	got := rawAccessToken(&data)
	if got != "enc:abc123" {
		t.Errorf("rawAccessToken = %q, want %q", got, "enc:abc123")
	}
}

func TestRawAccessToken_Missing(t *testing.T) {
	data := []byte("realm: test\n")
	got := rawAccessToken(&data)
	if got != "" {
		t.Errorf("rawAccessToken = %q, want empty string", got)
	}
}

// --- Profile Tests ---

// clearProfileEnv resets profile-related process state so tests don't leak
// into each other via the package-level profileOverride var or BAI_PROFILE.
func clearProfileEnv(t *testing.T) {
	t.Helper()
	SetProfileOverride("")
	t.Cleanup(func() { SetProfileOverride("") })
	t.Setenv("BAI_PROFILE", "")
}

func testConfigWithProfiles() *Config {
	return &Config{
		GatewayURL: "https://prod.example.com",
		BFFURL:     "prod.example.com:443",
		Domain:     "example.com",
		Defaults:   Defaults{Model: "prod-model"},
		Profiles: map[string]Profile{
			"dev": {Endpoint: "dev.internal:443", Gateway: "https://dev.internal", Domain: "dev.example.com", Model: "dev-model"},
			"ci":  {Endpoint: "ci.internal:443"}, // partial override — only endpoint set
		},
	}
}

func TestProfileNames_Sorted(t *testing.T) {
	cfg := testConfigWithProfiles()
	got := cfg.ProfileNames()
	want := []string{"ci", "dev"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("ProfileNames() = %v, want %v", got, want)
	}
}

func TestEffective_NoActiveProfileReturnsBaseValues(t *testing.T) {
	clearProfileEnv(t)
	cfg := testConfigWithProfiles()
	if got := cfg.EffectiveBFFURL(); got != "prod.example.com:443" {
		t.Errorf("EffectiveBFFURL() = %q", got)
	}
	if got := cfg.EffectiveGatewayURL(); got != "https://prod.example.com" {
		t.Errorf("EffectiveGatewayURL() = %q", got)
	}
	if got := cfg.EffectiveDomain(); got != "example.com" {
		t.Errorf("EffectiveDomain() = %q", got)
	}
	if got := cfg.EffectiveModel(); got != "prod-model" {
		t.Errorf("EffectiveModel() = %q", got)
	}
}

func TestEffective_ProfileOverrideAppliesAllFields(t *testing.T) {
	clearProfileEnv(t)
	SetProfileOverride("dev")
	cfg := testConfigWithProfiles()
	if got := cfg.EffectiveBFFURL(); got != "dev.internal:443" {
		t.Errorf("EffectiveBFFURL() = %q", got)
	}
	if got := cfg.EffectiveGatewayURL(); got != "https://dev.internal" {
		t.Errorf("EffectiveGatewayURL() = %q", got)
	}
	if got := cfg.EffectiveDomain(); got != "dev.example.com" {
		t.Errorf("EffectiveDomain() = %q", got)
	}
	if got := cfg.EffectiveModel(); got != "dev-model" {
		t.Errorf("EffectiveModel() = %q", got)
	}
}

func TestEffective_PartialProfileFallsBackToBaseForUnsetFields(t *testing.T) {
	clearProfileEnv(t)
	SetProfileOverride("ci")
	cfg := testConfigWithProfiles()
	if got := cfg.EffectiveBFFURL(); got != "ci.internal:443" {
		t.Errorf("EffectiveBFFURL() = %q, want the ci profile's endpoint", got)
	}
	if got := cfg.EffectiveGatewayURL(); got != "https://prod.example.com" {
		t.Errorf("EffectiveGatewayURL() = %q, want base value since ci profile doesn't set gateway", got)
	}
	if got := cfg.EffectiveModel(); got != "prod-model" {
		t.Errorf("EffectiveModel() = %q, want base value since ci profile doesn't set model", got)
	}
}

func TestEffective_ViaBAIProfileEnvVar(t *testing.T) {
	clearProfileEnv(t)
	t.Setenv("BAI_PROFILE", "dev")
	cfg := testConfigWithProfiles()
	if got := cfg.EffectiveBFFURL(); got != "dev.internal:443" {
		t.Errorf("EffectiveBFFURL() = %q, want BAI_PROFILE=dev applied", got)
	}
}

func TestEffective_ViaDefaultProfile(t *testing.T) {
	clearProfileEnv(t)
	cfg := testConfigWithProfiles()
	cfg.DefaultProfile = "dev"
	if got := cfg.EffectiveBFFURL(); got != "dev.internal:443" {
		t.Errorf("EffectiveBFFURL() = %q, want default_profile applied", got)
	}
}

func TestEffective_OverridePrecedenceOverEnvAndDefault(t *testing.T) {
	clearProfileEnv(t)
	t.Setenv("BAI_PROFILE", "ci")
	SetProfileOverride("dev")
	cfg := testConfigWithProfiles()
	cfg.DefaultProfile = "ci"
	if got := cfg.EffectiveBFFURL(); got != "dev.internal:443" {
		t.Errorf("EffectiveBFFURL() = %q, want profileOverride (dev) to win over BAI_PROFILE and default_profile (both ci)", got)
	}
}

func TestEffective_UnknownProfileFallsBackSilently(t *testing.T) {
	// Effective* accessors never surface the "unknown profile" error directly
	// (that's activeProfile's job, checked eagerly in Load) — they just fall
	// back to the base value so a bad profile name doesn't panic or crash a
	// read.
	clearProfileEnv(t)
	SetProfileOverride("nonexistent")
	cfg := testConfigWithProfiles()
	if got := cfg.EffectiveBFFURL(); got != "prod.example.com:443" {
		t.Errorf("EffectiveBFFURL() = %q, want base value as a safe fallback", got)
	}
}

func TestActiveProfile_UnknownNameErrors(t *testing.T) {
	clearProfileEnv(t)
	SetProfileOverride("nonexistent")
	cfg := testConfigWithProfiles()
	_, err := cfg.activeProfile()
	if err == nil {
		t.Fatal("expected an error for an unknown profile name, got nil")
	}
	if !strings.Contains(err.Error(), "dev") || !strings.Contains(err.Error(), "ci") {
		t.Errorf("error = %q, want it to list available profile names", err.Error())
	}
}

func TestActiveProfile_RequestedButNoneConfigured(t *testing.T) {
	clearProfileEnv(t)
	SetProfileOverride("dev")
	cfg := &Config{} // no Profiles map at all
	_, err := cfg.activeProfile()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "no profiles are configured") {
		t.Errorf("error = %q, want a clear \"no profiles configured\" message", err.Error())
	}
}

func TestActiveProfile_NoneRequestedIsNotAnError(t *testing.T) {
	clearProfileEnv(t)
	cfg := &Config{}
	p, err := cfg.activeProfile()
	if err != nil {
		t.Fatalf("activeProfile() error = %v, want nil when no profile is requested", err)
	}
	if p != nil {
		t.Errorf("activeProfile() = %+v, want nil", p)
	}
}

// TestLoad_ProfileOverrideDoesNotMutatePersistedFields is the key regression
// guard for the correctness bug an earlier design had: applying a profile
// directly onto Config's persisted fields meant an unrelated Save() call
// (e.g. a token refresh) would silently bake the temporarily active
// profile's values into ~/.bai/config.yaml. Effective* accessors must never
// touch cfg's base fields, so a Load -> read Effective* -> Save round trip
// leaves the base fields exactly as they were on disk.
func TestLoad_ProfileOverrideDoesNotMutatePersistedFields(t *testing.T) {
	withTempHome(t)
	for _, k := range []string{"BAI_GATEWAY", "BAI_BFF", "BAI_DOMAIN", "BAI_REALM", "BAI_MODEL", "BAI_ACCESS_TOKEN", "BAI_PROFILE"} {
		t.Setenv(k, "")
	}
	orig := keychain.Default
	keychain.SetBackend(newMockKeychain(false))
	defer keychain.SetBackend(orig)

	home, _ := os.UserHomeDir()
	baiDir := filepath.Join(home, ".bai")
	if err := os.MkdirAll(baiDir, 0o755); err != nil {
		t.Fatal(err)
	}
	yamlContent := "endpoint: prod.example.com:443\n" +
		"profiles:\n" +
		"  dev:\n" +
		"    endpoint: dev.internal:443\n"
	if err := os.WriteFile(filepath.Join(baiDir, "config.yaml"), []byte(yamlContent), 0o600); err != nil {
		t.Fatal(err)
	}

	clearProfileEnv(t)
	SetProfileOverride("dev")
	defer SetProfileOverride("")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.EffectiveBFFURL(); got != "dev.internal:443" {
		t.Fatalf("EffectiveBFFURL() = %q, want the dev profile applied", got)
	}
	if cfg.BFFURL != "prod.example.com:443" {
		t.Fatalf("cfg.BFFURL = %q, want the base value untouched by the active profile", cfg.BFFURL)
	}

	// Simulate an unrelated Save (e.g. a token refresh) while the dev
	// profile is active for this process.
	cfg.Auth.AccessToken = "new-token"
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Re-read the saved file directly (bypassing Load's profile resolution)
	// to check the persisted *base* endpoint field specifically. The dev
	// profile's endpoint legitimately still appears under profiles.dev — the
	// bug this guards against is the base "endpoint:" field itself getting
	// overwritten with the profile's value.
	raw, err := os.ReadFile(filepath.Join(baiDir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk Config
	if err := yaml.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("parse saved config.yaml: %v", err)
	}
	if onDisk.BFFURL != "prod.example.com:443" {
		t.Errorf("saved base endpoint = %q, want %q (the dev profile must not overwrite it)", onDisk.BFFURL, "prod.example.com:443")
	}
	if onDisk.Profiles["dev"].Endpoint != "dev.internal:443" {
		t.Errorf("saved profiles.dev.endpoint = %q, want %q (profiles themselves must round-trip)", onDisk.Profiles["dev"].Endpoint, "dev.internal:443")
	}
}

func TestLoad_UnknownProfileOverrideErrors(t *testing.T) {
	withTempHome(t)
	for _, k := range []string{"BAI_GATEWAY", "BAI_BFF", "BAI_DOMAIN", "BAI_REALM", "BAI_MODEL", "BAI_ACCESS_TOKEN", "BAI_PROFILE"} {
		t.Setenv(k, "")
	}
	clearProfileEnv(t)
	SetProfileOverride("nonexistent")
	defer SetProfileOverride("")

	if _, err := Load(); err == nil {
		t.Error("expected Load to error on an unknown --profile override, got nil")
	}
}

// requestsLike is a product with its own backend, like breq.
var requestsLike = app.Identity{
	Name: "breq", Dir: ".breq", EnvPrefix: "BREQ_", ClientID: "bai",
	KeychainService: "breq", BFFURL: "requests.bluefunda.com:443",
}

func withIdentity(t *testing.T, id app.Identity) {
	t.Helper()
	app.Set(id)
	t.Cleanup(func() { app.Set(app.Bai) })
}

func TestProductDefaults_Bai(t *testing.T) {
	if ProductBFFURL() != DefaultBFFURL {
		t.Errorf("bai default BFF = %q", ProductBFFURL())
	}
}

func TestProductDefaults_IdentityOverrides(t *testing.T) {
	withTempHome(t)
	withIdentity(t, requestsLike)
	if got := AuthURL(DefaultDomain, ""); got != "https://auth.bluefunda.com/realms/individual/protocol/openid-connect" {
		t.Errorf("AuthURL = %q — every product signs in to the individual realm", got)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.BFFURL != "requests.bluefunda.com:443" || cfg.Realm != DefaultRealm {
		t.Errorf("no config file: BFF %q realm %q, want the identity's BFF and the individual realm", cfg.BFFURL, cfg.Realm)
	}
}

// A ~/.breq/config.yaml written by the standalone breq CLI (v1.9) must keep
// working, so existing users stay signed in after the move.
func TestLoad_StandaloneBreqConfig(t *testing.T) {
	for _, withKeychain := range []bool{false, true} {
		t.Run(map[bool]string{false: "file", true: "keychain"}[withKeychain], func(t *testing.T) {
			testLoadStandaloneBreqConfig(t, withKeychain)
		})
	}
}

func testLoadStandaloneBreqConfig(t *testing.T, withKeychain bool) {
	home := withTempHome(t)
	withIdentity(t, requestsLike)
	orig := keychain.Default
	kc := newMockKeychain(withKeychain)
	keychain.SetBackend(kc)
	defer keychain.SetBackend(orig)

	expiry := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	legacy := "bff_url: requests.example.com:443\ndomain: bluefunda.com\n" +
		"auth:\n  access_token: at-123\n  refresh_token: rt-456\n  token_expiry: " + expiry.Format(time.RFC3339) + "\n" +
		"defaults:\n  output: json\n"
	dir := filepath.Join(home, ".breq")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.BFFURL != "requests.example.com:443" || cfg.Realm != DefaultRealm || cfg.Defaults.Output != "json" {
		t.Errorf("cfg = BFF %q realm %q output %q", cfg.BFFURL, cfg.Realm, cfg.Defaults.Output)
	}
	if cfg.Auth.AccessToken != "at-123" || cfg.Auth.RefreshToken != "rt-456" || !cfg.Auth.TokenExpiry.Equal(expiry) {
		t.Errorf("tokens not carried over: %+v", cfg.Auth)
	}
	if !cfg.TokenValid() {
		t.Error("an unexpired breq token must stay valid")
	}

	// Saving moves the tokens to the keychain when there is one, and still
	// loads back the same session.
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if withKeychain {
		if got, _ := kc.Get("access_token"); got != "at-123" {
			t.Errorf("keychain access_token = %q", got)
		}
	}
	again, err := Load()
	if err != nil || again.Auth.AccessToken != "at-123" || again.Auth.RefreshToken != "rt-456" {
		t.Errorf("reload after save: %+v, %v", again.Auth, err)
	}
}

// brokenKeychain reports itself available but can't keep secrets — like
// secret-tool on a headless session with no unlocked keyring. setErr makes
// Set fail outright; otherwise Set "succeeds" but nothing can be read back.
type brokenKeychain struct{ setErr bool }

func (b brokenKeychain) Available() bool { return true }
func (b brokenKeychain) Set(k, v string) error {
	if b.setErr {
		return errors.New("secret-tool store: no unlocked collection")
	}
	return nil
}
func (b brokenKeychain) Get(k string) (string, error) { return "", errors.New("not found") }
func (b brokenKeychain) Delete(k string) error        { return nil }

// Login must survive a keychain that exists but doesn't work: the tokens
// fall back to the encrypted YAML file and the next Load finds them.
func TestSaveLoad_BrokenKeychainFallsBackToFile(t *testing.T) {
	for name, kc := range map[string]brokenKeychain{
		"set fails":            {setErr: true},
		"set lost on readback": {setErr: false},
	} {
		t.Run(name, func(t *testing.T) {
			home := withTempHome(t)
			orig := keychain.Default
			keychain.SetBackend(kc)
			defer keychain.SetBackend(orig)

			cfg := defaultConfig()
			cfg.Auth.AccessToken = "access-abc"
			cfg.Auth.RefreshToken = "refresh-xyz"
			if err := Save(cfg); err != nil {
				t.Fatalf("Save: %v", err)
			}

			raw, err := os.ReadFile(filepath.Join(home, ".bai", "config.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "access-abc") {
				t.Error("token must be encrypted in the file, not plaintext")
			}
			if !strings.Contains(string(raw), "enc:") {
				t.Errorf("expected encrypted tokens in the file:\n%s", raw)
			}

			got, err := Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got.Auth.AccessToken != "access-abc" || got.Auth.RefreshToken != "refresh-xyz" {
				t.Errorf("Load lost tokens: access=%q refresh=%q", got.Auth.AccessToken, got.Auth.RefreshToken)
			}
		})
	}
}

// Tokens left in the file by a failed keychain write move into the keychain
// once it works, and both tokens (not just the access token) are recovered.
func TestLoad_MigratesFileTokensIntoWorkingKeychain(t *testing.T) {
	home := withTempHome(t)
	orig := keychain.Default
	defer keychain.SetBackend(orig)

	keychain.SetBackend(brokenKeychain{setErr: true})
	cfg := defaultConfig()
	cfg.Auth.AccessToken = "access-abc"
	cfg.Auth.RefreshToken = "refresh-xyz"
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	mock := newMockKeychain(true)
	keychain.SetBackend(mock)
	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.Auth.AccessToken != "access-abc" || got.Auth.RefreshToken != "refresh-xyz" {
		t.Errorf("tokens = %q / %q", got.Auth.AccessToken, got.Auth.RefreshToken)
	}
	if mock.store["access_token"] != "access-abc" || mock.store["refresh_token"] != "refresh-xyz" {
		t.Errorf("tokens not migrated into the keychain: %v", mock.store)
	}
	raw, _ := os.ReadFile(filepath.Join(home, ".bai", "config.yaml"))
	if strings.Contains(string(raw), "enc:") {
		t.Errorf("file should no longer hold tokens after migration:\n%s", raw)
	}
}

func TestLoadUserSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s, path, err := LoadUserSettings()
	if err != nil || len(s.Permissions.Allow) != 0 {
		t.Fatalf("missing file should give empty settings: %v %+v", err, s)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("permissions:\n  allow:\n    - \"bash:git fetch *\"\n  deny:\n    - \"bash:rm -rf *\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _, err = LoadUserSettings()
	if err != nil || len(s.Permissions.Allow) != 1 || s.Permissions.Deny[0] != "bash:rm -rf *" {
		t.Fatalf("got %+v, %v", s, err)
	}
	if err := os.WriteFile(path, []byte("permissions: [oops"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadUserSettings(); err == nil {
		t.Error("a broken settings file must be an error, not silently ignored")
	}
}

func TestLoadABAPSettings_OffByDefaultAndProjectWins(t *testing.T) {
	home := withTempHome(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := LoadABAPSettings(root)
	if err != nil || s.WorkspaceEnabled() {
		t.Fatalf("default must be off: %+v %v", s, err)
	}

	userDir := filepath.Join(home, ".bai")
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		t.Fatal(err)
	}
	user := "abap:\n  workspace:\n    enabled: true\n    dir: user-src\n    inline_max_lines: 50\n"
	if err := os.WriteFile(filepath.Join(userDir, "settings.yaml"), []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(root, ".bai")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "settings.yaml"), []byte("abap:\n  workspace:\n    enabled: false\n    dir: proj-src\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err = LoadABAPSettings(root)
	if err != nil {
		t.Fatal(err)
	}
	if s.WorkspaceEnabled() || s.Workspace.Dir != "proj-src" || s.Workspace.InlineMaxLines != 50 {
		t.Errorf("merged = %+v (enabled=%v)", s.Workspace, s.WorkspaceEnabled())
	}
}

func TestSaveTheme_SetsOnlyThemeAndRoundTrips(t *testing.T) {
	home := withTempHome(t)
	orig := keychain.Default
	keychain.SetBackend(newMockKeychain(false))
	defer keychain.SetBackend(orig)

	// No file yet: SaveTheme creates one, and Load reads the theme back.
	if err := SaveTheme("light"); err != nil {
		t.Fatalf("SaveTheme: %v", err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Theme != "light" {
		t.Errorf("Theme = %q, want light", cfg.Theme)
	}

	// An existing file keeps its other keys, comments and tokens as written.
	path := filepath.Join(home, ".bai", "config.yaml")
	before := "# mine\ndomain: example.com\ntheme: light\nauth:\n    access_token: enc:keepme\n"
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveTheme("dark"); err != nil {
		t.Fatalf("SaveTheme: %v", err)
	}
	data, _ := os.ReadFile(path)
	got := string(data)
	for _, want := range []string{"# mine", "domain: example.com", "theme: dark", "access_token: enc:keepme"} {
		if !strings.Contains(got, want) {
			t.Errorf("config.yaml missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "theme: light") {
		t.Errorf("old theme left behind:\n%s", got)
	}

	if err := SaveTheme("sepia"); err == nil {
		t.Error("SaveTheme accepted an invalid theme")
	}
}

func TestValidTheme(t *testing.T) {
	for _, s := range []string{"auto", "light", "dark"} {
		if !ValidTheme(s) {
			t.Errorf("ValidTheme(%q) = false", s)
		}
	}
	for _, s := range []string{"", "Light", "sepia"} {
		if ValidTheme(s) {
			t.Errorf("ValidTheme(%q) = true", s)
		}
	}
}
