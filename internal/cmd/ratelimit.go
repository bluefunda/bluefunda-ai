package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
)

func usageBarASCII(pct float64, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int(pct / 100 * float64(width))
	bar := ""
	for i := 0; i < width; i++ {
		if i < filled {
			bar += "#"
		} else {
			bar += "-"
		}
	}
	return bar
}

var rateLimitCmd = &cobra.Command{
	Use:     "rate-limit",
	Aliases: []string{"rl"},
	Short:   "Query current rate limit and token usage",
	RunE:    runRateLimit,
}

func runRateLimit(cmd *cobra.Command, args []string) error {
	conn, cfg, err := bffConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()

	resp, err := conn.Client.QueryRateLimit(ctx, &pb.QueryRateLimitRequest{})
	if err != nil {
		return fmt.Errorf("query rate limit: %w", err)
	}

	if resp.GetError() != "" {
		return fmt.Errorf("rate limit: %s", resp.GetError())
	}

	p := printer(cfg)
	if p.Format == ui.FormatJSON {
		p.ProtoJSON(resp)
		return nil
	}

	headers := []string{"FIELD", "VALUE"}
	rows := [][]string{
		{"Allowed", fmt.Sprintf("%t", resp.GetAllowed())},
		{"Remaining", fmt.Sprintf("%d", resp.GetRemaining())},
	}
	// While blocked, the reset time is the used-up window's (usually the 5-hour one).
	if !resp.GetAllowed() {
		if r := resetLabel(resp.GetResetAt(), time.Now()); r != "" {
			rows = append(rows, []string{"Resets", r})
		}
	}

	if stats := resp.GetUserStats(); stats != nil {
		rows = append(rows, []string{"Plan", ui.PlanLabel(stats.GetPlanType())})

		addUsageRow := func(label string, pct float64, used, limit int64) {
			bar := usageBarASCII(pct, 10)
			alert := ""
			switch {
			case pct >= 100:
				pct = 100
				alert = " ✗"
			case pct >= 95:
				alert = " ⚠ 95%"
			case pct >= 90:
				alert = " ⚠ 90%"
			case pct >= 75:
				alert = " ⚠ 75%"
			case pct >= 50:
				alert = " ◆ 50%"
			}
			amount := ""
			if limit > 0 {
				amount = fmt.Sprintf(" %s / %s", ui.Units(used), ui.Units(limit))
			}
			rows = append(rows, []string{label, fmt.Sprintf("[%s] %.1f%%%s%s", bar, pct, amount, alert)})
		}

		rpmPct := stats.GetRpmPercentage()
		rpmBar := usageBarASCII(rpmPct, 10)
		rows = append(rows, []string{"RPM", fmt.Sprintf("%d/%d [%s] %.1f%%", stats.GetRpmUsed(), stats.GetRpmLimit(), rpmBar, rpmPct)})
		// The proto still names the 5-hour window "daily" and the weekly one "monthly".
		addUsageRow("5-hour", stats.GetDailyPercentage(), stats.GetHourlyTokensUsed(), stats.GetHourlyTokensLimit())
		addUsageRow("Weekly", stats.GetMonthlyPercentage(), stats.GetWeeklyTokensUsed(), stats.GetWeeklyTokensLimit())
	}

	if usage := resp.GetTokenUsage(); usage != nil {
		rows = append(rows,
			[]string{"Input Tokens", fmt.Sprintf("%d", usage.GetInputTokens())},
			[]string{"Output Tokens", fmt.Sprintf("%d", usage.GetOutputTokens())},
			[]string{"Total Tokens", fmt.Sprintf("%d", usage.GetTotalTokens())},
		)
	}

	p.Table(headers, rows)
	return nil
}

// resetLabel shows a Unix reset time as "in 2h 14m (at 15:40)", or "" when it
// is unknown or already past.
func resetLabel(resetAt int64, now time.Time) string {
	if resetAt <= 0 {
		return ""
	}
	at := time.Unix(resetAt, 0)
	d := at.Sub(now).Round(time.Minute)
	if d <= 0 {
		return ""
	}
	h, m := int(d.Hours()), int(d.Minutes())%60
	in := fmt.Sprintf("%dm", m)
	if h > 0 {
		in = fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("in %s (at %s)", in, at.Local().Format("15:04"))
}
