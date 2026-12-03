CREATE TABLE IF NOT EXISTS xendit_attempts (
 order_id INTEGER PRIMARY KEY REFERENCES orders(id),
 reference TEXT NOT NULL UNIQUE,
 created_at INTEGER NOT NULL,
 session_id TEXT UNIQUE,
 checkout_url TEXT,
 payment_id TEXT UNIQUE
);
