package storage

import (
	"context"
	"database/sql"
	"errors"

	"worth/pkg/portfolio"
)

func (s *Store) Sales(ctx context.Context, holdingID int64) ([]portfolio.Sale, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,holding_id,date,units,price FROM sales WHERE holding_id=? OR ?=0 ORDER BY date,id", holdingID, holdingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []portfolio.Sale
	for rows.Next() {
		var sale portfolio.Sale
		if err := rows.Scan(&sale.ID, &sale.HoldingID, &sale.Date, &sale.Units, &sale.Price); err != nil {
			return nil, err
		}
		out = append(out, sale)
	}
	return out, rows.Err()
}

func (s *Store) SaveSale(ctx context.Context, sale portfolio.Sale) error {
	if err := sale.Validate(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var kind portfolio.Kind
	if err := tx.QueryRowContext(ctx, "SELECT kind FROM holdings WHERE id=?", sale.HoldingID).Scan(&kind); err != nil {
		return err
	}
	if !kind.Investment() {
		return errors.New("sales are supported only for stocks, mutual funds and metal ETFs")
	}
	if sale.ID == 0 {
		_, err = tx.ExecContext(ctx, "INSERT INTO sales(holding_id,date,units,price) VALUES(?,?,?,?)", sale.HoldingID, sale.Date, sale.Units, sale.Price)
	} else {
		var res sql.Result
		res, err = tx.ExecContext(ctx, "UPDATE sales SET date=?,units=?,price=? WHERE id=? AND holding_id=?", sale.Date, sale.Units, sale.Price, sale.ID, sale.HoldingID)
		err = changed(res, err)
	}
	if err != nil {
		return err
	}
	if err := syncPosition(ctx, tx, sale.HoldingID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteSale(ctx context.Context, id, holdingID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "DELETE FROM sales WHERE id=? AND holding_id=?", id, holdingID)
	if err := changed(res, err); err != nil {
		return err
	}
	if err := syncPosition(ctx, tx, holdingID); err != nil {
		return err
	}
	return tx.Commit()
}
