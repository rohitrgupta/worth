package portfolio

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

type Kind string

const (
	Stock      Kind = "stock"
	MutualFund Kind = "mutual_fund"
	HomeLoan   Kind = "home_loan"
	Land       Kind = "land"
	Cash       Kind = "cash"
	Other      Kind = "other"
)

var Kinds = []Kind{Stock, MutualFund, HomeLoan, Land, Cash, Other}

type Account struct {
	ID          int64
	Name        string
	Institution string
	Reference   string
	Notes       string
}

type Holding struct {
	ID           int64
	AccountID    int64
	Name         string
	Kind         Kind
	Symbol       string
	Units        float64
	Price        float64
	AsOf         string
	AnnualReturn float64
	MonthlyFlow  float64
	Notes        string
}

// Bare stock tickers default to NSE; BSE codes must be explicitly qualified.
func PriceSymbol(kind Kind, symbol string) string {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" || strings.Contains(symbol, ":") {
		return symbol
	}
	switch kind {
	case Stock:
		return "NSE:" + symbol
	case MutualFund:
		return "AMFI:" + symbol
	default:
		return symbol
	}
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (h Holding) Validate() error {
	if h.AccountID <= 0 || strings.TrimSpace(h.Name) == "" {
		return errors.New("account and holding name are required")
	}
	validKind := false
	for _, k := range Kinds {
		if h.Kind == k {
			validKind = true
		}
	}
	if !validKind {
		return fmt.Errorf("unsupported holding kind %q", h.Kind)
	}
	for _, v := range []float64{h.Units, h.Price, h.AnnualReturn, h.MonthlyFlow} {
		if !finite(v) {
			return errors.New("amounts must be finite numbers")
		}
	}
	if h.Units <= 0 || h.Price < 0 || h.MonthlyFlow < 0 {
		return errors.New("units must be positive; price and monthly flow cannot be negative")
	}
	if !finite(h.Units * h.Price) {
		return errors.New("holding value is too large")
	}
	if h.AnnualReturn <= -100 || h.AnnualReturn > 100 {
		return errors.New("annual return/loan interest must be greater than -100 and at most 100 percent")
	}
	if h.Kind == HomeLoan && h.AnnualReturn < 0 {
		return errors.New("loan interest cannot be negative")
	}
	if h.Kind == Stock || h.Kind == MutualFund {
		if strings.TrimSpace(h.Symbol) == "" {
			return errors.New("stocks and mutual funds require a price identifier")
		}
	}
	if _, err := time.Parse(time.DateOnly, h.AsOf); err != nil {
		return errors.New("valuation date must be YYYY-MM-DD")
	}
	return nil
}

func (h Holding) Value() float64 {
	v := h.Units * h.Price
	if h.Kind == HomeLoan {
		return -v
	}
	return v
}

type Projection struct {
	Year        int
	Assets      float64
	Liabilities float64
	NetWorth    float64
}

// Project applies end-of-month contributions. Loan rates are nominal annual
// interest divided by 12; investment returns are effective annual returns.
func Project(holdings []Holding, years int) ([]Projection, error) {
	if years < 1 || years > 50 {
		return nil, errors.New("projection horizon must be 1 to 50 years")
	}
	balances := make([]float64, len(holdings))
	for i, h := range holdings {
		if err := h.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", h.Name, err)
		}
		balances[i] = h.Units * h.Price
	}
	points := make([]Projection, 0, years+1)
	for month := 0; month <= years*12; month++ {
		if month > 0 {
			for i, h := range holdings {
				if h.Kind == HomeLoan {
					balances[i] = math.Max(0, balances[i]*(1+h.AnnualReturn/1200)-h.MonthlyFlow)
				} else {
					balances[i] = balances[i]*math.Pow(1+h.AnnualReturn/100, 1.0/12) + h.MonthlyFlow
				}
				if !finite(balances[i]) {
					return nil, fmt.Errorf("projection overflow for %s", h.Name)
				}
			}
		}
		if month%12 == 0 {
			p := Projection{Year: month / 12}
			for i, h := range holdings {
				if h.Kind == HomeLoan {
					p.Liabilities += balances[i]
				} else {
					p.Assets += balances[i]
				}
			}
			p.NetWorth = p.Assets - p.Liabilities
			if !finite(p.Assets) || !finite(p.Liabilities) || !finite(p.NetWorth) {
				return nil, errors.New("projected totals exceed numeric range")
			}
			points = append(points, p)
		}
	}
	return points, nil
}

func INR(value float64) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	s := fmt.Sprintf("%.2f", value)
	parts := strings.SplitN(s, ".", 2)
	digits := parts[0]
	if len(digits) > 3 {
		tail := digits[len(digits)-3:]
		head := digits[:len(digits)-3]
		groups := []string{tail}
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		if head != "" {
			groups = append([]string{head}, groups...)
		}
		digits = strings.Join(groups, ",")
	}
	return sign + "INR " + digits + "." + parts[1]
}
