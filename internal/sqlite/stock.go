package sqlite

import (
	"context"
	"errors"
)

const MaxStockKg = 1<<32 - 1

var ErrStockChanged = errors.New("online stock changed")

type StockEdit struct {
	Variant           string
	Previous, Desired int64
}

func (s *Store) OnlineStock(ctx context.Context) (map[string]int64, error) {
	rows, err := s.QueryContext(ctx, "SELECT variant,kg FROM online_stock")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	available := make(map[string]int64)
	for rows.Next() {
		var variant string
		var kg int64
		if err := rows.Scan(&variant, &kg); err != nil {
			return nil, err
		}
		available[variant] = kg
	}
	return available, rows.Err()
}

// SaveStock applies only edited rows. The first conditional UPDATE acquires
// SQLite's write lock, and a later mismatch rolls back any earlier updates.
func (s *Store) SaveStock(ctx context.Context, edits []StockEdit) error {
	if len(edits) == 0 {
		return nil
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, edit := range edits {
		result, err := tx.ExecContext(ctx, "UPDATE online_stock SET kg=? WHERE variant=? AND kg=?", edit.Desired, edit.Variant, edit.Previous)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return ErrStockChanged
		}
	}
	return tx.Commit()
}
