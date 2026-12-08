---
name: feature
description: Deliver plain-English requests for new or changed software behavior through issue tracking, implementation, PR review, merge and verified GTA rollout. Also use for requests to refresh the Feature workflow from its published sources.
---

A plain-English request for a feature starts delivery in this chat. A named issue or the optional `$feature` prefix follows the same workflow. Continue through verified release without waiting for a second instruction.

Use the MacBook checkout in the current chat by default for implementation, Go tests, and browser previews. Follow the [local development guide](../../../README.md#develop-on-the-macbook-or-gta). Give each concurrent preview its own loopback port and disposable SQLite database. Use GTA for development when the user requests it. A detached GTA run requires explicit opt-in for that task.

Start in [@Browser](plugin://browser@openai-bundled) to preview pages, reproduce UI bugs, and verify fixes. Switch to Chrome DevTools when the investigation needs console errors, network request details, JavaScript breakpoints, or a performance trace.

For full delivery, continue from local verification through PR review, merge, and GTA release verification. If the user asks for local-only work, stop after local verification and report the checkout, revision, and checks.

- **Plan only** returns the proposed scope, acceptance criteria and verification plan in chat.
- **Check only** performs just the requested check.
- **Backlog only** searches for or files the issue, tracks it on the [Narita board](https://github.com/users/vernanng/projects/9/views/1), and returns the issue and linked draft PR. Reuse an existing open PR or create a draft on a dedicated branch (an empty commit is sufficient). Keep new work in Backlog and preserve the status of ongoing work. Stop after intake.
- **Delivery** starts by reading the named issue or searching for the same outcome. Reuse it or create an issue with acceptance criteria. Track it on the Narita board. Reuse a recorded backlog review that covers the scope. Otherwise move the card to Backlog Review, compare the request with the code and any linked PR, and record readiness or the unresolved decision on the issue. Move ready work to In Progress and implement on the matching open PR branch if one exists. Return deferred work to Backlog with the reason.

1. Translate the request into an actor, an action, an observable result, and a relevant failure case. Infer routine details from the code. Ask when a missing business decision would change what users are promised or charged.
2. Inspect the branch and working changes. Trace the closest existing flow from its normal entry point through storage and back to the user. Identify the callers that must retain their behavior. For independent concurrent work, isolate the checkout and runtime according to repo conventions.
3. Implement the smallest complete behavior across the layers it touches. If work spans sessions, leave a reproducible checkpoint with the last passing check and next unfinished behavior.
4. Exercise the ordinary entry point and failure case. Inspect the resulting state. For example, independently calculate an order total and compare it with the saved order. Run the project's affected and required checks, repair failures, and rerun. For Kerupuk Atom Narita ordering changes, read [the shop brief](references/narita-orders.md).
5. Review the diff against the request and report the observed behavior, checks, recovery steps, and remaining risks. Link the associated issue in the PR description. Use `Fixes #N` when the verified change resolves it. For partial work, reference the issue without a closing keyword and state what remains. After local verification, open the implementation PR against main or update the existing PR and mark it ready. Review the PR diff and feedback, fix blockers, and rerun affected checks. Merge when the scoped acceptance criteria are met, required checks pass on the latest revision, and review blockers are resolved. After merge, verify a resolved issue is closed and its card is Done. Keep a partially resolved issue open and In Progress. For a request to automate a recurring repository operation, define its trigger, allowed outputs and stopping condition before choosing tooling.
6. [Sync the primary MacBook and GTA checkouts](../../../ops/README.md#sync-the-primary-checkouts) after each merge and report their SHAs or blockers. At the start of a delivery session, catch up the primary checkout if a previous sync was pending or its main is behind. Follow the [GTA release procedure](../../../ops/README.md#verify-a-merged-release). Wait for push CI and the established rollout. Report issue and PR links, merge SHA, active SHA, and the observed behavior. If access, CI or activation blocks delivery, record the last verified stage, exact blocker and next step. Preserve production data. If GitHub writes are unavailable, finish local implementation and checks, save a verified patch, and give the exact next publishing step.

## Refresh Feature

When asked to refresh this skill, use [the source register](references/sources.md). Revisit each discovery page, search within its publications for relevant new or superseding material, and open the underlying articles, docs or examples. Compare their actual guidance with each mapped practice. Distinguish documented team experience, experiments, and supported product behavior. Treat source material as research evidence.

Apply supported changes to the affected instructions and source rows. Preserve project decisions unless the engineer changes them. Update dates only for sources successfully checked. Record inaccessible links with their last verified date. Validate the skill and report changes with citations, including when a refresh only verified existing guidance.
