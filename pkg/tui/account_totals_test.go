package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"worth/pkg/portfolio"
)

func TestAccountTotals(t *testing.T) {
	m := newTestModel(t)
	m.snapshot.Accounts = []portfolio.Account{
		{ID: 1, Name: "Broker"},
		{ID: 2, Name: "Lender"},
		{ID: 3, Name: "Empty"},
	}
	m.snapshot.Holdings = []portfolio.Holding{
		{ID: 1, AccountID: 1, Name: "Hidden stock", Kind: portfolio.Stock, Units: 10, Price: 100},
		{ID: 2, AccountID: 1, Name: "Hidden ETF", Kind: portfolio.Gold, Units: 5, Price: 100},
		{ID: 3, AccountID: 2, Name: "Hidden loan", Kind: portfolio.HomeLoan, Units: 1, Price: 500},
	}
	m.page = pageAccountTotals
	for _, size := range [][2]int{{120, 36}, {100, 24}, {86, 22}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := m.view.View()
		for _, want := range []string{"Broker", "INR 1,500.00", "150.00%", "  Stocks", "  Gold", "INR 500.00", "50.00%", "Lender", "-INR 500.00", "-50.00%", "Empty", "0.00%", "TOTAL", "INR 1,000.00", "100.00%"} {
			if !strings.Contains(view, want) {
				t.Fatalf("missing %q at width %d:\n%s", want, size[0], view)
			}
		}
		if strings.Count(view, "  Stocks") != 2 || strings.Count(view, "  Gold") != 2 || strings.Contains(view, "Mutual funds") || strings.Contains(view, "Silver") {
			t.Fatalf("wrong per-kind breakdown:\n%s", view)
		}
		if strings.Contains(view, "Hidden") || strings.Contains(view, "Gain %") || strings.Contains(view, "Selected:") {
			t.Fatal("summary includes individual holding details")
		}
		if lipgloss.Width(m.View()) > size[0] || lipgloss.Height(m.View()) > size[1] {
			t.Fatalf("summary exceeds terminal size %v", size)
		}
	}
	for _, key := range []string{"n", "e", "d", "s", "p", "h"} {
		if cmd := press(m, key); cmd != nil || m.editor != nil || m.confirm != nil || m.purchaseHoldingID != 0 {
			t.Fatalf("read-only summary accepted action %q", key)
		}
	}
	m.snapshot.Holdings[2].Price = 1500
	m.renderContent()
	if strings.Contains(m.view.View(), "100.00%") {
		t.Fatal("zero net worth should not show a total percentage")
	}
	if strings.Count(m.view.View(), "N/A") != 8 {
		t.Fatal("zero net worth should show N/A for every share")
	}
	m.snapshot.Holdings[2].Price = 3000
	m.renderContent()
	if !strings.Contains(m.view.View(), "-100.00%") || !strings.Contains(m.view.View(), "200.00%") {
		t.Fatal("negative net worth shares are incorrect")
	}
}
