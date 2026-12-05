package storage

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"worth/pkg/portfolio"
)

// UpdateLandPrice records a manual land unit price, or compounds the current
// price at the holding's annual rate when price is nil.
func (s *Store) UpdateLandPrice(ctx context.Context, id int64, date string, price *float64) error {
	return s.UpdateAppreciatedPrice(ctx, id, date, price, portfolio.Land)
}

// UpdateUnlistedStockPrice updates an unlisted-stock valuation in the same
// way as land, without requiring an exchange price feed.
func (s *Store) UpdateUnlistedStockPrice(ctx context.Context, id int64, date string, price *float64) error {
	return s.UpdateAppreciatedPrice(ctx, id, date, price, portfolio.UnlistedStock)
}

// UpdateAppreciatedPrice updates a manually priced asset by compounding its
// current price at the annual rate when price is nil.
func (s *Store) UpdateAppreciatedPrice(ctx context.Context, id int64, date string, price *float64, kind portfolio.Kind) error {
	target, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return errors.New("valuation date must be YYYY-MM-DD")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var h portfolio.Holding
	err = tx.QueryRowContext(ctx, `SELECT id,account_id,name,kind,symbol,units,price,as_of,annual_return,monthly_flow,notes
 FROM holdings WHERE id=?`, id).Scan(&h.ID, &h.AccountID, &h.Name, &h.Kind, &h.Symbol, &h.Units, &h.Price, &h.AsOf, &h.AnnualReturn, &h.MonthlyFlow, &h.Notes)
	if err != nil {
		return fmt.Errorf("load holding: %w", err)
	}
	if kind != portfolio.Land && kind != portfolio.UnlistedStock {
		return errors.New("holding kind does not support annual-rate valuation")
	}
	if h.Kind != kind {
		return fmt.Errorf("holding is not %s", strings.ReplaceAll(string(kind), "_", " "))
	}
	if err := h.Validate(); err != nil {
		return fmt.Errorf("invalid holding: %w", err)
	}
	previous, err := time.Parse(time.DateOnly, h.AsOf)
	if err != nil {
		return fmt.Errorf("invalid current valuation date: %w", err)
	}
	if target.Before(previous) {
		return errors.New("valuation date cannot be earlier than the current valuation")
	}
	source := "manual"
	if price == nil {
		if !target.After(previous) {
			return errors.New("recalculation date must be later than the current valuation")
		}
		days := float64((target.Unix() - previous.Unix()) / 86400)
		h.Price *= math.Pow(1+h.AnnualReturn/100, days/365)
		source = "annual rate"
	} else {
		h.Price = *price
	}
	h.AsOf = date
	if err := h.Validate(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE holdings SET price=?,as_of=? WHERE id=?", h.Price, date, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO valuations(holding_id,date,price,source) VALUES(?,?,?,?)
 ON CONFLICT(holding_id,date) DO UPDATE SET price=excluded.price,source=excluded.source`, id, date, h.Price, source); err != nil {
		return err
	}
	return tx.Commit()
}
