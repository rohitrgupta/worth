package market

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"worth/pkg/portfolio"
	"worth/pkg/storage"
)

const MaxFileSize = 64 << 20
const AMFIURL = "https://portal.amfiindia.com/spages/NAVAll.txt"
const NSEReportsURL = "https://www.nseindia.com/all-reports"
const BSEReportsURL = "https://www.bseindia.com/markets/MarketInfo/BhavCopy.aspx"

type Report struct {
	Prices       []storage.Price
	FundMappings []storage.FundMapping
	Skipped      int
	InvalidISINs int
}

func NSEURL(date string) (string, error) {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return "", errors.New("NSE date must be YYYY-MM-DD")
	}
	return "https://nsearchives.nseindia.com/content/cm/BhavCopy_NSE_CM_0_0_0_" + d.Format("20060102") + "_F_0000.csv.zip", nil
}

func Download(ctx context.Context, address string) ([]byte, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("download URL must be HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "worth/1.0")
	client := &http.Client{Timeout: 45 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %w; download manually from %s", err, NSEReportsURL)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download HTTP %d; NSE may block automated access or no report exists for that date; use %s or %s", resp.StatusCode, NSEReportsURL, BSEReportsURL)
	}
	return readLimited(resp.Body)
}

func readLimited(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileSize {
		return nil, errors.New("price file exceeds 64 MiB limit")
	}
	return data, nil
}

func ReadFile(filename string) ([]byte, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readLimited(f)
}

func Parse(data []byte) (Report, error) {
	if len(data) > MaxFileSize {
		return Report{}, errors.New("price file exceeds 64 MiB limit")
	}
	if bytes.HasPrefix(data, []byte("PK")) {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return Report{}, fmt.Errorf("read ZIP: %w", err)
		}
		var candidates []*zip.File
		for _, f := range z.File {
			if !f.FileInfo().IsDir() && strings.EqualFold(path.Ext(f.Name), ".csv") {
				candidates = append(candidates, f)
			}
		}
		if len(candidates) != 1 {
			return Report{}, errors.New("ZIP must contain exactly one bhav CSV file")
		}
		r, err := candidates[0].Open()
		if err != nil {
			return Report{}, err
		}
		content, err := readLimited(r)
		r.Close()
		if err != nil {
			return Report{}, err
		}
		return Parse(content)
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	first, _, _ := strings.Cut(text, "\n")
	if strings.Contains(first, "Scheme Code;") {
		return parseAMFI(text)
	}
	return parseCSV(text)
}

func normalize(s string) string {
	return strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(s, "\ufeff")))
}

func parseDate(s string) (string, error) {
	for _, layout := range []string{time.DateOnly, "02-Jan-2006", "02-Jan-06", "02/01/2006", "02-01-2006", "20060102"} {
		if d, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return d.Format(time.DateOnly), nil
		}
	}
	return "", fmt.Errorf("unsupported price date %q", s)
}

func priceValue(s string) (float64, error) {
	p, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
	if err != nil || p < 0 || p != p || p > 1e15 {
		return 0, fmt.Errorf("invalid price %q", s)
	}
	return p, nil
}

func parseCSV(text string) (Report, error) {
	out := Report{}
	r := csv.NewReader(strings.NewReader(text))
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return out, fmt.Errorf("read CSV header: %w", err)
	}
	cols := map[string]int{}
	for i, c := range header {
		cols[normalize(c)] = i
	}
	get := func(row []string, names ...string) string {
		for _, n := range names {
			if i, ok := cols[n]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}
	has := func(s string) bool { _, ok := cols[s]; return ok }
	format := ""
	switch {
	case has("KIND") && has("SYMBOL") && has("PRICE") && has("DATE"):
		format = "canonical"
	case has("TCKRSYMB") && has("CLSPRIC") && has("TRADDT"):
		format = "udiff"
	case has("SYMBOL") && has("CLOSE") && has("TIMESTAMP"):
		format = "nse-legacy"
	case has("SC_CODE") && has("CLOSE") && has("DATE"):
		format = "bse-legacy"
	default:
		return out, errors.New("unrecognized CSV: use NSE/BSE bhavcopy, AMFI NAVAll.txt, or kind,symbol,price,date CSV (legacy BSE files require a DATE column)")
	}
	for line := 2; ; line++ {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Report{}, fmt.Errorf("CSV record %d: %w", line, err)
		}
		if len(row) != len(header) {
			return Report{}, fmt.Errorf("CSV record %d: expected %d columns, got %d", line, len(header), len(row))
		}
		p := storage.Price{Kind: portfolio.Stock, Source: format}
		var rawPrice, rawDate string
		switch format {
		case "canonical":
			p.Kind = portfolio.Kind(strings.ToLower(get(row, "KIND")))
			p.Kind = p.Kind.PriceKind()
			p.Symbol = portfolio.PriceSymbol(p.Kind, get(row, "SYMBOL"))
			p.Source = "csv"
			rawPrice, rawDate = get(row, "PRICE"), get(row, "DATE")
			if p.Kind != portfolio.Stock && p.Kind != portfolio.MutualFund {
				return Report{}, fmt.Errorf("record %d: kind must be stock, mutual_fund, gold, silver or debt", line)
			}
		case "udiff":
			switch normalize(get(row, "SRC")) {
			case "BSE":
				if instrument := normalize(get(row, "FININSTRMTP")); instrument != "STK" {
					out.Skipped++
					continue
				}
				symbol := get(row, "FININSTRMID")
				if symbol != "" {
					p.Symbol = "BSE:" + symbol
				}
				p.Source = "bse"
			case "NSE":
				if normalize(get(row, "SCTYSRS")) != "EQ" {
					out.Skipped++
					continue
				}
				symbol := normalize(get(row, "TCKRSYMB"))
				if symbol != "" {
					p.Symbol = "NSE:" + symbol
				}
				p.Source = "nse"
			default:
				return Report{}, fmt.Errorf("record %d: UDiFF Src must be NSE or BSE", line)
			}
			rawPrice, rawDate = get(row, "CLSPRIC"), get(row, "TRADDT")
		case "nse-legacy":
			series := normalize(get(row, "SCTYSRS", "SERIES"))
			if series != "EQ" {
				out.Skipped++
				continue
			}
			symbol := normalize(get(row, "TCKRSYMB", "SYMBOL"))
			if symbol != "" {
				p.Symbol = "NSE:" + symbol
			}
			rawPrice, rawDate = get(row, "CLSPRIC", "CLOSE"), get(row, "TRADDT", "TIMESTAMP")
		case "bse-legacy":
			symbol := get(row, "SC_CODE")
			if symbol != "" {
				p.Symbol = "BSE:" + symbol
			}
			rawPrice, rawDate = get(row, "CLSPRIC", "CLOSE"), get(row, "TRADDT", "DATE")
		}
		if p.Symbol == "" {
			return Report{}, fmt.Errorf("record %d: missing symbol", line)
		}
		if rawPrice == "" || rawPrice == "-" || strings.EqualFold(rawPrice, "N/A") {
			out.Skipped++
			continue
		}
		p.Value, err = priceValue(rawPrice)
		if err != nil {
			return Report{}, fmt.Errorf("record %d: %w", line, err)
		}
		if p.Value == 0 {
			if format == "canonical" {
				return Report{}, fmt.Errorf("record %d: price must be greater than zero", line)
			}
			out.Skipped++
			continue
		}
		p.Date, err = parseDate(rawDate)
		if err != nil {
			return Report{}, fmt.Errorf("record %d: %w", line, err)
		}
		out.Prices = append(out.Prices, p)
	}
	if len(out.Prices) == 0 {
		return out, errors.New("no usable equity prices in file")
	}
	return out, nil
}

func parseAMFI(text string) (Report, error) {
	out := Report{}
	lines := strings.Split(text, "\n")
	header := strings.Split(strings.TrimSpace(lines[0]), ";")
	cols := map[string]int{}
	for i, c := range header {
		cols[normalize(c)] = i
	}
	nav, ok := cols["NET ASSET VALUE"]
	if !ok {
		return out, errors.New("AMFI header is missing Net Asset Value")
	}
	date, ok := cols["DATE"]
	if !ok {
		return out, errors.New("AMFI header is missing Date")
	}
	isinColumns := []int{}
	for _, name := range []string{"ISIN DIV PAYOUT/ ISIN GROWTH", "ISIN DIV REINVESTMENT"} {
		if col, ok := cols[name]; ok {
			isinColumns = append(isinColumns, col)
		}
	}
	for i, line := range lines[1:] {
		row := strings.Split(strings.TrimSpace(line), ";")
		if len(row) == 1 {
			continue
		} // AMFI category and fund-house headings.
		if len(row) != len(header) {
			return Report{}, fmt.Errorf("AMFI line %d: invalid column count", i+2)
		}
		if _, err := strconv.ParseUint(row[0], 10, 64); err != nil {
			return Report{}, fmt.Errorf("AMFI line %d: invalid scheme code", i+2)
		}
		for _, col := range isinColumns {
			isin := normalize(row[col])
			if isin == "" || isin == "-" || isin == "N.A." || isin == "N/A" {
				continue
			}
			if len(isin) != 12 || strings.Trim(isin, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
				out.InvalidISINs++
				continue
			}
			out.FundMappings = append(out.FundMappings, storage.FundMapping{ISIN: isin, Symbol: "AMFI:" + row[0]})
		}
		if row[nav] == "" || row[nav] == "N.A." || row[nav] == "-" {
			out.Skipped++
			continue
		}
		v, err := priceValue(row[nav])
		if err != nil {
			return Report{}, fmt.Errorf("AMFI line %d: %w", i+2, err)
		}
		if v == 0 {
			out.Skipped++
			continue
		}
		d, err := parseDate(row[date])
		if err != nil {
			return Report{}, fmt.Errorf("AMFI line %d: %w", i+2, err)
		}
		out.Prices = append(out.Prices, storage.Price{Kind: portfolio.MutualFund, Symbol: "AMFI:" + row[0], Value: v, Date: d, Source: "amfi"})
	}
	if len(out.Prices) == 0 {
		return out, errors.New("no usable AMFI NAVs found")
	}
	return out, nil
}

func Import(ctx context.Context, store *storage.Store, data []byte) (string, error) {
	report, err := Parse(data)
	if err != nil {
		return "", err
	}
	result, err := store.ApplyPricesAndFundMappings(ctx, report.Prices, report.FundMappings)
	if err != nil {
		return "", err
	}
	text := fmt.Sprintf("Stored %d prices; updated %d holdings; skipped %d non-EQ/unavailable records. Older prices do not replace newer valuations.", len(report.Prices), result.Updated, report.Skipped)
	if len(report.FundMappings) > 0 || report.InvalidISINs > 0 {
		text += fmt.Sprintf("\nProcessed %d AMFI ISIN mappings; skipped %d invalid ISIN values.", len(report.FundMappings), report.InvalidISINs)
	}
	text += fmt.Sprintf("\nHoldings with newer valuations: %d; market holdings without a matching price in this import: %d.", result.Newer, len(result.Unmatched))
	if len(result.Unmatched) > 0 {
		text += "\nNo price for: " + strings.Join(result.Unmatched, ", ") + ". Check kind, identifier, exchange and NSE EQ series."
	}
	snapshot, err := store.Snapshot(ctx)
	if err != nil {
		return "", err
	}
	if len(snapshot.Holdings) == 0 {
		text += "\nThis database has no holdings. Check -db: without -db the TUI uses the user config database, not ./worth.db. Stored prices will apply when a matching holding is saved with an eligible valuation date."
	}
	return text, nil
}
