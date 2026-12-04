-- Record event times transactionally, including writes by the previous binary.
CREATE TABLE buku_bon_handover (
    pickup_id INTEGER PRIMARY KEY REFERENCES bon_pickups(id),
    happened_at INTEGER,
    known_by INTEGER NOT NULL
);
INSERT INTO buku_bon_handover
SELECT p.id, h.created_at, COALESCE(h.created_at, (SELECT MIN(created_at) FROM bon_receipts WHERE pickup_id=p.id), unixepoch())
FROM bon_pickups p
LEFT JOIN (
    SELECT pickup_id, MIN(created_at) AS created_at FROM bon_receipts
    WHERE reference='handover:'||pickup_id AND channel IN ('cash','transfer')
    GROUP BY pickup_id HAVING COUNT(*)=1
) h ON h.pickup_id=p.id
WHERE p.state='collected';

CREATE TRIGGER buku_record_handover AFTER UPDATE OF state ON bon_pickups
WHEN NEW.state='collected' AND OLD.state<>'collected'
BEGIN
    INSERT INTO buku_bon_handover VALUES(NEW.id,unixepoch(),unixepoch());
END;

CREATE TABLE buku_order_events (
    order_id INTEGER NOT NULL REFERENCES orders(id),
    kind TEXT NOT NULL CHECK(kind IN ('payment','refund')),
    happened_at INTEGER NOT NULL,
    PRIMARY KEY(order_id,kind)
);
CREATE TRIGGER buku_record_order_payment AFTER UPDATE OF payment_id ON xendit_attempts
WHEN OLD.payment_id IS NULL AND NEW.payment_id IS NOT NULL
BEGIN
    INSERT INTO buku_order_events VALUES(NEW.order_id,'payment',unixepoch());
END;
CREATE TRIGGER buku_record_order_refund AFTER UPDATE OF status ON orders
WHEN NEW.status='refunded' AND OLD.status<>'refunded'
BEGIN
    INSERT INTO buku_order_events VALUES(NEW.id,'refund',unixepoch());
END;

CREATE INDEX buku_receipt_date ON bon_receipts(created_at);

CREATE TABLE buku_cash_closes (
    day TEXT PRIMARY KEY,
    opening INTEGER NOT NULL CHECK(opening>=0),
    counted INTEGER NOT NULL CHECK(counted>=0),
    source TEXT NOT NULL,
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE buku_cash_movements (
    reference TEXT PRIMARY KEY,
    day TEXT NOT NULL,
    kind TEXT NOT NULL CHECK(kind IN ('sale','in','out','deposit')),
    amount INTEGER NOT NULL CHECK(amount>0),
    source TEXT NOT NULL,
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX buku_cash_movement_day ON buku_cash_movements(day);

CREATE TABLE buku_bank_entries (
    reference TEXT PRIMARY KEY,
    day TEXT NOT NULL,
    kind TEXT NOT NULL CHECK(kind IN ('bon','cash','xendit')),
    counterpart TEXT NOT NULL,
    amount INTEGER NOT NULL CHECK(amount>0),
    source TEXT NOT NULL,
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch()),
    linked_by INTEGER REFERENCES accounts(id),
    linked_at INTEGER,
    link_source TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX buku_bank_counterpart ON buku_bank_entries(kind,counterpart) WHERE counterpart<>'';

CREATE TABLE buku_xendit_events (
    reference TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK(kind IN ('payment','refund')),
    payment_reference TEXT NOT NULL,
    day TEXT NOT NULL,
    gross INTEGER NOT NULL CHECK(gross>0),
    fee INTEGER NOT NULL,
    source TEXT NOT NULL,
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch()),
    CHECK((kind='payment' AND payment_reference='') OR
          (kind='refund' AND payment_reference<>'' AND payment_reference<>reference))
);
CREATE TABLE buku_xendit_payouts (
    reference TEXT PRIMARY KEY,
    day TEXT NOT NULL,
    amount INTEGER NOT NULL CHECK(amount>0),
    source TEXT NOT NULL,
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE buku_xendit_allocations (
    event_reference TEXT PRIMARY KEY REFERENCES buku_xendit_events(reference),
    payout_reference TEXT NOT NULL REFERENCES buku_xendit_payouts(reference),
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX buku_xendit_allocations_payout ON buku_xendit_allocations(payout_reference);
CREATE TABLE buku_xendit_pending (
    event_reference TEXT NOT NULL REFERENCES buku_xendit_events(reference),
    day TEXT NOT NULL,
    amount INTEGER NOT NULL,
    source TEXT NOT NULL,
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY(event_reference,day)
);

CREATE TABLE buku_batches (
    reference TEXT PRIMARY KEY,
    day TEXT NOT NULL,
    name TEXT NOT NULL,
    ingredients INTEGER NOT NULL CHECK(ingredients>=0),
    oil INTEGER NOT NULL CHECK(oil>=0),
    packaging INTEGER NOT NULL CHECK(packaging>=0),
    labour INTEGER NOT NULL CHECK(labour>=0),
    other INTEGER NOT NULL CHECK(other>=0),
    saleable_grams INTEGER NOT NULL CHECK(saleable_grams>0),
    source TEXT NOT NULL,
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX buku_batch_day ON buku_batches(day);
CREATE TABLE buku_batch_sales (
    reference TEXT PRIMARY KEY,
    batch_reference TEXT NOT NULL REFERENCES buku_batches(reference),
    day TEXT NOT NULL,
    grams INTEGER NOT NULL CHECK(grams>0),
    revenue INTEGER NOT NULL CHECK(revenue>=0),
    source TEXT NOT NULL,
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX buku_batch_sale_batch ON buku_batch_sales(batch_reference,day);
