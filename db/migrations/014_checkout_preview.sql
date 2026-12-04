CREATE TABLE IF NOT EXISTS checkout_orders (
    reference TEXT PRIMARY KEY,
    product TEXT NOT NULL,
    amount INTEGER NOT NULL CHECK (amount > 0),
    session_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'CREATING'
);
