# Narita #622 — offline shadow admission

Run `python3 -B -m unittest -v test_scheduler` here (standard library only).
Tests save signed JSON batches and a disposable SQLite database under this
folder, then remove them. No provider, dispatcher or real lease is involved.

**Trust boundary.** Only the JSON batch on stdin is caller input. The scheduler
pins `synthetic/narita#622` and different RSA public keys for `fixture-observer`
and `fixture-reader`. The latter represents the trusted issue/ownership reader:
it independently publishes a signed current snapshot to the database's single
`authority` slot. The clock, database and reader's publication path are trusted.
Private keys ship in the tests; this qualifies admission logic, not real identity
or protection against someone rolling back the database.

Under `BEGIN IMMEDIATE`, the scheduler reads that slot and checks freshness
again, including on replay. Both timestamps must be 0–60 seconds old and the
read must be at least as recent as every observation. A revision, generation or
owner mismatch rejects the whole batch and reports the authoritative state and
conflicting indexes. Retry only with matching evidence for an unowned issue.

**Local verification:** Python 3.12.3, 12 tests passed. Revision `a` × 40,
generation 7 produced one `shadow-1` proposal and reservation. A new Python
process replayed the saved file without changing the database. Tests compare
SQLite dumps across refusals, including changed authority, forged or expired
records, and an injected failure between the two writes. Concurrent submissions
also produced only one assignment.
