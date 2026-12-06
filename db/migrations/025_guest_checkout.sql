CREATE TABLE delivery_quotes_with_guests (
    id TEXT PRIMARY KEY,
    account_id INTEGER REFERENCES accounts(id),
    cart TEXT NOT NULL,
    method TEXT NOT NULL CHECK(method IN ('pickup','moro','batam')),
    address TEXT NOT NULL,
    subtotal INTEGER NOT NULL CHECK(subtotal > 0),
    shipping_fee INTEGER NOT NULL CHECK(shipping_fee >= 0),
    total_kg INTEGER NOT NULL CHECK(total_kg > 0),
    created_at INTEGER NOT NULL,
    contact_phone TEXT,
    guest_browser_hash BLOB,
    guest_name TEXT,
    CHECK ((account_id IS NULL) = (guest_browser_hash IS NOT NULL)),
    CHECK (guest_browser_hash IS NULL OR
           (length(guest_browser_hash)=32 AND guest_name IS NOT NULL AND contact_phone IS NOT NULL))
);
INSERT INTO delivery_quotes_with_guests(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone)
    SELECT id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone FROM delivery_quotes;
DROP TABLE delivery_quotes;
ALTER TABLE delivery_quotes_with_guests RENAME TO delivery_quotes;
CREATE INDEX delivery_quotes_created ON delivery_quotes(created_at);

CREATE TABLE orders_with_guests (
    id INTEGER PRIMARY KEY,
    account_id INTEGER REFERENCES accounts(id),
    method TEXT NOT NULL CHECK(method IN ('pickup','moro','batam')),
    address TEXT NOT NULL,
    subtotal INTEGER NOT NULL CHECK(subtotal > 0),
    shipping_fee INTEGER NOT NULL CHECK(shipping_fee >= 0),
    total INTEGER NOT NULL CHECK(total = subtotal + shipping_fee),
    total_kg INTEGER NOT NULL CHECK(total_kg > 0),
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    request_key TEXT NOT NULL,
    contact_phone TEXT,
    guest_browser_hash BLOB,
    guest_name TEXT,
    CHECK ((account_id IS NULL) = (guest_browser_hash IS NOT NULL)),
    CHECK (guest_browser_hash IS NULL OR
           (length(guest_browser_hash)=32 AND guest_name IS NOT NULL AND contact_phone IS NOT NULL)),
    UNIQUE(account_id,request_key)
);
INSERT INTO orders_with_guests(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone)
    SELECT id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone FROM orders;
DROP TABLE orders;
ALTER TABLE orders_with_guests RENAME TO orders;
CREATE INDEX orders_pending_expiry ON orders(expires_at) WHERE status='pending';
CREATE INDEX orders_account ON orders(account_id,id);
CREATE UNIQUE INDEX orders_guest_quote ON orders(request_key) WHERE account_id IS NULL;

CREATE TRIGGER moro_credit_payment AFTER UPDATE OF status ON orders
WHEN NEW.account_id IS NOT NULL AND NEW.status IN ('paid','late_paid')
BEGIN
    INSERT OR IGNORE INTO moro_paid_weights VALUES (NEW.id,NEW.account_id,NEW.total_kg);
END;

CREATE TRIGGER alert_staff_on_payment AFTER UPDATE OF status ON orders
WHEN NEW.status IN ('paid','late_paid') AND OLD.status NOT IN ('paid','late_paid')
BEGIN
    INSERT INTO order_alerts(order_id, kind) VALUES (NEW.id, 'paid')
    ON CONFLICT(order_id,kind) DO NOTHING;
END;

CREATE TRIGGER buku_record_order_refund AFTER UPDATE OF status ON orders
WHEN NEW.status='refunded' AND OLD.status<>'refunded'
BEGIN
    INSERT INTO buku_order_events VALUES(NEW.id,'refund',unixepoch());
END;
