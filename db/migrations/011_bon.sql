CREATE TABLE IF NOT EXISTS bon_limits (
  account_id INTEGER PRIMARY KEY REFERENCES accounts(id),
  limit_kg INTEGER NOT NULL CHECK(limit_kg >= 0),
  once_kg INTEGER NOT NULL DEFAULT 0 CHECK(once_kg >= 0),
  approved_by INTEGER NOT NULL REFERENCES accounts(id)
);
CREATE TABLE IF NOT EXISTS bon_pickups (
  id INTEGER PRIMARY KEY,
  account_id INTEGER NOT NULL REFERENCES accounts(id),
  request_key TEXT NOT NULL,
  source TEXT NOT NULL CHECK(source IN ('online','counter')),
  state TEXT NOT NULL CHECK(state IN ('requested','reserved','collected','cancelled')),
  kg INTEGER NOT NULL CHECK(kg > 0),
  total INTEGER NOT NULL CHECK(total > 0),
  approved_by INTEGER REFERENCES accounts(id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  UNIQUE(account_id,request_key)
);
CREATE INDEX IF NOT EXISTS bon_customer_pickups ON bon_pickups(account_id,id);
CREATE TABLE IF NOT EXISTS bon_lines (
  pickup_id INTEGER NOT NULL REFERENCES bon_pickups(id),
  variant TEXT NOT NULL,
  kg INTEGER NOT NULL CHECK(kg > 0),
  unit_price INTEGER NOT NULL CHECK(unit_price > 0),
  PRIMARY KEY(pickup_id,variant)
);
CREATE TABLE IF NOT EXISTS bon_receipts (
  id INTEGER PRIMARY KEY,
  pickup_id INTEGER NOT NULL REFERENCES bon_pickups(id),
  amount INTEGER NOT NULL CHECK(amount > 0),
  channel TEXT NOT NULL CHECK(channel IN ('cash','transfer','xendit')),
  reference TEXT NOT NULL,
  staff_id INTEGER REFERENCES accounts(id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  UNIQUE(channel,reference),
  CHECK((channel='xendit' AND staff_id IS NULL) OR (channel IN ('cash','transfer') AND staff_id IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS bon_receipts_pickup ON bon_receipts(pickup_id);
CREATE TABLE IF NOT EXISTS bon_payment_attempts (
  reference TEXT PRIMARY KEY,
  pickup_id INTEGER NOT NULL REFERENCES bon_pickups(id),
  amount INTEGER NOT NULL CHECK(amount > 0),
  state TEXT NOT NULL CHECK(state IN ('creating','open','paid','expired','failed')),
  session_id TEXT UNIQUE,
  payment_id TEXT UNIQUE,
  checkout_url TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE UNIQUE INDEX IF NOT EXISTS bon_open_attempt ON bon_payment_attempts(pickup_id)
  WHERE state IN ('creating','open');
CREATE VIEW IF NOT EXISTS bon_balances AS
SELECT p.*,
       COALESCE(r.paid,0) AS paid,
       CASE WHEN p.state='collected' THEN p.total-COALESCE(r.paid,0) ELSE 0 END AS due,
       CASE WHEN p.state='reserved' OR (p.state='collected' AND COALESCE(r.paid,0)<p.total)
            THEN p.kg ELSE 0 END AS used_kg
FROM bon_pickups p LEFT JOIN (
  SELECT pickup_id,SUM(amount) AS paid FROM bon_receipts GROUP BY pickup_id
) r ON r.pickup_id=p.id;

-- Only a fully paid pickup counts toward the same lifetime threshold as prepaid orders.
CREATE VIEW moro_customer_paid_kg AS
SELECT account_id,kg FROM moro_paid_weights
UNION ALL
SELECT account_id,kg FROM bon_balances WHERE state='collected' AND due=0;

DROP TRIGGER moro_unlock;
CREATE TRIGGER moro_unlock AFTER INSERT ON moro_paid_weights
WHEN (SELECT SUM(kg) FROM moro_customer_paid_kg WHERE account_id=NEW.account_id) >= 10
BEGIN
    INSERT OR IGNORE INTO moro_delivery_eligibility VALUES (NEW.account_id);
END;
CREATE TRIGGER moro_unlock_bon AFTER INSERT ON bon_receipts
WHEN (SELECT due FROM bon_balances WHERE id=NEW.pickup_id)=0
BEGIN
    INSERT OR IGNORE INTO moro_delivery_eligibility
    SELECT account_id FROM moro_customer_paid_kg
    WHERE account_id=(SELECT account_id FROM bon_pickups WHERE id=NEW.pickup_id)
    GROUP BY account_id HAVING SUM(kg)>=10;
END;
