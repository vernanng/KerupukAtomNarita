# Offline spending controls

Run `sh ops/test-autonomy-budget` from the repository root with Python 3.10+.
Use one trusted controller, one [journal](../README.md) and the same policy for
every worker. This fixture library contains no network client or real price list.

1. Construct `Budget(ledger)` for offline denial. For simulations supply
   `approved=True`, `task_limit` and `daily_limit` in integer USD microdollars.
   Map each allowed (provider alias, fixture model, stage) tuple to a
   `Capability((input, cached, output), available=True)`. Rates are integer
   microdollars per million tokens. Use only local aliases without credentials.
2. Pass `reserve(provider, request)` an Event with bare stage, no charge,
   total input and maximum output tokens. Use a stable event key and sequence
   for delivery retries. A fresh attempt needs a fresh key and sequence.
   Dispatch the exact bounded fixture once only when the returned Decision
   grants it. Inspect reason, reserved cost and remaining task and daily funds.
   Never fall back to another model. Cache hits are uncertain so the hold uses
   the higher input rate and rounds the combined worst case up.
3. Call `complete(event)` even for failures. Keep the identity, model, stage
   prefix and attempt. Supply incremental usage (cached included in input)
   and the actual charge including any discounts. A confirmed zero releases
   the hold. An unknown charge returns False and leaves the reservation open.
   Retain the usage payload and resubmit it with the confirmed price, even
   after a restart. Exact completion replays return False. Conflicts fail. Use this
   path exclusively for reserved events. The journal remains append-only.
4. Call `set_stopped(True)` to block new grants across workers and restarts.
   Existing calls may finish. Preserve the database, inspect outstanding
   reservations and replay missing confirmations before explicitly resuming
   with `set_stopped(False)`.

The task cap spans revisions. Daily accounting uses UTC reservation days.
Outstanding holds also reduce each subsequent day's available funds until
settled. Unreserved journal events count on their
UTC event day and an unbounded unknown blocks all grants. Actual overruns
count in full. Reopen the same database with the same policy after restart.
The two additional tables are local to the controller and can stay in place
when reverting to the journal alone.
