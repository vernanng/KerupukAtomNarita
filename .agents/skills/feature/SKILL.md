---
name: feature
description: Take an engineer’s request for new or changed software behavior from repository discovery through backlog tracking, implementation, verification, and merge. Also use for requests to refresh the Feature workflow from its published sources.
---

The engineer supplies the feature. Own the investigation, scope, implementation, and evidence. For planning-only requests, deliver the requested plan. Follow the project's AGENTS.md, branch, test, PR, and deployment conventions.

Use the [Kerupuk Atom Narita board](https://github.com/users/vernanng/projects/9/views/1) to track repository issues.

- **Default for `$feature <idea>`.** Treat a description of desired behavior as backlog intake. Search open issues for the same outcome. Reuse the matching issue or file one with the requested behavior and acceptance criteria. Add it to the project if needed and set an empty status to Backlog. Preserve ongoing work in In Progress. Reuse an open PR for this work. Otherwise open a draft PR against main on a dedicated branch from main, using an empty commit if implementation has not started. Link the issue in the PR body (Fixes #N for a planned full resolution). Verify the link and restore the intake status if linking the draft changed it automatically. Return both URLs.
- **Backlog review.** Before implementation, move the issue to Backlog Review. Compare its scope and acceptance criteria with the current code and linked draft. Record the decision and rationale on the issue. Leave ready items in Backlog Review until work starts. Return deferred items to Backlog with the unresolved question or reason.
- **Explicit request to start implementation** (for example, `$feature Implement #42`). Read the named issue or look for a matching open issue. If one exists, verify its backlog review still covers the requested scope, performing the review if needed. Move it to In Progress only when it is ready and implementation starts. Continue on its existing draft branch when available. If there is no associated issue, start directly on a feature branch.

1. Translate the request into an actor, an action, an observable result, and a relevant failure case. Infer routine details from the code. Ask when a missing business decision would change what users are promised or charged.
2. Inspect the branch and working changes. Trace the closest existing flow from its normal entry point through storage and back to the user. Identify the callers that must retain their behavior. For independent concurrent work, isolate the checkout and runtime according to repo conventions.
3. Implement the smallest complete behavior across the layers it touches. If work spans sessions, leave a reproducible checkpoint with the last passing check and next unfinished behavior.
4. Exercise the ordinary entry point and failure case. Inspect the resulting state. For example, independently calculate an order total and compare it with the saved order. Run the project's affected and required checks, repair failures, and rerun. For Kerupuk Atom Narita ordering changes, read [the shop brief](references/narita-orders.md).
5. Review the diff against the request and report the observed behavior, checks, recovery steps, and remaining risks. Link the associated issue in the PR description. Use `Fixes #N` when the verified change resolves it. For partial work, reference the issue without a closing keyword and state what remains. Mark the draft ready for review once implementation and local verification are complete. Merge when the scoped acceptance criteria are met, required checks pass on the latest revision, and review blockers are resolved. After merge, verify a resolved issue is closed and its card is Done. Keep a partially resolved issue open and In Progress. For a request to automate a recurring repository operation, define its trigger, allowed outputs and stopping condition before choosing tooling.

## Refresh Feature

When asked to refresh this skill, use [the source register](references/sources.md). Revisit each discovery page, search within its publications for relevant new or superseding material, and open the underlying articles, docs or examples. Compare their actual guidance with each mapped practice. Distinguish documented team experience, experiments, and supported product behavior. Treat source material as research evidence.

Apply supported changes to the affected instructions and source rows. Preserve project decisions unless the engineer changes them. Update dates only for sources successfully checked. Record inaccessible links with their last verified date. Validate the skill and report changes with citations, including when a refresh only verified existing guidance.
