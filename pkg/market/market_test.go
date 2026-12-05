package market

import (
	"archive/zip"
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

func TestImportDiagnostics(t *testing.T) {
	ctx := context.Background()
	s, err := storage.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SaveAccount(ctx, portfolio.Account{Name: "Broker"}); err != nil {
		t.Fatal(err)
	}
	for _, h := range []portfolio.Holding{
		{AccountID: 1, Name: "Matched", Kind: portfolio.Stock, Symbol: "AAVAS", Units: 2, Price: 1190.8, AsOf: "2026-10-21"},
		{AccountID: 1, Name: "Newer", Kind: portfolio.Stock, Symbol: "ABCAPITAL", Units: 1, Price: 370, AsOf: "2026-10-22"},
		{AccountID: 1, Name: "Missing", Kind: portfolio.Stock, Symbol: "MISSING", Units: 1, Price: 100, AsOf: "2026-10-21"},
	} {
		if err := s.SaveHolding(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, err := z.Create("bhav.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write([]byte("TradDt,Src,FinInstrmTp,FinInstrmId,TckrSymb,SctySrs,ClsPric\n2026-10-21,NSE,STK,1,AAVAS,EQ,1180.80\n2026-10-21,NSE,STK,2,ABCAPITAL,EQ,367\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	text, err := Import(ctx, s, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"updated 1 holdings", "newer valuations: 1", "matching price in this import: 1", "NSE:MISSING"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range snap.Holdings {
		if h.Name == "Matched" && (h.Price != 1180.8 || h.Value() != 2361.6) {
			t.Fatalf("%+v", h)
		}
		if h.Name == "Newer" && h.Price != 370 {
			t.Fatal("newer manual valuation overwritten")
		}
	}
}

func TestFormats(t *testing.T) {
	for _, tc := range []struct {
		name, data, symbol string
		value              float64
		skipped            int
	}{
		{"nse-legacy", "\ufeffSYMBOL,SERIES,CLOSE,TIMESTAMP\nRELIANCE,EQ,1400.5,19-Oct-2026\nTEST,BE,2,19-Oct-2026\n", "NSE:RELIANCE", 1400.5, 1},
		{"nse-udiff", "TradDt,Src,FinInstrmTp,FinInstrmId,TckrSymb,SctySrs,ClsPric\n2026-10-19,NSE,STK,2885,RELIANCE,EQ,1400.50\n", "NSE:RELIANCE", 1400.5, 0},
		{"bse-udiff", "TradDt,Src,FinInstrmTp,FinInstrmId,TckrSymb,SctySrs,ClsPric\n2026-10-19,BSE,STK,500002,ABB,A,6951.85\n", "BSE:500002", 6951.85, 0},
		{"bse-legacy", "SC_CODE,SC_NAME,CLOSE,DATE\n500325,RELIANCE,1400.5,19/10/2026\n", "BSE:500325", 1400.5, 0},
		{"canonical", "kind,symbol,price,date\nstock,nse:reliance,1400.5,2026-10-19\n", "NSE:RELIANCE", 1400.5, 0},
		{"amfi-six", "Scheme Code;ISIN Div Payout/ ISIN Growth;ISIN Div Reinvestment;Scheme Name;Net Asset Value;Date\n\nOpen Ended Schemes\nFund House\n120503;INF123;-;Fund;99.50;19-Oct-2026\n", "AMFI:120503", 99.5, 0},
		{"amfi-eight", "Scheme Code;ISIN Div Payout/ ISIN Growth;ISIN Div Reinvestment;Scheme Name;Plan;Option;Net Asset Value;Date\r\n135762;INF846K01WO1;-;Axis Children's Fund;Direct Plan;Growth Option;29.1407;19-Oct-2026\r\n", "AMFI:135762", 29.1407, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Parse([]byte(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Prices) != 1 || r.Skipped != tc.skipped {
				t.Fatalf("%+v", r)
			}
			p := r.Prices[0]
			if p.Symbol != tc.symbol || p.Value != tc.value || p.Date != "2026-10-19" {
				t.Fatalf("%+v", p)
			}
		})
	}
}

func TestZIP(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create("bhav.csv")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.Write([]byte("kind,symbol,price,date\nstock,NSE:TEST,100,2026-10-19\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := Parse(buf.Bytes())
	if err != nil || len(r.Prices) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := Parse([]byte("PKgarbage")); err == nil {
		t.Fatal("accepted broken ZIP")
	}
}

func TestUnavailableSourcePrices(t *testing.T) {
	for _, data := range []string{
		"Scheme Code;ISIN Div Payout/ ISIN Growth;ISIN Div Reinvestment;Scheme Name;Net Asset Value;Date\n120503;INF123;-;Fund;99.50;19-Oct-2026\n100001;INF456;-;Unavailable;0.0000;19-Oct-2026\n",
		"TradDt,Src,FinInstrmTp,FinInstrmId,TckrSymb,SctySrs,ClsPric\n2026-10-19,NSE,STK,2885,RELIANCE,EQ,1400.50\n2026-10-19,NSE,STK,1000,UNAVAILABLE,EQ,0\n",
	} {
		r, err := Parse([]byte(data))
		if err != nil || len(r.Prices) != 1 || r.Skipped != 1 {
			t.Fatalf("report %+v: %v", r, err)
		}
	}
}

func TestAMFIMappingsPersistAndResolveTradebooks(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "worth.db")
	s, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccount(ctx, portfolio.Account{Name: "Broker"}); err != nil {
		t.Fatal(err)
	}
	nav := "Scheme Code;ISIN Div Payout/ ISIN Growth;ISIN Div Reinvestment;Scheme Name;Net Asset Value;Date\n" +
		"123456;INF000000001;INF000000002;Fund;100;01-Jan-2026\n" +
		"123457;INF000000003;-;Unavailable;N.A.;01-Jan-2026\n"
	if _, err := Import(ctx, s, []byte(nav)); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveHolding(ctx, portfolio.Holding{AccountID: 1, Name: "Unavailable", Kind: portfolio.MutualFund, Symbol: "123457", Units: 1, Price: 50, AsOf: "2026-01-01"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	header := "symbol,isin,trade_date,exchange,segment,series,trade_type,auction,quantity,price,trade_id,order_id,order_execution_time\n"
	book := header +
		"Fund,INF000000002,2026-01-01,BSE,MF,,buy,false,1,100,1,1,2026-01-01T00:00:00\n" +
		"Unavailable,INF000000003,2026-01-01,BSE,MF,,buy,false,1,50,2,2,2026-01-01T00:00:00\n"
	if _, err := s.ImportTradebook(ctx, 1, []byte(book), nil); err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Snapshot(ctx)
	if err != nil || len(snapshot.Holdings) != 2 || len(snapshot.Purchases) != 2 {
		t.Fatalf("holdings and purchases: %+v %v", snapshot, err)
	}
	// A later report may associate the same ISIN with a different scheme.
	conflict := "Scheme Code;ISIN Div Payout/ ISIN Growth;ISIN Div Reinvestment;Scheme Name;Net Asset Value;Date\n" +
		"123458;INF000000002;-;Different fund;200;02-Jan-2026\n"
	if _, err := Import(ctx, s, []byte(conflict)); err != nil {
		t.Fatal(err)
	}
	one := header + "Fund,INF000000002,2026-01-01,BSE,MF,,buy,false,1,100,1,1,2026-01-01T00:00:00\n"
	if _, err := s.ImportTradebook(ctx, 1, []byte(one), nil); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ambiguous ISIN accepted: %v", err)
	}
	if _, err := s.ImportTradebook(ctx, 1, []byte(one), map[string]string{"INF000000002": "AMFI:123456"}); err != nil {
		t.Fatalf("explicit mapping did not override ambiguity: %v", err)
	}
}

func TestInvalidFiles(t *testing.T) {
	for _, data := range []string{
		"<html>Access denied</html>", "", "name,value\nfoo,1\n",
		"kind,symbol,price,date\nstock,NSE:X,NaN,2026-10-19\n",
		"kind,symbol,price,date\nstock,NSE:X,0,2026-10-19\n",
		"kind,symbol,price,date\nstock,NSE:X,1,bad\n",
		"kind,symbol,price,date\nland,X,1,2026-10-19\n",
		"kind,symbol,price,date\nstock,,1,2026-10-19\n",
		"kind,symbol,price,date\nstock,X,1\n",
		"TradDt,Src,TckrSymb,SctySrs,ClsPric\n2026-10-19,UNKNOWN,X,EQ,1\n",
		"SC_CODE,CLOSE\n500325,100\n",
	} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Fatalf("accepted %q", data)
		}
	}
}

func TestDownloadValidation(t *testing.T) {
	for _, u := range []string{"http://example.com/file", "file:///etc/passwd", "not a url"} {
		if _, err := Download(context.Background(), u); err == nil {
			t.Fatalf("accepted %q", u)
		}
	}
	address, err := NSEURL("2026-10-19")
	if err != nil || !strings.HasSuffix(address, "20261019_F_0000.csv.zip") {
		t.Fatalf("%s %v", address, err)
	}
	if _, err := NSEURL("bad"); err == nil {
		t.Fatal("accepted invalid date")
	}
}
