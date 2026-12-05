package storage

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"worth/pkg/portfolio"
)

func TestLandPriceUpdates(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "worth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveAccount(ctx, portfolio.Account{Name: "Property"}); err != nil {
		t.Fatal(err)
	}
	for _, h := range []portfolio.Holding{
		{AccountID: 1, Name: "A", Kind: portfolio.Land, Symbol: "PLOT", Units: 2, Price: 100, AsOf: "2025-01-01", AnnualReturn: 10, MonthlyFlow: 100},
		{AccountID: 1, Name: "B", Kind: portfolio.Land, Symbol: "PLOT", Units: 1, Price: 200, AsOf: "2025-01-01", AnnualReturn: -10},
		{AccountID: 1, Name: "Stock", Kind: portfolio.Stock, Symbol: "TEST", Units: 1, Price: 50, AsOf: "2025-01-01"},
	} {
		if err := s.SaveHolding(ctx, h); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.UpdateLandPrice(ctx, 1, "2026-01-01", nil); err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]portfolio.Holding{}
	for _, h := range snapshot.Holdings {
		byID[h.ID] = h
	}
	if math.Abs(byID[1].Price-110) > 1e-9 || byID[1].Units != 2 || byID[1].AsOf != "2026-01-01" || byID[2].Price != 200 {
		t.Fatalf("unexpected holdings: %+v", byID)
	}
	history, err := s.History(ctx, 1)
	if err != nil || len(history) != 2 || history[0].Source != "annual rate" {
		t.Fatalf("history: %+v, %v", history, err)
	}
	manual := 123.5
	if err := s.UpdateLandPrice(ctx, 1, "2026-01-01", &manual); err != nil {
		t.Fatal(err)
	}
	history, err = s.History(ctx, 1)
	if err != nil || len(history) != 2 || history[0].Price != manual || history[0].Source != "manual" {
		t.Fatalf("manual correction: %+v, %v", history, err)
	}
	invalid := math.NaN()
	for _, tc := range []struct {
		id    int64
		date  string
		price *float64
	}{
		{1, "2025-12-31", &manual}, {1, "2026-01-01", nil},
		{1, "bad", &manual}, {1, "2026-01-02", &invalid},
		{3, "2026-01-02", &manual}, {99, "2026-01-02", &manual},
	} {
		if err := s.UpdateLandPrice(ctx, tc.id, tc.date, tc.price); err == nil {
			t.Fatalf("accepted invalid update: %+v", tc)
		}
	}
	history, err = s.History(ctx, 1)
	if err != nil || len(history) != 2 || history[0].Price != manual {
		t.Fatalf("invalid update changed history: %+v, %v", history, err)
	}
	if err := s.UpdateLandPrice(ctx, 2, "2025-07-02", nil); err != nil {
		t.Fatal(err)
	}
	snapshot, err = s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range snapshot.Holdings {
		if h.ID == 2 && math.Abs(h.Price-200*math.Pow(0.9, 182.0/365)) > 1e-9 {
			t.Fatalf("fractional-year decrease: %v", h.Price)
		}
	}

}

func TestUnlistedStockPriceUpdates(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "worth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveAccount(ctx, portfolio.Account{Name: "Private equity"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHolding(ctx, portfolio.Holding{
		AccountID: 1, Name: "Acme", Kind: portfolio.UnlistedStock, Units: 10,
		Price: 100, AsOf: "2025-01-01", AnnualReturn: 10,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateUnlistedStockPrice(ctx, 1, "2026-01-01", nil); err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	h := snapshot.Holdings[0]
	if math.Abs(h.Price-110) > 1e-9 || h.Units != 10 || h.AsOf != "2026-01-01" {
		t.Fatalf("unexpected unlisted stock: %+v", h)
	}
	history, err := s.History(ctx, h.ID)
	if err != nil || len(history) != 2 || history[0].Source != "annual rate" {
		t.Fatalf("history: %+v, %v", history, err)
	}
	if err := s.UpdateLandPrice(ctx, 1, "2027-01-01", nil); err == nil {
		t.Fatal("land update accepted an unlisted stock")
	}
}
