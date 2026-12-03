CREATE TABLE IF NOT EXISTS order_alerts (
    order_id INTEGER NOT NULL REFERENCES orders(id),
    kind TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','sending','sent','unknown')),
    claimed_at INTEGER,
    PRIMARY KEY (order_id, kind)
);

CREATE TRIGGER IF NOT EXISTS alert_staff_on_payment AFTER UPDATE OF status ON orders
WHEN NEW.status IN ('paid','late_paid') AND OLD.status NOT IN ('paid','late_paid')
BEGIN
    INSERT INTO order_alerts(order_id, kind) VALUES (NEW.id, 'paid')
    ON CONFLICT(order_id,kind) DO NOTHING;
END;

INSERT INTO order_alerts(order_id,kind)
SELECT id,'paid' FROM orders WHERE status IN ('paid','late_paid')
ON CONFLICT(order_id,kind) DO NOTHING;
