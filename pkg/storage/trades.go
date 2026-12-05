package storage

import (
	"context"
	"errors"
	"fmt"

	"worth/pkg/portfolio"
	"worth/pkg/trades"
)

func (s *Store) ImportTrades(ctx context.Context, accountID int64, kind portfolio.Kind, data []byte) (string, error) {
	if !kind.Investment() {
		return "", errors.New("trade kind must be stock, mutual_fund, gold, silver or debt")
	}
	lots, err := trades.Parse(data)
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE id=?", accountID).Scan(&exists); err != nil {
		return "", fmt.Errorf("select an existing account: %w", err)
	}
	type key struct {
		id           int64
		date         string
		units, price float64
	}
	seen := map[key]int{}
	touched := map[int64]bool{}
	holdings := map[string]int64{}
	added, skipped, created := 0, 0, 0
	for _, lot := range lots {
		symbol := portfolio.PriceSymbol(kind, lot.Symbol)
		id, ok := holdings[symbol]
		if !ok {
			var newHolding bool
			id, newHolding, err = tradeHolding(ctx, tx, accountID, kind, symbol, lot.Symbol)
			if err != nil {
				return "", err
			}
			if newHolding {
				created++
			}
			holdings[symbol] = id
		}

		k := key{id, lot.Date, lot.Units, lot.Price}
		seen[k]++
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM purchases WHERE holding_id=? AND date=? AND units=? AND price=?", id, lot.Date, lot.Units, lot.Price).Scan(&count); err != nil {
			return "", err
		}
		if count >= seen[k] {
			skipped++
			continue
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO purchases(holding_id,date,units,price) VALUES(?,?,?,?)", id, lot.Date, lot.Units, lot.Price); err != nil {
			return "", err
		}
		touched[id] = true
		added++
	}
	for id := range touched {
		if err := syncPosition(ctx, tx, id); err != nil {
			return "", fmt.Errorf("holding %d: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return fmt.Sprintf("Imported %d purchases; skipped %d matching purchases; created %d holdings in account %d. Quantities and FIFO costs recalculated. Age/P&L columns ignored.", added, skipped, created, accountID), nil
}
