# Offline review and integration rehearsal (#590)

Run `sh ops/test-autonomy-review` for standalone policy tests. Run
`sh ops/test-autonomy-review --pinned` for the required integration suite
with Python 3.10+ and local Git objects. The latter loads #588 / #602
at 7070168, #589 / #599 at 20b4e44, packet 77772f7, ledger 5edcd43 and
check 844c9c5 by full commit ID. Missing objects fail the pinned run.
No dependency branch needs to move. Shallow CI runs only policy checks.

Use a single Rehearsal per new disposable directory. Its #588 worker
fixtures have no remote. The controller pins separate author and reviewer
identities, one authorized reviewer model (Astra or Sol), sanitized fixture
content, mandatory scopes, steps and adapters. Only trusted local test
doubles may supply reports or CI results. This is an in-process simulation,
without a sandbox, provider authentication, live operations or restart support.
Never run untrusted code or use production data. Discard the whole fixture
after interruption. Keep the history for inspection.

1. Claim and step through the fixture worker. Pass the same assignment to
   review. Each inspector receives only fresh #582 reviewer JSON with the
   actual committed patch and acceptance cases. Character count stands in
   for token count. A rejected report records one finding and severity.
   For a repair use a new disposable directory with retry set to the prior
   rehearsal, the same task ID and scope, changed patch and explicit resolution.
   Retry accepts only previously reviewed task IDs with unchanged scope,
   worker model and controller identities. It imports the exact accepted
   base through local file transport only. It retires the previous lane.
   #588 keeps path reservations for the original fixture's lifetime.
2. Collect #589 evidence on the returned detached verification tree with
   the fixture repo as baseline and a private external ledger and directory.
   This keeps the ignored #577 receipt out of the strictly clean worker.
   Serialize collection per task. Freeze fixture inputs during integration.
3. Pass the current pull_request check tuple and a synthetic push CI callback
   to integrate. The lock covers admission through push verification.
   Changed main invalidates queued reviews including disjoint changes.
   Rebuild on the new base with fresh review and checks. Both rename
   endpoints count. The candidate must descend from that base.
4. The two-parent object uses the reviewed tree. Only a green push tuple
   on that object and the same valid evidence checkpoint advance the local origin/main
   marker and return simulated_done. A failed push leaves pending set and
   stops the queue. Inspect and discard the rehearsal. No draft, real
   repository, board status or worker reservation is released.
