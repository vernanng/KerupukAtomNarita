CREATE TABLE apple_identities (
    subject TEXT PRIMARY KEY NOT NULL,
    account_id INTEGER NOT NULL UNIQUE REFERENCES accounts(id),
    email TEXT NOT NULL,
    is_private_email INTEGER NOT NULL CHECK(is_private_email IN (0,1)),
    encrypted_refresh_token BLOB NOT NULL,
    linked_at INTEGER NOT NULL,
    recovery_request_id INTEGER UNIQUE
);

CREATE TABLE apple_customer_registrations (
    token_hash BLOB PRIMARY KEY NOT NULL,
    subject TEXT NOT NULL UNIQUE,
    email TEXT NOT NULL,
    is_private_email INTEGER NOT NULL CHECK(is_private_email IN (0,1)),
    suggested_name TEXT NOT NULL,
    encrypted_refresh_token BLOB NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX apple_customer_registrations_expiry ON apple_customer_registrations(expires_at);

CREATE TEMP TABLE old_recovery_sequence (seq INTEGER);
INSERT INTO old_recovery_sequence SELECT seq FROM sqlite_sequence WHERE name='account_recovery_requests';

CREATE TABLE account_recovery_requests_with_apple (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    method TEXT NOT NULL CHECK(method IN ('google','facebook','email','apple')),
    identifier TEXT NOT NULL,
    password_hash BLOB,
    receipt_hash BLOB NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    CHECK ((method='email') = (password_hash IS NOT NULL))
);
INSERT INTO account_recovery_requests_with_apple(id,method,identifier,password_hash,receipt_hash,expires_at)
    SELECT id,method,identifier,password_hash,receipt_hash,expires_at FROM account_recovery_requests;
DROP TABLE account_recovery_requests;
ALTER TABLE account_recovery_requests_with_apple RENAME TO account_recovery_requests;
CREATE INDEX account_recovery_lookup ON account_recovery_requests(method,identifier);
CREATE INDEX account_recovery_expiry ON account_recovery_requests(expires_at);
UPDATE sqlite_sequence SET seq=max(seq,COALESCE((SELECT seq FROM old_recovery_sequence),0))
    WHERE name='account_recovery_requests';
INSERT INTO sqlite_sequence(name,seq)
SELECT 'account_recovery_requests',seq FROM old_recovery_sequence
WHERE NOT EXISTS(SELECT 1 FROM sqlite_sequence WHERE name='account_recovery_requests');
DROP TABLE old_recovery_sequence;

CREATE TABLE ios_oauth_flows (
    state_hash BLOB PRIMARY KEY NOT NULL,
    app_state TEXT NOT NULL,
    challenge TEXT NOT NULL,
    browser_hash BLOB NOT NULL,
    provider TEXT NOT NULL CHECK(provider IN ('google','facebook')),
    nonce TEXT NOT NULL,
    verifier TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX ios_oauth_flow_expiry ON ios_oauth_flows(expires_at);

CREATE TABLE ios_oauth_exchanges (
    code_hash BLOB PRIMARY KEY NOT NULL,
    challenge TEXT NOT NULL,
    provider TEXT NOT NULL CHECK(provider IN ('google','facebook')),
    subject TEXT NOT NULL,
    email TEXT NOT NULL,
    suggested_name TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX ios_oauth_exchange_expiry ON ios_oauth_exchanges(expires_at);
