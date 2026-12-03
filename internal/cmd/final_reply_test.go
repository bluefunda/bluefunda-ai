package cmd

import "testing"

func TestNeedsFinalReply(t *testing.T) {
	cases := []struct {
		name      string
		calls     int
		text      string
		iteration int
		asked     bool
		want      bool
	}{
		{"empty after tools", 0, "  \n", 3, false, true},
		{"already asked", 0, "", 3, true, false},
		{"has a reply", 0, "Updated README.", 3, false, false},
		{"still calling tools", 2, "", 3, false, false},
		{"first turn", 0, "", 0, false, false},
	}
	for _, c := range cases {
		if got := needsFinalReply(c.calls, c.text, c.iteration, c.asked); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
