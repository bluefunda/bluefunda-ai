package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/fatih/color"
	"github.com/muesli/termenv"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/bluefunda/bluefunda-ai/internal/app"
	"github.com/bluefunda/bluefunda-ai/internal/config"
	"github.com/bluefunda/bluefunda-ai/internal/tips"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
	"github.com/bluefunda/bluefunda-ai/internal/updatecheck"
)

var (
	cfgGateway string
	cfgBFF     string
	cfgDomain  string
	cfgOutput  string
	cfgProfile string
	rootNew    bool
	// Agentic session flags — shared with the deprecated 'bai code' alias.
	rootModel            string
	rootFast             bool
	rootThink            bool
	rootAuto             bool
	rootAutoApply        bool
	rootMaxTurns         int
	rootMaxContextTokens int
	rootMaxBudgetUSD     float64
	rootDir              string
	rootContinue         bool
	rootResume           string
	rootPrint            bool
	rootNoTools          bool
	rootOutFormat        string
	rootWorktree         bool
	rootNoColor          bool
	rootPlan             bool
	rootAllowedTools     []string
	rootDisallowedTools  []string
	rootTools            []string
	rootInputFormat      string
	rootJSONSchema       string

	// Captured by PersistentPostRunE for Execute's post-run signal
	// recording — PersistentPostRunE sees the actually-invoked (leaf)
	// command, which a bare rootCmd.Execute() error does not expose.
	invokedCmdPath string
	invokedFlags   []string
)

// Version is set at build time via -ldflags.
var Version = "dev"

var rootCmd = &cobra.Command{
	Use:   "bai [prompt]",
	Short: "Your AI pair programmer",
	Long:  "BlueFunda AI — interactive AI with local file and shell access.",
	Example: `  bai                                interactive session with tools
  bai "fix the failing tests"        start with a prompt
  bai --fast                         use Groq fast-responder
  bai --think                        extended thinking mode
  bai --auto "add godoc to exports"  auto-approve all tool calls
  bai -c                             resume most recent session
  bai --remote "add tests for x.go"  a normal session, also saved to the server
  bai teleport <id>                  continue a saved session (or agent run) anywhere
  bai agent run "fix the flaky test" server does it and opens a pull request (needs a repo)
  bai agent run --no-pr "…"          server does it and pushes a branch only
  bai agent list                     your background agent runs
  bai login                          sign in`,
	Args: cobra.ArbitraryArgs,
	RunE: runDefault,
}

func runDefault(cmd *cobra.Command, args []string) error {
	// `bai agnet list`: root takes any words as a prompt, so a mistyped command would go to
	// the model (and to login when signed out). Stop it with a suggestion first.
	if err := mistypedCommand(cmd, args); err != nil {
		return err
	}
	cfg := loadConfig()
	// BAI_TOKEN_COMMAND signs a headless run in without `bai login`
	// (bai-runner); bffConn uses it.
	if cfg.Auth.AccessToken == "" && app.Getenv("TOKEN_COMMAND") == "" {
		if rootPrint {
			// Headless: fail so the caller sees it, not exit 0 having done nothing.
			return fmt.Errorf("not signed in — run `%s login` or set %sTOKEN_COMMAND",
				app.Current().Name, app.Current().EnvPrefix)
		}
		fmt.Println("Not signed in. Run `bai login` to get started.")
		fmt.Println()
		fmt.Println("  bai login     sign in with your BlueFunda account")
		fmt.Println("  bai doctor    check configuration and connectivity")
		return nil
	}
	if rootRemotePR {
		return errRemotePR
	}
	codeRemote = rootRemote
	// Sync root flags → shared code vars so the agentic loop can read them.
	codeModel = rootModel
	codeAuto = rootAuto
	codeAutoApply = rootAutoApply
	if rootMaxTurns > 0 {
		codeMaxTurns = rootMaxTurns
	}
	codeMaxTurnsSet = cmd.Flags().Changed("max-turns")
	if rootMaxContextTokens > 0 {
		codeMaxContextTokens = rootMaxContextTokens
	}
	if rootMaxBudgetUSD > 0 {
		codeMaxBudgetUSD = rootMaxBudgetUSD
	}
	if rootDir != "" {
		codeDir = rootDir
	}
	codeContinue = rootContinue
	codeResume = rootResume
	codePrint = rootPrint
	codeOutputFormat = rootOutFormat
	if rootFast {
		codeModel = "fast"
	}
	if rootThink {
		codeModel = "think"
	}
	if rootNoTools {
		codeNoTools = true
	}
	codeWorktree = rootWorktree
	codePlanMode = rootPlan
	codeAllowedTools = rootAllowedTools
	codeDisallowedTools = rootDisallowedTools
	codeTools = rootTools
	codeInputFormat = rootInputFormat
	codeJSONSchema = rootJSONSchema
	return runAgenticSession(args)
}

func init() {
	// Infrastructure flags — hidden from help but still functional for power users and scripts.
	rootCmd.PersistentFlags().StringVar(&cfgGateway, "gateway", "", "Gateway base URL (overrides config)")
	rootCmd.PersistentFlags().StringVar(&cfgBFF, "bff", "", "gRPC endpoint host:port (overrides config)")
	rootCmd.PersistentFlags().StringVar(&cfgDomain, "domain", "", "Auth domain (overrides config)")
	_ = rootCmd.PersistentFlags().MarkHidden("gateway")
	_ = rootCmd.PersistentFlags().MarkHidden("bff")
	_ = rootCmd.PersistentFlags().MarkHidden("domain")

	rootCmd.PersistentFlags().StringVarP(&cfgOutput, "output", "o", "", "Output format: table, json, quiet")
	rootCmd.PersistentFlags().StringVar(&cfgProfile, "profile", "", "Activate a named backend profile for this session (see: bai config use-profile)")
	rootCmd.Flags().BoolVar(&rootNew, "new", false, "Force a new session")
	rootCmd.Flags().BoolP("version", "v", false, "Print version and exit")

	// Agentic session flags (also registered on the deprecated 'bai code' alias).
	rootCmd.Flags().StringVarP(&rootModel, "model", "m", "", "Model alias: auto, fast, think, opus, openai, anthropic, ...")
	rootCmd.Flags().BoolVar(&rootFast, "fast", false, "Use Groq fast-responder (~300ms)")
	rootCmd.Flags().BoolVar(&rootThink, "think", false, "Enable extended thinking")
	rootCmd.Flags().BoolVar(&rootAuto, "auto", false, "Auto-approve all tool calls")
	rootCmd.Flags().BoolVar(&rootAutoApply, "auto-apply", false, "Same as --auto")
	rootCmd.Flags().IntVar(&rootMaxTurns, "max-turns", defaultMaxTurnsFlag, "Max agentic loop iterations")
	rootCmd.Flags().IntVar(&rootMaxContextTokens, "max-context-tokens", 0, "Max context tokens before auto-compaction (default 100000; env BAI_MAX_CONTEXT_TOKENS)")
	rootCmd.Flags().Float64Var(&rootMaxBudgetUSD, "max-budget-usd", 0, "Stop session when estimated cost exceeds this USD amount (0 = no limit; env BAI_MAX_BUDGET_USD)")
	rootCmd.Flags().StringVar(&rootDir, "dir", ".", "Working directory for file operations")
	registerAddDirFlag(rootCmd.Flags(), &codeAddDirs)
	rootCmd.Flags().BoolVarP(&rootContinue, "continue", "c", false, "Resume most recent session")
	rootCmd.Flags().StringVar(&rootResume, "resume", "", "Resume a specific session ID")
	rootCmd.Flags().BoolVarP(&rootPrint, "print", "p", false, "Headless mode: print output to stdout")
	rootCmd.Flags().StringVar(&rootOutFormat, "output-format", "text", "Output format for --print: text, json, stream-json")
	rootCmd.Flags().BoolVar(&rootNoTools, "no-tools", false, "Disable local tools (pure chat mode)")
	rootCmd.Flags().BoolVarP(&rootWorktree, "worktree", "w", false, "Run agent in an isolated git worktree; prompt to apply/discard on exit")
	rootCmd.Flags().BoolVar(&rootPlan, "plan", false, "Start in plan mode: restrict to read-only tools until /plan allows changes")
	registerPermissionFlags(rootCmd.Flags(), &rootAllowedTools, &rootDisallowedTools)
	registerToolsFlag(rootCmd.Flags(), &rootTools)
	registerHeadlessFlags(rootCmd.Flags(), &rootInputFormat, &rootJSONSchema)
	registerImageFlag(rootCmd.Flags(), &codeImages)
	rootCmd.PersistentFlags().BoolVar(&rootNoColor, "no-color", false, "Disable colored output")
	_ = rootCmd.PersistentFlags().MarkHidden("no-color")
	rootCmd.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if v, _ := cmd.Flags().GetBool("version"); v {
			fmt.Println("bai version " + Version)
			os.Exit(0)
		}
		applyGlobalFlags()
		return nil
	}
	rootCmd.PersistentPostRunE = func(cmd *cobra.Command, args []string) error {
		invokedCmdPath = cmd.CommandPath()
		cmd.Flags().Visit(func(f *pflag.Flag) { invokedFlags = append(invokedFlags, f.Name) })

		cfg := loadConfig()
		quiet := outputFormat(cfg) == ui.FormatQuiet
		tips.MaybeShowTip(quiet)

		// Skip when this invocation launched the interactive TUI (#287) — the
		// footer badge (internal/ui/tui's renderFooter) already covers that
		// case; a second, redundant stderr line right as the alt-screen
		// closes would be noise, not help.
		launchedTUI := invokedCmdPath == "bai" && !rootPrint && isTerminal()
		if !launchedTUI {
			updatecheck.MaybeNotify(Version, quiet, cfg.UpdateCheckEnabled())
		}
		return nil
	}

	rootCmd.AddCommand(
		// Visible commands
		loginCmd,
		logoutCmd,
		initCmd,
		pluginsCmd,
		codeCmd,
		abapCmd,
		requestsCmd,
		configCmd,
		doctorCmd,
		memoryCmd,
		scheduleCmd,
		agentCmd,
		githubCmd,
		daemonCmd,
		mcpCmd,
		tipsCmd,
		updateCmd,
		versionCmd,
		completionCmd,
		// Hidden commands
		sessionsCmd,
		// Hidden backward-compat commands
		chatCmd,
		healthCmd,
		modelCmd,
		userCmd,
		billingCmd,
		rateLimitCmd,
	)
}

// applyGlobalFlags applies the persistent flags every product root shares.
func applyGlobalFlags() {
	config.SetProfileOverride(cfgProfile)
	// NO_COLOR, TERM=dumb, and non-terminal stdout are already respected
	// automatically by fatih/color and lipgloss's own detection. --no-color
	// forces it off explicitly, e.g. for a color-capable terminal in CI.
	if rootNoColor {
		color.NoColor = true
		lipgloss.SetColorProfile(termenv.Ascii)
	}
}

// Execute runs the root command, then records this invocation's signal for
// the Contextual Tip Engine. Recording happens here rather than in
// PersistentPostRunE because only Execute's return value reflects whether
// the invoked command actually failed.
func Execute() error {
	start := time.Now()
	err := rootCmd.Execute()
	exitCode := 0
	if err != nil {
		exitCode = 1
	}
	cmdPath := invokedCmdPath
	if cmdPath == "" {
		cmdPath = rootCmd.Name()
	}
	_ = tips.Record(tips.Invocation{
		Command:        cmdPath,
		Flags:          invokedFlags,
		ExitCode:       exitCode,
		DurationBucket: tips.DurationBucket(time.Since(start)),
	})

	return err
}

// loadConfig loads the config and applies any flag overrides.
func loadConfig() *config.Config {
	cfg, err := config.Load()
	if err != nil {
		ui.Error("Failed to load config: " + err.Error())
		return &config.Config{}
	}
	if cfgGateway != "" {
		cfg.GatewayURL = cfgGateway
	}
	if cfgBFF != "" {
		cfg.BFFURL = cfgBFF
	}
	if cfgDomain != "" {
		cfg.Domain = cfgDomain
	}
	return cfg
}

// outputFormat returns the effective output format from flags or config.
func outputFormat(cfg *config.Config) ui.OutputFormat {
	if cfgOutput != "" {
		switch cfgOutput {
		case "json":
			return ui.FormatJSON
		case "quiet":
			return ui.FormatQuiet
		default:
			return ui.FormatTable
		}
	}
	switch cfg.Defaults.Output {
	case "json":
		return ui.FormatJSON
	case "quiet":
		return ui.FormatQuiet
	default:
		return ui.FormatTable
	}
}
