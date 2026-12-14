# Owner decision for #592 under #579

**NO-GO for live activation.** Keep manual Feature delivery and the separate
draft holds on #534, #559, #578 and #580. There is no live switch, provider,
worker, merge or release path in this experiment. No provider savings were
measured. The simulated scheduler trades overlap for a longer queue.

## Evidence

**Measured from frozen history.** #583 at 11deebc covers 120 PRs through
#574 at 2026-12-13 21:31:31 UTC. Exclude 37 native and one truncated list
(#356). Of 82 eligible workloads, 76 have claim samples, 32 are parseable
and 27 cover final paths outside root README. Reliable intake paths are
unknown. File overlap alone cannot establish an actual preventable collision.

**Simulated scheduling.** Replay all 82 in PR order, ready together. FIFO
takes the next available tasks. Exclusive scheduling skips tasks sharing
any final path within a batch, including README. Count each overlapping
pair once, regardless of shared file count. Equal slots in each comparison.

| Slots | FIFO batches / overlapping pairs | Exclusive batches / overlapping pairs |
|---|---:|---:|
| 1 | 82 / 0 | 82 / 0 |
| 3 | 28 / 62 | 62 / 0 |

The three-slot proxy falls 100%, above the 90% target by construction.
It uses future knowledge and costs 34 extra batches. At one slot the
percentage is undefined. Actual collision reduction and elapsed time are
unknown. No worker ran.

**Synthetic comparison.** Match #297, #302 and #304 once each per arm at
standard tier. Only IDs come from history. Each arm has three simulated
verified drafts and zero releases. All inputs below are invented test
values, including USD microdollars and lead time from intake through
verification. They test accounting and thresholds. They carry no predictive
weight and yield no estimate of provider savings.

| Metric | Baseline | Pilot | Fixture outcome |
|---|---:|---:|---|
| Inclusive input tokens | 4,000 | 2,200 | 45% lower, misses 50% |
| Microdollars per verified draft | 100 | 65 | 35% lower, within 30–50% for draft proxy |
| Median lead, ms | 1,000 | 750 | 25% lower, misses 30% |
| Regressions | 1 | 1 | No increase in aggregate |
| Skipped required fixture checks | 0 of 9 | 0 of 9 | Meets zero |

Independent arithmetic uses (baseline − pilot) / baseline. Inputs sum
1,200 + 1,800 + 1,000 against 600 + 1,050 + 550. Charges sum 90 + 130 + 80
against 60 + 85 + 50, divided by three each. Sorted times are 800/1,000/1,500
and 600/750/950. Each draft requires test, review and PR receipts on its
exact head. Negative tests are separate from the six successful runs.
No actual feature cost, time, regression rate or check coverage can be
inferred. No statistical interval or forecast is justified.

## Reproduce and recover

From a checkout containing the full Git objects for #603 at 83923a9,
#600 at 2db7210 and replay 11deebc, run with Python 3.10+ and Git.

```sh
python3 -IB ops/autonomy/pilot.py
sh ops/test-autonomy-pilot --pinned
sh ops/check
```

The first two commands require the exact local objects. Ordinary ops CI
runs the standalone policy tests even in shallow clones. Run the pinned
suite separately. It checks #590 verdict and receipt policy, #591 verified
snapshots and matching, and independently packs batches and counts pairs.
The fixture assumes approval for fixture-a only, a 150 microdollar task cap
and a shared 500 microdollar day. None is a live authorization.

**Offline rollback verified.** One controller owns a private temporary
directory. Pause between admissions, reopen and validate the committed
SQLite prefix, approval markers and proof hashes before resuming. An
interrupt after insert rolls back the pending task. Reopening also removes
its uncommitted proof after a simulated hard stop. Resume once without
duplicating the charge. Switching to manual preserves committed drafts and
proofs and blocks reactivation. The CLI discards its temporary directory
on exit. Admission, stale-proof and verification failures pause the journal
until explicit resume or manual rollback. Recovery tests reopen the same directory. No live lease recovery
or persistent service was tested.

## Owner decisions and blockers

- Approve eligible task classes, exclusions, provider/model allowlist,
  per-task and daily limits, matched sample size, capacity, regression
  observation window and a definition of preventable collisions.
- Require trustworthy intake scopes, lease recovery, supported tools,
  actual metering including failed attempts, and complete per-head receipts.
  Reconcile unknown charges separately. Compare total charges divided by
  verified drafts until release outcomes exist.
- Stop on missing approval, unavailable tooling, exhausted budget, stale
  evidence or lease, failed or missing gates. Preserve drafts and logs,
  reconcile leases and spend, then return to manual Feature delivery.
  Live rollback remains unverified.
- Only after separate approval consider one draft-only worker. Review
  evidence before expanding to two and then three disjoint workers.
  Activation, merging and release remain separate decisions.
