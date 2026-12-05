package storage

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"worth/pkg/portfolio"
)

func (s *Store) Purchases(ctx context.Context, holdingID int64) ([]portfolio.Purchase, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,holding_id,date,units,price FROM purchases WHERE holding_id=? OR ?=0 ORDER BY date,id", holdingID, holdingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []portfolio.Purchase
	for rows.Next() {
		var p portfolio.Purchase
		if err := rows.Scan(&p.ID, &p.HoldingID, &p.Date, &p.Units, &p.Price); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SavePurchase(ctx context.Context, p portfolio.Purchase) error {
	if err := p.Validate(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var kind portfolio.Kind
	if err := tx.QueryRowContext(ctx, "SELECT kind FROM holdings WHERE id=?", p.HoldingID).Scan(&kind); err != nil {
		return err
	}
	if !kind.Investment() {
		return errors.New("purchases are supported only for stocks, mutual funds, gold, silver and debt ETFs")
	}
	if p.ID == 0 {
		_, err = tx.ExecContext(ctx, "INSERT INTO purchases(holding_id,date,units,price) VALUES(?,?,?,?)", p.HoldingID, p.Date, p.Units, p.Price)
	} else {
		var res sql.Result
		res, err = tx.ExecContext(ctx, "UPDATE purchases SET date=?,units=?,price=? WHERE id=? AND holding_id=?", p.Date, p.Units, p.Price, p.ID, p.HoldingID)
		err = changed(res, err)
	}
	if err != nil {
		return err
	}
	if err := syncPosition(ctx, tx, p.HoldingID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeletePurchase(ctx context.Context, id, holdingID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "DELETE FROM purchases WHERE id=? AND holding_id=?", id, holdingID)
	if err := changed(res, err); err != nil {
		return err
	}
	if err := syncPosition(ctx, tx, holdingID); err != nil {
		return err
	}
	return tx.Commit()
}

func syncPosition(ctx context.Context, tx *sql.Tx, holdingID int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT id,date,units,price,0 FROM purchases WHERE holding_id=?
 UNION ALL SELECT id,date,units,price,1 FROM sales WHERE holding_id=?`, holdingID, holdingID)
	if err != nil {
		return err
	}
	var purchases []portfolio.Purchase
	var sales []portfolio.Sale
	for rows.Next() {
		var p portfolio.Purchase
		var sale bool
		p.HoldingID = holdingID
		if err := rows.Scan(&p.ID, &p.Date, &p.Units, &p.Price, &sale); err != nil {
			rows.Close()
			return err
		}
		if sale {
			sales = append(sales, portfolio.Sale(p))
		} else {
			purchases = append(purchases, p)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(purchases) == 0 {
		if len(sales) > 0 {
			return errors.New("record all purchases before selling; the sale needs available FIFO lots")
		}
		return errors.New("cannot delete the last purchase; edit it or delete the holding")
	}
	position, err := portfolio.FIFO(purchases, sales)
	if err != nil {
		return err
	}
	var price float64
	if err := tx.QueryRowContext(ctx, "SELECT price FROM holdings WHERE id=?", holdingID).Scan(&price); err != nil {
		return err
	}
	value := position.Units * price
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return errors.New("position value exceeds numeric range")
	}
	_, err = tx.ExecContext(ctx, "UPDATE holdings SET units=? WHERE id=?", position.Units, holdingID)
	return err
}
