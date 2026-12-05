package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"worth/pkg/portfolio"
)

func TestSaleLifecycle(t *testing.T) {
	for _, kind := range []portfolio.Kind{portfolio.Stock, portfolio.MutualFund, portfolio.Gold, portfolio.Silver, portfolio.Debt} {
		t.Run(string(kind), func(t *testing.T) {
			s, ctx, h := setup(t)
			h.Kind = kind
			if err := s.SaveHolding(ctx, h); err != nil {
				t.Fatal(err)
			}
			for _, p := range []portfolio.Purchase{
				{HoldingID: h.ID, Date: "2026-01-01", Units: 10, Price: 100},
				{HoldingID: h.ID, Date: "2026-02-01", Units: 20, Price: 200},
			} {
				if err := s.SavePurchase(ctx, p); err != nil {
					t.Fatal(err)
				}
			}
			sale := portfolio.Sale{HoldingID: h.ID, Date: "2026-03-01", Units: 15, Price: 250}
			if err := s.SaveSale(ctx, sale); err != nil {
				t.Fatal(err)
			}
			snap, err := s.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			got := snap.Holdings[0]
			if got.Units != 15 || got.Cost != 3000 || got.Realized != 1750 {
				t.Fatalf("%+v", got)
			}
			avg, _ := got.AverageCost()
			if avg != 200 {
				t.Fatalf("remaining average %v", avg)
			}
			sales, err := s.Sales(ctx, h.ID)
			if err != nil {
				t.Fatal(err)
			}
			sale = sales[0]
			sale.Price = 240
			if err := s.SaveSale(ctx, sale); err != nil {
				t.Fatal(err)
			}
			full := portfolio.Sale{HoldingID: h.ID, Date: "2026-04-01", Units: 15, Price: 150}
			if err := s.SaveSale(ctx, full); err != nil {
				t.Fatal(err)
			}
			snap, err = s.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			got = snap.Holdings[0]
			if got.Units != 0 || got.Cost != 0 || got.Realized != 850 {
				t.Fatalf("%+v", got)
			}
			if err := s.SaveHolding(ctx, got); err != nil {
				t.Fatal("cannot edit closed holding:", err)
			}
			if _, err := portfolio.Project(snap.Holdings, 1); err != nil {
				t.Fatal("closed holding breaks projections:", err)
			}
			if err := s.DeleteSale(ctx, sale.ID, h.ID); err != nil {
				t.Fatal(err)
			}
			snap, err = s.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			got = snap.Holdings[0]
			if got.Units != 15 || got.Cost != 3000 || got.Realized != 250 {
				t.Fatalf("sale delete not recomputed: %+v", got)
			}
			if err := s.DeleteHolding(ctx, h.ID); err != nil {
				t.Fatal(err)
			}
			sales, err = s.Sales(ctx, h.ID)
			if err != nil || len(sales) != 0 {
				t.Fatal("sales cascade failed", err)
			}
		})
	}
}

func TestInvalidLedgerChangesRollBack(t *testing.T) {
	s, ctx, h := setup(t)
	p := portfolio.Purchase{HoldingID: h.ID, Date: "2026-01-01", Units: 10, Price: 100}
	if err := s.SavePurchase(ctx, p); err != nil {
		t.Fatal(err)
	}
	for _, sale := range []portfolio.Sale{
		{HoldingID: h.ID, Date: "2026-02-01", Units: 11, Price: 100},
		{HoldingID: h.ID, Date: "2025-02-01", Units: 1, Price: 100},
		{HoldingID: h.ID, Date: "bad", Units: 1, Price: 100},
		{HoldingID: h.ID, Date: "2026-02-01", Units: 1, Price: 0},
	} {
		if err := s.SaveSale(ctx, sale); err == nil {
			t.Fatalf("accepted %+v", sale)
		}
	}
	sales, err := s.Sales(ctx, h.ID)
	if err != nil || len(sales) != 0 {
		t.Fatal("failed sale persisted", err)
	}
	if err := s.SaveSale(ctx, portfolio.Sale{HoldingID: h.ID, Date: "2026-02-01", Units: 10, Price: 150}); err != nil {
		t.Fatal(err)
	}
	ps, err := s.Purchases(ctx, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	p = ps[0]
	p.Units = 9
	if err := s.SavePurchase(ctx, p); err == nil {
		t.Fatal("purchase edit invalidated existing sale")
	}
	ps, err = s.Purchases(ctx, h.ID)
	if err != nil || ps[0].Units != 10 {
		t.Fatal("invalid edit not rolled back", err)
	}
	sales, err = s.Sales(ctx, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	sales[0].Date = "2025-01-01"
	if err := s.SaveSale(ctx, sales[0]); err == nil {
		t.Fatal("invalid sale date edit succeeded")
	}
}

func TestV2MigrationPreservesLedger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v2.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := s.SaveAccount(ctx, portfolio.Account{Name: "Broker"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHolding(ctx, portfolio.Holding{AccountID: 1, Name: "Test", Kind: portfolio.Stock, Symbol: "TEST", Units: 10, Price: 100, AsOf: "2026-01-01"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePurchase(ctx, portfolio.Purchase{HoldingID: 1, Date: "2026-01-01", Units: 10, Price: 50}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version=2"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveSale(ctx, portfolio.Sale{HoldingID: 1, Date: "2026-02-01", Units: 10, Price: 100}); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Snapshot(ctx)
	if err != nil || len(snap.Purchases) != 1 || len(snap.Sales) != 1 || snap.Holdings[0].Realized != 500 {
		t.Fatalf("%+v %v", snap, err)
	}
	rows, err := s.db.Query("PRAGMA foreign_key_check")
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Fatal("foreign key broken by migration")
	}
	rows.Close()
	if err := s.DeleteHolding(ctx, 1); err != nil {
		t.Fatal(err)
	}
	ps, err := s.Purchases(ctx, 0)
	if err != nil || len(ps) != 0 {
		t.Fatal("migration lost cascade", err)
	}
}
