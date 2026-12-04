-- Keep legacy roles intact. Older releases see managed accounts as customers.
CREATE TABLE owner_access (
    id INTEGER PRIMARY KEY CHECK (id=1),
    email TEXT NOT NULL UNIQUE,
    subject TEXT NOT NULL UNIQUE,
    account_id INTEGER NOT NULL UNIQUE REFERENCES accounts(id),
    password_enrolled INTEGER NOT NULL DEFAULT 0 CHECK (password_enrolled IN (0,1))
);

CREATE TABLE staff_access (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    email TEXT NOT NULL UNIQUE,
    subject TEXT UNIQUE,
    account_id INTEGER UNIQUE REFERENCES accounts(id),
    CHECK ((subject IS NULL) = (account_id IS NULL))
);

-- A session minted by an older release or an ordinary sign-in cannot inherit
-- a managed role. The Google timestamp also gates owner password enrollment.
CREATE TABLE managed_access_sessions (
    token_hash BLOB PRIMARY KEY NOT NULL REFERENCES sessions(token_hash) ON DELETE CASCADE,
    google_verified_at INTEGER
);

CREATE TRIGGER managed_access_session_cleanup AFTER DELETE ON sessions
BEGIN
    DELETE FROM managed_access_sessions WHERE token_hash=OLD.token_hash;
END;

CREATE VIEW account_access_roles AS
SELECT a.id, a.phone,
    CASE WHEN o.account_id IS NOT NULL THEN 'owner'
         WHEN s.account_id IS NOT NULL THEN 'staff'
         ELSE a.role END AS role,
    (o.account_id IS NOT NULL OR s.account_id IS NOT NULL) AS managed
FROM accounts a
LEFT JOIN owner_access o ON o.account_id=a.id
LEFT JOIN staff_access s ON s.account_id=a.id;

CREATE VIEW managed_owner_sessions AS
SELECT s.token_hash, s.account_id, s.expires_at, m.google_verified_at
FROM sessions s
JOIN owner_access o ON o.account_id=s.account_id
JOIN managed_access_sessions m ON m.token_hash=s.token_hash;
