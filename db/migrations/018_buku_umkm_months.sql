-- Owner reviews are append-only and tied to the profile and evidence seen at save.
CREATE TABLE buku_umkm_month_reviews (
    id INTEGER PRIMARY KEY,
    month TEXT NOT NULL,
    actor_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch()),
    evidence_version TEXT NOT NULL,
    eligibility TEXT NOT NULL CHECK (eligibility IN ('','eligible','ineligible','manual')),
    eligibility_ref TEXT NOT NULL,
    turnover_complete INTEGER NOT NULL CHECK (turnover_complete IN (0,1)),
    turnover_ref TEXT NOT NULL,
    previous_year INTEGER CHECK (previous_year BETWEEN 0 AND 10000000000),
    outside_before INTEGER CHECK (outside_before BETWEEN 0 AND 10000000000),
    outside_month INTEGER CHECK (outside_month BETWEEN 0 AND 10000000000),
    other_aggregate INTEGER CHECK (other_aggregate BETWEEN 0 AND 10000000000),
    withheld INTEGER CHECK (withheld BETWEEN 0 AND 10000000000),
    paid INTEGER CHECK (paid BETWEEN 0 AND 10000000000),
    settlement_ref TEXT NOT NULL
);
CREATE INDEX buku_umkm_month_reviews_latest ON buku_umkm_month_reviews(month,id DESC);
