ALTER TABLE order_google_analytics ADD COLUMN purchase_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE order_google_analytics ADD COLUMN purchase_due_at INTEGER NOT NULL DEFAULT 0;

-- A full pool meant the old sender never made a request.
UPDATE order_google_analytics SET last_status='retry:queue_full',purchase_sent_at=0
WHERE last_status='failed:queue_full';

-- Leave pre-existing purchases with unknown outcomes for owner review.
UPDATE order_google_analytics SET last_status='failed:unconfirmed',purchase_sent_at=0
WHERE last_status='sending';
UPDATE order_google_analytics SET purchase_sent_at=0 WHERE last_status LIKE 'failed:%';
UPDATE order_google_analytics SET last_status='skipped:historical'
WHERE last_status='' AND EXISTS(SELECT 1 FROM orders WHERE id=order_id AND status='paid');
