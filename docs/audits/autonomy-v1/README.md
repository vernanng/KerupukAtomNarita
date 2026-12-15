# Review 607 and the Autonomy v1 audit

The December 14 corrective review and the December 15 audit answer different questions. Review 607 measured whether one offline controller validates the reviewer before advice, rejects a known zero-cost build before reserving build funds, and consumes the instance at run entry. The later audit asked whether the wider system could safely complete and recover real provider work. Both records retained **HOLD**. The later auditors recommended **NO-GO for production** at the audited revision.

## Review 607 — corrective submission

The parent was `ab92f275d308c8ce41f15efee69c2c6e962532a0`. Its tree was `4c97ef62310612484b3547ae624563869eea847d`. The successor was `b32e543797059684d26ac8ac1ef4322cbc9f32b4`. The change touched the runtime and its test script. The submitter recorded these results.

| Check | Recorded outcome |
|---|---|
| Runtime regression | Parent baseline 14/14 passed. After correcting a test stub, the tests-first run had six failing assertions across three methods. The failures covered missing reviewer validation, premature build reservation and four reuse cases (`red.log`). Successor 18/18 passed (`green.log`). |
| Affected checks and fresh checkout | 30/30 selected checks against `81421dc` passed. The depth-one checkout passed Git integrity verification and 13/13 autonomy scripts (112 unit tests and two assertion scripts). Go, iOS and Android suites were outside the selection. |
| Invalid inputs | Eight constructor rejections without callbacks or databases. Missing reviewer previously allowed 504 synthetic microdollars of expense. The successor rejected the configuration before advice. |
| Repeat calls | 25 cases exercised with two key choices. All 50 second calls were rejected with no difference in captured state. |
| Uncertain outcomes | In the same-key timeout case, an open hold of 5,346 synthetic microdollars and the lease remained. In the successful same-key case, 2,274 settled and the lease retired. |

The pricing change also distinguished zero total cost from positive input cost with zero output. The former was refused before a build reservation or dispatch, and the latter could complete once. Confirmed non-entry settled once at zero. Failed settlement left the hold outstanding, and a pause after metered advice retained the advice charge. The example amounts above depend on fixture path length. Initial case names affected routing in the pricing probes, and the first reconciliation assertion expected the wrong routing-timeout stage. The submitter corrected both errors. The final records use neutral case paths and the corrected assertion. These were implementer checks submitted for independent review. Strong-mode delivery remained a separate scope under #608.

The checks used local fixtures and did not exercise restart recovery or real provider billing. An earlier pilot-output digest remained unexplained.

## Autonomy v1 — architecture and verification

The auditors inspected candidate `fcf99494f408feda80e1846bc28951f51d5ff3ee`, tree `9ee90ad866f74b1bc637ade6704df7880bac3fef`. Candidate ancestor `6749c90` and the Review 607 successor are distinct commits with the same Git tree, `713b83d5336bcde1e63f5241c7ec34db7f322816`. The following findings describe that candidate. They come from the audit reports and have not been retested against later code.

| Area | Reported evidence and consequence |
|---|---|
| Architecture and reliability (Auditor A) | Four SQLite stores and separate runtime, recovery and provider harnesses had different transaction boundaries. The controller kept coordination state in memory. A crash between reservation and claim binding, between worker completion and settlement, or after review or verification could leave a queue that recovery refused to reopen. Inspection supported selected synthetic claim, pending and build states. Live provider queues had an inspection path only. The audit found no supported path to reconcile a live queue or close its hold even with external evidence. |
| Routing and dispatch (A) | Task content or an absolute proof-directory name could trigger sensitive routing and select a reviewer identity that the worker path rejected after acquiring a dispatch lease. A correct component-level rejection could therefore leave operational cleanup outstanding. |
| Provider diagnostics (A and B) | The reports flagged missing retry controls and loss of provider failure diagnostics. The #615 timeout and #617 usage rejection remained unresolved. Neither incident established complete provider usage. |
| Financial correctness (Auditor B) | Live pilots reserved and settled against fixture pricing. Where available, reported provider usage was stored separately and unpriced. Token bounds were checked after invocation. Fixture amounts established neither subscription quota consumed nor a metered invoice. |
| Verification and authority (B) | Revision-bound evidence and queue-local duplicate suppression were strengths. Review independence, operator authorization and writer exclusion depended on trusted callers. |

### Findings that affected the release decision

| Finding at the audited revision | Consequence and verification called for in the reports |
|---|---|
| Attempt identity and cancellation | Auditor B found that recovery could accept inconsistent build and reservation attempt identifiers in an inconsistent claim. No recorded incident demonstrated this case. Separately, cancellation could leave the worker attempt pending while runtime settled and recovery refused to reopen it. Check that worker, reservation and receipt agree on the attempt, and reconcile after cancellation at each execution stage. |
| Spending across queues and stages | Each queue could admit work against its own allowance. A stop or outstanding hold in one queue did not enforce a global stop. Reviewer usage was outside actual provider accounting. The financial report also found that a routing timeout could release the output reservation while the provider outcome was unknown. Qualify a shared ceiling against concurrent queues and reconcile review usage, outstanding holds and late charges. |
| Receipts and independent review | The Pi receipt parser could accept an ambiguous completion stream. Codex could substitute the requested identity when serving identity was absent. A revision-bound callback response alone could not establish independent reviewer identity. The auditors called for attributable receipts and offline tests of contradictory, incomplete and stale evidence. Codex required an exact event and counter schema. The meaning of nonzero cache-write counters remained unverified against live usage. |
| Fallback, ownership and operations | Fallback used a separate simulation. The auditors found no demonstrated live handoff, externally enforced writer exclusion, periodic lease renewal or operational alerting for stuck work and outstanding exposure. They called for fault tests and observable reconciliation before unattended execution. |

### What passed and what remained open

The archived `fixed617.log` records 35 passing affected checks at `fcf9949`. That candidate recorded 12 recovery outcomes, three installed-Pi interruption trials and eight synthetic fallback tests. The larger campaign at `57cb5f4` recorded 36, nine and 24 respectively. The auditors performed static reviews, ran zero tests and did not open either live incident database.

Issue #617 reported three successful Codex loopbacks without three independently attributable run artifacts. The fixture applied explicit retry settings to a separate CLI invocation and injected its output into the controller. The normal pilot omitted explicit retry suppression and discarded stderr and useful nonzero-exit diagnostics. The number of requests it actually issued remains unknown. The auditors called for counting requests through the normal adapter and retaining bounded, redacted failure diagnostics.

For #615 the 90-second timeout left remote completion and usage unknown. Reaping the local process did not establish remote cancellation. For #617 the live usage rejection occurred at `d188844`. The later offline checks passed at `fcf9949`. The original response was unavailable, so the proposed usage-schema explanation remained a hypothesis. Both incidents remained on hold without replay.

### Historical decisions and conditions

The reports recommended keeping integration at `7de6c23`, preserving the frozen baseline and incidents, and making a controlled private backup. The full candidate was on hold for integration and main. Wave 4.6b remained on hold pending offline corrections. Wave 4.7 had no operational acceptance. The reports differed on when narrower work could begin.

| Source and section | Recommendation at the audited revision |
|---|---|
| Architecture report, §§3 and 9, and architecture and reliability report, milestones and go/no-go matrix | Test the corrected normal adapter offline. Consolidate state in one authoritative SQLite store and a controller that can reopen it, with a durable record for reconciliation. Require supervised fault testing, worker isolation and monitoring before live concurrency or unattended work. |
| Short verification report, §§8–9 | Allow the offline subset of Wave 4.7 after corrective fault and balance tests (G2). Consider separately reviewed inert components after reproducible private integration checks (G3). Operational acceptance, provider spending and unattended use had further gates. |
| Financial verification report, §9, decisions I and J | Hold Wave 4.7 acceptance and component merges at this revision until R1–R4 cover adapter fixes, state consolidation, real financial accounting and observability. |
| Provider work, verification reports §§8–9 | Preserve unresolved exposure and obtain an owner disposition. The reports limited a fresh pilot to a separately authorized, non-metered probe with measured request count and attributable receipts. Live fallback required authoritative proof that the first provider never started. Spending required shared limits, provider-enforced ceilings and explicit financial approval. |

The registers are report-specific. For example, ARCH-003 concerns routing in the short architecture report and accounting in the reliability report. The short verification report counts one blocker and the financial report counts five. Read the spending findings under VERIFY-001/002/006/007/008/011 in the financial report and the attempt, cancellation and receipt findings under VERIFY-003–006 in the short verification report. These were historical recommendations. This documentation supplies no promotion or spending authorization.

## Publication checks and source identity

During preparation, SHA-256 verification passed for all 195 entries in the Review 607 manifest. The supplied read-only SQLite checker was rerun against the archived copies. All 50 autonomy, 50 worker and 34 dispatch databases matched captured rows, passed integrity checks and returned no foreign-key violations. On follow-up review, the archive reconciliation script also reproduced the recorded observations byte for byte. The three archived pilot outputs had identical SHA-256 digests. No runtime suite or provider call was rerun for this publication.

Readers with the private archive can repeat the publication checks from its extracted evidence directory using Bash.

```bash
set -euo pipefail
sha256sum --check SHA256SUMS
python3 -IB check-databases.py
python3 -IB reconcile.py | cmp - observations.csv
```

The archive also contains a two-revision Git pack and a restore script. It has no origin/main history for the original 30-check comparison. The public fingerprints identify the source records. Repeating the artifact checks requires access to the originals.

| Source | SHA-256 |
|---|---|
| Review 607 SHA256SUMS | `d1c290eac5de22e36a45e8f26c8b337284454865327863771a1fba2d5eb5e07d` |
| Replay fixture | `9c01029cfedf76d655ceea4230a1aeaef893cf7087f78b940f074e1f6054d59e` |
| Parent, canonical and candidate pilot stdout | `d3537807a654d8e085eda259803549e7545a862184c0940b3829947ecd2d5409` |
| auditor-a-architecture.md | `219e7037e976855b70c6fc7c130cdec8527f851990119132d1f92a8348385fd1` |
| auditor-a-architecture-reliability.md | `7797fc5ae80a455b46eb51f498da5cd160fdb35441244c67cbda84ec50b85fca` |
| auditor-b-verification.md | `b67d4d4813d647e2b938827e4d227ebd108fa0950c32918f086f36ec9d359354` |
| auditor-b-verification-financial.md | `bc91c779cdbeb2a2f1b42124526f29b5df69cb24ba91841f3c16680fc8c8e19b` |
