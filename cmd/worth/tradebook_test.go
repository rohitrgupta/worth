package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

func TestImportTradebookCLI(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "worth.db")
	ctx := context.Background()
	s, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SaveAccount(ctx, portfolio.Account{Name: "Broker"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyPrices(ctx, []storage.Price{{Kind: portfolio.MutualFund, Symbol: "123456", Value: 110, Date: "2026-02-01", Source: "test"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	book := filepath.Join(dir, "book.csv")
	mapping := filepath.Join(dir, "funds.csv")
	data := "symbol,isin,trade_date,exchange,segment,series,trade_type,auction,quantity,price,trade_id,order_id,order_execution_time\n" +
		"Fund,INF000000001,2026-01-01,BSE,MF,,buy,false,2,100,1,1,2026-01-01T00:00:00\n"
	if err := os.WriteFile(book, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mapping, []byte("isin,amfi\nINF000000001,123456\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(ctx, []string{"-db", path, "import-tradebook", "-account", "1", book}, &out, &out); err == nil || !strings.Contains(err.Error(), "mapping") {
		t.Fatalf("missing mapping accepted: %v", err)
	}
	for _, want := range []string{"Imported 1 purchases", "skipped 1"} {
		out.Reset()
		if err := run(ctx, []string{"-db", path, "import-tradebook", "-account", "1", "-mf-map", mapping, book}, &out, &out); err != nil || !strings.Contains(out.String(), want) {
			t.Fatalf("%s %v", out.String(), err)
		}
	}

}

func TestAutomaticFundMappingCLI(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "worth.db")
	ctx := context.Background()
	s, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccount(ctx, portfolio.Account{Name: "Broker"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	nav := filepath.Join(dir, "NAVAll.txt")
	book := filepath.Join(dir, "book.csv")
	navData := "Scheme Code;ISIN Div Payout/ ISIN Growth;ISIN Div Reinvestment;Scheme Name;Net Asset Value;Date\n123456;INF000000001;-;Fund;110;01-Jan-2026\n"
	bookData := "symbol,isin,trade_date,exchange,segment,series,trade_type,auction,quantity,price,trade_id,order_id,order_execution_time\nFund,INF000000001,2026-01-01,BSE,MF,,buy,false,2,100,1,1,2026-01-01T00:00:00\n"
	if err := os.WriteFile(nav, []byte(navData), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(book, []byte(bookData), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(ctx, []string{"-db", path, "import", nav}, &out, &out); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run(ctx, []string{"-db", path, "import-tradebook", "-account", "1", book}, &out, &out); err != nil || !strings.Contains(out.String(), "Imported 1 purchases") {
		t.Fatalf("%s %v", out.String(), err)
	}
}
