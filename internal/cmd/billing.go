package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/bluefunda/bluefunda-ai/api/proto/bff"
	caigrpc "github.com/bluefunda/bluefunda-ai/internal/grpc"
	"github.com/bluefunda/bluefunda-ai/internal/ui"
)

var billingCmd = &cobra.Command{
	Use:    "billing",
	Short:  "Billing and subscription operations",
	Hidden: true,
}

// --- billing subscription ---

var billingSubCmd = &cobra.Command{
	Use:   "subscription",
	Short: "Show current subscription details",
	RunE:  runBillingSubscription,
}

func runBillingSubscription(cmd *cobra.Command, args []string) error {
	conn, cfg, err := bffConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()

	// The effective plan and its source; an older server has no
	// GetSubscription, so fall back to the plan the rate limit reports.
	sub, err := conn.Client.GetSubscription(ctx, &pb.GetSubscriptionRequest{})
	if err != nil && status.Code(err) != codes.Unimplemented {
		return fmt.Errorf("get subscription: %w", err)
	}
	limits, err := conn.Client.QueryRateLimit(ctx, &pb.QueryRateLimitRequest{})
	if err != nil {
		if sub == nil {
			return fmt.Errorf("get subscription: %w", err)
		}
		limits = nil // the plan alone is still worth showing
	}

	v := newSubscriptionView(sub, limits)
	p := printer(cfg)
	if p.Format == ui.FormatJSON {
		p.JSON(v)
		return nil
	}
	p.Table([]string{"FIELD", "VALUE"}, v.rows())
	return nil
}

// storeSubscription is one store subscription the user holds themselves.
type storeSubscription struct {
	Store  string `json:"store"`
	Plan   string `json:"plan,omitempty"`
	Status string `json:"status,omitempty"`
}

// subscriptionView is what `bai billing subscription` shows: the effective
// plan, where it comes from, the user's own store subscriptions, and the
// current limits.
type subscriptionView struct {
	Plan               string              `json:"plan"`
	PlanLabel          string              `json:"plan_label"`
	Source             string              `json:"source,omitempty"`
	FromOrganization   bool                `json:"from_organization"`
	IsPro              bool                `json:"is_pro"`
	StoreSubscriptions []storeSubscription `json:"store_subscriptions"`
	HourlyLimit        int64               `json:"hourly_limit,omitempty"` // per 5 hours, usage units
	WeeklyLimit        int64               `json:"weekly_limit,omitempty"`
	HourlyUsed         int64               `json:"hourly_used,omitempty"`
	WeeklyUsed         int64               `json:"weekly_used,omitempty"`
}

func newSubscriptionView(sub *pb.GetSubscriptionResponse, limits *pb.QueryRateLimitResponse) subscriptionView {
	stats := limits.GetUserStats()
	v := subscriptionView{
		Plan:               sub.GetPlan(),
		Source:             sub.GetSource(),
		IsPro:              sub.GetIsPro(),
		StoreSubscriptions: []storeSubscription{},
		HourlyLimit:        stats.GetHourlyTokensLimit(),
		WeeklyLimit:        stats.GetWeeklyTokensLimit(),
		HourlyUsed:         stats.GetHourlyTokensUsed(),
		WeeklyUsed:         stats.GetWeeklyTokensUsed(),
	}
	if sub == nil { // older server: only the rate limit's plan is known
		v.Plan = stats.GetPlanType()
		v.IsPro = v.Plan != "" && !strings.EqualFold(v.Plan, "free")
	}
	v.PlanLabel = ui.PlanLabel(v.Plan)
	v.FromOrganization = ui.PlanFromOrganization(v.Plan, v.Source)
	for _, s := range []struct {
		store string
		sub   *pb.StoreSubscription
	}{{"stripe", sub.GetStripe()}, {"apple", sub.GetApple()}, {"google", sub.GetGoogle()}} {
		if s.sub.GetActive() {
			v.StoreSubscriptions = append(v.StoreSubscriptions, storeSubscription{Store: s.store, Plan: s.sub.GetPlan(), Status: s.sub.GetStatus()})
		}
	}
	return v
}

var storeNames = map[string]string{"stripe": "Stripe", "apple": "App Store", "google": "Google Play"}

func (v subscriptionView) rows() [][]string {
	rows := [][]string{{"Plan", v.PlanLabel}}
	if src := ui.PlanSourceLabel(v.Source); src != "" {
		rows = append(rows, []string{"Source", src})
	} else if v.FromOrganization {
		rows = append(rows, []string{"Source", ui.PlanSourceLabel("org")})
	}
	for _, s := range v.StoreSubscriptions {
		val := ui.PlanLabel(s.Plan)
		if s.Plan == "" {
			val = "active"
		}
		if s.Status != "" {
			val += " (" + s.Status + ")"
		}
		rows = append(rows, []string{storeNames[s.Store] + " subscription", val})
	}
	if v.HourlyLimit > 0 {
		rows = append(rows, []string{"5-hour limit", fmt.Sprintf("%s (used %s)", ui.Units(v.HourlyLimit), ui.Units(v.HourlyUsed))})
	}
	if v.WeeklyLimit > 0 {
		rows = append(rows, []string{"Weekly limit", fmt.Sprintf("%s (used %s)", ui.Units(v.WeeklyLimit), ui.Units(v.WeeklyUsed))})
	}
	return rows
}

// --- billing plans ---

var billingPlansCmd = &cobra.Command{
	Use:   "plans",
	Short: "List available subscription plans",
	RunE:  runBillingPlans,
}

func runBillingPlans(cmd *cobra.Command, args []string) error {
	conn, cfg, err := bffConn()
	if err != nil {
		return err
	}
	defer conn.Close()

	ctx, cancel := caigrpc.ContextWithTimeout()
	defer cancel()

	resp, err := conn.Client.GetStripePlans(ctx, &pb.GetStripePlansRequest{})
	if err != nil {
		return fmt.Errorf("get plans: %w", err)
	}

	if resp.GetError() != "" {
		return fmt.Errorf("plans: %s", resp.GetError())
	}

	p := printer(cfg)
	if p.Format == ui.FormatJSON {
		p.ProtoJSON(resp)
		return nil
	}

	headers := []string{"NAME", "PRICE", "PERIOD", "FEATURES"}
	rows := make([][]string, 0, len(resp.GetPlans()))
	for _, plan := range resp.GetPlans() {
		price := fmt.Sprintf("$%.2f", float64(plan.GetPriceCents())/100)
		rows = append(rows, []string{
			plan.GetName(),
			price,
			plan.GetBillingPeriod(),
			truncate(strings.Join(plan.GetFeatures(), ", "), 50),
		})
	}
	p.Table(headers, rows)
	return nil
}

func init() {
	billingCmd.AddCommand(billingSubCmd, billingPlansCmd)
}
