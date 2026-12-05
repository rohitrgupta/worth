package storage

import (
	"strings"
	"testing"

	"worth/pkg/portfolio"
	"worth/pkg/trades"
)

const bookHeader = "symbol,isin,trade_date,exchange,segment,series,trade_type,auction,quantity,price,trade_id,order_id,order_execution_time\n"

func TestTradebookImport(t *testing.T) {
	s, ctx, _ := setup(t)
	_, err := s.ApplyPrices(ctx, []Price{{Kind: portfolio.Stock, Symbol: "TEST", Value: 150, Date: "2026-02-01", Source: "test"}, {Kind: portfolio.MutualFund, Symbol: "123456", Value: 110, Date: "2026-02-01", Source: "test"}})
	if err != nil {
		t.Fatal(err)
	}
	mapping, err := trades.ParseFundMapping([]byte("isin,amfi\nINF000000001,123456\n"))
	if err != nil {
		t.Fatal(err)
	}
	book := bookHeader +
		"TEST,INE000000001,2026-01-02,NSE,EQ,EQ,sell,false,1,120,3,3,2026-01-02T12:00:00\n" +
		"TEST,INE000000001,2026-01-01,NSE,EQ,EQ,buy,false,1,100,1,1,2026-01-01T10:00:00\n" +
		"TEST,INE000000001,2026-01-01,NSE,EQ,EQ,buy,false,1,100,2,2,2026-01-01T10:00:00\n" +
		"Fund,INF000000001,2026-01-01,BSE,MF,,buy,false,2.5,100,4,4,2026-01-01T00:00:00\n"
	text, err := s.ImportTradebook(ctx, 1, []byte(book), mapping)
	if err != nil || !strings.Contains(text, "3 purchases and 1 sales") {
		t.Fatalf("%s %v", text, err)
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range snap.Holdings {
		switch h.Symbol {
		case "NSE:TEST":
			if h.Units != 1 || h.Cost != 100 || h.Realized != 20 || h.Price != 150 {
				t.Fatalf("stock: %+v", h)
			}
		case "AMFI:123456":
			if h.Units != 2.5 || h.Price != 110 {
				t.Fatalf("fund: %+v", h)
			}
		}
	}
	text, err = s.ImportTradebook(ctx, 1, []byte(book), mapping)
	if err != nil || !strings.Contains(text, "skipped 4") {
		t.Fatalf("%s %v", text, err)
	}
	changed := strings.Replace(book, "1,120,3", "1,121,3", 1)
	if _, err := s.ImportTradebook(ctx, 1, []byte(changed), mapping); err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatalf("changed trade accepted: %v", err)
	}
	// A new trade followed by a FIFO-invalid sale must not leave partial changes.
	invalid := bookHeader +
		"TEST,INE000000001,2026-01-03,NSE,EQ,EQ,buy,false,1,110,5,5,2026-01-03T10:00:00\n" +
		"TEST,INE000000001,2026-01-04,NSE,EQ,EQ,sell,false,10,110,6,6,2026-01-04T10:00:00\n"
	if _, err := s.ImportTradebook(ctx, 1, []byte(invalid), nil); err == nil {
		t.Fatal("oversell accepted")
	}
	after, err := s.Snapshot(ctx)
	if err != nil || len(after.Purchases) != len(snap.Purchases) || len(after.Sales) != len(snap.Sales) {
		t.Fatalf("failed import left changes: %v", err)
	}
	earlier := bookHeader + "TEST,INE000000001,2026-01-01,NSE,EQ,EQ,buy,false,1,90,7,7,2026-01-01T09:00:00\n"
	if _, err := s.ImportTradebook(ctx, 1, []byte(earlier), nil); err == nil || !strings.Contains(err.Error(), "chronological order") {
		t.Fatalf("out-of-order purchase accepted: %v", err)
	}
	sale := snap.Sales[0]
	if err := s.DeleteSale(ctx, sale.ID, sale.HoldingID); err != nil {
		t.Fatal(err)
	}
	text, err = s.ImportTradebook(ctx, 1, []byte(book), mapping)
	if err != nil || !strings.Contains(text, "1 sales") || !strings.Contains(text, "skipped 3") {
		t.Fatalf("deleted trade could not be reimported: %s %v", text, err)
	}
}

func TestTradebookRejectsUntrackedDuplicate(t *testing.T) {
	s, ctx, h := setup(t)
	if err := s.SavePurchase(ctx, portfolio.Purchase{HoldingID: h.ID, Date: "2026-01-01", Units: 1, Price: 100}); err != nil {
		t.Fatal(err)
	}

	book := bookHeader + "RELIANCE,INE000000001,2026-01-01,NSE,EQ,EQ,buy,false,1,100,1,1,2026-01-01T10:00:00\n"
	if _, err := s.ImportTradebook(ctx, 1, []byte(book), nil); err == nil || !strings.Contains(err.Error(), "untracked") {
		t.Fatalf("untracked duplicate accepted: %v", err)
	}
}

func TestFundMappingsRollbackWithInvalidPrices(t *testing.T) {
	s, ctx, _ := setup(t)
	mappings := []FundMapping{{ISIN: "INF000000001", Symbol: "AMFI:123456"}}
	_, err := s.ApplyPricesAndFundMappings(ctx, []Price{{Kind: portfolio.MutualFund, Symbol: "123456", Value: -1, Date: "2026-01-01", Source: "test"}}, mappings)
	if err == nil {
		t.Fatal("invalid price accepted")
	}
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM fund_isins").Scan(&count); err != nil || count != 0 {
		t.Fatalf("mapping committed despite failed prices: %d %v", count, err)
	}
}
