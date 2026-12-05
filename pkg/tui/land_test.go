package tui

import (
	"strings"
	"testing"

	"worth/pkg/portfolio"
)

func TestLandUpdateWorkflow(t *testing.T) {
	m := newTestModel(t)
	if err := m.store.SaveAccount(m.ctx, portfolio.Account{Name: "Property"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"A", "B"} {
		if err := m.store.SaveHolding(m.ctx, portfolio.Holding{AccountID: 1, Name: name, Kind: portfolio.Land, Symbol: "PLOT", Units: 2, Price: 100, AsOf: "2025-01-01", AnnualReturn: 10}); err != nil {
			t.Fatal(err)
		}
	}
	m.Update(m.reload("Ready")())
	m.page = pageLand
	m.sidebar = false
	m.renderContent()
	if !strings.Contains(m.view.View(), "PLOT") {
		t.Fatal("identifier not displayed")
	}
	if !strings.Contains(m.view.View(), "c calculate price") {
		t.Fatal("calculation shortcut not displayed")
	}
	press(m, "down")
	press(m, "e")
	if m.editor == nil || m.editor.kind != "holding" || m.editor.id != 2 {
		t.Fatal("wrong selected holding")
	}
	m.editor.fields[5].input.SetValue("150")
	m.editor.fields[6].input.SetValue("2025-01-01")
	complete(t, m, press(m, "ctrl+s"))
	press(m, "c")
	if m.editor == nil || m.editor.kind != "land calculation" || m.editor.id != 2 {
		t.Fatal("calculation did not open for selected holding")
	}
	m.editor.fields[0].input.SetValue("2026-01-01")
	complete(t, m, press(m, "ctrl+s"))
	hs := m.holdings()
	if hs[0].Price != 100 || hs[1].Price < 164.999 || hs[1].Price > 165.001 {
		t.Fatalf("wrong prices: %+v", hs)
	}
	press(m, "c")
	m.editor.fields[0].input.SetValue("2025-01-01")
	cmd := press(m, "ctrl+s")
	m.Update(cmd())
	if !m.failed || m.editor == nil || !strings.Contains(m.status, "earlier") {
		t.Fatal("invalid date did not keep editor open with an error")
	}
	press(m, "esc")
	complete(t, m, press(m, "h"))
	press(m, "c")
	if m.editor != nil {
		t.Fatal("calculation opened while showing history")
	}
}

func TestLandCalculationWithoutHolding(t *testing.T) {
	m := newTestModel(t)
	m.page = pageLand
	press(m, "c")
	if m.editor != nil || !m.failed {
		t.Fatal("calculation should require a selected holding")
	}
	m.page = pageStock
	press(m, "c")
	if m.editor != nil {
		t.Fatal("calculation opened on a non-land page")
	}
	for _, page := range pages {
		if page == "Land prices" {
			t.Fatal("obsolete Land prices page remains")
		}
	}
}

func TestUnlistedStockPageAndCalculation(t *testing.T) {
	m := newTestModel(t)
	if err := m.store.SaveAccount(m.ctx, portfolio.Account{Name: "Private equity"}); err != nil {
		t.Fatal(err)
	}
	if err := m.store.SaveHolding(m.ctx, portfolio.Holding{
		AccountID: 1, Name: "Acme", Kind: portfolio.UnlistedStock, Units: 10,
		Price: 100, AsOf: "2025-01-01", AnnualReturn: 10,
	}); err != nil {
		t.Fatal(err)
	}
	m.Update(m.reload("Ready")())
	m.page = pageUnlistedStock
	m.sidebar = false
	m.renderContent()

	if len(m.holdings()) != 1 || !strings.Contains(m.view.View(), "UNLISTED STOCKS") {
		t.Fatal("unlisted stock page did not show its holding")
	}
	if !strings.Contains(m.view.View(), "c calculate price") {
		t.Fatal("calculation shortcut not displayed")
	}
	press(m, "c")
	if m.editor == nil || m.editor.kind != "unlisted stock calculation" {
		t.Fatal("unlisted stock calculation did not open")
	}
	m.editor.fields[0].input.SetValue("2026-01-01")
	complete(t, m, press(m, "ctrl+s"))
	h := m.holdings()[0]
	if h.Price < 109.999 || h.Price > 110.001 || h.AsOf != "2026-01-01" {
		t.Fatalf("wrong unlisted stock valuation: %+v", h)
	}
}

func TestUnlistedStockCalculationRejectsOtherKinds(t *testing.T) {
	m := newTestModel(t)
	m.page = pageUnlistedStock
	press(m, "c")
	if m.editor != nil || !m.failed || !strings.Contains(m.status, "unlisted stock") {
		t.Fatal("calculation should require an unlisted stock")
	}
}
