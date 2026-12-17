-- Run on a restored copy with sqlite3 -readonly. One statement = one read snapshot.
-- IDs are local to the indicated table; no contact details or payment tokens.
-- Match internal/catalog.ValidStorageKey, including the historical Bulat spelling.
WITH catalog(variant) AS (
    VALUES ('bulat'), ('panjang'), ('warna-warni-panjang'), ('warna-warna-bulat')
), lines AS (
    SELECT order_id, SUM(quantity * unit_price) AS subtotal,
           SUM(quantity * pack_grams) AS grams,
           MIN(typeof(quantity) = 'integer' AND quantity > 0 AND kg = CASE pack_grams WHEN 1000 THEN quantity ELSE 0 END) AS valid
    FROM order_lines GROUP BY order_id
), findings AS (
    SELECT 'order' AS entity, o.id AS record_id, 'lines or totals' AS discrepancy
    FROM orders o LEFT JOIN lines l ON l.order_id = o.id
    WHERE l.order_id IS NULL OR NOT l.valid OR o.subtotal <> l.subtotal
       OR o.total <> l.subtotal + o.shipping_fee OR o.total_grams <> l.grams
       OR o.total_kg <> (l.grams + 999) / 1000
    UNION ALL
    SELECT 'stock', variant, 'missing stock row' FROM catalog
    WHERE NOT EXISTS (SELECT 1 FROM online_stock s WHERE s.variant = catalog.variant)
    UNION ALL
    SELECT 'stock', variant, 'unknown stock key' FROM online_stock
    WHERE variant NOT IN (SELECT variant FROM catalog)
    UNION ALL
    SELECT 'stock', variant, 'grams or legacy kg' FROM online_stock
    WHERE grams < 0 OR grams % 500 <> 0 OR kg <> grams / 1000
    UNION ALL
    SELECT 'order', o.id, 'missing refund attempt'
    FROM orders o LEFT JOIN payment_resolutions x ON x.order_id = o.id
    WHERE (o.status = 'refunded' OR x.refund_state = 'SUCCEEDED') AND NOT EXISTS (
        SELECT 1 FROM doku_attempts a WHERE a.order_id = o.id)
    UNION ALL
    SELECT 'order', o.id, 'DOKU payment or refund'
    FROM doku_attempts a JOIN orders o ON o.id = a.order_id
    LEFT JOIN doku_activity p ON p.reference = a.reference AND p.kind = 'payment'
    LEFT JOIN doku_activity r ON r.reference = a.reference AND r.kind = 'refund'
    LEFT JOIN payment_resolutions x ON x.order_id = o.id
    WHERE o.payment_method <> 'online' OR a.amount <> o.total
       OR (a.state IN ('paid','refunded')) <> (p.id IS NOT NULL)
       OR (a.state = 'paid') <> (o.status IN ('paid','late_paid'))
       OR p.amount <> a.amount OR p.provider_reference <> a.request_id
       OR (a.state = 'refunded') <> (r.id IS NOT NULL)
       OR (a.state = 'refunded') <> (o.status = 'refunded') OR r.amount <> a.amount
       OR (x.choice = 'refund' AND o.status NOT IN ('late_paid','refunded'))
       OR (a.state = 'refunded') <> (x.refund_state IS 'SUCCEEDED')
       OR r.channel <> p.channel OR r.happened_at < p.happened_at
       OR (r.id IS NOT NULL AND (x.choice IS NOT 'refund' OR x.provider_reference IS NOT r.provider_reference))
    UNION ALL
    SELECT 'bon', b.id, 'lines or totals'
    FROM bon_pickups b LEFT JOIN bon_lines l ON l.pickup_id = b.id
    GROUP BY b.id HAVING b.kg IS NOT SUM(l.kg) OR b.total IS NOT SUM(l.kg * l.unit_price)
    UNION ALL
    SELECT 'bon', id, 'receipts exceed balance or precede collection'
    FROM bon_balances WHERE due < 0 OR (state <> 'collected' AND paid > 0)
    UNION ALL
    SELECT 'bon', a.pickup_id, 'DOKU installment'
    FROM doku_attempts a JOIN bon_balances balance ON balance.id = a.pickup_id
    LEFT JOIN doku_activity p ON p.reference = a.reference AND p.kind = 'payment'
    LEFT JOIN doku_activity r ON r.reference = a.reference AND r.kind = 'refund'
    LEFT JOIN bon_receipts b ON b.channel = 'doku' AND b.reference = a.reference
    WHERE r.id IS NOT NULL OR a.state = 'refunded'
       OR (a.state = 'pending' AND a.amount > balance.due)
       OR (a.state = 'paid') <> (p.id IS NOT NULL) OR (a.state = 'paid') <> (b.id IS NOT NULL)
       OR p.provider_reference <> a.request_id OR p.amount <> a.amount
       OR b.amount <> a.amount OR b.pickup_id <> a.pickup_id
    UNION ALL
    SELECT 'bon', b.pickup_id, 'missing DOKU attempt'
    FROM bon_receipts b WHERE b.channel = 'doku' AND NOT EXISTS (
        SELECT 1 FROM doku_attempts a WHERE a.reference = b.reference AND a.pickup_id IS NOT NULL)
)
SELECT entity, record_id, discrepancy FROM findings ORDER BY entity, record_id, discrepancy;
