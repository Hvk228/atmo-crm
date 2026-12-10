package templates

import "testing"

func TestFinanceChartWidth(t *testing.T) {
	cases := []struct {
		name       string
		value, max int64
		want       int
	}{
		{name: "maximum", value: 100, max: 100, want: 100},
		{name: "half", value: 50, max: 100, want: 50},
		{name: "small visible value", value: 1, max: 1000, want: 4},
		{name: "zero", value: 0, max: 100, want: 0},
		{name: "negative", value: -10, max: 100, want: 0},
		{name: "empty scale", value: 10, max: 0, want: 0},
		{name: "large values", value: 9_000_000_000_000_000_000, max: 9_000_000_000_000_000_000, want: 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := financeChartWidth(tc.value, tc.max); got != tc.want {
				t.Fatalf("financeChartWidth(%d, %d) = %d, want %d", tc.value, tc.max, got, tc.want)
			}
		})
	}
}
