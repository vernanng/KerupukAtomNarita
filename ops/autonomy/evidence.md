# Offline evidence for one revision

Run `sh ops/test-autonomy-evidence` with Python 3.10+ and Git. The default
fixtures stand in for three held drafts. To exercise their exact interfaces
from a checkout containing the corresponding Git objects, run the following.

```sh
mkdir -p .preview/589
git archive 5edcd43 ops/autonomy/ledger.py | tar -x -C .preview/589
git archive 77772f7 ops/autonomy/packet.py | tar -x -C .preview/589
git show 844c9c5:ops/check > .preview/589/check
sh ops/test-autonomy-evidence .preview/589
```

Use only trusted, isolated offline fixtures. Keep the journal and manifest
directory private and outside both checkouts. The controller owns scope,
mandatory affected step names and sanitized proof argv. Supply absolute
controller-owned adapter executables outside both checkouts. The gate hashes
the executable at argv[0] and both the canonical path and contents of each
external file listed in `inputs=[...]` in order. Include all scripts and fixture data.
Inputs must reside outside both checkouts. Child processes discard
inherited Git overrides. Keep runtime, arguments, scripts and inputs
private and fixed. Never launch a checkout-relative script via an interpreter.
The candidate check script must match the trusted packet base byte for byte.
Review adapters before use. Do not accept a model's policy, commands,
results or journal writes. This library runs processes and provides no sandbox.

Build `Evidence(packet, scopes, proofs, steps)` with an approved #582 worker
packet. Its checks must list `sh ops/check` and the shell-quoted adapter
commands. The packet base must be the fixture's origin/main for #577.
Supply a nonempty list of exact step names such as `["ops/test-case"]`.
Include all applicable scopes and at least one of feature, fix or performance.
Use a dictionary mapping each required adapter name to an argv tuple.

| Scope | Required adapters |
| --- | --- |
| feature | success, failure |
| fix | regression on base then head |
| performance | benchmark on base then head |
| interface | htmx, no_js |
| money | money_expected, money_committed_sql |
| stock | stock_expected, stock_committed_sql |
| migration | previous_binary |

Adapters check the packet criteria and print exactly one line `PASS NAME`
on exit 0. A regression must first print `FAIL regression` on exit 1.
Benchmark appends positive integer nanoseconds for the same workload.
The expected adapter independently calculates a total and committed_sql
reads it from committed SQLite rows. Both append an integer in the same
unit. A mismatch fails. The previous_binary adapter runs the old binary
against an upgraded fixture copy. The suite uses synthetic browser and
benchmark markers, a disposable committed SQLite database and an old
fixture reader. It does not drive a browser or migrate the shop database.

Call `gate.collect(root, baseline, directory, ledger, event)` with clean head
and base checkouts and a fresh #581 event identity and sequence. The result
references a SHA-256 JSON filename containing output digests, timings and
exit codes. Missing executables use 127 and timeouts use 124. Raw logs are
withheld. Preserve the journal, approval markers and manifests together
in the same private directory. Collection removes the task's approval
marker before running checks, including on interrupted retries. Serialize attempts
per task and stop on any exception. Only `gate.approved(root, directory,
ledger, task_id)` authorizes the current checkpoint. A different packet,
changed revision, missing artifact or failed #577 receipt blocks approval.
Recollect with a new sequence after any change. The current main branch
lacks #577's record and evidence flags, so direct verification there blocks.
