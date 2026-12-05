package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"worth/pkg/portfolio"
)

func TestSaleWorkflowAndColumns(t *testing.T) {
	m := newTestModel(t)
	if err := m.store.SaveAccount(m.ctx, portfolio.Account{Name: "Broker"}); err != nil {
		t.Fatal(err)
	}
	if err := m.store.SaveHolding(m.ctx, portfolio.Holding{AccountID: 1, Name: "Test", Kind: portfolio.Stock, Symbol: "TEST", Units: 30, Price: 250, AsOf: "2026-10-21"}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []portfolio.Purchase{
		{HoldingID: 1, Date: "2026-01-01", Units: 10, Price: 100},
		{HoldingID: 1, Date: "2026-02-01", Units: 20, Price: 200},
	} {
		if err := m.store.SavePurchase(m.ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	m.Update(m.reload("Ready")())
	m.page = pageStock
	press(m, "s")
	if m.editor == nil || m.editor.kind != "sale" {
		t.Fatal("sale editor did not open")
	}
	m.editor.fields[0].input.SetValue("2026-03-01")
	m.editor.fields[1].input.SetValue("15")
	m.editor.fields[2].input.SetValue("250")
	complete(t, m, press(m, "ctrl+s"))
	if len(m.sales()) != 1 || m.snapshot.Holdings[0].Realized != 1750 {
		t.Fatal("sale not reflected")
	}
	press(m, "e")
	m.editor.fields[2].input.SetValue("240")
	complete(t, m, press(m, "ctrl+s"))
	if m.snapshot.Holdings[0].Realized != 1600 {
		t.Fatal("sale edit not reflected")
	}
	press(m, "v")
	if m.salesMode {
		t.Fatal("could not switch to buys")
	}
	press(m, "v")
	press(m, "esc")
	for _, size := range [][2]int{{160, 36}, {120, 36}, {100, 24}, {86, 22}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := m.view.View()
		for _, want := range []string{"Units", "Avg Buy", "Latest", "Invested", "Value", "250.00", "200.00", "3000.00", "+25.00%"} {
			if !strings.Contains(view, want) {
				t.Fatalf("missing %s at %d: %s", want, size[0], view)
			}
		}
		columns := []string{"Units", "Avg Buy", "Latest", "Invested", "Value"}
		for i := 1; i < len(columns); i++ {
			if strings.Index(view, columns[i-1]) > strings.Index(view, columns[i]) {
				t.Fatalf("wrong column order at width %d: %s", size[0], view)
			}
		}
		if strings.Contains(view, "Kind") {
			t.Fatal("wrong column order")
		}
		if lipgloss.Width(m.View()) > size[0] || lipgloss.Height(m.View()) > size[1] {
			t.Fatalf("overflow %v", size)
		}
	}
	press(m, "s")
	m.editor.fields[1].input.SetValue("100")
	m.editor.fields[2].input.SetValue("200")
	cmd := press(m, "ctrl+s")
	if cmd == nil {
		t.Fatal("expected asynchronous validation")
	}
	m.Update(cmd())
	if !m.failed || m.editor == nil || !strings.Contains(m.status, "exceeds") {
		t.Fatal("oversell error not shown")
	}
	press(m, "esc")
	press(m, "d")
	complete(t, m, press(m, "y"))
	if len(m.sales()) != 0 || m.snapshot.Holdings[0].Units != 30 {
		t.Fatal("sale delete failed")
	}
	press(m, "esc")
	press(m, "s")
	m.editor.fields[1].input.SetValue("30")
	m.editor.fields[2].input.SetValue("200")
	complete(t, m, press(m, "ctrl+s"))
	press(m, "esc")
	press(m, "e")
	complete(t, m, press(m, "ctrl+s"))
	if m.snapshot.Holdings[0].Units != 0 {
		t.Fatal("closed position cannot be edited")
	}
}
