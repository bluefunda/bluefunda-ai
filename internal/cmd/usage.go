package cmd

import (
	"time"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	"github.com/bluefunda/bluefunda-ai/internal/ui/tui"
)

// usageInfo turns a QueryRateLimit response into what /usage shows.
func usageInfo(resp *pb.QueryRateLimitResponse, now time.Time) *tui.UsageInfo {
	info := &tui.UsageInfo{}
	if s := resp.GetUserStats(); s != nil {
		info.PlanType = s.GetPlanType()
		info.RPMUsed = s.GetRpmUsed()
		info.RPMLimit = s.GetRpmLimit()
		info.RPMPercent = s.GetRpmPercentage()
		info.DailyPercent = s.GetDailyPercentage()
		info.MonthlyPercent = s.GetMonthlyPercentage()
		info.HourlyLimit = s.GetHourlyTokensLimit()
		info.WeeklyLimit = s.GetWeeklyTokensLimit()
		info.HourlyUsed = s.GetHourlyTokensUsed()
		info.WeeklyUsed = s.GetWeeklyTokensUsed()
	}
	if u := resp.GetTokenUsage(); u != nil {
		info.InputTokens = int64(u.GetInputTokens())
		info.OutputTokens = int64(u.GetOutputTokens())
		info.TotalTokens = int64(u.GetTotalTokens())
	}
	if resetAt := resp.GetResetAt(); resetAt > 0 {
		if secs := int(time.Unix(resetAt, 0).Sub(now).Seconds()); secs > 0 {
			info.RetryAfter = secs
		}
	}
	return info
}
