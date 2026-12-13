CREATE TABLE IF NOT EXISTS whatsapp_contacts (
    phone TEXT PRIMARY KEY,
    display_name TEXT NOT NULL DEFAULT '',
    tags TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_whatsapp_contacts_name
    ON whatsapp_contacts(display_name COLLATE NOCASE, phone ASC);

CREATE TABLE IF NOT EXISTS whatsapp_quick_replies (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    title TEXT NOT NULL,
    shortcut TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_whatsapp_quick_replies_title
    ON whatsapp_quick_replies(title COLLATE NOCASE, id ASC);

INSERT INTO whatsapp_quick_replies(title, shortcut, body) VALUES
    ('Konfirmasi pesanan', '/konfirmasi', 'Terima kasih, pesanan Kerupuk Atom Narita Anda sudah kami terima dan sedang diproses.'),
    ('Pesanan siap diambil', '/ambil', 'Pesanan Kerupuk Atom Narita Anda sudah siap diambil di toko Jl. Jend. Sudirman, Moro. Silakan tunjukkan nomor pesanan saat pengambilan.'),
    ('Info pemesanan online', '/pesan', 'Untuk pemesanan praktis dan cek stok terbaru Kerupuk Atom Narita, silakan pesan langsung di https://kerupukatomnarita.com');

ALTER TABLE whatsapp_inbox_messages ADD COLUMN reply_to_provider_id TEXT NOT NULL DEFAULT '';
ALTER TABLE whatsapp_inbox_messages ADD COLUMN media_filename TEXT NOT NULL DEFAULT '';
