package ui

import "testing"

func TestPlanLabel(t *testing.T) {
	for plan, want := range map[string]string{
		"": "Free", "free": "Free", "pro": "Pro", "org": "Org", "ORG": "Org",
		"enterprise": "Enterprise", "premium": "Premium", " team ": "Team",
	} {
		if got := PlanLabel(plan); got != want {
			t.Errorf("PlanLabel(%q) = %q, want %q", plan, got, want)
		}
	}
}

func TestPlanFromOrganization(t *testing.T) {
	cases := []struct {
		plan, source string
		want         bool
	}{
		{"org", "org", true},
		{"org", "", true},
		{"enterprise", "org", true},
		{"pro", "stripe", false},
		{"free", "", false},
	}
	for _, c := range cases {
		if got := PlanFromOrganization(c.plan, c.source); got != c.want {
			t.Errorf("PlanFromOrganization(%q, %q) = %v", c.plan, c.source, got)
		}
	}
}

func TestPlanSourceLabel(t *testing.T) {
	if got := PlanSourceLabel("org"); got != "Provided by your organization" {
		t.Errorf("org: %q", got)
	}
	if got := PlanSourceLabel("apple"); got != "App Store subscription" {
		t.Errorf("apple: %q", got)
	}
	if got := PlanSourceLabel(""); got != "" {
		t.Errorf("empty: %q", got)
	}
}

func TestUnits(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0", 999: "999", 64_000: "64K", 1_000_000: "1M", 1_875_000: "1.9M",
		15_000_000: "15M", 68_000_000: "68M", 2_500_000_000: "2.5B",
	} {
		if got := Units(n); got != want {
			t.Errorf("Units(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestLimitReachedMessage(t *testing.T) {
	org := LimitReachedMessage("org", "org", "weekly", "2d 3h")
	if org != "You've reached your organization's weekly limit. It resets in 2d 3h." {
		t.Errorf("org: %q", org)
	}
	pro := LimitReachedMessage("pro", "stripe", "5-hour", "")
	if pro != "You've reached your 5-hour usage limit." {
		t.Errorf("pro: %q", pro)
	}
}
