package storage

import (
	"context"
	"errors"

	"worth/pkg/portfolio"
)

type Security struct {
	Symbol   string
	Date     string
	Price    float64
	Sessions int
}

type WatchedSecurity struct {
	Symbol string
	Points []portfolio.Close
}

func (s *Store) analysisData(ctx context.Context) ([]Security, []WatchedSecurity, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.symbol,p.date,p.price,
 (SELECT count(*) FROM prices h WHERE h.kind='stock' AND h.symbol=p.symbol)
 FROM prices p WHERE p.kind='stock' AND p.date=(SELECT max(h.date) FROM prices h WHERE h.kind='stock' AND h.symbol=p.symbol)
 ORDER BY p.symbol`)
	if err != nil {
		return nil, nil, err
	}
	var catalog []Security
	for rows.Next() {
		var item Security
		if err := rows.Scan(&item.Symbol, &item.Date, &item.Price, &item.Sessions); err != nil {
			rows.Close()
			return nil, nil, err
		}
		catalog = append(catalog, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	rows, err = s.db.QueryContext(ctx, "SELECT symbol FROM watchlist ORDER BY symbol")
	if err != nil {
		return nil, nil, err
	}
	var watched []WatchedSecurity
	for rows.Next() {
		var item WatchedSecurity
		if err := rows.Scan(&item.Symbol); err != nil {
			rows.Close()
			return nil, nil, err
		}
		watched = append(watched, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	for i := range watched {
		rows, err := s.db.QueryContext(ctx, `SELECT date,price FROM
 (SELECT date,price FROM prices WHERE kind='stock' AND symbol=? ORDER BY date DESC LIMIT 250) ORDER BY date`, watched[i].Symbol)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var p portfolio.Close
			if err := rows.Scan(&p.Date, &p.Price); err != nil {
				rows.Close()
				return nil, nil, err
			}
			watched[i].Points = append(watched[i].Points, p)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, nil, err
		}
	}
	return catalog, watched, nil
}

func (s *Store) AddWatch(ctx context.Context, symbol string) error {
	symbol = portfolio.PriceSymbol(portfolio.Stock, symbol)
	res, err := s.db.ExecContext(ctx, `INSERT INTO watchlist(symbol)
 SELECT ? WHERE EXISTS(SELECT 1 FROM prices WHERE kind='stock' AND symbol=?)
 ON CONFLICT(symbol) DO NOTHING`, symbol, symbol)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("security is already watched or has no imported stock/ETF prices")
	}
	return nil
}

func (s *Store) RemoveWatch(ctx context.Context, symbol string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM watchlist WHERE symbol=?", portfolio.PriceSymbol(portfolio.Stock, symbol))
	return changed(res, err)
}
