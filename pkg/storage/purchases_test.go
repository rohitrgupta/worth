package storage

import (
	"context"
	"database/sql"
	"math"
	"path/filepath"
	"testing"

	"worth/pkg/portfolio"
)

func TestPurchaseLifecycle(t *testing.T) {
	for _, kind := range []portfolio.Kind{portfolio.Stock, portfolio.MutualFund, portfolio.Gold, portfolio.Silver, portfolio.Debt} {
		t.Run(string(kind), func(t *testing.T) {
			s, ctx, h := setup(t)
			h.Kind = kind
			if kind == portfolio.MutualFund {
				h.Symbol = "120503"
			}
			if err := s.SaveHolding(ctx, h); err != nil {
				t.Fatal(err)
			}
			p := portfolio.Purchase{HoldingID: h.ID, Date: "2026-01-01", Units: 10, Price: 100}
			if err := s.SavePurchase(ctx, p); err != nil {
				t.Fatal(err)
			}
			p.Date = "2026-02-01"
			p.Units = 30
			p.Price = 200
			if err := s.SavePurchase(ctx, p); err != nil {
				t.Fatal(err)
			}
			snap, err := s.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			got := snap.Holdings[0]
			avg, ok := got.AverageCost()
			gain, known := got.GainPercent()
			if !ok || !known || avg != 175 || got.Units != 40 || got.Cost != 7000 || math.Abs(gain-(-42.8571428571)) > 1e-7 {
				t.Fatalf("%+v avg=%v gain=%v", got, avg, gain)
			}
			ps, err := s.Purchases(ctx, h.ID)
			if err != nil || len(ps) != 2 {
				t.Fatalf("%v %v", ps, err)
			}
			ps[1].Price = 100
			if err := s.SavePurchase(ctx, ps[1]); err != nil {
				t.Fatal(err)
			}
			if err := s.DeletePurchase(ctx, ps[0].ID, h.ID); err != nil {
				t.Fatal(err)
			}
			snap, err = s.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			got = snap.Holdings[0]
			if got.Units != 30 || got.Cost != 3000 || got.PurchaseCount != 1 {
				t.Fatalf("%+v", got)
			}
			got.Units = 31
			if err := s.SaveHolding(ctx, got); err == nil {
				t.Fatal("manual quantity change ignored ledger")
			}
			if err := s.DeletePurchase(ctx, ps[1].ID, h.ID); err == nil {
				t.Fatal("last purchase deletion should preserve holding")
			}
			if err := s.DeleteHolding(ctx, h.ID); err != nil {
				t.Fatal(err)
			}
			ps, err = s.Purchases(ctx, h.ID)
			if err != nil || len(ps) != 0 {
				t.Fatal("purchase cascade failed", err)
			}
		})
	}
}

func TestInvalidPurchasesAreAtomic(t *testing.T) {
	s, ctx, h := setup(t)
	for _, p := range []portfolio.Purchase{
		{HoldingID: h.ID, Date: "bad", Units: 1, Price: 100},
		{HoldingID: h.ID, Date: "2026-01-01", Units: 0, Price: 100},
		{HoldingID: h.ID, Date: "2026-01-01", Units: 1, Price: math.NaN()},
		{HoldingID: h.ID, Date: "2026-01-01", Units: math.MaxFloat64, Price: math.MaxFloat64},
		{HoldingID: 99999, Date: "2026-01-01", Units: 1, Price: 100},
		{ID: 99999, HoldingID: h.ID, Date: "2026-01-01", Units: 1, Price: 100},
	} {
		if err := s.SavePurchase(ctx, p); err == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
	h.Kind = portfolio.Cash
	if err := s.SaveHolding(ctx, h); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePurchase(ctx, portfolio.Purchase{HoldingID: h.ID, Date: "2026-01-01", Units: 1, Price: 100}); err == nil {
		t.Fatal("accepted cash purchase")
	}
	ps, err := s.Purchases(ctx, 0)
	if err != nil || len(ps) != 0 {
		t.Fatalf("%v %v", ps, err)
	}
}

func TestExistingDatabaseMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v1.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE accounts(id INTEGER PRIMARY KEY,name TEXT NOT NULL UNIQUE,institution TEXT NOT NULL DEFAULT '',reference TEXT NOT NULL DEFAULT '',notes TEXT NOT NULL DEFAULT '');
CREATE TABLE holdings(id INTEGER PRIMARY KEY,account_id INTEGER NOT NULL,name TEXT NOT NULL,kind TEXT NOT NULL,symbol TEXT NOT NULL DEFAULT '',units REAL NOT NULL,price REAL NOT NULL,as_of TEXT NOT NULL,annual_return REAL NOT NULL,monthly_flow REAL NOT NULL,notes TEXT NOT NULL DEFAULT '');
INSERT INTO accounts(id,name) VALUES(1,'Existing');
INSERT INTO holdings VALUES(1,1,'Legacy','stock','AAVAS',10,1180.8,'2026-10-21',12,0,'keep');
PRAGMA user_version=1;`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	snap, err := s.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h := snap.Holdings[0]
	if h.Units != 10 || h.Price != 1180.8 || h.Notes != "keep" || h.PurchaseCount != 0 {
		t.Fatalf("%+v", h)
	}
	if _, known := h.GainPercent(); known {
		t.Fatal("fabricated legacy purchase cost")
	}
}

func TestMetalETFPrices(t *testing.T) {
	for _, kind := range []portfolio.Kind{portfolio.Gold, portfolio.Silver, portfolio.Debt} {
		s, ctx, h := setup(t)
		h.Kind = kind
		h.Symbol = "GOLDBEES"
		if kind == portfolio.Silver {
			h.Symbol = "SILVERBEES"
		}
		if kind == portfolio.Debt {
			h.Symbol = "LIQUIDBEES"
		}
		if err := s.SaveHolding(ctx, h); err != nil {
			t.Fatal(err)
		}
		if err := s.SavePurchase(ctx, portfolio.Purchase{HoldingID: h.ID, Date: "2026-01-01", Units: 10, Price: 100}); err != nil {
			t.Fatal(err)
		}
		p := Price{Kind: portfolio.Stock, Symbol: portfolio.PriceSymbol(kind, h.Symbol), Value: 123, Date: "2026-10-21", Source: "nse"}
		result, err := s.ApplyPrices(ctx, []Price{p})
		if err != nil || result.Updated != 1 {
			t.Fatalf("%+v %v", result, err)
		}
		h.Price = 100
		h.ID = 0
		if err := s.SaveHolding(ctx, h); err != nil {
			t.Fatal(err)
		}
		snap, err := s.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range snap.Holdings {
			if h.Price != 123 || h.Kind != kind {
				t.Fatalf("%+v", h)
			}
			if h.PurchaseCount > 0 {
				gain, known := h.GainPercent()
				if !known || gain != 23 || h.Cost != 1000 {
					t.Fatalf("import changed purchase cost: %+v gain %v", h, gain)
				}
			}
		}
	}
}
