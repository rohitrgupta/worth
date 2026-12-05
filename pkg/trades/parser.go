package trades

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"worth/pkg/portfolio"
)

type Row struct {
	Symbol string
	Date   string
	Units  float64
	Price  float64
}

// Parse reads one or more ticker/header/lot blocks copied from a broker.
func Parse(data []byte) ([]Row, error) {
	if len(data) > 8<<20 {
		return nil, fmt.Errorf("trade file exceeds 8 MiB")
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 64<<10)
	var out []Row
	symbol := ""
	header := false
	blockRows := 0
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if text == "" {
			continue
		}
		fields := strings.Fields(text)
		if len(fields) == 1 {
			if symbol != "" && (!header || blockRows == 0) {
				return nil, fmt.Errorf("line %d: previous ticker has no purchase rows", line)
			}
			symbol = strings.ToUpper(text)
			for _, r := range symbol {
				if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(":&-_.", r)) {
					return nil, fmt.Errorf("line %d: invalid ticker", line)
				}
			}
			header = false
			blockRows = 0
			continue
		}
		if symbol == "" {
			return nil, fmt.Errorf("line %d: expected ticker before header", line)
		}
		if !header {
			if len(fields) != 6 || !strings.EqualFold(fields[0], "Date") || !strings.EqualFold(fields[1], "Qty.") || !strings.EqualFold(fields[2], "Price") || fields[3] != "Age" || fields[4] != "(days)" || fields[5] != "P&L" {
				return nil, fmt.Errorf("line %d: expected Date Qty. Price Age (days) P&L header", line)
			}
			header = true
			continue
		}
		if len(fields) != 5 {
			return nil, fmt.Errorf("line %d: expected date, quantity, price, age and P&L", line)
		}
		number := func(s string) (float64, error) { return strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64) }
		units, err := number(fields[1])
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid quantity", line)
		}
		price, err := number(fields[2])
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid purchase price", line)
		}
		p := portfolio.Purchase{HoldingID: 1, Date: fields[0], Units: units, Price: price}
		if err := p.Validate(); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		out = append(out, Row{Symbol: symbol, Date: p.Date, Units: units, Price: price})
		blockRows++
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 || blockRows == 0 {
		return nil, fmt.Errorf("trade file must contain a ticker, header and purchase rows")
	}
	return out, nil
}
