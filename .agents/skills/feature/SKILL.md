---
name: feature
description: Take a plain-English feature or named issue from intake to a tested release and maintain the project delivery workflow.
---

# Deliver a feature

Work in this chat on the MacBook. Record what a person can do, what they should observe and how the application should handle a failed attempt. Follow an explicitly narrower request through its stated stopping point.

## Intake and claim

Run `sh ops/work-status` before creating or claiming work to inspect open issues, active board cards, open PRs and touched files, local worktrees, and loopback preview ports. Match an existing issue and PR or create an issue using [the feature issue template](../../../.github/ISSUE_TEMPLATE/feature.md) on the [Narita board](https://github.com/users/vernanng/projects/9/views/1) with a `Live State` block and observable acceptance criteria. Reuse a recorded review if it covers the request. Otherwise move the issue to `Backlog Review`, inspect the relevant code and PR, and record the readiness decision. Return deferred work to `Backlog` with a reason.

Before editing code for ready work, move the issue to `In Progress`, create an isolated worktree on a branch named `issue-<N>-<short-slug>`, open a linked Draft PR (`Refs #<N>`, using an empty initial commit if needed), and update the issue's `Live State` block with the branch/worktree, Draft PR, claimed files, and preview port.

For backlog-only intake, leave a linked Draft PR and retain the status of work already underway. An empty branch commit can open the draft. For plan-only work, return scope, acceptance criteria and verification steps. For check-only work, report the requested observation. Local-only delivery ends with the checkout, revision and checks.

## Build and self-verify

Inspect uncommitted work and follow the existing operation through HTTP, storage and its response. Isolate independent changes in worktrees. Run the built application on loopback in an ignored project-local preview directory with a disposable database. Exercise the ordinary, no-JS, and failure paths. Compare the resulting state with an independent expectation. Use the [order brief](references/narita-orders.md) when checkout or payment changes.

Follow the [MacBook setup](../../../README.md#develop-on-the-macbook) and use Codex @Browser through the [preview toolbar](../../../README.md#local-preview-toolbar). Run the required repository tests and document behavior in the README. When pausing or handing off across sessions, push a WIP commit to the Draft PR and update `Last checkpoint` and `Next step / Blockers` in the issue's `Live State` block with reproduction steps. Refer consequential new business decisions to the owner.

## Peer review and release

Before marking a PR ready, run a fresh-context, read-only peer reviewer pass against the PR diff and the issue's acceptance criteria. Resolve valid findings and re-run checks.

Review the diff and record observed outcomes, verification evidence, peer review status, and any recovery work in the PR using [the PR template](../../../.github/PULL_REQUEST_TEMPLATE.md). Switch `Refs #<N>` to `Closes #<N>` only for completed scope. Mark the PR ready, resolve feedback and merge after required checks pass on the reviewed head. Confirm push CI on the merged SHA and a `Done` card for a closed issue. Keep incomplete work open and `In Progress`. Fast-forward a clean primary checkout on `main`, then immediately remove finished worktrees (`git worktree remove`) and prune merged local branches. If publishing is blocked, preserve the tested patch and identify the missing access. For recurring automation, specify the trigger, allowed outputs and stopping condition before implementation.

## Refresh Feature

Visit the discovery points and underlying publications in the [research register](references/sources.md). Look for superseding guidance and distinguish documented product behavior from individual teams’ experiments. Revise practices supported by the evidence and preserve the owner’s project decisions. Update a verification date only after checking its source. Record unreachable sources with their previous dates, validate the revised skill and cite the findings.
