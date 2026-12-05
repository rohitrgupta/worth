package storage

// Rebuild the original positive-quantity constraint to retain closed positions.
func (s *Store) migrateHoldings() (err error) {
	if _, err = s.db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer func() {
		_, restoreErr := s.db.Exec("PRAGMA foreign_keys=ON")
		if err == nil {
			err = restoreErr
		}
	}()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE TABLE holdings_v3 (
 id INTEGER PRIMARY KEY, account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
 name TEXT NOT NULL, kind TEXT NOT NULL, symbol TEXT NOT NULL DEFAULT '',
 units REAL NOT NULL CHECK(units >= 0), price REAL NOT NULL CHECK(price >= 0),
 as_of TEXT NOT NULL, annual_return REAL NOT NULL, monthly_flow REAL NOT NULL CHECK(monthly_flow >= 0),
 notes TEXT NOT NULL DEFAULT ''
);
INSERT INTO holdings_v3 SELECT id,account_id,name,kind,symbol,units,price,as_of,annual_return,monthly_flow,notes FROM holdings;
DROP TABLE holdings;
ALTER TABLE holdings_v3 RENAME TO holdings;
PRAGMA user_version=3;`)
	if err != nil {
		return err
	}
	return tx.Commit()
}
