-- Retain the receipt IDs and provider labels used by historical reports.
DROP TRIGGER moro_unlock_bon;
DROP TRIGGER moro_unlock;
DROP VIEW moro_customer_paid_kg;
DROP VIEW bon_balances;
ALTER TABLE bon_receipts RENAME TO bon_receipts_previous;
CREATE TABLE bon_receipts (
  id INTEGER PRIMARY KEY,
  pickup_id INTEGER NOT NULL REFERENCES bon_pickups(id),
  amount INTEGER NOT NULL CHECK(amount > 0),
  channel TEXT NOT NULL,
  reference TEXT NOT NULL,
  staff_id INTEGER REFERENCES accounts(id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  UNIQUE(channel,reference),
  CHECK((channel NOT IN ('cash','transfer') AND staff_id IS NULL) OR
        (channel IN ('cash','transfer') AND staff_id IS NOT NULL))
);
INSERT INTO bon_receipts SELECT * FROM bon_receipts_previous;
DROP TABLE bon_receipts_previous;
-- Preserve imported receipt labels while limiting new receipts to active channels.
CREATE TRIGGER bon_receipt_channel BEFORE INSERT ON bon_receipts
WHEN NEW.channel NOT IN ('cash','transfer','doku')
BEGIN
    SELECT RAISE(ABORT,'Unknown receipt channel');
END;
CREATE TRIGGER bon_receipt_channel_update BEFORE UPDATE OF channel ON bon_receipts
WHEN NEW.channel<>OLD.channel AND NEW.channel NOT IN ('cash','transfer','doku')
BEGIN
    SELECT RAISE(ABORT,'Unknown receipt channel');
END;
CREATE INDEX bon_receipts_pickup ON bon_receipts(pickup_id);
CREATE INDEX buku_receipt_date ON bon_receipts(created_at);
CREATE VIEW bon_balances AS
SELECT p.*, COALESCE(r.paid,0) AS paid,
       CASE WHEN p.state='collected' THEN p.total-COALESCE(r.paid,0) ELSE 0 END AS due,
       CASE WHEN p.state='reserved' OR (p.state='collected' AND COALESCE(r.paid,0)<p.total)
            THEN p.kg ELSE 0 END AS used_kg
FROM bon_pickups p LEFT JOIN (
  SELECT pickup_id,SUM(amount) AS paid FROM bon_receipts GROUP BY pickup_id
) r ON r.pickup_id=p.id;
CREATE VIEW moro_customer_paid_kg AS
SELECT account_id,kg FROM moro_paid_weights
UNION ALL
SELECT account_id,kg FROM bon_balances WHERE state='collected' AND due=0;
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

CREATE TABLE doku_attempts (
  reference TEXT PRIMARY KEY,
  request_id TEXT NOT NULL UNIQUE,
  order_id INTEGER REFERENCES orders(id),
  pickup_id INTEGER REFERENCES bon_pickups(id),
  amount INTEGER NOT NULL CHECK(amount BETWEEN 1 AND 999999999999),
  currency TEXT NOT NULL CHECK(currency='IDR'),
  state TEXT NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','paid','expired','refunded')),
  checkout_url TEXT NOT NULL DEFAULT '',
  checkout_minutes INTEGER NOT NULL DEFAULT 60 CHECK(checkout_minutes > 0),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  checked_at INTEGER,
  creating_at INTEGER,
  CHECK ((order_id IS NULL) <> (pickup_id IS NULL))
);
CREATE UNIQUE INDEX doku_order ON doku_attempts(order_id);
CREATE UNIQUE INDEX doku_bon_pending ON doku_attempts(pickup_id) WHERE state='pending';
CREATE TABLE doku_activity (
  id INTEGER PRIMARY KEY,
  reference TEXT NOT NULL REFERENCES doku_attempts(reference),
  kind TEXT NOT NULL CHECK(kind IN ('payment','refund')),
  provider_reference TEXT NOT NULL UNIQUE,
  amount INTEGER NOT NULL CHECK(amount > 0),
  channel TEXT NOT NULL,
  happened_at INTEGER NOT NULL,
  source TEXT NOT NULL,
  UNIQUE(reference,kind)
);
CREATE TABLE doku_events (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL,
  request_id TEXT NOT NULL,
  digest TEXT NOT NULL,
  reference TEXT NOT NULL,
  provider_reference TEXT NOT NULL,
  status TEXT NOT NULL,
  currency TEXT NOT NULL,
  amount INTEGER NOT NULL,
  received_at INTEGER NOT NULL DEFAULT (unixepoch()),
  outcome TEXT NOT NULL,
  UNIQUE(source,request_id,digest)
);
CREATE INDEX doku_events_reference ON doku_events(reference,id);
CREATE TABLE doku_review_evidence (
  id INTEGER PRIMARY KEY,
  reference TEXT NOT NULL,
  evidence TEXT NOT NULL,
  actor_id INTEGER NOT NULL REFERENCES accounts(id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  reviewed_by INTEGER REFERENCES accounts(id),
  reviewed_at INTEGER,
  review TEXT,
  UNIQUE(reference,evidence,actor_id)
);
CREATE TABLE doku_payouts (
  reference TEXT PRIMARY KEY,
  day TEXT NOT NULL,
  source TEXT NOT NULL,
  evidence_kind TEXT NOT NULL CHECK(evidence_kind IN ('sandbox_export','fixture')),
  actor_id INTEGER NOT NULL REFERENCES accounts(id)
);
CREATE TABLE doku_payout_imports (
  payout TEXT NOT NULL REFERENCES doku_payouts(reference),
  document_hash TEXT NOT NULL,
  source TEXT NOT NULL,
  actor_id INTEGER NOT NULL REFERENCES accounts(id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  PRIMARY KEY(payout,document_hash)
);
CREATE TABLE doku_payout_items (
  provider_reference TEXT PRIMARY KEY,
  payout TEXT NOT NULL REFERENCES doku_payouts(reference),
  reference TEXT NOT NULL,
  kind TEXT NOT NULL CHECK(kind IN ('payment','refund')),
  amount INTEGER NOT NULL CHECK(amount > 0),
  fee INTEGER CHECK(fee >= 0),
  fee_source TEXT CHECK((fee_source IS NULL) = (fee IS NULL))
);
CREATE INDEX doku_payout_items_batch ON doku_payout_items(payout);
CREATE TABLE doku_bank_credits (
  reference TEXT PRIMARY KEY,
  payout TEXT NOT NULL UNIQUE REFERENCES doku_payouts(reference),
  day TEXT NOT NULL,
  amount INTEGER NOT NULL CHECK(amount > 0),
  source TEXT NOT NULL,
  evidence_kind TEXT NOT NULL CHECK(evidence_kind IN ('sandbox_export','fixture')),
  actor_id INTEGER NOT NULL REFERENCES accounts(id)
);
CREATE TABLE doku_reconciliation_conflicts (
  payout TEXT NOT NULL,
  related_payout TEXT NOT NULL DEFAULT '',
  reference TEXT NOT NULL,
  reason TEXT NOT NULL,
  actor_id INTEGER NOT NULL REFERENCES accounts(id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  reviewed_by INTEGER REFERENCES accounts(id),
  reviewed_at INTEGER,
  review TEXT,
  PRIMARY KEY (payout,related_payout,reference,reason)
);
CREATE TABLE doku_journal_documents (
  kind TEXT NOT NULL CHECK(kind IN ('payment','refund','fee','payout')),
  reference TEXT NOT NULL,
  document_id INTEGER NOT NULL UNIQUE REFERENCES buku_documents(id),
  PRIMARY KEY(kind,reference)
);
