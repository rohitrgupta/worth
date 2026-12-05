package tui

import (
	"fmt"
	"sort"
	"strings"

	"worth/pkg/portfolio"
)

type tradeRow struct {
	date     string
	sale     bool
	units    float64
	price    float64
	held     float64
	realized float64
	err      error
}

// tradeHistory lists buys and sales in FIFO processing order with running totals.
func tradeHistory(purchases []portfolio.Purchase, sales []portfolio.Sale) []tradeRow {
	type event struct {
		date string
		id   int64
		sale bool
		idx  int
	}
	var events []event
	for i, p := range purchases {
		events = append(events, event{p.Date, p.ID, false, i})
	}
	for i, s := range sales {
		events = append(events, event{s.Date, s.ID, true, i})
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
	var rows []tradeRow
	var ps []portfolio.Purchase
	var ss []portfolio.Sale
	var prevRealized float64
	for _, e := range events {
		row := tradeRow{date: e.date, sale: e.sale}
		if e.sale {
			s := sales[e.idx]
			row.units, row.price = s.Units, s.Price
			ss = append(ss, s)
		} else {
			p := purchases[e.idx]
			row.units, row.price = p.Units, p.Price
			ps = append(ps, p)
		}
		pos, err := portfolio.FIFO(ps, ss)
		if err != nil {
			row.err = err
			rows = append(rows, row)
			break
		}
		row.held = pos.Units
		row.realized = pos.Realized - prevRealized
		prevRealized = pos.Realized
		rows = append(rows, row)
	}
	return rows
}

func (m *Model) tradesView() string {
	var b strings.Builder
	b.WriteString(accent.Render("TRADE HISTORY") + "  ↑/↓ scroll | p buys | Esc back\n\n")
	for _, h := range m.snapshot.Holdings {
		if h.ID == m.tradeHoldingID {
			fmt.Fprintf(&b, "%s | Identifier: %s | Units: %g\n", h.Name, h.Symbol, h.Units)
			fmt.Fprintf(&b, "Total purchased: %s | Realized FIFO gain/loss: %s\n", portfolio.INR(h.TotalPurchased), portfolio.INR(h.Realized))
		}
	}
	var ps []portfolio.Purchase
	for _, p := range m.snapshot.Purchases {
		if p.HoldingID == m.tradeHoldingID {
			ps = append(ps, p)
		}
	}
	var ss []portfolio.Sale
	for _, s := range m.snapshot.Sales {
		if s.HoldingID == m.tradeHoldingID {
			ss = append(ss, s)
		}
	}
	rows := tradeHistory(ps, ss)
	if len(rows) == 0 {
		b.WriteString("\nNo trades recorded. Press p to add buys or import a tradebook.\n")
		return b.String()
	}
	var bought, sold float64
	var buys, sells int
	fmt.Fprintf(&b, "\n%-10s %-4s %12s %12s %15s %12s %14s\n", "Date", "Type", "Units", "Price INR", "Amount INR", "Units held", "Realized INR")
	for _, r := range rows {
		kind, realized := "BUY", ""
		if r.sale {
			kind, realized = "SELL", fmt.Sprintf("%.2f", r.realized)
			sold += r.units * r.price
			sells++
		} else {
			bought += r.units * r.price
			buys++
		}
		line := fmt.Sprintf("%-10s %-4s %12g %12.4f %15.2f %12g %14s", r.date, kind, r.units, r.price, r.units*r.price, r.held, realized)
		if r.err != nil {
			b.WriteString(bad.Render(line+"  "+r.err.Error()) + "\n")
			continue
		}
		b.WriteString(line + "\n")
	}
	fmt.Fprintf(&b, "\n%d buys: %s | %d sales: %s\n", buys, portfolio.INR(bought), sells, portfolio.INR(sold))
	return b.String()
}
