package portfolio

import (
	"math"
	"testing"
)

func TestPriceSymbol(t *testing.T) {
	for _, tc := range []struct {
		kind        Kind
		input, want string
	}{
		{Stock, " aavas ", "NSE:AAVAS"},
		{Stock, "bse:500325", "BSE:500325"},
		{MutualFund, "120503", "AMFI:120503"},
		{MutualFund, "amfi:120503", "AMFI:120503"},
		{UnlistedStock, " acme ", "ACME"},
		{Cash, "", ""},
		{Stock, "", ""},
	} {
		if got := PriceSymbol(tc.kind, tc.input); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}

func validHolding(kind Kind) Holding {
	return Holding{AccountID: 1, Name: "Test", Kind: kind, Symbol: "NSE:TEST", Units: 1, Price: 1000, AsOf: "2026-10-19"}
}

func TestProject(t *testing.T) {
	asset := validHolding(Stock)
	asset.AnnualReturn = 12
	loan := validHolding(HomeLoan)
	loan.Price = 1200
	loan.MonthlyFlow = 100
	points, err := Project([]Holding{asset, loan}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 3 {
		t.Fatalf("got %d points", len(points))
	}
	if points[0].NetWorth != -200 {
		t.Fatalf("initial: %+v", points[0])
	}
	if math.Abs(points[1].Assets-1120) > 1e-7 || points[1].Liabilities != 0 {
		t.Fatalf("year 1: %+v", points[1])
	}
	if points[2].Liabilities != 0 {
		t.Fatal("paid-off loan went negative")
	}
}

func TestContributionsAndInterest(t *testing.T) {
	h := validHolding(Cash)
	h.MonthlyFlow = 100
	p, err := Project([]Holding{h}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if p[1].Assets != 2200 {
		t.Fatalf("zero-return contributions: %+v", p[1])
	}
	h.Kind = HomeLoan
	h.AnnualReturn = 12
	h.MonthlyFlow = 0
	p, err = Project([]Holding{h}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(p[1].Liabilities-1000*math.Pow(1.01, 12)) > 1e-7 {
		t.Fatalf("loan interest: %+v", p[1])
	}
	h.Kind = Stock
	h.AnnualReturn = -50
	p, err = Project([]Holding{h}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(p[1].Assets-500) > 1e-7 {
		t.Fatalf("negative return: %+v", p[1])
	}
}

func TestValidation(t *testing.T) {
	for _, mutate := range []func(*Holding){
		func(h *Holding) { h.Units = 0 }, func(h *Holding) { h.Price = -1 },
		func(h *Holding) { h.Price = math.NaN() }, func(h *Holding) { h.MonthlyFlow = math.Inf(1) },
		func(h *Holding) { h.AnnualReturn = -100 }, func(h *Holding) { h.AsOf = "bad" },
		func(h *Holding) { h.Kind = "invalid" }, func(h *Holding) { h.Symbol = "" },
		func(h *Holding) { h.Kind = HomeLoan; h.AnnualReturn = -1 },
	} {
		h := validHolding(Stock)
		mutate(&h)
		if h.Validate() == nil {
			t.Fatalf("accepted invalid holding: %+v", h)
		}
	}
	for _, years := range []int{0, 51} {
		if _, err := Project(nil, years); err == nil {
			t.Fatalf("accepted %d years", years)
		}
	}
}

func TestINR(t *testing.T) {
	for value, want := range map[float64]string{0: "INR 0.00", 12345678.9: "INR 1,23,45,678.90", -1234.5: "-INR 1,234.50", 999.999: "INR 1,000.00"} {
		if got := INR(value); got != want {
			t.Errorf("INR(%v)=%s, want %s", value, got, want)
		}

	}
}

func TestInvestmentGain(t *testing.T) {
	for _, kind := range []Kind{Stock, MutualFund, Gold, Silver, Debt} {
		h := validHolding(kind)
		if _, known := h.GainPercent(); known {
			t.Fatal("unknown purchase cost has a gain")
		}
		h.PurchaseCount = 2
		h.Units = 10
		h.Cost = 8000
		pct, known := h.GainPercent()
		if !known || pct != 25 {
			t.Fatalf("kind %s gain %v", kind, pct)
		}
		h.Price = 600
		pct, _ = h.GainPercent()
		if pct != -25 {
			t.Fatalf("loss %v", pct)
		}
		h.Price = 800
		pct, _ = h.GainPercent()
		if pct != 0 {
			t.Fatalf("flat %v", pct)
		}
		if UnlistedStock.Investment() {
			t.Fatal("unlisted stocks must not use market-price workflows")
		}
	}
}
