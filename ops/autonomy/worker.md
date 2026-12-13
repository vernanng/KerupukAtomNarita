# Isolated offline draft workers (#588)

Use Python 3.10+ and Git. Run `sh ops/test-autonomy-worker` for standalone
fixtures. To include the held scheduler, router and packet contracts, use
local Git objects only.

```sh
mkdir -p .preview/588
git archive 1a7d4cb ops/autonomy/dispatch.py | tar -x -C .preview/588
git archive c7dacbe ops/autonomy/routing.py | tar -x -C .preview/588
git archive 77772f7 ops/autonomy/packet.py | tar -x -C .preview/588
sh ops/test-autonomy-worker .preview/588
```

Use `Fixtures.create(new_directory, files)` once for a disposable queue of
approved tasks. Supply synthetic regular files as path-to-bytes mappings.
Keep the directory private. Git worktrees share refs. This fixture harness
assumes trusted Python callbacks and immutable inputs during each step.
It provides no sandbox for arbitrary code. Never point it at a real checkout.

The controller supplies a current #601 wake result, the approved worker
packet and the matching deterministic #598 decision. Only a fresh proposal
can start a claim. Replays use the same reservation and packet. Inspect,
paused, expired, conflicting and uncertain assignments are ineligible.
Each task has one detached worktree. Ownership stays locked for the fixture
lifetime. Use separate queues for different replay experiments.

The controlled adapters replace all external effects locally.

- `claim` models ops/claim with a task-keyed draft record and a worktree.
- `live_state` reads the local ops/live-state equivalent. Each numbered
  `step` saves a heartbeat, head SHA, attempt evidence and next action.
- `review` records a read-only base/head request equivalent to ops/codex-run
  review with a digest of the actual Git diff. Controller review remains separate. No automatic approval.

Use integer synthetic cost units. Each execution costs a fixed amount,
reserved once before calling the fake executor. It receives only the packet,
owned file bytes and the prior failure digest. Return a Result with edits
as bytes or None for deletion. Include both endpoints of renames. The
adapter validates ownership before writing and checks actual staged paths.
Return stable failure descriptions without timestamps. Their SHA-256
digests stop repeated failures. There are at most two repairs after attempt 1.

Reopen `Fixtures(directory)` after restart. Reuse the same attempt number
for redelivery. Refresh the wake snapshot before new work. Supply a fixture
clock returning epoch seconds at admission and completion. Discard results
that cross lease expiry. Advance only on a recorded repair action with a new number.
A pending charge with unknown outcome requires inspection. Keep the
database and worktrees together. Preserve unrecorded trees for manual
inspection. Cancel with `cancel(task)` to stop future attempts and discard
late results. Cancellation does not refund started work.
