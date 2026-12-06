-- Earlier servers attempt to insert even the first applied migration at
-- startup. Refuse that write before they can serve the converted inventory
-- without the Panjang request validation.
CREATE TRIGGER require_panjang_aware_server
BEFORE INSERT ON schema_migrations
WHEN NEW.name='002_shop.sql'
BEGIN
    SELECT RAISE(ABORT, 'Database uses the Panjang inventory key. Start a release with migration 021.');
END;
