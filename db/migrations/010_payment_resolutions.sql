CREATE TABLE payment_resolutions (
 order_id INTEGER PRIMARY KEY REFERENCES orders(id),
 offered_date TEXT NOT NULL DEFAULT '',
 choice TEXT NOT NULL DEFAULT '' CHECK (choice IN ('','wait','refund')),
 refund_state TEXT NOT NULL DEFAULT '',
 refund_id TEXT UNIQUE
);
