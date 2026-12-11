package cmd

import (
	"strings"
	"testing"
	"time"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
)

func orgLimits() *pb.QueryRateLimitResponse {
	return &pb.QueryRateLimitResponse{UserStats: &pb.UserLimitStats{
		PlanType: "org", HourlyTokensLimit: 15_000_000, WeeklyTokensLimit: 68_000_000,
		HourlyTokensUsed: 1_875_000, WeeklyTokensUsed: 27_200_000,
	}}
}

func rowsText(rows [][]string) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(strings.Join(r, ": ") + "\n")
	}
	return b.String()
}

func TestSubscriptionView_OrgMemberWithoutStoreSubscription(t *testing.T) {
	v := newSubscriptionView(&pb.GetSubscriptionResponse{Plan: "org", Source: "org", IsPro: true,
		Stripe: &pb.StoreSubscription{}, Apple: &pb.StoreSubscription{}, Google: &pb.StoreSubscription{}}, orgLimits())
	if v.PlanLabel != "Org" || !v.FromOrganization || v.HourlyLimit != 15_000_000 || v.WeeklyLimit != 68_000_000 {
		t.Errorf("view: %+v", v)
	}
	if len(v.StoreSubscriptions) != 0 {
		t.Errorf("no store subscription expected: %+v", v.StoreSubscriptions)
	}
	out := rowsText(v.rows())
	for _, want := range []string{"Plan: Org", "Source: Provided by your organization", "5-hour limit: 15M (used 1.9M)", "Weekly limit: 68M (used 27.2M)"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "upgrade") || strings.Contains(out, "Stripe") {
		t.Errorf("no upgrade or store rows for an org member without a store subscription:\n%s", out)
	}
}

func TestSubscriptionView_OrgMemberWhoAlsoPaysKeepsTheStoreRow(t *testing.T) {
	v := newSubscriptionView(&pb.GetSubscriptionResponse{Plan: "org", Source: "org", IsPro: true,
		Stripe: &pb.StoreSubscription{Active: true, Plan: "pro"}}, orgLimits())
	out := rowsText(v.rows())
	if !strings.Contains(out, "Plan: Org") || !strings.Contains(out, "Stripe subscription: Pro") {
		t.Errorf("want the Org plan and the Stripe subscription:\n%s", out)
	}
}

func TestSubscriptionView_OlderServerFallsBackToTheRateLimitPlan(t *testing.T) {
	// GetSubscription unimplemented: sub is nil.
	v := newSubscriptionView(nil, &pb.QueryRateLimitResponse{UserStats: &pb.UserLimitStats{PlanType: "pro"}})
	if v.Plan != "pro" || v.PlanLabel != "Pro" || !v.IsPro || v.Source != "" || v.FromOrganization {
		t.Errorf("view: %+v", v)
	}
	if out := rowsText(v.rows()); strings.Contains(out, "limit") {
		t.Errorf("no limit rows without limits:\n%s", out)
	}
}

func TestSubscriptionView_UnknownPlanIsNotFree(t *testing.T) {
	v := newSubscriptionView(&pb.GetSubscriptionResponse{Plan: "enterprise", Source: "org"}, nil)
	if v.PlanLabel != "Enterprise" || !v.FromOrganization {
		t.Errorf("view: %+v", v)
	}
}

func TestUsageInfoCarriesLimits(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	info := usageInfo(&pb.QueryRateLimitResponse{ResetAt: now.Add(time.Hour).Unix(), UserStats: orgLimits().GetUserStats()}, now)
	if info.PlanType != "org" || info.HourlyLimit != 15_000_000 || info.WeeklyLimit != 68_000_000 ||
		info.HourlyUsed != 1_875_000 || info.WeeklyUsed != 27_200_000 || info.RetryAfter != 3600 {
		t.Errorf("info: %+v", info)
	}
}
