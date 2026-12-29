package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bluefunda/bluefunda-ai/internal/config"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "View and set configuration",
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "Show all configuration values",
	RunE:  runConfigList,
}

var configGetCmd = &cobra.Command{
	Use:   "get <key>",
	Short: "Get a configuration value",
	Args:  cobra.ExactArgs(1),
	RunE:  runConfigGet,
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>  or  set key=value",
	Short: "Set a configuration value",
	Args:  cobra.RangeArgs(1, 2),
	RunE:  runConfigSet,
}

var configUseProfileCmd = &cobra.Command{
	Use:   "use-profile <name>",
	Short: "Set the persistent default backend profile",
	Args:  cobra.ExactArgs(1),
	RunE:  runConfigUseProfile,
}

func init() {
	configCmd.AddCommand(configListCmd, configGetCmd, configSetCmd, configUseProfileCmd)
}

type configKeyDef struct {
	get func(*config.Config) string
	set func(*config.Config, string) error
}

var configKeys = map[string]configKeyDef{
	"model": {
		get: func(c *config.Config) string { return c.Defaults.Model },
		set: func(c *config.Config, v string) error { c.Defaults.Model = v; return nil },
	},
	"output": {
		get: func(c *config.Config) string { return c.Defaults.Output },
		set: func(c *config.Config, v string) error { c.Defaults.Output = v; return nil },
	},
	"endpoint": {
		get: func(c *config.Config) string { return c.BFFURL },
		set: func(c *config.Config, v string) error { c.BFFURL = v; return nil },
	},
	"update.check": {
		get: func(c *config.Config) string { return strconv.FormatBool(c.UpdateCheckEnabled()) },
		set: func(c *config.Config, v string) error {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("invalid value %q for update.check — want true or false", v)
			}
			c.UpdateCheck = &b
			return nil
		},
	},
	"theme": {
		get: func(c *config.Config) string {
			if c.Theme == "" {
				return "auto"
			}
			return c.Theme
		},
		set: func(c *config.Config, v string) error {
			if !config.ValidTheme(v) {
				return fmt.Errorf("invalid value %q for theme — want auto, light or dark", v)
			}
			c.Theme = v
			return nil
		},
	},
	"tui.image_previews": {
		get: func(c *config.Config) string {
			if c.ImagePreviews == "" {
				return tui.PreviewsAuto
			}
			return c.ImagePreviews
		},
		set: func(c *config.Config, v string) error {
			if !tui.ValidImagePreviews(v) {
				return fmt.Errorf("invalid value %q for tui.image_previews — want auto, blocks or off", v)
			}
			c.ImagePreviews = v
			return nil
		},
	},
	"notifications": {
		get: func(c *config.Config) string { return c.NotificationMode() },
		set: func(c *config.Config, v string) error {
			mode, ok := config.ParseNotifications(v)
			if !ok {
				return fmt.Errorf("invalid value %q for notifications — want off, bell or desktop", v)
			}
			c.Notifications = mode
			return nil
		},
	},
	"escalation.model": {
		get: func(c *config.Config) string {
			if c.Escalation.Model == "" {
				return escalationModel("") // the built-in default
			}
			return c.Escalation.Model
		},
		set: func(c *config.Config, v string) error { c.Escalation.Model = strings.TrimSpace(v); return nil },
	},
	"escalation.enabled": {
		get: func(c *config.Config) string {
			return strconv.FormatBool(c.Escalation.Enabled == nil || *c.Escalation.Enabled)
		},
		set: func(c *config.Config, v string) error {
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fmt.Errorf("invalid value %q for escalation.enabled — want true or false", v)
			}
			c.Escalation.Enabled = &b
			return nil
		},
	},
}

// validConfigKeys lists configKeys' keys for error messages, in the order
// they're documented (map iteration order is random).
const validConfigKeys = "model, output, endpoint, update.check, theme, tui.image_previews, notifications, escalation.model, escalation.enabled"

func runConfigList(cmd *cobra.Command, args []string) error {
	cfg := loadConfig()
	p := printer(cfg)
	headers := []string{"KEY", "VALUE"}
	rows := [][]string{
		{"model", cfg.Defaults.Model},
		{"output", cfg.Defaults.Output},
		{"endpoint", cfg.BFFURL},
		{"update.check", strconv.FormatBool(cfg.UpdateCheckEnabled())},
		{"theme", configKeys["theme"].get(cfg)},
		{"tui.image_previews", configKeys["tui.image_previews"].get(cfg)},
		{"notifications", cfg.NotificationMode()},
		{"escalation.model", configKeys["escalation.model"].get(cfg)},
		{"escalation.enabled", configKeys["escalation.enabled"].get(cfg)},
	}
	defaultProfile := cfg.DefaultProfile
	if defaultProfile == "" {
		defaultProfile = "(none)"
	}
	rows = append(rows, []string{"default_profile", defaultProfile})
	if names := cfg.ProfileNames(); len(names) > 0 {
		rows = append(rows, []string{"profiles", strings.Join(names, ", ")})
	}
	p.Table(headers, rows)
	return nil
}

func runConfigGet(cmd *cobra.Command, args []string) error {
	key := strings.ToLower(args[0])
	cfg := loadConfig()
	k, ok := configKeys[key]
	if !ok {
		return fmt.Errorf("unknown key %q — valid keys: "+validConfigKeys, key)
	}
	fmt.Println(k.get(cfg))
	return nil
}

func runConfigSet(cmd *cobra.Command, args []string) error {
	var key, value string
	if len(args) == 1 {
		parts := strings.SplitN(args[0], "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("usage: bai config set key=value  or  bai config set key value")
		}
		key, value = strings.ToLower(parts[0]), parts[1]
	} else {
		key, value = strings.ToLower(args[0]), args[1]
	}
	cfg := loadConfig()
	k, ok := configKeys[key]
	if !ok {
		return fmt.Errorf("unknown key %q — valid keys: "+validConfigKeys, key)
	}
	if err := k.set(cfg, value); err != nil {
		return err
	}
	if err := config.Save(cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	printer(cfg).Success(fmt.Sprintf("Set %s = %s", key, value))
	return nil
}

func runConfigUseProfile(cmd *cobra.Command, args []string) error {
	cfg := loadConfig()
	return useProfile(cfg, args[0], printer(cfg))
}

// useProfile validates name against cfg.Profiles and, if valid, sets it as
// the persistent default profile. Split out from runConfigUseProfile so it's
// testable without going through cobra/loadConfig.
func useProfile(cfg *config.Config, name string, p *ui.Printer) error {
	if _, ok := cfg.Profiles[name]; !ok {
		available := cfg.ProfileNames()
		if len(available) == 0 {
			return fmt.Errorf("no profiles are configured — add a `profiles:` block to ~/.bai/config.yaml first")
		}
		return fmt.Errorf("unknown profile %q — available: %s", name, strings.Join(available, ", "))
	}

	cfg.DefaultProfile = name
	if err := config.Save(cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	p.Success(fmt.Sprintf("Default profile set to %q", name))
	return nil
}
