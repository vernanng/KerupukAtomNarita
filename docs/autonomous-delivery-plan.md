# Autonomous feature delivery: proposed pilot

**Draft for owner review, not operating instructions.** No agent starts, provider calls,
merges or changes to existing release holds are authorized by this document. The pilot
would cover web, Go and operations work only. Android and iOS are out of scope.

## What the owner would see

Ask once, for example: “Add discount vouchers at checkout and let me manage them.”
The controller records the request, turns it into acceptance tests and assigns work.
It asks only for missing business decisions (such as whether discounts stack), required
permissions or a blocker it cannot resolve within budget. Instead of a transcript, the
owner receives the PR, test evidence, verified merge revision, elapsed time, model cost
and any outstanding decisions. A draft or failed release must never be reported as done.

## Evidence behind the design

- **Advice frequency:** [one hour of triage](https://github.com/vernanng/KerupukAtomNarita/issues/533#issuecomment-7680738388)
  had 25 runs, 21 skips and 4 successful advice steps across just 2 issue/PR pairs.
  This measures Actions steps, not provider billing. Optimize for useful decisions per
  delivered feature, not calls per hour. [PR #576](https://github.com/vernanng/KerupukAtomNarita/pull/576)
  reports skip reasons. It does not start workers.
- **Scheduling:** [the replay](https://github.com/vernanng/KerupukAtomNarita/issues/555#issuecomment-7680817947)
  used 82 complete, nonempty file lists outside the native folders from the latest 120
  merged PRs through #574. At three slots, first-in-first-out took 28 batches with 43
  overlapping pairs outside the root README. Locking every file took 62 batches. The
  table below uses a single integration owner for root README edits and exclusive
  ownership elsewhere. Each task appears once. Utilization = tasks / (slots × batches).

| Worker slots | Batches | Other file overlaps | Utilization |
| ---: | ---: | ---: | ---: |
| 2 | 42 | 0 | 98% |
| 3 | 33 | 0 | 83% |
| 5 | 31 | 0 | 53% |

These are equal-duration simulations with actual final file lists, not measured delivery
speed. Only 27 of 76 sampled historical claims were parseable and covered all non-README
edits. Generate exact paths before scheduling and verify the actual diff afterwards.

**Review context:** count tokens with `o200k_base` in `AGENTS.md` at the head, the
issue scope and acceptance criteria, and `git diff BASE HEAD`. Compare that packet to
the same text plus the full contents of all changed files at the head.

| PR | Base → head | With full files | Diff first | Reduction |
| --- | --- | ---: | ---: | ---: |
| #574 | `5710e60` → `068d607` | 34,610 | 4,711 | 86.4% |
| #576 | `e363a26` → `63ca433` | 12,144 | 2,918 | 76.0% |

The combined input reduction was 83.7% on two examples. This is not a measured cost
or quality improvement. Reviewers must be able to open additional files on demand.

## Proposed request-to-release path

1. **Intake.** An authenticated owner request creates one issue. A lightweight controller
   on the MacBook wakes on an approved request, dependency completion, check result or
   expired worker lease. Deduplicate deliveries by task, revision and event. No idle LLM
   polling. GitHub holds shared status; a local SQLite journal records leases, budgets,
   retry counts and evidence references. Reconcile against GitHub after restart.
2. **Plan.** Resolve paths, dependency order, available tools and affected checks in code.
   Use a coding model only for ambiguous requirements or decomposition. Require exact file
   lists and a ready marker. An unready task gets a concrete blocker, not a silent skip.
   Reserve shared contracts first. Split only work that can run independently.
3. **Assign.** Start one worker, scaling up to three for disjoint ready tasks. Each has
   an issue, worktree and draft PR. Give it the goal, allowed files, acceptance cases,
   required checks and last failure, not prior conversations. Start around 8,000 input
   tokens per worker and 5,000 per reviewer; expand when needed. Use a capable low-cost
   coding model for routine changes and escalate for money, stock, migrations or
   unresolved reasoning. Workers cannot merge or silently expand ownership.
4. **Advise selectively.** Reuse the held [JEV experiment](https://github.com/vernanng/KerupukAtomNarita/pull/534)
   only after approval. Ask about ambiguous routing, semantic duplicates, unfamiliar
   failures or gaps in evidence. Batch related questions. Cache by sanitized input,
   revision, model and prompt version. Never forward credentials, customer data or raw
   logs. On timeout or low confidence, inspect locally. Advice never replaces a test,
   review or release gate. Track skipped, requested, failed and useful results separately.
5. **Prove the change.** Reproduce bugs with a failing test; specify success and failure
   cases for features; benchmark performance claims before and after. Run `ops/check`.
   For interfaces verify HTMX, normal navigation and no-JS fallback. For money and stock,
   calculate expected values independently and inspect committed SQLite records. For
   migrations also test the previous binary on an upgraded copy. Return concise failure
   excerpts. Stop after two repair attempts or a repeated identical failure.
6. **Review and integrate.** A fresh read-only reviewer starts with the diff and criteria.
   Run independent checks concurrently on the same SHA. Invalidate evidence after edits.
   Recheck actual paths, including renames. Serialize integration and revalidate against
   updated main. During the pilot stop at draft. Only after explicit release enablement
   may the integration owner run `ops/finish` on reviewed work. Require green push CI
   on the exact merge SHA before closing, reporting success and cleaning up.

## Pilot gates and failure tests

| Stage | Evidence required before proceeding |
| --- | --- |
| Offline replay | Repeat event and restart tests: no duplicate claim, charge or merge. Block missing paths, unresolved dependencies and conflicting edits. Check CLI compatibility before scheduling. |
| Shadow scheduling | Compare proposed batches with actual revisions. Simulate a stale lease, unavailable provider, exhausted budget and worker crash. Preserve work; no silent takeover. |
| Draft-only execution | Start with one worker on approved tasks. Test a changed head, failing test, missing review, stale green CI and failing push. None may produce a false success. Expand to two then three workers only with disjoint work. |
| Release decision | Compare matched tasks with the existing workflow at equal capacity. Obtain owner approval separately. No automatic promotion based on a benchmark. |

Record per task: input, cached and output tokens by model, actual provider charges,
check time, retries, owner interruptions, first-pass success, regressions and verified
revision. Include failed attempts in total cost. Divide by verified features, keeping
unknown charges separate rather than treating them as zero. Compare draft-only work
using cost per verified draft until real releases are available.

**Proposed targets, not promises:** 50% fewer input tokens, 30–50% lower cost per
verified feature, 30% lower median delivery time and 90% fewer preventable collisions,
with no increase in regressions and zero skipped required checks. Stop the pilot on a
missed gate. Disable dispatch, preserve drafts and logs, reconcile outstanding leases,
and resume the existing manual Feature workflow.

**Owner decisions before starting:** approve model/provider allowlist, per-task and daily
spend caps, permitted task classes and a pilot sample. Default to no paid dispatch until
configured. Keep [coordination #559](https://github.com/vernanng/KerupukAtomNarita/pull/559),
JEV #534 and [check optimization #578](https://github.com/vernanng/KerupukAtomNarita/pull/578)
separate; reuse their tested components rather than creating competing controllers.
