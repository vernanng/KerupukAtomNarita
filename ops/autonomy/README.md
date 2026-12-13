# Offline task journal

Use Python 3.10+ and a private, existing controller directory outside the shop data
directory. From the repository root, run `sh ops/test-autonomy-ledger` for a
disposable example. No worker, provider or scheduler runs.

`Ledger(directory)` opens or creates `autonomy.sqlite3`. Call `record(Event(...))`
once per confirmed event, including failed attempts. Use the issue number as
`task_id`, a lowercase Git SHA-1 as `revision`, a stable UUID hex string as
`event_id`, Unix milliseconds as `time_ms` and a SHA-256 digest as the evidence
reference. Stages are build, test, review or verify with an optional
_failed or _passed suffix. Models are limited to fixture-a through fixture-z
until real provider identifiers are approved. Never pass user text,
credentials, command output or evidence contents.

The producer assigns a positive sequence across all revisions and attempts of
a task before delivery. Each event is a complete checkpoint with **incremental**
usage. Cached input is included in input tokens. Supply the actual charge in
integer millionths of a US dollar, zero for confirmed free events, or None for
an unknown charge.

Exact retries return False. A changed event under the same task, revision and
event ID raises ValueError. Reused sequence numbers raise sqlite3.IntegrityError.
Retain the original payload for retries after an interrupted write.
After restart, `checkpoint(task_id)` returns the highest sequence or None.
`summary(task_id)` returns cumulative usage, known charges and the number of
unpriced events overall and by model. Known charges are a subtotal whenever
any price is missing. Keep the file across restarts and preserve it for recovery
if reverting the code.
