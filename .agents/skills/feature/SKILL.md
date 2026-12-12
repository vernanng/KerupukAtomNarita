---
name: feature
description: Take a plain-English feature or named issue from intake to a tested release and maintain the project delivery workflow.
---

# Deliver a feature

Work in this chat on the MacBook. Record what a person can do, what they should observe and how the application should handle a failed attempt. Follow an explicitly narrower request through its stated stopping point.

## Intake and scope

Look for a matching issue and PR before creating either. Put the issue on the [Narita board](https://github.com/users/vernanng/projects/9/views/1) with observable acceptance criteria. Reuse a recorded review if it covers the request. Otherwise move the issue to Backlog Review, inspect the relevant code and PR, and record the readiness decision. Start ready work in In Progress on its existing branch when possible. Return deferred work to Backlog with a reason.

For backlog-only intake, leave a linked draft PR and retain the status of work already underway. An empty branch commit can open the draft. For plan-only work, return scope, acceptance criteria and verification steps. For check-only work, report the requested observation. Local-only delivery ends with the checkout, revision and checks.

## Build and verify

Inspect uncommitted work and follow the existing operation through HTTP, storage and its response. Isolate independent changes in worktrees. Run the built application on loopback in an ignored project-local preview directory with a disposable database. Exercise the ordinary and failure paths. Compare the resulting state with an independent expectation. Use the [order brief](references/narita-orders.md) when checkout or payment changes.

Follow the [MacBook setup](../../../README.md#develop-on-the-macbook) and use Codex @Browser through the [preview toolbar](../../../README.md#local-preview-toolbar). Run the required repository tests and document behavior in the README. Leave a tested checkpoint with reproduction steps for work spanning sessions. Refer consequential new business decisions to the owner.

## Release

Review the diff and link the issue in the implementation PR. Report observed outcomes, checks and any recovery work. Use a closing keyword only for completed scope. Mark the PR ready, resolve feedback and merge after required checks pass on the reviewed head. Confirm push CI on the merged SHA and a Done card for a closed issue. Keep incomplete work open and In Progress. Fast-forward a clean primary checkout on main. If publishing is blocked, preserve the tested patch and identify the missing access. For recurring automation, specify the trigger, allowed outputs and stopping condition before implementation.

## Refresh Feature

Visit the discovery points and underlying publications in the [research register](references/sources.md). Look for superseding guidance and distinguish documented product behavior from individual teams’ experiments. Revise practices supported by the evidence and preserve the owner’s project decisions. Update a verification date only after checking its source. Record unreachable sources with their previous dates, validate the revised skill and cite the findings.
