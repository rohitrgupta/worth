package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"worth/pkg/portfolio"
)

func TestWatchlistHistoryAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "watch.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var prices []Price
	for i := 0; i < 260; i++ {
		prices = append(prices, Price{Kind: portfolio.Stock, Symbol: "NSE:GOLDBEES", Value: 100 + float64(i), Date: time.Date(2025, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), Source: "nse"})
	}
	prices = append(prices, Price{Kind: portfolio.MutualFund, Symbol: "AMFI:120503", Value: 1, Date: "2026-01-01", Source: "amfi"}, Price{Kind: portfolio.Stock, Symbol: "BSE:500325", Value: 123, Date: "2026-01-01", Source: "bse"})
	if _, err := s.ApplyPrices(ctx, prices); err != nil {
		t.Fatal(err)
	}
	if err := s.AddWatch(ctx, "GOLDBEES"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddWatch(ctx, "NSE:GOLDBEES"); err == nil {
		t.Fatal("duplicate watch accepted")
	}
	if err := s.AddWatch(ctx, "MISSING"); err == nil {
		t.Fatal("missing security accepted")
	}
	if err := s.AddWatch(ctx, "AMFI:120503"); err == nil {
		t.Fatal("mutual fund accepted")
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Securities) != 2 || len(snap.Watchlist) != 1 || len(snap.Watchlist[0].Points) != 250 {
		t.Fatalf("%+v", snap)
	}
	points := snap.Watchlist[0].Points
	if points[0].Price != 110 || points[249].Price != 359 {
		t.Fatalf("incorrect history bounds: %+v %+v", points[0], points[249])
	}
	// Reimports correct the existing day rather than manufacturing another observation.
	last := prices[259]
	last.Value = 400
	if _, err := s.ApplyPrices(ctx, []Price{last}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	snap, err = s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Watchlist) != 1 || len(snap.Watchlist[0].Points) != 250 || snap.Watchlist[0].Points[249].Price != 400 {
		t.Fatal("watchlist or correction not persisted")
	}
	if err := s.RemoveWatch(ctx, "GOLDBEES"); err != nil {
		t.Fatal(err)
	}
	snap, err = s.Snapshot(ctx)
	if err != nil || len(snap.Watchlist) != 0 || len(snap.Securities) != 2 {
		t.Fatal("removal destroyed prices", err)
	}
}
