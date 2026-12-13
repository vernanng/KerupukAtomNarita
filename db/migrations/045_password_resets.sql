CREATE TABLE password_resets (
    reference_hash BLOB PRIMARY KEY NOT NULL,
    account_id INTEGER NOT NULL REFERENCES email_credentials(account_id),
    password_hash BLOB NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX password_resets_expiry ON password_resets(expires_at);
CREATE INDEX password_resets_account ON password_resets(account_id);

-- Also invalidate outstanding requests when older binaries change credentials.
CREATE TRIGGER clear_resets_on_delete BEFORE DELETE ON email_credentials BEGIN
    DELETE FROM password_resets WHERE account_id=OLD.account_id;
END;
CREATE TRIGGER clear_resets_on_change BEFORE UPDATE ON email_credentials BEGIN
    DELETE FROM password_resets WHERE account_id=OLD.account_id;
END;
