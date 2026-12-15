# Review 607 and the Autonomy v1 audit

The December 14 corrective review and the December 15 audit answer different questions. Review 607 measured whether one offline controller rejects invalid work before spending fixture funds and consumes each instance once. The later audit asked whether the wider system could safely complete and recover real provider work. Both records retained **HOLD**. The later auditors recommended **NO-GO for production** at the audited revision.

## Review 607 — corrective submission

The parent was `ab92f275d308c8ce41f15efee69c2c6e962532a0`. The successor was `b32e543797059684d26ac8ac1ef4322cbc9f32b4`. The change touched the runtime and its test script. The submitter recorded these results.

| Check | Recorded outcome |
|---|---|
| Runtime regression | Parent baseline 14/14 passed. After correcting a test stub, the tests-first run had six failing assertions across three methods. Successor 18/18 passed. |
| Affected checks and fresh checkout | 30/30 selected checks passed. A shallow checkout passed 13/13 autonomy scripts. Go, iOS and Android suites were outside the selection. |
| Invalid inputs | Eight constructor rejections without callbacks or databases. Missing reviewer previously allowed 504 synthetic microdollars of expense. The successor rejected the configuration before advice. |
| Repeat calls | 25 cases exercised with two key choices. All 50 second calls were rejected with identical before/after state. |
| Uncertain outcomes | In the same-key timeout case, an open hold of 5,346 synthetic microdollars and the lease remained. In the successful same-key case, 2,274 settled and the lease retired. |

The pricing change also distinguished zero total cost from positive input cost with zero output. The former was refused before a build reservation or dispatch, and the latter could complete once. A settlement failure kept exposure outstanding. The submitter corrected two verification errors: case names had affected routing in the initial pricing probes, and the first reconciliation assertion expected the wrong routing-timeout stage. The final records use neutral case paths and the corrected assertion. These were implementer checks submitted for independent review. Strong-mode delivery remained a separate scope under #608.

The checks used local fixtures and did not exercise restart recovery or real provider billing. An earlier pilot-output digest remained unexplained.

## Autonomy v1 — architecture and verification

The auditors inspected candidate `fcf99494f408feda80e1846bc28951f51d5ff3ee`, tree `9ee90ad866f74b1bc637ade6704df7880bac3fef`. Candidate ancestor `6749c90` and the Review 607 successor are distinct commits with the same Git tree, `713b83d5336bcde1e63f5241c7ec34db7f322816`. The following findings describe that candidate. They come from the audit reports and have not been retested against later code.

| Area | Reported evidence and consequence |
|---|---|
| Architecture and reliability (Auditor A) | Four SQLite stores and separate runtime, recovery and provider harnesses had different transaction boundaries. The controller kept coordination state in memory. Recovery stopped at particular queue stages, leaving later crashes without a demonstrated restart path. |
| Routing and dispatch (A) | Sensitive tasks could select a reviewer identity that the worker path rejected after acquiring a dispatch lease. A correct component-level rejection could therefore leave operational cleanup outstanding. |
| Provider diagnostics (A and B) | The reports flagged missing retry controls and loss of provider failure diagnostics. The #615 timeout and #617 usage rejection remained unresolved. Neither incident established complete provider usage. |
| Financial correctness (Auditor B) | The ledger supported fixture reservations and conservative holds. The reports found no reconciled provider charge that could establish actual spend or enforce a live spending ceiling. |
| Verification and authority (B) | Revision-bound evidence and queue-local duplicate suppression were strengths. Review independence, operator authorization and writer exclusion depended on trusted callers. |

### Findings that affected the release decision

| Finding at the audited revision | Consequence and verification called for in the reports |
|---|---|
| Attempt identity and cancellation | Auditor B found that recovery could accept inconsistent build and reservation attempt identifiers in an inconsistent claim. No recorded incident demonstrated this case. Separately, cancellation could leave the worker attempt pending while runtime settled and recovery refused to reopen it. Check that worker, reservation and receipt agree on the attempt, and reconcile after cancellation at each execution stage. |
| Spending across queues and stages | Each queue could admit work against its own allowance. Reviewer usage was outside actual provider accounting. The financial report also found that a routing timeout could release the output reservation while the provider outcome was unknown. Qualify a shared ceiling against concurrent queues and reconcile review usage, outstanding holds and late charges. |
| Receipts and independent review | The Pi receipt parser could accept an ambiguous completion stream. Codex could substitute the requested identity when serving identity was absent. A revision-bound callback response alone could not establish independent reviewer identity. The auditors called for attributable receipts and offline tests of contradictory, incomplete and stale evidence. |
| Fallback, ownership and operations | Fallback used a separate simulation. The auditors found no demonstrated live handoff, externally enforced writer exclusion, periodic lease renewal or operational alerting for stuck work and outstanding exposure. They called for fault tests and observable reconciliation before unattended execution. |

### What passed and what remained open

The archived candidate log `fixed617.log` contains 35 passing affected checks at `fcf9949`. Earlier repeated recovery and interruption campaigns ran at other revisions. The three Codex loopback successes reported in #617 lacked three independently attributable run artifacts. The auditors performed static reviews and ran zero tests. They did not open either live incident database.

For #615 the 90-second timeout left remote completion and usage unknown. For #617 the live usage rejection occurred at `d188844`; the later offline checks passed at `fcf9949`. The original response was unavailable, so the proposed usage-schema explanation remained a hypothesis. Neither incident established a safe retry or a final bill.

The four reports use different finding identifiers and severity counts. The shorter verification report records one blocker and the financial report records five. Their totals should be read within each report. Across reports the decision was to preserve the integration tip at `7de6c23`, hold promotion of the full candidate to main, and consider separately verified offline components in smaller PRs. Live trials required incident reconciliation, offline qualification of retries and diagnostics, and a fresh authorization. Unattended operation and actual spending remained unapproved.

This recommendation applies to the historical candidate. This evidence record grants no release approval.

## Publication checks and source identity

During preparation, SHA-256 verification passed for all 195 entries in the Review 607 manifest. The supplied read-only SQLite checker was rerun against the archived copies. All 50 autonomy, 50 worker and 34 dispatch databases matched captured rows, passed integrity checks and returned no foreign-key violations. On follow-up review, the archive reconciliation script also reproduced the recorded observations byte for byte. The three archived pilot outputs had identical SHA-256 digests. No runtime suite or provider call was rerun for this publication.

With the original archive extracted, run `sha256sum --check SHA256SUMS` and `python3 -IB check-databases.py` from the evidence directory. The original material includes private source trees and fixture databases. The fingerprints below identify the local records used for this public extract.

| Source | SHA-256 |
|---|---|
| Review 607 SHA256SUMS | `d1c290eac5de22e36a45e8f26c8b337284454865327863771a1fba2d5eb5e07d` |
| Parent, canonical and candidate pilot stdout | `d3537807a654d8e085eda259803549e7545a862184c0940b3829947ecd2d5409` |
| auditor-a-architecture.md | `219e7037e976855b70c6fc7c130cdec8527f851990119132d1f92a8348385fd1` |
| auditor-a-architecture-reliability.md | `7797fc5ae80a455b46eb51f498da5cd160fdb35441244c67cbda84ec50b85fca` |
| auditor-b-verification.md | `b67d4d4813d647e2b938827e4d227ebd108fa0950c32918f086f36ec9d359354` |
| auditor-b-verification-financial.md | `bc91c779cdbeb2a2f1b42124526f29b5df69cb24ba91841f3c16680fc8c8e19b` |
