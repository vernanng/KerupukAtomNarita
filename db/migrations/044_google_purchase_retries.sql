ALTER TABLE order_google_analytics ADD COLUMN purchase_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE order_google_analytics ADD COLUMN purchase_due_at INTEGER NOT NULL DEFAULT 0;

-- The old sender could have reached Google. Keep its claim marker for a rollback.
UPDATE order_google_analytics SET last_status='failed:unconfirmed'
WHERE last_status='sending';
