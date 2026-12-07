CREATE TABLE saved_carts (
    owner TEXT PRIMARY KEY,
    cart TEXT NOT NULL,
    skipped_by INTEGER REFERENCES accounts(id)
);
CREATE INDEX orders_guest_latest ON orders(guest_browser_hash,created_at DESC,id DESC) WHERE guest_browser_hash IS NOT NULL;
