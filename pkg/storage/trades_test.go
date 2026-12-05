package storage

import (
	"strings"
	"testing"

	"worth/pkg/portfolio"
)

const tradeSample = "ZYDUSLIFE\nDate\tQty.\tPrice\tAge (days)\tP&L\n2026-09-04\t5\t1,131.70\t48\t-72.00\n2026-09-03\t10\t1,138.90\t48\t-216.00\n"

func TestImportTrades(t *testing.T) {
	s, ctx, _ := setup(t)
	if _, err := s.ApplyPrices(ctx, []Price{{Kind: portfolio.Stock, Symbol: "NSE:ZYDUSLIFE", Value: 1100, Date: "2026-10-21", Source: "nse"}}); err != nil {
		t.Fatal(err)
	}
	text, err := s.ImportTrades(ctx, 1, portfolio.Stock, []byte(tradeSample))
	if err != nil || !strings.Contains(text, "Imported 2 purchases") || !strings.Contains(text, "created 1 holdings") {
		t.Fatalf("%s %v", text, err)
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var h portfolio.Holding
	for _, item := range snap.Holdings {
		if item.Symbol == "NSE:ZYDUSLIFE" {
			h = item
		}
	}
	if h.Units != 15 || h.Cost != 17047.5 || h.Price != 1100 || h.AsOf != "2026-10-21" {
		t.Fatalf("%+v", h)
	}
	text, err = s.ImportTrades(ctx, 1, portfolio.Stock, []byte(tradeSample))
	if err != nil || !strings.Contains(text, "Imported 0 purchases; skipped 2") {
		t.Fatalf("%s %v", text, err)
	}
	// Age and P&L may change on a later broker export, but the lots do not.
	text, err = s.ImportTrades(ctx, 1, portfolio.Stock, []byte(strings.ReplaceAll(tradeSample, "48", "49")))
	if err != nil || !strings.Contains(text, "Imported 0 purchases; skipped 2") {
		t.Fatalf("%s %v", text, err)
	}
	// Preserve identical lots within a file and skip their multiplicity on reimport.
	extra := tradeSample + "2026-09-04\t5\t1,131.70\t48\t-72.00\n"
	text, err = s.ImportTrades(ctx, 1, portfolio.Stock, []byte(extra))
	if err != nil || !strings.Contains(text, "Imported 1 purchases; skipped 2") {
		t.Fatalf("%s %v", text, err)
	}
	text, err = s.ImportTrades(ctx, 1, portfolio.Stock, []byte(extra))
	if err != nil || !strings.Contains(text, "Imported 0 purchases; skipped 3") {
		t.Fatalf("%s %v", text, err)
	}
}

func TestTradeImportRollbackAndExistingKind(t *testing.T) {
	s, ctx, h := setup(t)
	before, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data := "RELIANCE\nDate Qty. Price Age (days) P&L\n2026-01-01 2 100 10 0\n" + tradeSample
	if _, err := s.ImportTrades(ctx, 1, portfolio.Stock, []byte(data)); err == nil {
		t.Fatal("missing new holding market price accepted")
	}
	after, err := s.Snapshot(ctx)
	if err != nil || len(after.Purchases) != len(before.Purchases) || len(after.Holdings) != len(before.Holdings) {
		t.Fatal("partial import committed", err)
	}
	h.Kind = portfolio.Gold
	if err := s.SaveHolding(ctx, h); err != nil {
		t.Fatal(err)
	}
	text, err := s.ImportTrades(ctx, 1, portfolio.Stock, []byte("RELIANCE\nDate Qty. Price Age (days) P&L\n2026-01-01 2 100 10 0\n"))
	if err != nil || !strings.Contains(text, "created 0 holdings") {
		t.Fatalf("%s %v", text, err)
	}
	after, err = s.Snapshot(ctx)
	if err != nil || after.Holdings[0].Kind != portfolio.Gold || after.Holdings[0].Units != 2 {
		t.Fatalf("%+v %v", after, err)
	}
	if _, err := s.ImportTrades(ctx, 9999, portfolio.Stock, []byte(tradeSample)); err == nil {
		t.Fatal("missing account accepted")
	}
}
