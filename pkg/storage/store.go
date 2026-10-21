package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"worth/pkg/portfolio"
)

type Store struct{ db *sql.DB }

type Price struct {
	Kind   portfolio.Kind
	Symbol string
	Value  float64
	Date   string
	Source string
}

type Snapshot struct {
	Accounts []portfolio.Account
	Holdings []portfolio.Holding
}

func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if strings.HasPrefix(path, "file:") {
			return nil, errors.New("use a filesystem path, not a SQLite URI")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.init(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) init() error {
	_, err := s.db.Exec(`
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
CREATE TABLE IF NOT EXISTS accounts (
 id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE,
 institution TEXT NOT NULL DEFAULT '', reference TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS holdings (
 id INTEGER PRIMARY KEY, account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
 name TEXT NOT NULL, kind TEXT NOT NULL, symbol TEXT NOT NULL DEFAULT '',
 units REAL NOT NULL CHECK(units > 0), price REAL NOT NULL CHECK(price >= 0),
 as_of TEXT NOT NULL, annual_return REAL NOT NULL, monthly_flow REAL NOT NULL CHECK(monthly_flow >= 0),
 notes TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS valuations (
 holding_id INTEGER NOT NULL REFERENCES holdings(id) ON DELETE CASCADE,
 date TEXT NOT NULL, price REAL NOT NULL, source TEXT NOT NULL,
 PRIMARY KEY(holding_id, date)
);
CREATE TABLE IF NOT EXISTS prices (
 kind TEXT NOT NULL, symbol TEXT NOT NULL, date TEXT NOT NULL,
 price REAL NOT NULL CHECK(price > 0), source TEXT NOT NULL,
 PRIMARY KEY(kind, symbol, date)
);
PRAGMA user_version = 1;
`)
	return err
}

func (s *Store) Snapshot(ctx context.Context) (Snapshot, error) {
	out := Snapshot{}
	rows, err := s.db.QueryContext(ctx, "SELECT id,name,institution,reference,notes FROM accounts ORDER BY name,id")
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var a portfolio.Account
		if err := rows.Scan(&a.ID, &a.Name, &a.Institution, &a.Reference, &a.Notes); err != nil {
			rows.Close()
			return out, err
		}
		out.Accounts = append(out.Accounts, a)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	rows, err = s.db.QueryContext(ctx, `SELECT id,account_id,name,kind,symbol,units,price,as_of,annual_return,monthly_flow,notes FROM holdings ORDER BY kind,name,id`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var h portfolio.Holding
		if err := rows.Scan(&h.ID, &h.AccountID, &h.Name, &h.Kind, &h.Symbol, &h.Units, &h.Price, &h.AsOf, &h.AnnualReturn, &h.MonthlyFlow, &h.Notes); err != nil {
			return out, err
		}
		out.Holdings = append(out.Holdings, h)
	}
	return out, rows.Err()
}

func (s *Store) SaveAccount(ctx context.Context, a portfolio.Account) error {
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" {
		return errors.New("account name is required")
	}
	if a.ID == 0 {
		_, err := s.db.ExecContext(ctx, "INSERT INTO accounts(name,institution,reference,notes) VALUES(?,?,?,?)", a.Name, a.Institution, a.Reference, a.Notes)
		return err
	}
	res, err := s.db.ExecContext(ctx, "UPDATE accounts SET name=?,institution=?,reference=?,notes=? WHERE id=?", a.Name, a.Institution, a.Reference, a.Notes, a.ID)
	return changed(res, err)
}

func changed(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("record no longer exists; reload and try again")
	}
	return nil
}

func (s *Store) SaveHolding(ctx context.Context, h portfolio.Holding) error {
	h.Symbol = portfolio.PriceSymbol(h.Kind, h.Symbol)
	h.Name = strings.TrimSpace(h.Name)
	if err := h.Validate(); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if h.ID == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO holdings(account_id,name,kind,symbol,units,price,as_of,annual_return,monthly_flow,notes) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			h.AccountID, h.Name, h.Kind, h.Symbol, h.Units, h.Price, h.AsOf, h.AnnualReturn, h.MonthlyFlow, h.Notes)
		if err != nil {
			return err
		}
		h.ID, err = res.LastInsertId()
		if err != nil {
			return err
		}
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE holdings SET account_id=?,name=?,kind=?,symbol=?,units=?,price=?,as_of=?,annual_return=?,monthly_flow=?,notes=? WHERE id=?`,
			h.AccountID, h.Name, h.Kind, h.Symbol, h.Units, h.Price, h.AsOf, h.AnnualReturn, h.MonthlyFlow, h.Notes, h.ID)
		if err := changed(res, err); err != nil {
			return err
		}
	}
	if h.Kind == portfolio.Stock || h.Kind == portfolio.MutualFund {
		var p Price
		err := tx.QueryRowContext(ctx, `SELECT price,date,source FROM prices WHERE kind=? AND symbol=? ORDER BY date DESC LIMIT 1`,
			h.Kind, h.Symbol).Scan(&p.Value, &p.Date, &p.Source)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && p.Date >= h.AsOf {
			if _, err := tx.ExecContext(ctx, `UPDATE holdings SET price=?,as_of=? WHERE id=?`, p.Value, p.Date, h.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO valuations(holding_id,date,price,source) VALUES(?,?,?,?)
 ON CONFLICT(holding_id,date) DO UPDATE SET price=excluded.price,source=excluded.source`, h.ID, p.Date, p.Value, p.Source); err != nil {
				return err
			}
			// Record the entered valuation below only when it is a distinct date.
			if p.Date == h.AsOf {
				return tx.Commit()
			}
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO valuations(holding_id,date,price,source) VALUES(?,?,?,'manual')
 ON CONFLICT(holding_id,date) DO UPDATE SET price=excluded.price,source=excluded.source`, h.ID, h.AsOf, h.Price)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteAccount(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM accounts WHERE id=?", id)
	if err != nil {
		return fmt.Errorf("delete account (remove its holdings first): %w", err)
	}
	return changed(res, nil)
}

func (s *Store) DeleteHolding(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM holdings WHERE id=?", id)
	return changed(res, err)
}

type PriceResult struct {
	Updated   int
	Newer     int
	Unmatched []string
}

// ApplyPrices retains dated source prices and never replaces a newer valuation.
func (s *Store) ApplyPrices(ctx context.Context, prices []Price) (PriceResult, error) {
	var result PriceResult
	if len(prices) == 0 {
		return result, errors.New("no usable prices found")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id,kind,symbol FROM holdings WHERE kind IN ('stock','mutual_fund') ORDER BY id`)
	if err != nil {
		return result, err
	}
	type target struct {
		id     int64
		kind   portfolio.Kind
		symbol string
	}
	var targets []target
	type priceKey struct {
		kind   portfolio.Kind
		symbol string
	}
	byKey := make(map[priceKey][]int64)
	for rows.Next() {
		var h target
		if err := rows.Scan(&h.id, &h.kind, &h.symbol); err != nil {
			rows.Close()
			return result, err
		}
		h.symbol = portfolio.PriceSymbol(h.kind, h.symbol)
		targets = append(targets, h)
		key := priceKey{h.kind, h.symbol}
		byKey[key] = append(byKey[key], h.id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	updated := make(map[int64]bool)
	matched := make(map[int64]bool)
	for _, p := range prices {
		probe := portfolio.Holding{AccountID: 1, Name: "price", Kind: p.Kind, Symbol: p.Symbol, Units: 1, Price: p.Value, AsOf: p.Date}
		if err := probe.Validate(); err != nil || p.Value <= 0 || strings.TrimSpace(p.Source) == "" {
			return result, fmt.Errorf("invalid price for %q on %q", p.Symbol, p.Date)
		}
		if p.Kind != portfolio.Stock && p.Kind != portfolio.MutualFund {
			return result, errors.New("import only supports stocks and mutual funds")
		}
		p.Symbol = portfolio.PriceSymbol(p.Kind, p.Symbol)
		_, err := tx.ExecContext(ctx, `INSERT INTO prices(kind,symbol,date,price,source) VALUES(?,?,?,?,?)
 ON CONFLICT(kind,symbol,date) DO UPDATE SET price=excluded.price,source=excluded.source`, p.Kind, p.Symbol, p.Date, p.Value, p.Source)
		if err != nil {
			return result, err
		}
		for _, id := range byKey[priceKey{p.Kind, p.Symbol}] {
			matched[id] = true
			_, err := tx.ExecContext(ctx, `INSERT INTO valuations(holding_id,date,price,source) VALUES(?,?,?,?)
 ON CONFLICT(holding_id,date) DO UPDATE SET price=excluded.price,source=excluded.source`, id, p.Date, p.Value, p.Source)
			if err != nil {
				return result, err
			}
			res, err := tx.ExecContext(ctx, `UPDATE holdings SET price=?,as_of=?,symbol=? WHERE id=? AND as_of<=?`, p.Value, p.Date, p.Symbol, id, p.Date)
			if err != nil {
				return result, err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return result, err
			}
			if n > 0 {
				updated[id] = true
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	result.Updated = len(updated)
	result.Newer = len(matched) - len(updated)
	for _, h := range targets {
		if !matched[h.id] {
			result.Unmatched = append(result.Unmatched, fmt.Sprintf("%s (holding %d)", h.symbol, h.id))
		}
	}
	return result, nil
}

type Valuation struct {
	Date   string
	Price  float64
	Source string
}

func (s *Store) History(ctx context.Context, id int64) ([]Valuation, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT date,price,source FROM valuations WHERE holding_id=? ORDER BY date DESC LIMIT 100", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Valuation
	for rows.Next() {
		var v Valuation
		if err := rows.Scan(&v.Date, &v.Price, &v.Source); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "worth", "worth.db"), nil
}

func Today() string { return time.Now().Format(time.DateOnly) }
