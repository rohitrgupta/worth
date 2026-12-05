package portfolio

import (
	"fmt"
	"math"
	"time"
)

type Close struct {
	Date  string
	Price float64
}

type Trend struct {
	Latest   Close
	Change   *float64
	Momentum *float64
	SMA5     *float64
	SMA20    *float64
	SMA50    *float64
	Label    string
}

// Analyze accepts unique dated closes in ascending order, without filling gaps.
func Analyze(points []Close) (Trend, error) {
	out := Trend{Label: "Insufficient history"}
	if len(points) == 0 {
		return out, nil
	}
	for i, p := range points {
		if _, err := time.Parse(time.DateOnly, p.Date); err != nil {
			return out, fmt.Errorf("invalid analysis date %q", p.Date)
		}
		if !finite(p.Price) || p.Price <= 0 {
			return out, fmt.Errorf("invalid closing price on %s", p.Date)
		}
		if i > 0 && p.Date <= points[i-1].Date {
			return out, fmt.Errorf("analysis dates must be unique and ascending")
		}
	}
	n := len(points)
	out.Latest = points[n-1]
	change := func(period int) *float64 {
		if n <= period {
			return nil
		}
		v := (out.Latest.Price/points[n-1-period].Price - 1) * 100
		return &v
	}
	average := func(period int) *float64 {
		if n < period {
			return nil
		}
		var v float64
		for _, p := range points[n-period:] {
			v += p.Price / float64(period)
		}
		return &v
	}
	out.Change = change(1)
	out.Momentum = change(20)
	out.SMA5 = average(5)
	out.SMA20 = average(20)
	out.SMA50 = average(50)
	if out.SMA50 != nil && out.Momentum != nil {
		switch {
		case out.Latest.Price > *out.SMA5 && *out.SMA5 > *out.SMA20 && *out.SMA20 > *out.SMA50 && *out.Momentum > 0:
			out.Label = "Uptrend"
		case out.Latest.Price < *out.SMA5 && *out.SMA5 < *out.SMA20 && *out.SMA20 < *out.SMA50 && *out.Momentum < 0:
			out.Label = "Downtrend"
		default:
			out.Label = "Mixed / sideways"
		}
	}
	for _, v := range []*float64{out.Change, out.Momentum, out.SMA5, out.SMA20, out.SMA50} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0)) {
			return out, fmt.Errorf("analysis exceeds numeric range")
		}
	}
	return out, nil
}
