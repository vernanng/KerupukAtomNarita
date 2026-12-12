CREATE TABLE IF NOT EXISTS whatsapp_templates (
    name TEXT PRIMARY KEY,
    language TEXT NOT NULL DEFAULT 'id',
    category TEXT NOT NULL CHECK (category IN ('utility','marketing','authentication','service')),
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','env','webhook')),
    reclassified_from TEXT NOT NULL DEFAULT '',
    pending_category TEXT NOT NULL DEFAULT '',
    pending_change_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS whatsapp_marketing_consents (
    phone TEXT PRIMARY KEY,
    account_id INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    customer_name TEXT NOT NULL DEFAULT '',
    opted_in INTEGER NOT NULL CHECK (opted_in IN (0,1)),
    source TEXT NOT NULL CHECK (source IN ('checkout','account','webhook_stop','admin')),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS quote_whatsapp_consents (
    quote_id TEXT PRIMARY KEY REFERENCES delivery_quotes(id) ON DELETE CASCADE,
    opted_in INTEGER NOT NULL CHECK (opted_in IN (0,1))
);

CREATE TABLE IF NOT EXISTS whatsapp_campaigns (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    template_name TEXT NOT NULL,
    template_language TEXT NOT NULL,
    body_param TEXT NOT NULL DEFAULT '',
    ttl_seconds INTEGER NOT NULL DEFAULT 0,
    product_policy TEXT NOT NULL DEFAULT '',
    target_mode TEXT NOT NULL CHECK (target_mode IN ('opted_in','test_phone')),
    created_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    recipient_count INTEGER NOT NULL DEFAULT 0,
    accepted_count INTEGER NOT NULL DEFAULT 0,
    failed_count INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS whatsapp_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    provider_message_id TEXT UNIQUE,
    order_id INTEGER REFERENCES orders(id) ON DELETE SET NULL,
    order_alert_kind TEXT NOT NULL DEFAULT '',
    campaign_id INTEGER REFERENCES whatsapp_campaigns(id) ON DELETE SET NULL,
    phone TEXT NOT NULL,
    template_name TEXT NOT NULL,
    template_language TEXT NOT NULL,
    template_category TEXT NOT NULL CHECK (template_category IN ('utility','marketing','authentication','service')),
    api_endpoint TEXT NOT NULL CHECK (api_endpoint IN ('messages','marketing_messages')),
    status TEXT NOT NULL CHECK (status IN ('queued','accepted','sent','delivered','read','failed','unknown')),
    ttl_seconds INTEGER NOT NULL DEFAULT 0,
    pricing_category TEXT NOT NULL DEFAULT '',
    error_detail TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
    ,updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_whatsapp_messages_created ON whatsapp_messages(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_whatsapp_messages_phone ON whatsapp_messages(phone);
CREATE INDEX IF NOT EXISTS idx_whatsapp_messages_order ON whatsapp_messages(order_id, order_alert_kind);
CREATE INDEX IF NOT EXISTS idx_whatsapp_messages_campaign ON whatsapp_messages(campaign_id);

CREATE TABLE IF NOT EXISTS whatsapp_webhook_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    event_kind TEXT NOT NULL,
    provider_message_id TEXT NOT NULL DEFAULT '',
    template_name TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL,
    received_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_whatsapp_webhook_events_received ON whatsapp_webhook_events(received_at DESC, id DESC);
