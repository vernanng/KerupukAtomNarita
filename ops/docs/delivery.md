# Delivery measurement

Use the [review procedure](../../CONTRIBUTING.md#from-issue-to-merge) and record results in the PR. No service, credentials in files or tracking commits are needed. The commands use the existing GitHub CLI login from the repository root.

## Before merge

Use one of `routine`, `sensitive` or `cross-platform` for risk. Record `independent` or `self`, the actual reviewer, decision `pass` only when findings are resolved, and the full reviewed SHA. Link the evidence or summarize it without customer data. Keep the decision pending on a new revision until review is complete.

For example, on a sensitive PR numbered 700, run `python3 ops/delivery.py review 700`. A stale SHA, pending decision or self-review stops the check. A draft can pass this local check while waiting for CI or approval. The command cannot authenticate reviewers, approve, push or merge.

Before each push, group related fixes, rerun the affected checks and record why another revision was needed. Retry only the affected job for an infrastructure failure when possible. A source fix needs a fresh run on the new commit.

## After merge

Run `python3 ops/delivery.py report 700` with the actual PR number. Paste its JSON in the PR and link the separate push run on main. Report again after any rerun. Use the following definitions consistently.

- Delivery runs from PR creation to merge. For linked follow-ups, measure from the first opening to the last corrective merge. Open PRs have no completed delivery time.
- Post-open non-merge commits measure revision activity. Classify the cause separately (defect, integration, test, scope or other). A fresh run on a new SHA differs from a retry of the same run.
- Final PR CI runs from workflow creation through last update, including queue time. Count the latest attempt outcome per run. Job seconds sum completed assigned jobs across attempts, including parallel work. Cancelled job seconds are work in cancelled runs. Divide their sum by total PR job seconds across the cohort. Keep standalone UI probes and main runs separate.
- The report uses retained Go CI PR runs on the branch with a matching PR commit. Rewritten history, deleted runs or branch renames can omit work. Record missing evidence and any supplemental run links. A null result means pending or unavailable. Check that the report head matches the reviewed SHA.
- Record active development and review minutes separately from elapsed time. Track per-reviewer findings and usage. Deduplicate overlapping findings. Use unknown for unavailable cost, tokens or time. Runner seconds cannot establish charges.
- The change owner revisits the PR 7 and 30 days after merge. Record confirmed defects that escaped review, discovery date, severity, evidence and fix. Distinguish pre-existing issues and verified customer impact. Mark missing observations unknown. Record zero only after checking linked issues, corrective PRs and available release evidence.

## Compare each group of five

Report the median delivery time per completed change and median final CI time per merged PR. Compare similar risks. Include counts of corrective follow-ups, escaped defects and measurement coverage. The initial reference was 30m 27s per PR, 29m per linked change, 10m 05s final CI and 27% of PR job time in cancelled runs. The next five aim for delivery within 25 minutes, CI within 9 minutes, at most 20% cancelled work, no corrective follow-ups and a record for every change. These are evaluation targets. Never skip tests, omit findings or delay a fix to meet them.
