-- Rename keys in place. A conflicting primary key aborts the migration rather
-- than combining stock or changing the number or value of historical lines.
UPDATE online_stock SET variant = 'panjang' WHERE variant IN ('lonjong', 'longjong');
UPDATE order_lines SET variant = 'panjang' WHERE variant IN ('lonjong', 'longjong');
UPDATE bon_lines SET variant = 'panjang' WHERE variant IN ('lonjong', 'longjong');

-- Checkout serialized quantities as URL-encoded key/value pairs. Match only
-- complete keys, including the first key, and preserve the rest of each quote.
UPDATE delivery_quotes
SET cart = substr(replace(replace('&' || cart, '&lonjong=', '&panjang='), '&longjong=', '&panjang='), 2)
WHERE instr('&' || cart, '&lonjong=') > 0 OR instr('&' || cart, '&longjong=') > 0;
