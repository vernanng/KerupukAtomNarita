CREATE TABLE doku_bank_credit_history (
  payout TEXT NOT NULL REFERENCES doku_payouts(reference),
  version INTEGER NOT NULL CHECK (version >= 0),
  reference TEXT NOT NULL,
  day TEXT NOT NULL,
  amount INTEGER NOT NULL CHECK (amount > 0),
  source TEXT NOT NULL,
  evidence_kind TEXT NOT NULL CHECK (evidence_kind IN ('sandbox_export','fixture')),
  actor_id INTEGER NOT NULL REFERENCES accounts(id),
  corrected_by INTEGER NOT NULL REFERENCES accounts(id),
  correction TEXT NOT NULL CHECK (length(trim(correction)) > 0),
  corrected_at INTEGER NOT NULL DEFAULT (unixepoch()),
  PRIMARY KEY (payout,version)
);
CREATE INDEX doku_bank_credit_history_reference ON doku_bank_credit_history(reference COLLATE NOCASE);
