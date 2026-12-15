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

The checks used local fixtures and did not exercise restart recovery or real provider billing. An earlier pilot-output digest remained unexplained.

## Autonomy v1 — architecture and verification

The auditors inspected candidate `fcf99494f408feda80e1846bc28951f51d5ff3ee`, tree `9ee90ad866f74b1bc637ade6704df7880bac3fef`. Their baseline pointed to the Review 607 successor. The following findings describe that candidate. They come from the audit reports and have not been retested against later code.

| Area | Reported evidence and consequence |
|---|---|
| Architecture and reliability (Auditor A) | Four SQLite stores and separate runtime, recovery and provider harnesses had different transaction boundaries. The controller kept coordination state in memory. Recovery stopped at particular queue stages, leaving later crashes without a demonstrated restart path. |
| Routing and dispatch (A) | Sensitive tasks could select a reviewer identity that the worker path rejected after acquiring a dispatch lease. A correct component-level rejection could therefore leave operational cleanup outstanding. |
| Provider diagnostics (A and B) | The reports flagged missing retry controls and loss of provider failure diagnostics. The #615 timeout and #617 usage rejection remained unresolved. Neither incident established complete provider usage. |
| Financial correctness (Auditor B) | The ledger supported fixture reservations and conservative holds. The reports found no reconciled provider charge that could establish actual spend or enforce a live spending ceiling. |
| Verification and authority (B) | Revision-bound evidence and queue-local duplicate suppression were strengths. Review independence, operator authorization and writer exclusion depended on trusted callers. |

The auditors called for incident reconciliation and offline corrective qualification before another live pilot. Their recommendation applies to the historical candidate. This evidence record grants no release approval.

## Publication checks and source identity

During preparation, SHA-256 verification passed for all 195 entries in the Review 607 manifest. The supplied read-only SQLite checker was rerun against the archived copies. All 50 autonomy, 50 worker and 34 dispatch databases matched captured rows, passed integrity checks and returned no foreign-key violations. The three archived pilot outputs had identical SHA-256 digests. No runtime suite or provider call was rerun for this publication.

With the original archive extracted, run `sha256sum --check SHA256SUMS` and `python3 -IB check-databases.py` from the evidence directory. The original material includes private source trees and fixture databases. The fingerprints below identify the local records used for this public extract.

| Source | SHA-256 |
|---|---|
| Review 607 SHA256SUMS | `d1c290eac5de22e36a45e8f26c8b337284454865327863771a1fba2d5eb5e07d` |
| Parent, canonical and candidate pilot stdout | `d3537807a654d8e085eda259803549e7545a862184c0940b3829947ecd2d5409` |
| auditor-a-architecture.md | `219e7037e976855b70c6fc7c130cdec8527f851990119132d1f92a8348385fd1` |
| auditor-a-architecture-reliability.md | `7797fc5ae80a455b46eb51f498da5cd160fdb35441244c67cbda84ec50b85fca` |
| auditor-b-verification.md | `b67d4d4813d647e2b938827e4d227ebd108fa0950c32918f086f36ec9d359354` |
| auditor-b-verification-financial.md | `bc91c779cdbeb2a2f1b42124526f29b5df69cb24ba91841f3c16680fc8c8e19b` |
