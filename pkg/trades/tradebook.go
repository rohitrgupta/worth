package trades

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"worth/pkg/portfolio"
)

type TradebookRow struct {
	Name, Symbol, Date, Exchange, Segment, TradeID, ExecutionTime string
	Sale                                                          bool
	Units, Price                                                  float64
	Kind                                                          portfolio.Kind
}

func csvRecords(data []byte, required ...string) ([][]string, map[string]int, error) {
	if len(data) > 8<<20 {
		return nil, nil, fmt.Errorf("CSV file exceeds 8 MiB")
	}
	r := csv.NewReader(bytes.NewReader(data))
	header, err := r.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("read CSV header: %w", err)
	}
	columns := make(map[string]int)
	for i, value := range header {
		name := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(value, "\ufeff")))
		if _, ok := columns[name]; ok {
			return nil, nil, fmt.Errorf("duplicate CSV column %q", name)
		}
		columns[name] = i
	}
	for _, name := range required {
		if _, ok := columns[name]; !ok {
			return nil, nil, fmt.Errorf("missing CSV column %q", name)
		}
	}
	rows, err := r.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("read CSV: %w", err)
	}
	return rows, columns, nil
}

// ParseFundMapping maps tradebook ISINs to AMFI scheme codes.
func ParseFundMapping(data []byte) (map[string]string, error) {
	rows, cols, err := csvRecords(data, "isin", "amfi")
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for i, row := range rows {
		isin := strings.ToUpper(strings.TrimSpace(row[cols["isin"]]))
		code := strings.TrimSpace(row[cols["amfi"]])
		if isin == "" || code == "" || strings.Trim(code, "0123456789") != "" {
			return nil, fmt.Errorf("mapping record %d: ISIN and numeric AMFI scheme code required", i+2)
		}
		if _, ok := result[isin]; ok {
			return nil, fmt.Errorf("mapping record %d: duplicate ISIN %s", i+2, isin)
		}
		result[isin] = "AMFI:" + code
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("fund mapping is empty")
	}
	return result, nil
}

// ParseTradebook reads EQ or MF tradebook CSVs, including buys and sells.
func ParseTradebook(data []byte, fundMapping map[string]string) ([]TradebookRow, error) {
	return ParseTradebookWithResolver(data, func(isin string) (string, error) {
		symbol := fundMapping[isin]
		if symbol == "" {
			return "", fmt.Errorf("no AMFI mapping for ISIN %s", isin)
		}
		return symbol, nil
	})
}

// ParseTradebookWithResolver resolves MF ISINs as each trade is parsed.
func ParseTradebookWithResolver(data []byte, resolve func(string) (string, error)) ([]TradebookRow, error) {
	rows, cols, err := csvRecords(data, "symbol", "isin", "trade_date", "exchange", "segment", "series", "trade_type", "auction", "quantity", "price", "trade_id", "order_execution_time")
	if err != nil {
		return nil, err
	}
	var result []TradebookRow
	for i, row := range rows {
		get := func(name string) string { return strings.TrimSpace(row[cols[name]]) }
		t := TradebookRow{Name: get("symbol"), Date: get("trade_date"), Exchange: strings.ToUpper(get("exchange")), Segment: strings.ToUpper(get("segment")), TradeID: get("trade_id"), ExecutionTime: get("order_execution_time")}
		if t.Name == "" || t.TradeID == "" || get("isin") == "" {
			return nil, fmt.Errorf("tradebook record %d: symbol, ISIN and trade ID are required", i+2)
		}
		if !strings.EqualFold(get("auction"), "false") {
			return nil, fmt.Errorf("tradebook record %d: only non-auction trades are supported", i+2)
		}
		executed, err := time.Parse("2006-01-02T15:04:05", t.ExecutionTime)
		if err != nil {
			return nil, fmt.Errorf("tradebook record %d: invalid execution time: %v", i+2, err)
		}
		t.Date = executed.Format(time.DateOnly)
		switch t.Segment {
		case "EQ":
			if t.Exchange != "NSE" || !strings.EqualFold(get("series"), "EQ") {
				return nil, fmt.Errorf("tradebook record %d: only NSE EQ-series trades are supported; BSE requires a security code", i+2)
			}
			t.Kind = portfolio.Stock
			t.Symbol = portfolio.PriceSymbol(t.Kind, t.Name)
			for _, r := range strings.ToUpper(t.Name) {
				if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("&-_.", r)) {
					return nil, fmt.Errorf("tradebook record %d: invalid NSE ticker", i+2)
				}
			}
		case "MF":
			if t.Exchange != "BSE" && t.Exchange != "NSE" {
				return nil, fmt.Errorf("tradebook record %d: unsupported MF exchange", i+2)
			}
			t.Kind = portfolio.MutualFund
			isin := strings.ToUpper(get("isin"))
			t.Symbol, err = resolve(isin)
			if err != nil {
				return nil, fmt.Errorf("tradebook record %d: %w", i+2, err)
			}
		default:
			return nil, fmt.Errorf("tradebook record %d: unsupported segment %q", i+2, t.Segment)
		}
		switch strings.ToLower(get("trade_type")) {
		case "buy":
		case "sell":
			t.Sale = true
		default:
			return nil, fmt.Errorf("tradebook record %d: trade type must be buy or sell", i+2)
		}
		t.Units, err = strconv.ParseFloat(get("quantity"), 64)
		if err != nil {
			return nil, fmt.Errorf("tradebook record %d: invalid quantity", i+2)
		}
		t.Price, err = strconv.ParseFloat(get("price"), 64)
		if err != nil {
			return nil, fmt.Errorf("tradebook record %d: invalid price", i+2)
		}
		if err := (portfolio.Purchase{HoldingID: 1, Date: t.Date, Units: t.Units, Price: t.Price}).Validate(); err != nil {
			return nil, fmt.Errorf("tradebook record %d: %w", i+2, err)
		}
		result = append(result, t)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("tradebook contains no trades")
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].ExecutionTime < result[j].ExecutionTime })
	return result, nil
}
