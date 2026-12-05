-- Narita's provisional books. Operational records are referenced without backfill.
CREATE TABLE buku_documents (
    id INTEGER PRIMARY KEY,
    day TEXT NOT NULL,
    reference TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK (length(trim(reference)) > 0),
    source TEXT NOT NULL CHECK (length(trim(source)) > 0),
    amount INTEGER NOT NULL CHECK (amount BETWEEN 0 AND 10000000000),
    origin TEXT NOT NULL CHECK (origin IN ('document','cash','batch','bon','xendit')),
    origin_reference TEXT NOT NULL COLLATE NOCASE,
    origin_source TEXT NOT NULL,
    replaces INTEGER UNIQUE REFERENCES buku_documents(id),
    submitted_by INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch()),
    CHECK ((origin='document') = (origin_reference=''))
);
CREATE INDEX buku_document_origin ON buku_documents(origin,origin_reference) WHERE origin<>'document';
CREATE INDEX buku_document_day ON buku_documents(day,id);

CREATE TABLE buku_document_returns (
    document_id INTEGER PRIMARY KEY REFERENCES buku_documents(id),
    reason TEXT NOT NULL CHECK (length(trim(reason)) > 0),
    actor_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE buku_journals (
    id INTEGER PRIMARY KEY,
    document_id INTEGER NOT NULL REFERENCES buku_documents(id),
    day TEXT NOT NULL,
    note TEXT NOT NULL CHECK (length(trim(note)) > 0),
    reverses INTEGER UNIQUE REFERENCES buku_journals(id),
    actor_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX buku_journal_day ON buku_journals(day,id);
CREATE INDEX buku_journal_document ON buku_journals(document_id,id);

CREATE TABLE buku_journal_lines (
    journal_id INTEGER NOT NULL REFERENCES buku_journals(id),
    line INTEGER NOT NULL,
    account TEXT NOT NULL CHECK (account IN (
        'cash','bank','clearing','receivables','inventory','other_assets',
        'payables','other_liabilities','equity','sales','other_income','cogs','expense'
    )),
    side TEXT NOT NULL CHECK (side IN ('D','K')),
    amount INTEGER NOT NULL CHECK (amount BETWEEN 1 AND 10000000000),
    PRIMARY KEY(journal_id,line)
);

CREATE TABLE buku_tax_annotations (
    id INTEGER PRIMARY KEY,
    journal_id INTEGER NOT NULL REFERENCES buku_journals(id),
    category TEXT NOT NULL CHECK (category IN ('gross','outside','pending')),
    fiscal_day TEXT,
    gross INTEGER CHECK (gross BETWEEN 0 AND 10000000000),
    note TEXT NOT NULL CHECK (length(trim(note)) > 0),
    actor_id INTEGER NOT NULL REFERENCES accounts(id),
    recorded_at INTEGER NOT NULL DEFAULT (unixepoch()),
    CHECK ((category='gross') = (gross IS NOT NULL) AND (category='gross') = (fiscal_day IS NOT NULL))
);
CREATE INDEX buku_tax_annotation_journal ON buku_tax_annotations(journal_id,id DESC);
