-- The profile begins unknown. Each save adds a dated snapshot without backfill.
CREATE TABLE buku_tax_profiles (
    id INTEGER PRIMARY KEY,
    effective_on TEXT NOT NULL,
    legal_form TEXT NOT NULL,
    registered_on TEXT NOT NULL,
    framework TEXT NOT NULL,
    framework_on TEXT NOT NULL,
    tax_year_start TEXT NOT NULL,
    pph_regime TEXT NOT NULL,
    pph_on TEXT NOT NULL,
    pkp_status TEXT NOT NULL,
    pkp_on TEXT NOT NULL,
    actor_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch()),
    CHECK (registered_on <= effective_on AND framework_on <= effective_on
        AND pph_on <= effective_on AND pkp_on <= effective_on),
    CHECK ((framework_on = '' OR framework <> '') AND (pph_on = '' OR pph_regime <> '')
        AND (pkp_on = '' OR pkp_status <> ''))
);
CREATE INDEX buku_tax_profile_effective ON buku_tax_profiles(effective_on, id DESC);
