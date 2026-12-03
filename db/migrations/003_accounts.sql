CREATE TABLE accounts (
    id INTEGER PRIMARY KEY,
    phone TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL DEFAULT 'customer' CHECK(role IN ('customer','staff','owner'))
);
CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY NOT NULL,
    account_id INTEGER NOT NULL REFERENCES accounts(id),
    expires_at INTEGER NOT NULL
);
CREATE TABLE login_challenges (
    token_hash BLOB PRIMARY KEY NOT NULL,
    code_hash BLOB NOT NULL,
    phone TEXT NOT NULL,
    source TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 5
);
CREATE INDEX login_challenges_phone_time ON login_challenges(phone,created_at);
CREATE INDEX login_challenges_source_time ON login_challenges(source,created_at);
