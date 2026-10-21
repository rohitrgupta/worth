package storage

import (
	"context"
	"path/filepath"
	"testing"

	"worth/pkg/portfolio"
)

func setup(t *testing.T) (*Store, context.Context, portfolio.Holding) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "portfolio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx := context.Background()
	if err := s.SaveAccount(ctx, portfolio.Account{Name: "Broker", Institution: "Test bank", Reference: "**1234"}); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	h := portfolio.Holding{AccountID: snap.Accounts[0].ID, Name: "Reliance", Kind: portfolio.Stock, Symbol: "nse:reliance", Units: 10, Price: 100, AsOf: "2026-10-01", AnnualReturn: 10}
	if err := s.SaveHolding(ctx, h); err != nil {
		t.Fatal(err)
	}
	snap, err = s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return s, ctx, snap.Holdings[0]
}

func TestPersistenceAndConstraints(t *testing.T) {
	s, ctx, h := setup(t)
	if h.Symbol != "NSE:RELIANCE" {
		t.Fatal("symbol not normalized")
	}
	if err := s.DeleteAccount(ctx, h.AccountID); err == nil {
		t.Fatal("deleted nonempty account")
	}
	bad := h
	bad.AccountID = 99999
	if err := s.SaveHolding(ctx, bad); err == nil {
		t.Fatal("accepted nonexistent account")
	}
	h.Price = 110
	h.AsOf = "2026-10-02"
	if err := s.SaveHolding(ctx, h); err != nil {
		t.Fatal(err)
	}
	history, err := s.History(ctx, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].Price != 110 {
		t.Fatalf("history: %+v", history)
	}
	if err := s.DeleteHolding(ctx, h.ID); err != nil {
		t.Fatal(err)
	}
	history, err = s.History(ctx, h.ID)
	if err != nil || len(history) != 0 {
		t.Fatalf("history not removed: %v %v", history, err)
	}
	if err := s.DeleteAccount(ctx, h.AccountID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHolding(ctx, h.ID); err == nil {
		t.Fatal("missing delete was successful")
	}
}

func TestPriceImportDatesAndAtomicity(t *testing.T) {
	s, ctx, h := setup(t)
	p := Price{Kind: portfolio.Stock, Symbol: "NSE:RELIANCE", Value: 120, Date: "2026-10-19", Source: "nse"}
	n, err := s.ApplyPrices(ctx, []Price{p, p})
	if err != nil || n.Updated != 1 {
		t.Fatalf("update result=%+v err=%v", n, err)
	}
	p.Value = 90
	p.Date = "2026-09-01"
	n, err = s.ApplyPrices(ctx, []Price{p})
	if err != nil || n.Updated != 0 || n.Newer != 1 {
		t.Fatalf("older update result=%+v err=%v", n, err)
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Holdings[0].Price != 120 || snap.Holdings[0].AsOf != "2026-10-19" {
		t.Fatalf("stale overwrite: %+v", snap)
	}
	// Equal ticker text on another exchange must not update this holding.
	p.Symbol = "BSE:RELIANCE"
	p.Date = "2026-10-20"
	n, err = s.ApplyPrices(ctx, []Price{p})
	if err != nil || n.Updated != 0 || len(n.Unmatched) != 1 {
		t.Fatalf("exchange collision: %+v %v", n, err)
	}
	p.Symbol = "NSE:RELIANCE"
	p.Value = 150
	invalid := p
	invalid.Value = -1
	if _, err := s.ApplyPrices(ctx, []Price{p, invalid}); err == nil {
		t.Fatal("invalid batch committed")
	}
	snap, err = s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Holdings[0].Price != 120 {
		t.Fatal("partial import was not rolled back")
	}
	history, err := s.History(ctx, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 3 {
		t.Fatalf("history: %+v", history)
	}
	p.Date = "2026-10-19"
	p.Value = 125
	if _, err := s.ApplyPrices(ctx, []Price{p}); err != nil {
		t.Fatal(err)
	}
	snap, err = s.Snapshot(ctx)
	if err != nil || snap.Holdings[0].Price != 125 {
		t.Fatal("same-date correction not applied", err)
	}
}

func TestReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "worth.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccount(context.Background(), portfolio.Account{Name: "Persisted"}); err != nil {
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
	snap, err := s.Snapshot(context.Background())
	if err != nil || len(snap.Accounts) != 1 || snap.Accounts[0].Name != "Persisted" {
		t.Fatalf("not persisted: %+v %v", snap, err)
	}
}

func TestLegacyBareSymbols(t *testing.T) {
	s, ctx, h := setup(t)
	// Reproduce holdings saved before identifier normalization was introduced.
	if _, err := s.db.ExecContext(ctx, "UPDATE holdings SET symbol=' reliance ' WHERE id=?", h.ID); err != nil {
		t.Fatal(err)
	}
	result, err := s.ApplyPrices(ctx, []Price{{Kind: portfolio.Stock, Symbol: "NSE:RELIANCE", Value: 120, Date: h.AsOf, Source: "nse"}})
	if err != nil || result.Updated != 1 || len(result.Unmatched) != 0 {
		t.Fatalf("%+v %v", result, err)
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := snap.Holdings[0]
	if got.Price != 120 || got.Symbol != "NSE:RELIANCE" || got.Units != h.Units || got.AnnualReturn != h.AnnualReturn {
		t.Fatalf("%+v", got)
	}
}

func TestSaveUsesCachedPrices(t *testing.T) {
	for _, tc := range []struct {
		name, kind, symbol, date string
		want                     float64
		wantDate                 string
	}{
		{"newer stock", "stock", "RELIANCE", "2026-10-01", 120, "2026-10-21"},
		{"same date stock", "stock", "NSE:RELIANCE", "2026-10-21", 120, "2026-10-21"},
		{"newer manual", "stock", "RELIANCE", "2026-10-22", 50, "2026-10-22"},
		{"other exchange", "stock", "BSE:RELIANCE", "2026-10-01", 50, "2026-10-01"},
		{"bare scheme", "mutual_fund", "120503", "2026-10-01", 99, "2026-10-21"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, ctx, h := setup(t)
			_, err := s.ApplyPrices(ctx, []Price{
				{Kind: portfolio.Stock, Symbol: "NSE:RELIANCE", Value: 120, Date: "2026-10-21", Source: "nse"},
				{Kind: portfolio.MutualFund, Symbol: "AMFI:120503", Value: 99, Date: "2026-10-21", Source: "amfi"},
			})
			if err != nil {
				t.Fatal(err)
			}
			h.ID = 0
			h.Kind = portfolio.Kind(tc.kind)
			h.Symbol = tc.symbol
			h.AsOf = tc.date
			h.Price = 50
			if err := s.SaveHolding(ctx, h); err != nil {
				t.Fatal(err)
			}
			// Exercise updates as well as inserts.
			var id int64
			if err := s.db.QueryRowContext(ctx, "SELECT max(id) FROM holdings").Scan(&id); err != nil {
				t.Fatal(err)
			}
			h.ID = id
			h.Notes = "edited"
			if err := s.SaveHolding(ctx, h); err != nil {
				t.Fatal(err)
			}
			var price float64
			var date string
			if err := s.db.QueryRowContext(ctx, "SELECT price,as_of FROM holdings WHERE id=?", id).Scan(&price, &date); err != nil {
				t.Fatal(err)
			}
			if price != tc.want || date != tc.wantDate {
				t.Fatalf("got %v %s, want %v %s", price, date, tc.want, tc.wantDate)
			}
			history, err := s.History(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if history[0].Price != tc.want {
				t.Fatalf("history disagrees: %+v", history)
			}
		})
	}
}
