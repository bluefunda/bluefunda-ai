package cmd

import "testing"

func TestFormatUSD(t *testing.T) {
	cases := map[float64]string{
		0:      "$0.00",
		0.0001: "$0.0001",
		0.005:  "$0.0050",
		0.01:   "$0.01",
		2.5:    "$2.50",
	}
	for in, want := range cases {
		if got := formatUSD(in); got != want {
			t.Errorf("formatUSD(%v) = %q, want %q", in, got, want)
		}
	}
}
