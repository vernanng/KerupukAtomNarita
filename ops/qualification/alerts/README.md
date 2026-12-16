# Local alert delivery drill

Run `python3 -B drill.py` in this directory. Python 3 and a local Unix socket pair are required. The receiver runs in a separate process. Its inbox, acknowledgement and handoff state are ephemeral.

The fixture includes an active lease, an overdue lease, a provider timeout with unknown exposure, a simulated invoice above its budget and an exporter whose heartbeat stopped. Elapsed milliseconds measure delivery through receipt. All amounts are invented. A missing actual charge is represented as null.

The JSON output includes the intended recipient and received payload for each alert, deduplication and operator actions, and before/after hashes of the read-only SQLite store. The drill exits unsuccessfully on failed assertions.
