CREATE TABLE IF NOT EXISTS whatsapp_conversations (
    phone TEXT PRIMARY KEY,
    profile_name TEXT NOT NULL DEFAULT '',
    last_message_preview TEXT NOT NULL DEFAULT '',
    last_message_direction TEXT NOT NULL DEFAULT 'inbound' CHECK (last_message_direction IN ('inbound','outbound')),
    last_message_at INTEGER NOT NULL DEFAULT 0,
    last_inbound_at INTEGER NOT NULL DEFAULT 0,
    last_inbound_provider_id TEXT NOT NULL DEFAULT '',
    unread_count INTEGER NOT NULL DEFAULT 0 CHECK (unread_count >= 0),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_whatsapp_conversations_recent
    ON whatsapp_conversations(last_message_at DESC, phone ASC);

CREATE TABLE IF NOT EXISTS whatsapp_inbox_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    phone TEXT NOT NULL REFERENCES whatsapp_conversations(phone) ON DELETE CASCADE,
    provider_message_id TEXT UNIQUE,
    direction TEXT NOT NULL CHECK (direction IN ('inbound','outbound')),
    message_type TEXT NOT NULL DEFAULT 'text',
    body TEXT NOT NULL DEFAULT '',
    media_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'received' CHECK (status IN ('received','queued','accepted','sent','delivered','read','failed','unknown')),
    error_detail TEXT NOT NULL DEFAULT '',
    sent_by INTEGER REFERENCES accounts(id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_whatsapp_inbox_messages_phone
    ON whatsapp_inbox_messages(phone, created_at ASC, id ASC);

CREATE TABLE IF NOT EXISTS whatsapp_pending_statuses (
    provider_message_id TEXT PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('sent','delivered','read','failed','unknown')),
    pricing_category TEXT NOT NULL DEFAULT '',
    error_detail TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_registration_contacts_whatsapp
    ON registration_contacts(whatsapp);

CREATE INDEX IF NOT EXISTS idx_orders_contact_phone_id
    ON orders(contact_phone, id DESC);

CREATE INDEX IF NOT EXISTS idx_accounts_phone_id
    ON accounts(phone, id DESC);
