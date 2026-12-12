CREATE TABLE IF NOT EXISTS quote_google_analytics (
    quote_id TEXT PRIMARY KEY REFERENCES delivery_quotes(id) ON DELETE CASCADE,
    ga_client_id TEXT NOT NULL,
    ga_session_id INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS order_google_analytics (
    order_id INTEGER PRIMARY KEY REFERENCES orders(id) ON DELETE CASCADE,
    ga_client_id TEXT NOT NULL,
    ga_session_id INTEGER NOT NULL DEFAULT 0,
    purchase_sent_at INTEGER NOT NULL DEFAULT 0,
    ads_conversion_sent_at INTEGER NOT NULL DEFAULT 0,
    last_status TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_order_google_analytics_created ON order_google_analytics(created_at DESC, order_id DESC);
