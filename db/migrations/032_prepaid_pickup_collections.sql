CREATE TABLE order_pickup_collections (
    order_id INTEGER PRIMARY KEY REFERENCES orders(id),
    staff_id INTEGER NOT NULL REFERENCES accounts(id),
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
