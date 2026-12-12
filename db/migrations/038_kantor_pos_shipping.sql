-- Add nationwide Kantor Pos (Pos Reguler) shipping and destination province tracking.
DROP TRIGGER IF EXISTS preserve_quote_payment_method;
CREATE TABLE kantor_pos_quotes (
    id TEXT PRIMARY KEY,
    account_id INTEGER REFERENCES accounts(id),
    cart TEXT NOT NULL,
    method TEXT NOT NULL CHECK(method IN ('pickup','moro','batam','karimun','tanjung_batu','kantor_pos')),
    address TEXT NOT NULL,
    shipping_province TEXT NOT NULL DEFAULT '',
    subtotal INTEGER NOT NULL CHECK(subtotal > 0),
    shipping_fee INTEGER NOT NULL CHECK(shipping_fee >= 0),
    total_kg INTEGER NOT NULL CHECK(total_kg > 0),
    created_at INTEGER NOT NULL,
    contact_phone TEXT,
    guest_browser_hash BLOB,
    guest_name TEXT,
    payment_method TEXT NOT NULL DEFAULT 'online' CHECK(payment_method='online' OR (payment_method='at_pickup' AND method='pickup')),
    CHECK (method<>'kantor_pos' OR shipping_province<>''),
    CHECK ((account_id IS NULL) = (guest_browser_hash IS NOT NULL)),
    CHECK (guest_browser_hash IS NULL OR
           (length(guest_browser_hash)=32 AND guest_name IS NOT NULL AND contact_phone IS NOT NULL))
);
INSERT INTO kantor_pos_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone,guest_browser_hash,guest_name,payment_method)
SELECT id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone,guest_browser_hash,guest_name,payment_method FROM delivery_quotes;
DROP TABLE delivery_quotes;
ALTER TABLE kantor_pos_quotes RENAME TO delivery_quotes;
CREATE INDEX delivery_quotes_created ON delivery_quotes(created_at);

CREATE TABLE kantor_pos_orders (
    id INTEGER PRIMARY KEY,
    account_id INTEGER REFERENCES accounts(id),
    method TEXT NOT NULL CHECK(method IN ('pickup','moro','batam','karimun','tanjung_batu','kantor_pos')),
    address TEXT NOT NULL,
    shipping_province TEXT NOT NULL DEFAULT '',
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
    payment_method TEXT NOT NULL DEFAULT 'online' CHECK(payment_method='online' OR (payment_method='at_pickup' AND method='pickup')),
    pickup_paid_by INTEGER REFERENCES accounts(id),
    CHECK (method<>'kantor_pos' OR shipping_province<>''),
    CHECK ((account_id IS NULL) = (guest_browser_hash IS NOT NULL)),
    CHECK (guest_browser_hash IS NULL OR
           (length(guest_browser_hash)=32 AND guest_name IS NOT NULL AND contact_phone IS NOT NULL)),
    UNIQUE(account_id, request_key)
);
INSERT INTO kantor_pos_orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone,guest_browser_hash,guest_name,payment_method,pickup_paid_by)
SELECT id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone,guest_browser_hash,guest_name,payment_method,pickup_paid_by FROM orders;
DROP TABLE orders;
ALTER TABLE kantor_pos_orders RENAME TO orders;
CREATE INDEX orders_pending_expiry ON orders(expires_at) WHERE status='pending';
CREATE INDEX orders_account ON orders(account_id,id);
CREATE INDEX orders_guest_latest ON orders(guest_browser_hash,created_at DESC,id DESC) WHERE guest_browser_hash IS NOT NULL;
CREATE UNIQUE INDEX orders_guest_quote ON orders(request_key) WHERE account_id IS NULL;

CREATE TRIGGER moro_credit_payment AFTER UPDATE OF status ON orders
WHEN NEW.account_id IS NOT NULL AND NEW.status IN ('paid','late_paid')
BEGIN
    INSERT OR IGNORE INTO moro_paid_weights VALUES (NEW.id,NEW.account_id,NEW.total_kg);
END;

CREATE TRIGGER alert_staff_on_payment AFTER UPDATE OF status ON orders
WHEN NEW.status IN ('paid','late_paid') AND OLD.status NOT IN ('paid','late_paid') AND NEW.payment_method='online'
BEGIN
    INSERT INTO order_alerts(order_id, kind) VALUES (NEW.id, 'paid')
    ON CONFLICT(order_id,kind) DO NOTHING;
END;

CREATE TRIGGER buku_record_order_refund AFTER UPDATE OF status ON orders
WHEN NEW.status='refunded' AND OLD.status<>'refunded'
BEGIN
    INSERT INTO buku_order_events VALUES(NEW.id,'refund',unixepoch());
END;

-- A previous binary can still create legacy orders, but it must not turn a
-- saved pay-at-pickup quote into a prepaid order after a rollback.
CREATE TRIGGER preserve_quote_payment_method BEFORE INSERT ON orders
WHEN EXISTS (
    SELECT 1 FROM delivery_quotes q
    WHERE q.id=NEW.request_key AND q.account_id IS NEW.account_id AND q.guest_browser_hash IS NEW.guest_browser_hash
    AND q.payment_method<>'' AND q.payment_method<>NEW.payment_method
)
BEGIN
    SELECT RAISE(ABORT, 'order payment method does not match quote');
END;
