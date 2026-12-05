package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"worth/pkg/portfolio"
	"worth/pkg/trades"
)

func tradeHolding(ctx context.Context, tx *sql.Tx, accountID int64, kind portfolio.Kind, symbol, name string) (int64, bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,kind,symbol FROM holdings WHERE account_id=?`, accountID)
	if err != nil {
		return 0, false, err
	}
	var id int64
	for rows.Next() {
		var candidate int64
		var candidateKind portfolio.Kind
		var candidateSymbol string
		if err := rows.Scan(&candidate, &candidateKind, &candidateSymbol); err != nil {
			rows.Close()
			return 0, false, err
		}
		if candidateKind.Investment() && candidateKind.PriceKind() == kind.PriceKind() && portfolio.PriceSymbol(candidateKind, candidateSymbol) == symbol {
			if id != 0 {
				rows.Close()
				return 0, false, fmt.Errorf("multiple holdings match %s in account %d; resolve duplicates before importing", symbol, accountID)
			}
			id = candidate
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil || id != 0 {
		return id, false, err
	}
	var value float64
	var date, source string
	err = tx.QueryRowContext(ctx, `SELECT price,date,source FROM prices WHERE kind=? AND symbol=? ORDER BY date DESC LIMIT 1`, kind.PriceKind(), symbol).Scan(&value, &date, &source)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("no cached market price for %s; import bhavcopy/NAV prices first or create the holding manually", symbol)
	}
	if err != nil {
		return 0, false, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO holdings(account_id,name,kind,symbol,units,price,as_of,annual_return,monthly_flow,notes) VALUES(?,?,?,?,0,?,?,0,0,'')`, accountID, name, kind, symbol, value, date)
	if err != nil {
		return 0, false, err
	}
	id, err = res.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO valuations(holding_id,date,price,source) VALUES(?,?,?,?)", id, date, value, source); err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// ImportTradebook atomically imports trades and remembers their broker IDs.
func (s *Store) ImportTradebook(ctx context.Context, accountID int64, data []byte, mapping map[string]string) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE id=?", accountID).Scan(&exists); err != nil {
		return "", fmt.Errorf("select an existing account: %w", err)
	}
	resolver := func(isin string) (string, error) {
		if symbol := mapping[isin]; symbol != "" {
			return symbol, nil
		}
		rows, err := tx.QueryContext(ctx, "SELECT symbol FROM fund_isins WHERE isin=? ORDER BY symbol", isin)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		var symbols []string
		for rows.Next() {
			var symbol string
			if err := rows.Scan(&symbol); err != nil {
				return "", err
			}
			symbols = append(symbols, symbol)
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		switch len(symbols) {
		case 0:
			return "", fmt.Errorf("no AMFI mapping for ISIN %s; import NAVAll.txt or provide -mf-map", isin)
		case 1:
			return symbols[0], nil
		default:
			return "", fmt.Errorf("ambiguous AMFI mapping for ISIN %s (%s); provide -mf-map", isin, strings.Join(symbols, ", "))
		}
	}
	records, err := trades.ParseTradebookWithResolver(data, resolver)
	if err != nil {
		return "", err
	}
	type holdingKey struct{ kind, symbol string }
	holdings := map[holdingKey]int64{}
	touched := map[int64]bool{}
	buys, sells, skipped, created := 0, 0, 0, 0
	for _, row := range records {
		var holdingID int64
		var date, executionTime string
		var units, price float64
		var sale bool
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(p.holding_id,s.holding_id), COALESCE(p.date,s.date),
 COALESCE(p.units,s.units), COALESCE(p.price,s.price), t.sale_id IS NOT NULL, t.execution_time
 FROM tradebook_imports t LEFT JOIN purchases p ON p.id=t.purchase_id LEFT JOIN sales s ON s.id=t.sale_id
 WHERE t.account_id=? AND t.exchange=? AND t.segment=? AND t.trade_id=?`,
			accountID, row.Exchange, row.Segment, row.TradeID).Scan(&holdingID, &date, &units, &price, &sale, &executionTime)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		key := holdingKey{string(row.Kind.PriceKind()), row.Symbol}
		id, ok := holdings[key]
		if !ok {
			var newHolding bool
			id, newHolding, err = tradeHolding(ctx, tx, accountID, row.Kind, row.Symbol, row.Name)
			if err != nil {
				return "", err
			}
			if newHolding {
				created++
			}
			holdings[key] = id
		}
		if holdingID != 0 {
			if holdingID != id || date != row.Date || units != row.Units || price != row.Price || sale != row.Sale || executionTime != row.ExecutionTime {
				return "", fmt.Errorf("trade %s/%s/%s differs from the imported record; resolve it before importing", row.Exchange, row.Segment, row.TradeID)
			}
			skipped++
			continue
		}
		// Existing untracked records may be the same broker trade. Do not silently duplicate them.
		var count int
		if row.Sale {
			err = tx.QueryRowContext(ctx, `SELECT count(*) FROM sales s WHERE s.holding_id=? AND s.date=? AND s.units=? AND s.price=?
 AND NOT EXISTS (SELECT 1 FROM tradebook_imports t WHERE t.sale_id=s.id)`, id, row.Date, row.Units, row.Price).Scan(&count)
		} else {
			err = tx.QueryRowContext(ctx, `SELECT count(*) FROM purchases p WHERE p.holding_id=? AND p.date=? AND p.units=? AND p.price=?
 AND NOT EXISTS (SELECT 1 FROM tradebook_imports t WHERE t.purchase_id=p.id)`, id, row.Date, row.Units, row.Price).Scan(&count)
		}
		if err != nil {
			return "", err
		}
		if count > 0 {
			return "", fmt.Errorf("trade %s/%s/%s matches an existing untracked ledger entry; resolve the possible duplicate before importing", row.Exchange, row.Segment, row.TradeID)
		}
		if !row.Sale {
			err = tx.QueryRowContext(ctx, `SELECT count(*) FROM tradebook_imports t
 JOIN purchases p ON p.id=t.purchase_id
 WHERE p.holding_id=? AND p.date=? AND t.execution_time>?`, id, row.Date, row.ExecutionTime).Scan(&count)
			if err != nil {
				return "", err
			}
			if count > 0 {
				return "", fmt.Errorf("trade %s/%s/%s precedes an already imported purchase on the same day; import same-day purchases in chronological order", row.Exchange, row.Segment, row.TradeID)
			}
		}
		var res sql.Result
		if row.Sale {
			res, err = tx.ExecContext(ctx, "INSERT INTO sales(holding_id,date,units,price) VALUES(?,?,?,?)", id, row.Date, row.Units, row.Price)
			sells++
		} else {
			res, err = tx.ExecContext(ctx, "INSERT INTO purchases(holding_id,date,units,price) VALUES(?,?,?,?)", id, row.Date, row.Units, row.Price)
			buys++
		}
		if err != nil {
			return "", err
		}
		recordID, err := res.LastInsertId()
		if err != nil {
			return "", err
		}
		if row.Sale {
			_, err = tx.ExecContext(ctx, "INSERT INTO tradebook_imports(account_id,exchange,segment,trade_id,execution_time,sale_id) VALUES(?,?,?,?,?,?)", accountID, row.Exchange, row.Segment, row.TradeID, row.ExecutionTime, recordID)
		} else {
			_, err = tx.ExecContext(ctx, "INSERT INTO tradebook_imports(account_id,exchange,segment,trade_id,execution_time,purchase_id) VALUES(?,?,?,?,?,?)", accountID, row.Exchange, row.Segment, row.TradeID, row.ExecutionTime, recordID)
		}
		if err != nil {
			return "", err
		}
		touched[id] = true
	}
	for id := range touched {
		if err := syncPosition(ctx, tx, id); err != nil {
			return "", fmt.Errorf("holding %d: %w; import all earlier purchases first", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return fmt.Sprintf("Imported %d purchases and %d sales; skipped %d previously imported trades; created %d holdings in account %d.", buys, sells, skipped, created, accountID), nil
}
