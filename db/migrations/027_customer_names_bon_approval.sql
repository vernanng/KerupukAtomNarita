ALTER TABLE accounts ADD COLUMN customer_name TEXT NOT NULL DEFAULT ''
    CHECK (customer_name = trim(customer_name) AND length(customer_name) <= 100);

CREATE TABLE google_customer_registrations (
    token_hash BLOB PRIMARY KEY NOT NULL,
    subject TEXT NOT NULL,
    verified_email TEXT NOT NULL,
    next_url TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);

CREATE TABLE bon_pickup_approvals (
    pickup_id INTEGER PRIMARY KEY REFERENCES bon_pickups(id),
    owner_id INTEGER NOT NULL REFERENCES accounts(id),
    approved_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TRIGGER bon_approval_requires_owner BEFORE INSERT ON bon_pickup_approvals
WHEN NOT EXISTS (SELECT 1 FROM account_access_roles WHERE id = NEW.owner_id AND role = 'owner')
BEGIN
    SELECT RAISE(ABORT, 'Bon approval must be recorded by the owner');
END;

-- Historical reservations remain valid. New transitions need an approval
-- recorded by the per-pickup path, including if the previous binary runs.
CREATE TRIGGER bon_pickup_starts_requested BEFORE INSERT ON bon_pickups
WHEN NEW.state <> 'requested' OR NEW.approved_by IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'Bon pickup must start as a request');
END;

CREATE TRIGGER bon_pickup_requires_approval BEFORE UPDATE OF state ON bon_pickups
WHEN (NEW.state = 'reserved' AND OLD.state <> 'reserved' AND
      (OLD.state <> 'requested' OR NOT EXISTS (
          SELECT 1 FROM bon_pickup_approvals a
          WHERE a.pickup_id = OLD.id AND a.owner_id = NEW.approved_by
      ))) OR (NEW.state = 'collected' AND OLD.state NOT IN ('reserved','collected'))
BEGIN
    SELECT RAISE(ABORT, 'Bon pickup requires owner approval');
END;
