CREATE TABLE moro_delivery_eligibility (
    account_id INTEGER PRIMARY KEY REFERENCES accounts(id)
);

CREATE TABLE delivery_quotes (
    id TEXT PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts(id),
    cart TEXT NOT NULL,
    method TEXT NOT NULL CHECK(method IN ('pickup','moro','batam')),
    address TEXT NOT NULL,
    subtotal INTEGER NOT NULL CHECK(subtotal > 0),
    shipping_fee INTEGER NOT NULL CHECK(shipping_fee >= 0),
    total_kg INTEGER NOT NULL CHECK(total_kg > 0),
    created_at INTEGER NOT NULL
);
CREATE INDEX delivery_quotes_created ON delivery_quotes(created_at);
