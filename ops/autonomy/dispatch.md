# Offline shadow scheduling (#587)

Call `dispatch.wake` once on approved intake, dependency completion, check
result, lease expiry, restart or operator control. It returns task numbers
in `proposed`, a reason per unscheduled open task in `blocked`, `paused` and
all `outstanding` reservations keyed by task number. It never starts workers,
polls a model, invokes gh or changes GitHub. Use only trusted offline inputs.

Use one private directory per queue, separate from the shop. Keep
`dispatch.sqlite3` across restarts. Each wake takes the following inputs.

- `issues` is the complete approved #595 graph's issues list. Use unique
  integer task numbers, packet dependencies and direct non-symlink paths.
  Include completed tasks for dependency resolution.
- `github` maps each number to an Observation with the agreed 40-character
  revision and optional heartbeat in epoch seconds. Normalize #557 Backlog
  or Backlog Review with Ready yes to ready, open claims and PRs to held,
  CLOSED + COMPLETED + tracked Done to done, everything else to blocked.
- `external` maps positive owner IDs to reserved paths including all open PR
  files and both sides of renames. Use the task number for its own PR.
  Supply None if any owner, page, file count or scope is unresolved.
  `capabilities` contains the supported CLI operations from fixture help.
  Missing required flags including pagination prevent proposals.
- `ledger` supplies #593 checkpoint(number). A dependency needs both done
  and verify_passed for the same revision. Freeze inputs during each wake.
- `serial` is a strictly increasing positive snapshot sequence, stable across
  redelivery. Supply complete snapshots in order with nondecreasing `now`
  in epoch seconds. SQLite commits proposals and delivery cursor together.
  After a lost reply read outstanding on replay. Never launch from this data.

Default one slot, maximum three. Reservations count against slots. Conflicts
include equal paths and directory prefixes ignoring case. Like #558 a lease
expires after 24 hours. Expiry keeps ownership uncertain. Use control="pause"
to preserve work and stop proposals. After independently confirming a handoff
and clearing active claims, supply release={number: (reservation_id,
observed_ledger_sequence)} with zero for no checkpoint. Use control="resume"
to resume after resolving uncertainty. Verified completion can clear a lease.
Fresh owners still consume a slot during resume. A vanished owner retains
all observed paths until resolution. If the journal sequence moves backwards,
restore the missing checkpoint before proceeding. A handoff recorded during
pause remains effective for the same revision and checkpoint on resume.
For external owners outside intake, use their returned reservation ID with
sequence zero once the owner disappears. Resolve these before importing
the owner into intake. A handoff never makes a blocked task eligible.

Run `sh ops/test-autonomy-dispatch` for the standalone suite. To include the
three held contracts, use local Git objects in a disposable fixture directory.

```sh
mkdir -p .preview/587
git archive 5edcd43 ops/autonomy/ledger.py | tar -x -C .preview/587
git archive 45166a9 ops/autonomy/intake.py | tar -x -C .preview/587
git archive 11deebc ops/autonomy/replay.py ops/testdata/autonomy/replay.json | tar -x -C .preview/587
sh ops/test-autonomy-dispatch .preview/587
```

The #594 replay treats final paths as synthetic approved ownership. It
compares exclusive batches, with root README reserved like any other file.
