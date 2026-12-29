package config

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestEscalationModel(t *testing.T) {
	off := false
	on := true
	cases := []struct {
		name    string
		env     string
		esc     Escalation
		want    string
		enabled bool
	}{
		{"default", "", Escalation{}, "", true},
		{"configured", "", Escalation{Model: "openai"}, "openai", true},
		{"env wins over config", "gemini", Escalation{Model: "openai"}, "gemini", true},
		{"env off", "off", Escalation{Model: "openai"}, "", false},
		{"config off", "", Escalation{Model: "OFF"}, "", false},
		{"disabled", "gemini", Escalation{Model: "openai", Enabled: &off}, "", false},
		{"enabled explicitly", "", Escalation{Enabled: &on}, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("BAI_ESCALATION_MODEL", c.env)
			cfg := &Config{Escalation: c.esc}
			if got, enabled := cfg.EscalationModel(); got != c.want || enabled != c.enabled {
				t.Errorf("EscalationModel() = %q, %v; want %q, %v", got, enabled, c.want, c.enabled)
			}
		})
	}
}

func TestMergeProject_Escalation(t *testing.T) {
	off := false
	cfg := &Config{Escalation: Escalation{Model: "openai"}}
	cfg.mergeProject(&ProjectConfig{Escalation: Escalation{Enabled: &off}})
	if cfg.Escalation.Model != "openai" || cfg.Escalation.Enabled == nil || *cfg.Escalation.Enabled {
		t.Errorf("project escalation not merged: %+v", cfg.Escalation)
	}
	cfg.mergeProject(&ProjectConfig{Escalation: Escalation{Model: "gemini"}})
	if cfg.Escalation.Model != "gemini" {
		t.Errorf("project escalation model not merged: %q", cfg.Escalation.Model)
	}
}

func TestEscalationYAML(t *testing.T) {
	var p ProjectConfig
	if err := yaml.Unmarshal([]byte("escalation:\n  model: openai\n  enabled: false\n"), &p); err != nil {
		t.Fatal(err)
	}
	if p.Escalation.Model != "openai" || p.Escalation.Enabled == nil || *p.Escalation.Enabled {
		t.Errorf("parsed %+v", p.Escalation)
	}
	out, err := yaml.Marshal(&Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); strings.Contains(got, "escalation") {
		t.Errorf("an unset escalation block is written to the config file:\n%s", got)
	}
}
