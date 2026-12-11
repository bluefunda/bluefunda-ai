package ui

import (
	"fmt"
	"strings"
)

// PlanLabel is how a plan name from the server is shown: "org" → "Org",
// "pro" → "Pro", and any other name capitalized ("enterprise" → "Enterprise").
// An empty name is the free plan. An unknown name is never shown as "Free".
func PlanLabel(plan string) string {
	p := strings.ToLower(strings.TrimSpace(plan))
	switch p {
	case "", "free":
		return "Free"
	case "org":
		return "Org"
	}
	return strings.ToUpper(p[:1]) + p[1:]
}

// PlanFromOrganization reports whether the plan is provided by the user's
// organization rather than bought: source "org", or plan "org".
func PlanFromOrganization(plan, source string) bool {
	return strings.EqualFold(source, "org") || strings.EqualFold(plan, "org")
}

// PlanSourceLabel describes where a plan comes from, or "" when unknown.
func PlanSourceLabel(source string) string {
	switch strings.ToLower(source) {
	case "org":
		return "Provided by your organization"
	case "stripe":
		return "Stripe subscription"
	case "apple":
		return "App Store subscription"
	case "google":
		return "Google Play subscription"
	}
	return ""
}

// Units formats a usage amount compactly: 15000000 → "15M", 1875000 →
// "1.9M", 64000 → "64K".
func Units(n int64) string {
	trim := func(f float64, suffix string) string {
		s := fmt.Sprintf("%.1f", f)
		return strings.TrimSuffix(s, ".0") + suffix
	}
	switch {
	case n >= 1_000_000_000:
		return trim(float64(n)/1e9, "B")
	case n >= 1_000_000:
		return trim(float64(n)/1e6, "M")
	case n >= 1_000:
		return trim(float64(n)/1e3, "K")
	}
	return fmt.Sprintf("%d", n)
}

// LimitReachedMessage is the message for a used-up window ("5-hour" or
// "weekly"). Organization plans name the organization's limit and offer no
// upgrade; resetIn is a human duration such as "2h 14m", or "".
func LimitReachedMessage(plan, source, window, resetIn string) string {
	msg := "You've reached your " + window + " usage limit."
	if PlanFromOrganization(plan, source) {
		msg = "You've reached your organization's " + window + " limit."
	}
	if resetIn != "" {
		msg += " It resets in " + resetIn + "."
	}
	return msg
}
