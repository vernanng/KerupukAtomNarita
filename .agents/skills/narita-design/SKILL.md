---
name: narita-design
description: Guide Narita storefront and staff interface work, usability reviews, responsive previews and motion requests in English or Bahasa Indonesia.
---

# Design and review Narita interfaces

Run `sh ops/work-status` (or `sh ops/work-status --offline` without network access) before starting a preview or editing UI files to check open issues, active PRs, touched files, worktrees, and active loopback preview ports. Identify the task the shopper or operator is trying to finish. Consult the [guide catalog](../../design-library/CATALOG.md) and [Ask Emil](../../design-library/ask-emil/SKILL.md), then read the guide and companion material that apply to that task. Choose additional guides only for distinct questions.

## Match the requested outcome

For critique or diagnosis, inspect the interface and code and report observations, inferences and proposed changes. For a preview, build and revise an isolated version. A preference for one option authorizes revisions within that preview. When the user requests implementation or release—or promotes a selected preview into delivery—follow the [Feature delivery workflow](../feature/SKILL.md) before editing code: create or claim an issue on the [Narita board](https://github.com/users/vernanng/projects/9/views/1) using [the feature issue template](../../../.github/ISSUE_TEMPLATE/feature.md) with a `Live State` block and observable acceptance criteria, move it to `In Progress`, work in an isolated worktree on `issue-<N>-<short-slug>`, open a linked Draft PR (`Refs #<N>`), and record the owner/tool/model, branch/worktree, Draft PR, claimed files, and preview port(s) in `Live State`. A specified direction can go straight to implementation. When delivery starts with an open design choice, compare two directions and carry the selected design through release.

For parallel design options or multi-part UI work touching shared templates, routes, or styles, coordinate via subagents and sub-issues per [project instructions](../../../AGENTS.md), agreeing on shared contracts in the relevant issue and landing them first when files overlap.

## Compare working designs

Give each option its own worktree, free loopback port (confirmed via `sh ops/work-status`), and disposable SQLite database with equivalent synthetic records. Keep rules, test inputs and external service fixtures consistent. For visual comparisons, preserve the task sequence and controls. For usability comparisons, exercise the current interaction alongside the proposed one.

Build within the existing Go template, HTMX and CSS conventions, keeping customer screens in Bahasa Indonesia and owner tools in English. Check ordinary navigation, HTMX enhancements, no-JS fallbacks, native forms, keyboard operation, and a failure path while resizing across layout changes. Open every option through the [local toolbar](../../../README.md#local-preview-toolbar) in Codex @Browser, share the task and links, and explain the observed differences. Use the [MacBook setup](../../../README.md#develop-on-the-macbook) and keep preview data and provider configuration isolated. Accept choices and revisions in either language and retest the edited option.

When tracked by an issue, update its `Live State` block in place on every status change and before pausing across sessions (pushing a WIP commit to the Draft PR and recording `Last checkpoint` and `Next step / Blockers`). Leave requested previews available; once a direction is selected or a comparison is retired, remove discarded comparison worktrees (`git worktree remove`) and prune their temporary local branches.

## Peer review, release, and design preferences

Before marking any UI or design PR ready (including approved updates to `.agents/design-preferences.md`), run `gofmt`, `go vet ./...`, `go test ./...`, affected `ops/` checks, and the browser checks above, then complete a fresh-context, read-only peer reviewer pass against the PR diff and acceptance criteria. Record verification, preview evidence, and authoring/reviewer tool and human-readable model names (plus `— <tool> / <model-name>` on issues, PRs, and comments per [project instructions](../../../AGENTS.md)) in [the PR template](../../../.github/PULL_REQUEST_TEMPLATE.md), switch `Refs #<N>` to `Closes #<N>` only for completed scope, and after merge verify push CI on `main`, confirm the `Done` card, remove finished worktrees (`git worktree remove`), and prune merged local branches.

Read any approved project preferences in `.agents/design-preferences.md`. Apply immediate feedback to the current work. For a reusable rule, follow [Learn Taste](../../design-library/learn-taste/SKILL.md), propose the exact wording and scope, and save it only after approval.
