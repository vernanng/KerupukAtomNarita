CREATE TABLE facebook_identities (
    subject TEXT PRIMARY KEY NOT NULL,
    account_id INTEGER NOT NULL UNIQUE REFERENCES accounts(id),
    linked_at INTEGER NOT NULL,
    recovery_request_id INTEGER UNIQUE
);

CREATE TABLE facebook_login_flows (
    state_hash BLOB PRIMARY KEY NOT NULL,
    browser_hash BLOB NOT NULL UNIQUE,
    intent TEXT NOT NULL CHECK(intent IN ('signin','register','link','recover')),
    next_url TEXT NOT NULL,
    session_hash BLOB,
    expires_at INTEGER NOT NULL
);
CREATE INDEX facebook_login_flows_expiry ON facebook_login_flows(expires_at);

CREATE TABLE facebook_customer_registrations (
    token_hash BLOB PRIMARY KEY NOT NULL,
    subject TEXT NOT NULL,
    email TEXT NOT NULL,
    suggested_name TEXT NOT NULL DEFAULT '',
    next_url TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);

CREATE TABLE account_recovery_requests_with_facebook (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    method TEXT NOT NULL CHECK(method IN ('google','facebook','email')),
    identifier TEXT NOT NULL,
    password_hash BLOB,
    receipt_hash BLOB NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    CHECK ((method='email') = (password_hash IS NOT NULL))
);
INSERT INTO account_recovery_requests_with_facebook(id,method,identifier,password_hash,receipt_hash,expires_at)
    SELECT id,method,identifier,password_hash,receipt_hash,expires_at FROM account_recovery_requests;
DROP TABLE account_recovery_requests;
ALTER TABLE account_recovery_requests_with_facebook RENAME TO account_recovery_requests;
CREATE INDEX account_recovery_lookup ON account_recovery_requests(method,identifier);
CREATE INDEX account_recovery_expiry ON account_recovery_requests(expires_at);
