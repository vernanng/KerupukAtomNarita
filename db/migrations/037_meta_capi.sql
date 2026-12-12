CREATE TABLE IF NOT EXISTS meta_order_attribution (
    order_id INTEGER PRIMARY KEY REFERENCES orders(id) ON DELETE CASCADE,
    fbp TEXT NOT NULL DEFAULT '',
    fbc TEXT NOT NULL DEFAULT '',
    client_user_agent TEXT NOT NULL DEFAULT '',
    client_ip_address TEXT NOT NULL DEFAULT '',
    purchase_sent_at INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS meta_capi_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    event_name TEXT NOT NULL,
    event_id TEXT NOT NULL,
    order_id INTEGER REFERENCES orders(id) ON DELETE SET NULL,
    source_url TEXT NOT NULL DEFAULT '',
    test_event_code TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('sent','failed')),
    http_status INTEGER NOT NULL DEFAULT 0,
    events_received INTEGER NOT NULL DEFAULT 0,
    fbtrace_id TEXT NOT NULL DEFAULT '',
    error_detail TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_meta_capi_events_created ON meta_capi_events(created_at DESC, id DESC);
