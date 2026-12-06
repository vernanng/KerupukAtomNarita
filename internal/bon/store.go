// Package bon records approved pay-later pickups and their repayments.
package bon

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"example.com/go-web-app/internal/catalog"
)

var (
	ErrInvalid    = errors.New("data bon tidak valid")
	ErrState      = errors.New("status bon tidak mengizinkan tindakan ini")
	ErrCapacity   = errors.New("batas bon pelanggan belum mencukupi")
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

type rowsDB interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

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

func getLimit(ctx context.Context, db rowsDB, account int64) (l Limit, err error) {
	err = db.QueryRowContext(ctx, `SELECT COALESCE((SELECT limit_kg FROM bon_limits WHERE account_id=a.id),0),
		COALESCE((SELECT once_kg FROM bon_limits WHERE account_id=a.id),0),
        COALESCE((SELECT SUM(used_kg) FROM bon_balances WHERE account_id=a.id),0),
		COALESCE((SELECT SUM(due) FROM bon_balances WHERE account_id=a.id),0) FROM accounts a WHERE a.id=?`, account).
		Scan(&l.LimitKg, &l.OnceKg, &l.UsedKg, &l.Balance)
	return
}
func (s Store) Limit(ctx context.Context, account int64) (Limit, error) {
	return getLimit(ctx, s.DB, account)
}

func requireStaff(ctx context.Context, db rowsDB, actor int64, ownerOnly bool) error {
	var role string
	if err := db.QueryRowContext(ctx, "SELECT role FROM account_access_roles WHERE id=?", actor).Scan(&role); err != nil {
		return err
	}
	if role != "owner" && (ownerOnly || role != "staff") {
		return ErrPermission
	}
	return nil
}
func setLimit(ctx context.Context, c *sql.Conn, owner, account, kg int64) error {
	if kg < 0 || kg > math.MaxUint32 {
		return ErrInvalid
	}
	if err := requireStaff(ctx, c, owner, true); err != nil {
		return err
	}
	// Require the customer to exist, even on SQLite connections with FKs off.
	if _, err := getLimit(ctx, c, account); err != nil {
		return err
	}
	_, err := c.ExecContext(ctx, `INSERT INTO bon_limits(account_id,limit_kg,approved_by) VALUES(?,?,?)
	ON CONFLICT(account_id) DO UPDATE SET limit_kg=excluded.limit_kg,approved_by=excluded.approved_by`, account, kg, owner)
	return err
}
func (s Store) SetLimit(ctx context.Context, owner, account, kg int64) error {
	return s.write(ctx, func(c *sql.Conn) error { return setLimit(ctx, c, owner, account, kg) })
}

// AllowOnce grants a bounded pickup for a customer who may have no standing limit.
func (s Store) AllowOnce(ctx context.Context, owner, account, kg int64) error {
	if kg < 0 || kg > math.MaxUint32 {
		return ErrInvalid
	}
	return s.write(ctx, func(c *sql.Conn) error {
		if err := requireStaff(ctx, c, owner, true); err != nil {
			return err
		}
		if _, err := getLimit(ctx, c, account); err != nil {
			return err
		}
		_, err := c.ExecContext(ctx, `INSERT INTO bon_limits(account_id,limit_kg,once_kg,approved_by) VALUES(?,0,?,?)
        ON CONFLICT(account_id) DO UPDATE SET once_kg=excluded.once_kg,approved_by=excluded.approved_by`, account, kg, owner)
		return err
	})
}
func totals(lines []Line) (int64, int64, error) {
	seen := map[string]bool{}
	var kg, total int64
	for _, l := range lines {
		if !catalog.ValidStorageKey(l.Variant) {
			return 0, 0, ErrInvalid
		}
		if seen[l.Variant] || l.Kg < 1 || l.Kg > math.MaxUint32 || l.UnitPrice < 1 || l.UnitPrice > (math.MaxInt64-total)/l.Kg {
			return 0, 0, ErrInvalid
		}
		seen[l.Variant] = true
		kg += l.Kg
		total += l.Kg * l.UnitPrice
	}
	if kg == 0 {
		return 0, 0, ErrInvalid
	}
	return kg, total, nil
}

func (s Store) Create(ctx context.Context, actor, account int64, source, key string, lines []Line) (int64, error) {
	kg, total, err := totals(lines)
	if err != nil {
		return 0, err
	}
	if key == "" || len(key) > 100 {
		return 0, ErrInvalid
	}
	var id int64
	err = s.write(ctx, func(c *sql.Conn) error {
		switch source {
		case "online":
			if actor != account {
				return ErrPermission
			}
		case "counter":
			if err := requireStaff(ctx, c, actor, false); err != nil {
				return err
			}
		default:
			return ErrInvalid
		}
		err := c.QueryRowContext(ctx, "SELECT id FROM bon_pickups WHERE account_id=? AND request_key=?", account, key).Scan(&id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		limit, err := getLimit(ctx, c, account)
		if err != nil {
			return err
		}
		if source == "online" && limit.LimitKg == 0 && limit.OnceKg == 0 {
			return ErrPermission
		}
		res, err := c.ExecContext(ctx, `INSERT INTO bon_pickups(account_id,request_key,source,state,kg,total) VALUES(?,?,?,'requested',?,?)`, account, key, source, kg, total)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		if err != nil {
			return err
		}
		for _, l := range lines {
			if _, err = c.ExecContext(ctx, "INSERT INTO bon_lines(pickup_id,variant,kg,unit_price) VALUES(?,?,?,?)", id, l.Variant, l.Kg, l.UnitPrice); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func reserve(ctx context.Context, c *sql.Conn, id int64, source string, lines []Line, owner int64) error {
	if source == "online" {
		for _, l := range lines {
			res, err := c.ExecContext(ctx, "UPDATE online_stock SET kg=kg-? WHERE variant=? AND kg>=?", l.Kg, l.Variant, l.Kg)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n != 1 {
				return fmt.Errorf("%w: %s", ErrStock, l.Variant)
			}
		}
	}
	if _, err := c.ExecContext(ctx, "INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(?,?)", id, owner); err != nil {
		return err
	}
	_, err := c.ExecContext(ctx, "UPDATE bon_pickups SET state='reserved',approved_by=? WHERE id=?", owner, id)
	return err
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

func (s Store) Approve(ctx context.Context, owner, id int64, newLimit *int64) error {
	return s.write(ctx, func(c *sql.Conn) error {
		if err := requireStaff(ctx, c, owner, true); err != nil {
			return err
		}
		p, err := scanPickup(c.QueryRowContext(ctx, pickupQuery+" WHERE b.id=?", id))
		if err != nil {
			return err
		}
		if p.State == "reserved" {
			return nil
		}
		if p.State != "requested" {
			return ErrState
		}
		if newLimit != nil {
			if err = setLimit(ctx, c, owner, p.AccountID, *newLimit); err != nil {
				return err
			}
			limit, err := getLimit(ctx, c, p.AccountID)
			if err != nil {
				return err
			}
			if p.Kg > limit.LimitKg-limit.UsedKg {
				return ErrCapacity
			}
		} else {
			limit, err := getLimit(ctx, c, p.AccountID)
			if err != nil {
				return err
			}
			available := max(int64(0), limit.LimitKg-limit.UsedKg)
			if p.Kg > available && p.Kg <= available+limit.OnceKg {
				if _, err := c.ExecContext(ctx, "UPDATE bon_limits SET once_kg=0 WHERE account_id=?", p.AccountID); err != nil {
					return err
				}
			}
		}
		lines, err := getLines(ctx, c, id)
		if err != nil {
			return err
		}
		return reserve(ctx, c, id, p.Source, lines, owner)
	})
}

func (s Store) Cancel(ctx context.Context, actor, id int64) error {
	return s.write(ctx, func(c *sql.Conn) error {
		if err := requireStaff(ctx, c, actor, false); err != nil {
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
		if err := requireStaff(ctx, c, actor, false); err != nil {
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
	err = c.QueryRowContext(ctx, `SELECT due-COALESCE((SELECT amount FROM bon_payment_attempts WHERE pickup_id=b.id AND state IN ('creating','open')),0)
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
		if err := requireStaff(ctx, c, actor, false); err != nil {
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
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bon_payment_attempts
		WHERE pickup_id=? AND state IN ('creating','open'))`, id).Scan(&pending)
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
