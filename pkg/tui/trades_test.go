package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

func TestTradeImportEditor(t *testing.T) {
	m := newTestModel(t)
	if err := m.store.SaveAccount(m.ctx, portfolio.Account{Name: "Broker"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.store.ApplyPrices(m.ctx, []storage.Price{{Kind: portfolio.Stock, Symbol: "NSE:ZYDUSLIFE", Value: 1100, Date: "2026-10-21", Source: "nse"}}); err != nil {
		t.Fatal(err)
	}
	m.Update(m.reload("Ready")())
	m.page = pageAccounts
	press(m, "i")
	if m.editor == nil || m.editor.kind != "trade import" || m.editor.id != m.snapshot.Accounts[0].ID {
		t.Fatal("wrong trade destination")
	}
	file := filepath.Join(t.TempDir(), "trades.txt")
	if err := os.WriteFile(file, []byte("ZYDUSLIFE\nDate Qty. Price Age (days) P&L\n2026-09-04 5 1,131.70 48 -72.00\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m.editor.fields[0].input.SetValue(file)
	complete(t, m, press(m, "ctrl+s"))
	if len(m.snapshot.Holdings) != 1 || m.snapshot.Holdings[0].Units != 5 || len(m.snapshot.Purchases) != 1 {
		t.Fatal("trades not imported")
	}
}

func TestDebtTradeImportFromPage(t *testing.T) {
	m := newTestModel(t)
	for _, name := range []string{"Bank", "Broker"} {
		if err := m.store.SaveAccount(m.ctx, portfolio.Account{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.store.ApplyPrices(m.ctx, []storage.Price{{Kind: portfolio.Stock, Symbol: "NSE:LIQUIDBEES", Value: 1000, Date: "2026-10-21", Source: "nse"}}); err != nil {
		t.Fatal(err)
	}
	m.Update(m.reload("Ready")())
	m.page = pageDebt
	if !strings.Contains(m.holdingsView(), "i import trades") {
		t.Fatal("debt page does not offer trade import")
	}
	press(m, "i")
	if m.editor == nil || m.editor.kind != "trade import" || m.editor.id != m.snapshot.Accounts[0].ID || m.editor.fields[1].input.Value() != string(portfolio.Debt) {
		t.Fatal("debt page should open a debt trade import")
	}
	file := filepath.Join(t.TempDir(), "trades.txt")
	if err := os.WriteFile(file, []byte("LIQUIDBEES\nDate Qty. Price Age (days) P&L\n2026-09-04 4 999.50 48 2.00\n2026-09-10 6 999.90 42 0.60\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m.editor.fields[0].input.SetValue(file)
	complete(t, m, press(m, "ctrl+s"))
	hs := m.holdings()
	if len(hs) != 1 || hs[0].Kind != portfolio.Debt || hs[0].Units != 10 || hs[0].PurchaseCount != 2 {
		t.Fatalf("debt trades not imported: %+v", hs)
	}
	m.page = pageHomeLoan
	press(m, "i")
	if m.editor != nil {
		t.Fatal("loan page should not import trades")
	}
}
