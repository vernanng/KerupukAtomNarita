CREATE TABLE orders (
    id INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts(id),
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
    UNIQUE(account_id, request_key)
);
CREATE INDEX orders_pending_expiry ON orders(expires_at) WHERE status='pending';
CREATE INDEX orders_account ON orders(account_id,id);

CREATE TABLE order_lines (
    order_id INTEGER NOT NULL REFERENCES orders(id),
    variant TEXT NOT NULL REFERENCES online_stock(variant),
    kg INTEGER NOT NULL CHECK(kg>0),
    unit_price INTEGER NOT NULL CHECK(unit_price>0),
    PRIMARY KEY(order_id,variant)
);
