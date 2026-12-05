package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

func TestAnalysisPickerAndDetails(t *testing.T) {
	m := newTestModel(t)
	var prices []storage.Price
	for i := 0; i < 50; i++ {
		prices = append(prices, storage.Price{Kind: portfolio.Stock, Symbol: "NSE:GOLDBEES", Value: 100 + float64(i), Date: time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), Source: "nse"})
	}
	prices = append(prices, storage.Price{Kind: portfolio.Stock, Symbol: "NSE:SILVERBEES", Value: 200, Date: "2026-01-01", Source: "nse"})
	if _, err := m.store.ApplyPrices(m.ctx, prices); err != nil {
		t.Fatal(err)
	}
	m.Update(m.reload("Ready")())
	m.page = pageAnalysis
	press(m, "n")
	if !m.analysisPicker {
		t.Fatal("picker did not open")
	}
	press(m, "gold")
	if matches := m.analysisMatches(); len(matches) != 1 || matches[0].Symbol != "NSE:GOLDBEES" {
		t.Fatalf("%+v", matches)
	}
	complete(t, m, press(m, "enter"))
	if m.analysisPicker || len(m.snapshot.Watchlist) != 1 {
		t.Fatal("watch not added")
	}
	press(m, "enter")
	for _, want := range []string{"SMA 5: 147.00", "SMA 20: 139.50", "SMA 50: 124.50", "Trend: Uptrend", "Close chart:"} {
		if !strings.Contains(m.analysisView(), want) {
			t.Fatalf("missing %q", want)
		}
	}
	for _, size := range [][2]int{{160, 36}, {120, 36}, {100, 24}, {86, 22}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		if lipgloss.Width(m.View()) > size[0] || lipgloss.Height(m.View()) > size[1] {
			t.Fatal("details overflow", size)
		}
	}
	press(m, "esc")
	press(m, "n")
	press(m, "silver")
	complete(t, m, press(m, "enter"))
	press(m, "down")
	press(m, "enter")
	if !strings.Contains(m.analysisView(), "Insufficient history") || !strings.Contains(m.analysisView(), "SMA 50: N/A") {
		t.Fatal(m.analysisView())
	}
	complete(t, m, press(m, "d"))
	if len(m.snapshot.Watchlist) != 1 {
		t.Fatal("watch not removed")
	}
	press(m, "n")
	press(m, "missing")
	if cmd := press(m, "enter"); cmd != nil || !m.failed {
		t.Fatal("empty search should show an error")
	}
	press(m, "esc")
}

func TestAnalysisEmptyAndChart(t *testing.T) {
	m := newTestModel(t)
	m.page = pageAnalysis
	press(m, "n")
	if !strings.Contains(m.analysisPickerView(), "Import a bhavcopy") {
		t.Fatal("missing empty-state guidance")
	}
	for _, points := range [][]portfolio.Close{nil, {{Date: "2026-01-01", Price: 100}}, {{Date: "2026-01-01", Price: 100}, {Date: "2026-01-02", Price: 100}}} {
		view := priceChart(points, 5, 3)
		if len(points) > 0 && !strings.Contains(view, "*") {
			t.Fatal("chart missing price mark")
		}
	}
}
