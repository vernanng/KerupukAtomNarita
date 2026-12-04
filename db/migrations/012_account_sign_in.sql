-- Google accounts do not have a legacy, verified WhatsApp number.
CREATE TABLE accounts_with_optional_phone (
    id INTEGER PRIMARY KEY,
    phone TEXT UNIQUE,
    role TEXT NOT NULL DEFAULT 'customer' CHECK(role IN ('customer','staff','owner'))
);
INSERT INTO accounts_with_optional_phone(id,phone,role) SELECT id,phone,role FROM accounts;
DROP TABLE accounts;
ALTER TABLE accounts_with_optional_phone RENAME TO accounts;

CREATE TABLE google_identities (
    subject TEXT PRIMARY KEY NOT NULL,
    account_id INTEGER NOT NULL UNIQUE REFERENCES accounts(id),
    linked_at INTEGER NOT NULL,
    recovery_request_id INTEGER UNIQUE
);
CREATE TABLE google_login_flows (
    state_hash BLOB PRIMARY KEY NOT NULL,
    browser_hash BLOB NOT NULL UNIQUE,
    verifier TEXT NOT NULL,
    nonce TEXT NOT NULL,
    intent TEXT NOT NULL CHECK(intent IN ('signin','register','link','recover')),
    next_url TEXT NOT NULL,
    session_hash BLOB,
    expires_at INTEGER NOT NULL
);
CREATE INDEX google_login_flows_expiry ON google_login_flows(expires_at);
CREATE TABLE email_credentials (
    email TEXT PRIMARY KEY NOT NULL,
    account_id INTEGER NOT NULL UNIQUE REFERENCES accounts(id),
    password_hash BLOB NOT NULL,
    recovery_request_id INTEGER UNIQUE
);
CREATE TABLE email_attempts (
    source_hash BLOB NOT NULL,
    email_hash BLOB NOT NULL,
    attempted_at INTEGER NOT NULL
);
CREATE INDEX email_attempts_source ON email_attempts(source_hash,attempted_at);
CREATE INDEX email_attempts_email ON email_attempts(email_hash,attempted_at);
CREATE INDEX email_attempts_expiry ON email_attempts(attempted_at);

CREATE TABLE account_recovery_requests (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    method TEXT NOT NULL CHECK(method IN ('google','email')),
    identifier TEXT NOT NULL,
    password_hash BLOB,
    receipt_hash BLOB NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    CHECK ((method='email') = (password_hash IS NOT NULL))
);
CREATE INDEX account_recovery_lookup ON account_recovery_requests(method,identifier);
CREATE INDEX account_recovery_expiry ON account_recovery_requests(expires_at);

ALTER TABLE delivery_quotes ADD COLUMN contact_phone TEXT;
ALTER TABLE orders ADD COLUMN contact_phone TEXT;
