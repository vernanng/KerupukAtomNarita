---
name: feature
description: Take a Narita feature or named issue from intake to a tested release (issue, Draft PR, checks, peer review, merge, cleanup), or refresh the delivery workflow research.
---

# Deliver a feature

This file is the single source for delivery rules. Other skills link here and do not restate them. Set `NARITA_AGENT="<tool> / <human-readable model>"` once per session. The helpers use it for attribution, and you add `— <tool> / <model>` to any comment or review you write by hand.

## Stop where the request stops

| Request | Ends with |
|---|---|
| plan only | scope, acceptance criteria and verification steps (no issue edits) |
| backlog only | issue in `Backlog` or `Backlog Review` plus a linked Draft PR; work already underway keeps its status |
| check only | the requested observation |
| local only | checkout, revision and `ops/check` result |
| preview | a running preview, left available (see [narita-design](../narita-design/SKILL.md)) |

## JEV checkpoints for implementation

Run these [checkpoints](../../../docs/development.md#jev-checkpoints) by default on the Mac for feature work. Pipe only approved sanitized summaries to `python3 -IB ops/jev.py STAGE`. Keep private code, raw logs, issue bodies, personal data and credentials local. When safe input or network access is unavailable, continue locally with the same required checks.

- After work-status and before claiming, use `start` with proposed work and related active work. Confirm the suggested skill and resolve overlap before editing.
- For a failed build or test outside the wrapper, use `failure` once per distinct failure with a sanitized description before retrying.
- For final checks and after fixes, use `verify` with requirements, observed evidence, gaps and proposed completion claim. It runs `sh ops/check` and routes failures automatically. For UI work add `--approved-png PATH` only for a reviewed, approved synthetic preview. Always inspect the actual interface locally.
- On `codex-inspect`, independently investigate the flagged or uncertain items in this session against local evidence before proceeding. Record unresolved gaps. Use `dashboard` at handoff. Advice cannot clear failed checks, replace peer review, authorize actions or approve release.

## 1. Intake and claim

1. Run `sh ops/work-status`, or add `--offline` when there is no network. Look for matching issues, overlapping PR files, worktrees and busy ports. If another session's files overlap, agree on the shared files and interfaces in that issue before editing.
2. Reuse the matching issue, or create one on the [Narita board](https://github.com/users/vernanng/projects/9/views/1) from the [feature template](../../../.github/ISSUE_TEMPLATE/feature.md). It needs the actor and action, the observable result, one failure case and acceptance criteria. If readiness is unclear, set `Backlog Review`, inspect the code, and record the decision. Deferred work goes back to `Backlog` with a reason.
3. Before editing, run `sh ops/claim <N> <slug> [--here] [--port P] [--files "…"]`. It creates the `issue-<N>-<slug>` worktree and a Draft PR with `Refs #N`, moves the board card to `In Progress`, and fills in `Live State`.
4. **Parallel parts:** use one parent issue and give each contributor (including subagents) a sub-issue, claimed with `ops/claim`, and strict file ownership. Freeze shared contracts (routes, view structs, schema, output formats) in the parent issue first, and land them first when files overlap. The coordinator reviews and integrates the work, and links completed sub-issues in the final PR. Unfinished work stays open with its next step recorded.

## 2. Build and self-verify

- For known files, use `sh ops/check --plan PATH...` for offline routing. Confirm the hints against the code. Resolve unclear scope in this session. Model suggestions are advisory and cannot waive verification.
- Start from uncommitted work. Trace the existing route, template, storage and response before changing them.
- Preview on loopback, using a project-local `.preview/<name>` directory and a disposable database ([MacBook setup](../../../docs/development.md#run-a-macbook-preview)).
- Exercise normal navigation, HTMX (where it applies), the no-JS fallback and the failure path.
- For stock and money, calculate the expected result independently and inspect the committed SQLite rows. For migrations, upgrade an old copy and run the previous binary against it. When checkout or payment changes, read the [order brief](references/narita-orders.md).
- Run `sh ops/check` on the final changes. Run independent review concurrently on that same diff when possible. Fix every failure, including missing affected tools, before release. A plan or a diagnostic run with skipped checks cannot substitute for verification.
- Document the behavior in `README.md` and in the affected guides.
- Refer consequential new business decisions to the owner.
- **Status changes and pauses:** run `sh ops/live-state <N> status=… checkpoint="…" next="…"`. Before a pause or handoff, also push a WIP commit. Use issue comments for handoff logs and decisions, and PR reviews for feedback on the diff.

## 3. Peer review and release

1. **Size:** aim for about 600 changed non-generated lines per PR. Split larger work into sub-issues.
2. **Peer review:** run a fresh-context, read-only reviewer that sees only the diff and the acceptance criteria. Use `sh ops/codex-run review --base origin/main` or a read-only subagent. Record the findings by severity, the reviewer's tool and model, and the resolutions in the [PR template](../../../.github/PULL_REQUEST_TEMPLATE.md). Fix valid findings and rerun `ops/check`.
3. **Evidence:** put the observed outcomes, verification evidence and recovery steps in the PR. Switch `Refs #N` to `Closes #N` only when the full scope is done.
4. **Merge:** run `sh ops/finish <N> --merge`. It marks the PR ready, waits for required checks on the reviewed head, merges, and waits for push CI on the merged SHA. It then sets the issue and board to `Done` and removes the worktree, branch and previews. Incomplete work stays open and `In Progress`.
5. **Hygiene:** run `sh ops/worktree-prune` whenever `work-status` reports stale worktrees.
6. **Blocked publishing:** keep the tested patch and name the missing access.
7. **Recurring automation:** specify the trigger, allowed outputs and stopping condition before implementation.

## Refresh Feature

Visit the discovery points and publications in the [research register](references/sources.md). Look for guidance that supersedes ours, and distinguish documented product behavior from individual teams' experiments.
- Revise the practices the evidence supports, keeping the owner's project decisions.
- Update a verification date only after checking its source. Record unreachable sources with their previous dates.
- Validate the revised skill and cite the findings.
