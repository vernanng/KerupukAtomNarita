-- Self-reported contact only. Shared numbers are allowed.
CREATE TABLE registration_contacts (
    account_id INTEGER PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    whatsapp TEXT NOT NULL CHECK (
        length(whatsapp) BETWEEN 12 AND 16
        AND substr(whatsapp, 1, 4) = '+628'
        AND substr(whatsapp, 2) NOT GLOB '*[^0-9]*'
    )
);
