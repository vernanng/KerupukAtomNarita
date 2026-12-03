CREATE TABLE moro_delivery_delegates (
    account_id INTEGER PRIMARY KEY REFERENCES accounts(id)
);
CREATE TABLE moro_paid_weights (
    order_id INTEGER PRIMARY KEY REFERENCES orders(id),
    account_id INTEGER NOT NULL REFERENCES accounts(id),
    kg INTEGER NOT NULL CHECK(kg > 0)
);
CREATE INDEX moro_paid_weights_customer ON moro_paid_weights(account_id);

CREATE TRIGGER moro_unlock AFTER INSERT ON moro_paid_weights
WHEN (SELECT SUM(kg) FROM moro_paid_weights WHERE account_id=NEW.account_id) >= 10
BEGIN
    INSERT OR IGNORE INTO moro_delivery_eligibility VALUES (NEW.account_id);
END;

CREATE TRIGGER moro_credit_payment AFTER UPDATE OF status ON orders
WHEN NEW.status IN ('paid','late_paid')
BEGIN
    INSERT OR IGNORE INTO moro_paid_weights VALUES (NEW.id,NEW.account_id,NEW.total_kg);
END;

-- Previously confirmed payments still count, including fully refunded orders.
INSERT INTO moro_paid_weights
    SELECT id,account_id,total_kg FROM orders WHERE status IN ('paid','late_paid','refunded');
