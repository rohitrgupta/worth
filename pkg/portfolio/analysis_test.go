package portfolio

import (
	"math"
	"testing"
	"time"
)

func closes(n int, first, step float64) []Close {
	var out []Close
	for i := 0; i < n; i++ {
		out = append(out, Close{Date: time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), Price: first + step*float64(i)})
	}
	return out
}

func TestAnalysisThresholds(t *testing.T) {
	for _, n := range []int{0, 1, 2, 4, 5, 19, 20, 21, 49, 50} {
		got, err := Analyze(closes(n, 100, 1))
		if err != nil {
			t.Fatal(err)
		}
		if (got.Change != nil) != (n >= 2) || (got.SMA5 != nil) != (n >= 5) || (got.SMA20 != nil) != (n >= 20) || (got.SMA50 != nil) != (n >= 50) || (got.Momentum != nil) != (n >= 21) {
			t.Fatalf("n=%d: %+v", n, got)
		}
		if n < 50 && got.Label != "Insufficient history" {
			t.Fatalf("n=%d: %s", n, got.Label)
		}
	}
}

func TestTrendMetrics(t *testing.T) {
	got, err := Analyze(closes(50, 100, 1))
	if err != nil {
		t.Fatal(err)
	}
	if got.Label != "Uptrend" || math.Abs(*got.SMA5-147) > 1e-9 || math.Abs(*got.SMA20-139.5) > 1e-9 || math.Abs(*got.SMA50-124.5) > 1e-9 || math.Abs(*got.Momentum-(149.0/129-1)*100) > 1e-9 || math.Abs(*got.Change-(149.0/148-1)*100) > 1e-9 {
		t.Fatalf("%+v", got)
	}
	got, err = Analyze(closes(50, 200, -1))
	if err != nil || got.Label != "Downtrend" {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = Analyze(closes(50, 100, 0))
	if err != nil || got.Label != "Mixed / sideways" || *got.Change != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestAnalysisInvalidData(t *testing.T) {
	for _, points := range [][]Close{
		{{Date: "bad", Price: 1}},
		{{Date: "2026-01-01", Price: 0}},
		{{Date: "2026-01-01", Price: math.NaN()}},
		{{Date: "2026-01-02", Price: 1}, {Date: "2026-01-01", Price: 2}},
		{{Date: "2026-01-01", Price: 1}, {Date: "2026-01-01", Price: 2}},
	} {
		if _, err := Analyze(points); err == nil {
			t.Fatalf("accepted %+v", points)
		}
	}
}
