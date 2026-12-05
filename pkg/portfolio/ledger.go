package portfolio

import (
	"fmt"
	"math"
	"sort"
)

type Sale struct {
	ID        int64
	HoldingID int64
	Date      string
	Units     float64
	Price     float64
}

func (s Sale) Validate() error {
	if err := (Purchase{HoldingID: s.HoldingID, Date: s.Date, Units: s.Units, Price: s.Price}).Validate(); err != nil {
		return fmt.Errorf("sale: %w", err)
	}
	return nil
}

type Position struct {
	Units          float64
	Cost           float64
	TotalPurchased float64
	Realized       float64
}

// FIFO uses purchase date then record ID; same-day purchases precede sales.
func FIFO(purchases []Purchase, sales []Sale) (Position, error) {
	type event struct {
		date         string
		id           int64
		units, price float64
		sale         bool
	}
	var events []event
	for _, p := range purchases {
		if err := p.Validate(); err != nil {
			return Position{}, err
		}
		events = append(events, event{p.Date, p.ID, p.Units, p.Price, false})
	}
	for _, s := range sales {
		if err := s.Validate(); err != nil {
			return Position{}, err
		}
		events = append(events, event{s.Date, s.ID, s.Units, s.Price, true})
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].date != events[j].date {
			return events[i].date < events[j].date
		}
		if events[i].sale != events[j].sale {
			return !events[i].sale
		}
		return events[i].id < events[j].id
	})
	var out Position
	var lots []event
	head := 0
	for _, e := range events {
		if !e.sale {
			lots = append(lots, e)
			out.TotalPurchased += e.units * e.price
		} else {
			remaining := e.units
			for remaining > 0 && head < len(lots) {
				tolerance := 4 * math.Max(remaining-math.Nextafter(remaining, 0), lots[head].units-math.Nextafter(lots[head].units, 0))
				if math.Abs(remaining-lots[head].units) <= tolerance {
					out.Realized += remaining*e.price - lots[head].units*lots[head].price
					remaining = 0
					lots[head].units = 0
					head++
					break
				}
				used := math.Min(remaining, lots[head].units)
				out.Realized += used * (e.price - lots[head].price)
				remaining -= used
				lots[head].units -= used
				if lots[head].units == 0 {
					head++
				}
			}
			tolerance := 4 * (e.units - math.Nextafter(e.units, 0))
			if remaining > 0 && (remaining == e.units || remaining > tolerance) {
				return Position{}, fmt.Errorf("sale on %s exceeds available purchased units by %g", e.date, remaining)
			}
		}
	}
	for _, lot := range lots[head:] {
		out.Units += lot.units
		out.Cost += lot.units * lot.price
	}
	for _, v := range []float64{out.Units, out.Cost, out.TotalPurchased, out.Realized} {
		if !finite(v) {
			return Position{}, fmt.Errorf("ledger totals exceed numeric range")
		}
	}
	return out, nil
}
