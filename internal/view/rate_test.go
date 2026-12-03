package view_test

import (
	"testing"

	"github.com/henry40408/pingward/internal/models"
	"github.com/henry40408/pingward/internal/view"
)

func TestSuccessRate(t *testing.T) {
	for _, tc := range []struct {
		succeeded, finished int64
		want                view.Rate
	}{
		{0, 0, view.Rate{Percent: "—"}},
		{1, 1, view.Rate{Percent: "100%", Fraction: "1/1", Runs: "1 of 1 run", Failed: "0 failed"}},
		{0, 1, view.Rate{Percent: "0.0%", Fraction: "0/1", Runs: "0 of 1 run", Failed: "1 failed"}},
		{1, 2, view.Rate{Percent: "50.0%", Fraction: "1/2", Runs: "1 of 2 runs", Failed: "1 failed"}},
		{32, 34, view.Rate{Percent: "94.1%", Fraction: "32/34", Runs: "32 of 34 runs", Failed: "2 failed"}},
		{2, 3, view.Rate{Percent: "66.6%", Fraction: "2/3", Runs: "2 of 3 runs", Failed: "1 failed"}},
		{998, 999, view.Rate{Percent: "99.8%", Fraction: "998/999", Runs: "998 of 999 runs", Failed: "1 failed"}},
		{999, 1000, view.Rate{Percent: "99.9%", Fraction: "999/1,000", Runs: "999 of the last 1,000 runs", Failed: "1 failed"}},
		{1000, 1000, view.Rate{Percent: "100%", Fraction: "1,000/1,000", Runs: "1,000 of the last 1,000 runs", Failed: "0 failed"}},
		{1999, 2000, view.Rate{Percent: "99.9%", Fraction: "1,999/2,000", Runs: "1,999 of the last 2,000 runs", Failed: "1 failed"}},
	} {
		got := view.SuccessRate(models.RunTally{Succeeded: tc.succeeded, Finished: tc.finished})
		if got != tc.want {
			t.Errorf("%d of %d: want %+v, got %+v", tc.succeeded, tc.finished, tc.want, got)
		}
	}
}

func TestFmtCount(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 1005: "1,005", 1_000_000: "1,000,000"} {
		if got := view.FmtCount(n); got != want {
			t.Errorf("%d: want %q, got %q", n, want, got)
		}
	}
}
