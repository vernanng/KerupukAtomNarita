ALTER TABLE buku_journal_lines RENAME TO buku_journal_lines_previous;
CREATE TABLE buku_journal_lines (
    journal_id INTEGER NOT NULL REFERENCES buku_journals(id),
    line INTEGER NOT NULL,
    account TEXT NOT NULL CHECK (account IN (
        'cash','bank','clearing','receivables','inventory','raw_oil','finished_goods','other_assets',
        'payables','other_liabilities','equity','sales','other_income','cogs','expense'
    )),
    side TEXT NOT NULL CHECK (side IN ('D','K')),
    amount INTEGER NOT NULL CHECK (amount BETWEEN 1 AND 10000000000),
    PRIMARY KEY(journal_id,line)
);
INSERT INTO buku_journal_lines(journal_id,line,account,side,amount)
SELECT journal_id,line,account,side,amount FROM buku_journal_lines_previous;
DROP TABLE buku_journal_lines_previous;
