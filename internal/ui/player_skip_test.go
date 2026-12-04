package ui

import "testing"

func TestAddSeg(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	cases := []struct {
		kind string
		a, b *float64
		want int
	}{
		{"recap", f(0), f(0), 0},        // "no recap" placeholder
		{"recap", f(0), f(64), 1},       // normal recap from the start
		{"recap", f(10), nil, 0},        // no end: would skip the episode
		{"credits", f(0), f(16), 0},     // opening credits, not the end credits
		{"credits", f(2900), nil, 1},    // end credits run to the end
		{"intro", f(30), f(600), 0},     // implausibly long
	}
	for i, c := range cases {
		if got := len(addSeg(nil, c.kind, c.a, c.b, 3000)); got != c.want {
			t.Errorf("case %d (%s): got %d want %d", i, c.kind, got, c.want)
		}
	}
}
