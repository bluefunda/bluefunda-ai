package config

import (
	"strings"
	"testing"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"gopkg.in/yaml.v3"
)

func TestNotificationMode(t *testing.T) {
	env := app.Current().EnvPrefix + "NOTIFICATIONS"
	tests := []struct {
		name, file, env, want string
	}{
		{"default is desktop", "", "", NotificationsDesktop},
		{"file off", "off", "", NotificationsOff},
		{"file bell", "bell", "", NotificationsBell},
		{"file false means off", "false", "", NotificationsOff},
		{"env overrides file", "desktop", "off", NotificationsOff},
		{"env is case-insensitive", "", "BELL", NotificationsBell},
		{"bad env falls back to file", "bell", "loud", NotificationsBell},
		{"bad file falls back to desktop", "loud", "", NotificationsDesktop},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(env, tt.env)
			cfg := &Config{Notifications: tt.file}
			if got := cfg.NotificationMode(); got != tt.want {
				t.Errorf("NotificationMode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNotificationsYAML(t *testing.T) {
	var cfg Config
	if err := yaml.Unmarshal([]byte("notifications: bell\n"), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Notifications != "bell" {
		t.Fatalf("Notifications = %q, want bell", cfg.Notifications)
	}
	out, err := yaml.Marshal(&Config{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "notifications") {
		t.Errorf("unset notifications should be omitted, got:\n%s", out)
	}
}
