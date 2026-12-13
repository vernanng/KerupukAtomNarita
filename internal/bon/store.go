// Package bon reads and settles historical pay-later pickups.
package bon

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalid    = errors.New("data bon tidak valid")
	ErrState      = errors.New("status bon tidak mengizinkan tindakan ini")
	ErrStock      = errors.New("stok online tidak mencukupi")
	ErrAmount     = errors.New("nominal melebihi sisa tagihan yang tersedia")
	ErrPermission = errors.New("akun tidak memiliki izin")
	ErrPending    = errors.New("pembayaran sebelumnya belum selesai")
)

type Line struct {
	Variant       string
	Kg, UnitPrice int64
}

type Pickup struct {
	ID, AccountID, Kg, Total, Paid, Due int64
	Phone, CustomerName, Source, State  string
	Lines                               []Line
}

type Limit struct {
	LimitKg, OnceKg, UsedKg, Balance int64
}

type Receipt struct {
	Amount             int64
	Channel, Reference string
	StaffID            sql.NullInt64
	CreatedAt          time.Time
}

type Store struct{ DB *sql.DB }

// Reserve the SQLite writer before reading balances, including when the same
// customer submits from two processes. Any failure rolls back all changes.
func (s Store) write(ctx context.Context, f func(*sql.Conn) error) error {
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	if err = f(conn); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}

func (s Store) Limit(ctx context.Context, account int64) (l Limit, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT COALESCE((SELECT limit_kg FROM bon_limits WHERE account_id=a.id),0),
		COALESCE((SELECT once_kg FROM bon_limits WHERE account_id=a.id),0),
        COALESCE((SELECT SUM(used_kg) FROM bon_balances WHERE account_id=a.id),0),
		COALESCE((SELECT SUM(due) FROM bon_balances WHERE account_id=a.id),0) FROM accounts a WHERE a.id=?`, account).
		Scan(&l.LimitKg, &l.OnceKg, &l.UsedKg, &l.Balance)
	return
}

func requireStaff(ctx context.Context, db *sql.Conn, actor int64) error {
	var role string
	if err := db.QueryRowContext(ctx, "SELECT role FROM account_access_roles WHERE id=?", actor).Scan(&role); err != nil {
		return err
	}
	if role != "owner" && role != "staff" {
		return ErrPermission
	}
	return nil
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func getLines(ctx context.Context, db queryer, id int64) ([]Line, error) {
	rows, err := db.QueryContext(ctx, "SELECT variant,kg,unit_price FROM bon_lines WHERE pickup_id=? ORDER BY variant", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []Line
	for rows.Next() {
		var line Line
		if err = rows.Scan(&line.Variant, &line.Kg, &line.UnitPrice); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

const pickupQuery = `SELECT b.id,b.account_id,COALESCE(a.phone,''),a.customer_name,b.source,b.state,b.kg,b.total,b.paid,b.due FROM bon_balances b JOIN accounts a ON a.id=b.account_id`

type scanner interface{ Scan(...any) error }

func scanPickup(row scanner) (p Pickup, err error) {
	err = row.Scan(&p.ID, &p.AccountID, &p.Phone, &p.CustomerName, &p.Source, &p.State, &p.Kg, &p.Total, &p.Paid, &p.Due)
	return
}
func (s Store) Pickup(ctx context.Context, id int64) (Pickup, error) {
	p, err := scanPickup(s.DB.QueryRowContext(ctx, pickupQuery+" WHERE b.id=?", id))
	if err != nil {
		return p, err
	}
	p.Lines, err = getLines(ctx, s.DB, id)
	return p, err
}
func (s Store) List(ctx context.Context, account, before int64) ([]Pickup, error) {
	rows, err := s.DB.QueryContext(ctx, pickupQuery+` WHERE (?=0 OR b.account_id=?) AND (?=0 OR b.id<?) ORDER BY b.id DESC LIMIT 50`, account, account, before, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Pickup
	for rows.Next() {
		p, err := scanPickup(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (s Store) Cancel(ctx context.Context, actor, id int64) error {
	return s.write(ctx, func(c *sql.Conn) error {
		if err := requireStaff(ctx, c, actor); err != nil {
			return err
		}
		p, err := scanPickup(c.QueryRowContext(ctx, pickupQuery+" WHERE b.id=?", id))
		if err != nil {
			return err
		}
		if p.State == "cancelled" {
			return nil
		}
		if p.State == "collected" {
			return ErrState
		}
		if p.State == "reserved" && p.Source == "online" {
			lines, err := getLines(ctx, c, id)
			if err != nil {
				return err
			}
			for _, l := range lines {
				res, err := c.ExecContext(ctx, "UPDATE online_stock SET kg=kg+? WHERE variant=?", l.Kg, l.Variant)
				if err != nil {
					return err
				}
				n, err := res.RowsAffected()
				if err != nil {
					return err
				}
				if n != 1 {
					return ErrStock
				}
			}
		}
		_, err = c.ExecContext(ctx, "UPDATE bon_pickups SET state='cancelled' WHERE id=?", id)
		return err
	})
}

func (s Store) Handover(ctx context.Context, actor, id, paid int64, channel string) error {
	return s.write(ctx, func(c *sql.Conn) error {
		if err := requireStaff(ctx, c, actor); err != nil {
			return err
		}
		p, err := scanPickup(c.QueryRowContext(ctx, pickupQuery+" WHERE b.id=?", id))
		if err != nil {
			return err
		}
		if p.State == "collected" {
			return nil
		}
		if p.State != "reserved" {
			return ErrState
		}
		if paid < 0 || paid > p.Total {
			return ErrAmount
		}
		if _, err = c.ExecContext(ctx, "UPDATE bon_pickups SET state='collected' WHERE id=?", id); err != nil {
			return err
		}
		if paid == 0 {
			return nil
		}
		return manualReceipt(ctx, c, actor, id, paid, channel, fmt.Sprintf("handover:%d", id))
	})
}

func manualReceipt(ctx context.Context, c *sql.Conn, actor, id, amount int64, channel, key string) error {
	if channel != "cash" && channel != "transfer" || key == "" || len(key) > 128 || amount <= 0 {
		return ErrInvalid
	}
	var prevID, prevAmount int64
	err := c.QueryRowContext(ctx, "SELECT pickup_id,amount FROM bon_receipts WHERE channel=? AND reference=?", channel, key).Scan(&prevID, &prevAmount)
	if err == nil {
		if prevID != id || prevAmount != amount {
			return ErrInvalid
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var available int64
	err = c.QueryRowContext(ctx, `SELECT due-COALESCE((SELECT amount FROM bon_payment_holds WHERE pickup_id=b.id),0)
		-COALESCE((SELECT amount FROM doku_attempts WHERE pickup_id=b.id AND state='pending'),0)
		FROM bon_balances b WHERE id=?`, id).Scan(&available)
	if err != nil {
		return err
	}
	if amount > available {
		return ErrAmount
	}
	_, err = c.ExecContext(ctx, "INSERT INTO bon_receipts(pickup_id,amount,channel,reference,staff_id) VALUES(?,?,?,?,?)", id, amount, channel, key, actor)
	return err
}
func (s Store) RecordPayment(ctx context.Context, actor, id, amount int64, channel, key string) error {
	return s.write(ctx, func(c *sql.Conn) error {
		if err := requireStaff(ctx, c, actor); err != nil {
			return err
		}
		if key == "" {
			return ErrInvalid
		}
		return manualReceipt(ctx, c, actor, id, amount, channel, "manual:"+key)
	})
}

// HistoricalPaymentPending reports a preserved claim to prevent collecting the same installment twice.
func (s Store) HistoricalPaymentPending(ctx context.Context, id int64) (bool, error) {
	var pending bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bon_payment_holds
		WHERE pickup_id=?)`, id).Scan(&pending)
	return pending, err
}

func (s Store) Receipts(ctx context.Context, id int64) ([]Receipt, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT amount,channel,reference,staff_id,created_at FROM bon_receipts WHERE pickup_id=? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Receipt
	for rows.Next() {
		var r Receipt
		var seconds int64
		if err = rows.Scan(&r.Amount, &r.Channel, &r.Reference, &r.StaffID, &seconds); err != nil {
			return nil, err
		}
		r.CreatedAt = time.Unix(seconds, 0)
		result = append(result, r)
	}
	return result, rows.Err()
}
