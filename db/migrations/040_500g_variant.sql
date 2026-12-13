-- Track shared per-variety inventory in grams and support 500 g and 1 kg order lines.
ALTER TABLE online_stock ADD COLUMN grams INTEGER NOT NULL DEFAULT 0 CHECK(typeof(grams) = 'integer' AND grams >= 0);
UPDATE online_stock SET grams = kg * 1000;

CREATE TRIGGER sync_online_stock_grams_from_kg
AFTER UPDATE OF kg ON online_stock
WHEN NEW.grams = OLD.grams AND NEW.kg <> OLD.kg
BEGIN
    UPDATE online_stock
    SET grams = MAX(0, OLD.grams + (NEW.kg - OLD.kg) * 1000)
    WHERE variant = NEW.variant;
END;

ALTER TABLE delivery_quotes ADD COLUMN total_grams INTEGER NOT NULL DEFAULT 0 CHECK(typeof(total_grams) = 'integer' AND total_grams >= 0);
UPDATE delivery_quotes SET total_grams = total_kg * 1000;

CREATE TRIGGER sync_quote_total_grams
AFTER INSERT ON delivery_quotes
WHEN NEW.total_grams = 0 AND NEW.total_kg > 0
BEGIN
    UPDATE delivery_quotes SET total_grams = NEW.total_kg * 1000 WHERE id = NEW.id;
END;

ALTER TABLE orders ADD COLUMN total_grams INTEGER NOT NULL DEFAULT 0 CHECK(typeof(total_grams) = 'integer' AND total_grams >= 0);
UPDATE orders SET total_grams = total_kg * 1000;

CREATE TRIGGER sync_order_total_grams
AFTER INSERT ON orders
WHEN NEW.total_grams = 0 AND NEW.total_kg > 0
BEGIN
    UPDATE orders SET total_grams = NEW.total_kg * 1000 WHERE id = NEW.id;
END;

CREATE TABLE order_lines_500g (
    order_id INTEGER NOT NULL REFERENCES orders(id),
    variant TEXT NOT NULL REFERENCES online_stock(variant),
    kg INTEGER NOT NULL CHECK(kg >= 0),
    unit_price INTEGER NOT NULL CHECK(unit_price > 0),
    pack_grams INTEGER NOT NULL DEFAULT 1000 CHECK(pack_grams IN (500, 1000)),
    quantity INTEGER NOT NULL DEFAULT 0 CHECK(quantity >= 0),
    PRIMARY KEY(order_id, variant, pack_grams),
    CHECK((pack_grams = 1000 AND kg > 0) OR (pack_grams = 500 AND quantity > 0 AND kg = 0))
);
INSERT INTO order_lines_500g(order_id, variant, kg, unit_price, pack_grams, quantity)
SELECT order_id, variant, kg, unit_price, 1000, kg FROM order_lines;
DROP TABLE order_lines;
ALTER TABLE order_lines_500g RENAME TO order_lines;

CREATE TRIGGER sync_order_line_quantity
AFTER INSERT ON order_lines
WHEN NEW.pack_grams = 1000 AND NEW.quantity = 0 AND NEW.kg > 0
BEGIN
    UPDATE order_lines
    SET quantity = NEW.kg
    WHERE order_id = NEW.order_id AND variant = NEW.variant AND pack_grams = NEW.pack_grams;
END;
