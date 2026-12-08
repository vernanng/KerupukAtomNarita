CREATE TABLE order_payment_holds (
    order_id INTEGER PRIMARY KEY REFERENCES orders(id)
);
CREATE TABLE bon_payment_holds (
    pickup_id INTEGER PRIMARY KEY REFERENCES bon_pickups(id),
    amount INTEGER NOT NULL CHECK(amount>0)
);
