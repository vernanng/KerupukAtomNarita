-- Keep the inventory, order and Bon quantities and amounts on their existing rows.
UPDATE online_stock SET variant='panjang' WHERE variant IN ('lonjong','longjong');
UPDATE order_lines SET variant='panjang' WHERE variant IN ('lonjong','longjong');
UPDATE bon_lines SET variant='panjang' WHERE variant IN ('lonjong','longjong');

-- Carts are sorted URL-encoded quantities. Match complete keys, including a
-- Panjang-only cart, without changing the ordering or other fields.
UPDATE delivery_quotes
SET cart=substr(replace(replace('&'||cart, '&lonjong=', '&panjang='), '&longjong=', '&panjang='), 2)
WHERE instr('&'||cart, '&lonjong=') > 0 OR instr('&'||cart, '&longjong=') > 0;

-- Earlier servers attempt to insert even the first applied migration at
-- startup. Refuse that write before they can serve the converted inventory.
CREATE TRIGGER require_panjang_aware_server
BEFORE INSERT ON schema_migrations
WHEN NEW.name='002_shop.sql'
BEGIN
    SELECT RAISE(ABORT, 'Database uses the Panjang inventory key. Start a release with migration 020.');
END;
