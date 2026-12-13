# Offline task packets

Pass one approved `FakeGitHub.intake(... )["issues"][i]["packet"]` from draft
#595 to `ops.autonomy.packet.build`. Packet v1 keeps the approved objective,
ordered acceptance cases, ownership, dependencies, contracts and stacking rule.
Supply full base and head Git SHAs, required instructions, check commands,
a local token counter and a role. Reviewers require a Git diff. Start without
expansions. No chat history, filesystem access, command execution or dispatch
occurs in the builder.

Use only previously sanitized fixtures. Set `sanitized=True` after checking every
input including patch provenance, failure output and excerpts against the
approved revisions and paths. The builder rejects unconfirmed inputs, unknown
fields, unapproved patch headers and recognized credentials in required text.
It withholds a suspicious failure in full before taking the last 1,000 characters.
Pattern checks cannot identify arbitrary opaque values. Keep raw logs out.

Count `Packet.text` as UTF-8 JSON using the supplied tokenizer. Inspect
`action` before using it. Above 8,000 worker or 5,000 reviewer tokens, split
the task or narrow optional context. Instructions and cases stay intact.
For missing evidence, rebuild with ordered `(approved_path, reason, excerpt)`
triples. `costs` records each reason and the change in serialized input tokens.
These are input estimates, excluding provider framing, caching and output.

## Reproduce

Run `sh ops/test-autonomy-packet` for dependency-free checks. To exercise actual
intake, set `PYTHONPATH` to the absolute ops directory of #595 at 45166a9 and
run `sh ops/test-autonomy-packet --intake`.

The benchmark requires the Git objects below and a one-time local tokenizer
install. The replay itself works offline.

```sh
npm install --prefix .preview/packet --ignore-scripts --no-audit --no-fund js-tiktoken@1.0.21
sh ops/test-autonomy-packet --benchmark
```

| PR | Base → head | Whole files | Diff first | Saved | Criteria retained |
| --- | --- | ---: | ---: | ---: | ---: |
| #574 | 5710e60 → 068d607 | 38,692 | 5,174 | 86.6% | 3/3 |
| #576 | e363a26 → 63ca433 | 13,951 | 3,324 | 76.2% | 3/3 |

With `o200k_base`, the two packets totaled 52,643 versus 8,498 tokens
(83.9% reduction). Each pair uses identical JSON apart from the appended
head files with paths and reasons. Both include head AGENTS.md, scope and
checklist snapshots from #573 and #575, the Git diff, a masked synthetic failure
and v1 metadata. Four dynamic cookie assignments in home.js are masked in the
whole-file baseline. #574 requests a split at 174 tokens over target.
The earlier 83.7% sample used different formatting. Neither predicts other tasks.

Separate deterministic probes inject a stock boundary regression and an
inverted model flag into copies of the historical diffs. Both lack evidence
until the unchanged row limit (+272 tokens) or model default (+176 tokens)
is supplied. Each probe then flags the mutation and clears its control.
These probes test evidence availability. Model review accuracy remains unmeasured.
