package tui

import (
	"fmt"
	"strings"

	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

func (m *Model) purchases() []portfolio.Purchase {
	var out []portfolio.Purchase
	for _, p := range m.snapshot.Purchases {
		if p.HoldingID == m.purchaseHoldingID {
			out = append(out, p)
		}
	}
	return out
}

func (m *Model) openPurchase(p *portfolio.Purchase) {
	if p == nil {
		p = &portfolio.Purchase{HoldingID: m.purchaseHoldingID, Date: storage.Today(), Units: 1}
	}
	m.openEditor("purchase", p.ID, []string{"Purchase date YYYY-MM-DD", "Purchased units", "Purchase price per unit INR"}, []string{p.Date, number(p.Units), number(p.Price)})
}

func (m *Model) sales() []portfolio.Sale {
	var out []portfolio.Sale
	for _, s := range m.snapshot.Sales {
		if s.HoldingID == m.purchaseHoldingID {
			out = append(out, s)
		}
	}
	return out
}

func (m *Model) openSale(s *portfolio.Sale) {
	if s == nil {
		s = &portfolio.Sale{HoldingID: m.purchaseHoldingID, Date: storage.Today(), Units: 1}
	}
	m.openEditor("sale", s.ID, []string{"Sale date YYYY-MM-DD", "Sold units", "Sale price per unit INR"}, []string{s.Date, number(s.Units), number(s.Price)})
}

func (m *Model) purchasesView() string {
	var b strings.Builder
	title := "PURCHASES"
	if m.salesMode {
		title = "SALES"
	}
	b.WriteString(accent.Render(title) + "  n new | e edit | d delete | v buys/sales | s sell | Esc back\n\n")
	b.WriteString("Units = purchases minus sales. Enter all historical buys first.\nFIFO: sales consume oldest purchase lots; no short selling.\nSame-day buys precede sales. Record IDs break same-date ties.\nSale proceeds are NOT automatically credited to cash accounts.\nNo brokerage/fees or taxes. Last purchase cannot be deleted.\n\n")
	for _, h := range m.snapshot.Holdings {
		if h.ID == m.purchaseHoldingID {
			fmt.Fprintf(&b, "%s | Units: %g\n", h.Name, h.Units)
			if avg, ok := h.AverageCost(); ok {
				fmt.Fprintf(&b, "Average buy: %s | Invested: %s\n", portfolio.INR(avg), portfolio.INR(h.Cost))
			}
			fmt.Fprintf(&b, "Total purchased: %s | Realized FIFO gain/loss: %s\n", portfolio.INR(h.TotalPurchased), portfolio.INR(h.Realized))
		}
	}
	if m.salesMode {
		b.WriteString("\nDate           Units   Sale price INR\n")
		sales := m.sales()
		if len(sales) == 0 {
			b.WriteString("No sales recorded. Press n to add one.\n")
		}
		for i, s := range sales {
			line := fmt.Sprintf("%s %10g %16.4f", s.Date, s.Units, s.Price)
			if i == m.cursor {
				line = selected.Render(line)
			}
			b.WriteString(line + "\n")
		}
		return b.String()
	}
	b.WriteString("\nDate           Units    Buy price INR\n")
	ps := m.purchases()
	if len(ps) == 0 {
		b.WriteString("No purchases recorded. Press n to add one.\n")
	}
	for i, p := range ps {
		line := fmt.Sprintf("%s %10g %16.4f", p.Date, p.Units, p.Price)
		if i == m.cursor {
			line = selected.Render(line)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}
