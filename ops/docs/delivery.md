# Delivery measurement

Use the [review procedure](../../CONTRIBUTING.md#from-issue-to-merge) and record results in the PR. No service, credentials in files or tracking commits are needed. The commands use the existing GitHub CLI login from the repository root.

## Before editing and before pushing

From the repository root, run `git fetch origin main`. Name the files you expect to edit, for example `python3 ops/delivery.py plan ios/NaritaApp/Narita/CheckoutView.swift`. Use exact paths. Repeat without arguments after editing. The command reads committed changes since the merge base, staged and unstaged changes, and untracked files outside ignore rules. It compares paths locally against open PRs to main, including drafts and both sides of renames.

- **Shared files.** For each entry in `overlaps`, agree who owns the shared section and which PR lands first. Record that order in the draft. Split independent work where practical. If two changes depend on the same checkout state, integrate the first before final review of the second. Test both behaviours together.
- **Base changes.** When `main_included` is false, inspect `changed_on_main` for shared files and integrate current main before final review even if the list is empty. Fetch and repeat if the snapshot is stale or incomplete.
- **Active CI.** Compare `local_head` with `published_head` and inspect `active_ci` for the current PR. Combine feedback from the same review round, run focused checks and verify the batch locally. If another push would interrupt useful verification, let it finish when practical. Push promptly for a blocking fix, collaboration or required hosted evidence. Record the reason for superseding a run.

This snapshot is advisory. File overlap can be harmless and different files can share a contract. Check other worktrees, planned changes and dependencies separately. The current PR lookup assumes a same-repository branch. No command here replaces independent review, the full local suite, required hosted checks or owner authorization.

## Coordinate the next decision

Run `python3 ops/delivery.py queue` while work is in flight and before refreshing a branch. It lists draft and open PRs to main. It puts PRs with no observed blockers first, ordered by the oldest successful CI update. Check dependencies and urgency before choosing an order. A draft stays a draft until its author is ready.

- When two PRs are close, agree which will land first. If the first is about to merge, let it land before integrating main into the second. Keep reviewing independent work in parallel. Recheck after each merge. Never postpone an urgent fix just to save a run.
- On the published revision, start independent review as soon as the diff and local evidence are available. Run hosted checks in parallel. Group fixes, repeat the checks and get a new decision on every new SHA.
- Give the owner a single handoff with the PR link, exact SHA, review findings, CI link, remaining limitations and the decision requested. Update it when evidence changes. Record timestamps only for a real request and response. Never infer authorization from these fields.

The queue checks main ancestry, the recorded review and both named jobs in the latest matching Go CI run. It can omit a run GitHub has not linked to the PR. Missing evidence requires inspection. Its output is a snapshot. It does not authenticate reviewers, check every branch rule, approve changes or replace the live merge checks below.

## Before merge

Use one of `routine`, `sensitive` or `cross-platform` for risk. Record `independent` or `self`, the actual reviewer, decision `pass` only when findings are resolved, and the full reviewed SHA. Link the evidence or summarize it without customer data. Keep the decision pending on a new revision until review is complete.

For example, on a sensitive PR numbered 700, run `python3 ops/delivery.py review 700`. A stale SHA, pending decision or self-review stops the check. A draft can pass this local check while waiting for CI or approval. The command cannot authenticate reviewers, approve, push or merge.

Before each push, group related fixes, rerun the affected checks and record why another revision was needed. Retry only the affected job for an infrastructure failure when possible. A source fix needs a fresh run on the new commit.

## Record the work as it happens

Start separate development and review timers when work begins. Pause during CI, queue and approval waits. Record active minutes and each reviewer's measured usage after each round. Mark overlapping reviewer sessions and keep their individual time separate from elapsed time. Record unknown values explicitly. Link a corrective change to its original PR and distinguish scope additions from defects.

In the PR template, replace the owner timing value with the full head SHA, request time and first owner response time, separated by spaces. Use UTC, for example `2026-12-18T01:30:00Z`. Use `unknown` when unavailable. Clear it on a new revision. The response can request changes. Report the decision separately from elapsed time.

## After merge

Run `python3 ops/delivery.py report 700` with the actual PR number. Paste its JSON in the PR and link the separate push run on main. Report again after any rerun. Use the following definitions consistently.

- Delivery runs from PR creation to merge. For linked follow-ups, measure from the first opening to the last corrective merge. Open PRs have no completed delivery time.
- `owner_response_seconds` measures the recorded request to first response for the exact head. `post_ci_seconds` measures the interval from the last successful head run update to merge. This includes other activity and may overlap the owner interval. Never add them together or attribute the entire interval to approval.
- Post-open non-merge commits measure revision activity. Classify the cause separately (defect, integration, test, scope or other). A fresh run on a new SHA differs from a retry of the same run.
- Final PR CI runs from workflow creation through last update, including queue time. Count the latest attempt outcome per run. Job seconds sum completed assigned jobs across attempts, including parallel work. Cancelled job seconds are work in cancelled runs. Divide their sum by total PR job seconds across the cohort. Keep standalone UI probes and main runs separate.
- The report uses retained Go CI PR runs on the branch with a matching PR commit. Rewritten history, deleted runs or branch renames can omit work. Record missing evidence and any supplemental run links. A null result means pending or unavailable. Check that the report head matches the reviewed SHA.
- Record active development and review minutes separately from elapsed time. Track per-reviewer findings and usage. Deduplicate overlapping findings. Use unknown for unavailable cost, tokens or time. Runner seconds cannot establish charges.
- The change owner revisits the PR 7 and 30 days after merge. Record confirmed defects that escaped review, discovery date, severity, evidence and fix. Distinguish pre-existing issues and verified customer impact. Mark missing observations unknown. Record zero only after checking linked issues, corrective PRs and available release evidence.

## Compare each group of five

Report the median delivery time per completed change and median final CI time per merged PR. Compare similar risks. Include counts of corrective follow-ups, escaped defects and measurement coverage. The initial reference was 30m 27s per PR, 29m per linked change, 10m 05s final CI and 27% of PR job time in cancelled runs. The next five aim for delivery within 25 minutes, CI within 9 minutes, at most 20% cancelled work, no corrective follow-ups and a record for every change. These are evaluation targets. Never skip tests, omit findings or delay a fix to meet them.
