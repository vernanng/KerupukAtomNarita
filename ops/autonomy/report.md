# Offline owner report

Run `python3 -IB ops/autonomy/report.py DIRECTORY [--replay FILE]` with
Python 3.10+. Supply a private, closed controller snapshot. The CLI prints
one English summary, reads SQLite in immutable read-only mode and never
runs checks or contacts providers. It refuses nonempty recovery files.
Do not point it at a live database. Only use approved fixture metadata.

## Snapshot

Keep the #581 autonomy.sqlite3 journal, #589 approved-TASK markers and
SHA256.json manifests together. Add a trusted pilot.json with one run per
feature execution. See `ops/test-autonomy-report` for the complete fixture.

```json
{
  "tiers": {"fixture-a": "standard"},
  "runs": [{
    "task": 4, "pr": 604, "workload": 302, "arm": "pilot",
    "head": "4444444444444444444444444444444444444444",
    "state": "draft", "approval": null,
    "merge": null,
    "lead_ms": 400, "wait_ms": 40, "repairs": 0,
    "interventions": 1, "regressions": 0, "file_conflicts": 0,
    "advice_accepted": 0, "advice_rejected": 0, "advice_failed": 1
  }]
}
```

The controller supplies the actual PR and current revision at capture.
Use a distinct task ID per execution, including each arm of a pair. Record
the latest evidence digest as approval only after #589 approved that head.
The report checks the highest-sequence event, marker, artifact hash, task,
event, head and passing checks. It reports historical evidence and cannot
authorize work. Keep head at the approved candidate. For a merged PR supply
a trusted merge object with the same pr and head, the resulting main commit
in main and the green push revision in push_ci_passed_sha. The last two
must match each other, including after a squash or rebase.
A draft stays a draft even if CI passed. Missing proof stays unverified.

Lead time runs from intake through outcome, including waiting. Supply
observed counters, including repairs and actual file conflicts. Omit no
task from the journal. The ledger does not contain these controller fields.
The report counts distinct task attempt IDs after the first as retries.
Input already includes cached tokens. Failed spend includes every failed
stage, even after recovery. All spend, including unsuccessful work, is
divided by verified features in each group. Drafts and releases are mutually
exclusive. Unknown prices leave only a known subtotal. No verified outcome
means no rate. Times are summed across tasks, not elapsed pilot duration.

## Matching and verification

Pair baseline and pilot by workload and declared model tier (small, standard
or premium). Use each key once per arm. The optional replay file must match
the frozen #583 snapshot. Its eligible historical PRs supply workload IDs,
never elapsed times or observed conflicts. Without that file the comparison
is synthetic. Unpaired, mixed-tier and ineligible runs remain in full totals.
No prices or savings are extrapolated from the replay.

Run `sh ops/test-autonomy-report` for the standalone snapshot. To verify
against the actual drafts from a checkout with their Git objects, run

```sh
mkdir -p .preview/591
git archive 5edcd43 ops/autonomy/ledger.py | tar -x -C .preview/591
git archive 11deebc ops/autonomy/replay.py ops/testdata/autonomy/replay.json | tar -x -C .preview/591
git archive 20b4e44 ops/autonomy/evidence.py | tar -x -C .preview/591
git show 844c9c5:ops/check > .preview/591/check
sh ops/test-autonomy-report .preview/591
```
