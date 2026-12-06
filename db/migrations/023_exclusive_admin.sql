-- Keep legacy owner and staff bindings available when sole-admin mode is off.
CREATE TABLE exclusive_admin_access (
    email TEXT PRIMARY KEY NOT NULL,
    subject TEXT NOT NULL UNIQUE,
    account_id INTEGER NOT NULL UNIQUE REFERENCES accounts(id),
    password_enrolled INTEGER NOT NULL DEFAULT 0 CHECK (password_enrolled IN (0,1))
);

CREATE VIEW effective_owner_access AS
SELECT email, subject, account_id, password_enrolled, 0 AS exclusive
FROM owner_access;
