---
name: narita-design
description: Guide Narita storefront and staff interface work, usability reviews, responsive previews and motion requests in English or Bahasa Indonesia.
---

# Design and review Narita interfaces

Identify the task the shopper or operator is trying to finish. Delivery rules (claim, checks, peer review, release) live in the [Feature workflow](../feature/SKILL.md). Follow them as soon as the user asks for implementation, or promotes a preview into delivery.

## Conventions

- Customer screens are in Bahasa Indonesia and owner tools are in English. Accept choices and revisions in either language.
- Compose the customer dashboard from named Go templates with typed view data and scoped ReUI/shadcn-style CSS tokens. Let account and order state select the components. Ordinary links and forms keep working under HTMX.
- **daisyUI:** only the prefixed card/button/join/badge/tab/stat subset is embedded. Open the [daisyUI guide](../../design-library/daisyui/SKILL.md) only when you use or regenerate that subset.
- **Motion, gestures and visual craft:** open the [guide catalog](../../design-library/CATALOG.md) and read only the guide that matches the question.
- Read the approved preferences in `.agents/design-preferences.md` if that file exists. Apply immediate feedback to the current work. For a reusable rule, follow [Learn Taste](../../design-library/learn-taste/SKILL.md) and save it only after approval.

## Match the requested outcome

- **Critique or diagnosis:** inspect the interface and code, then report observations, inferences and proposed changes.
- **Preview:** build and revise an isolated version. A stated preference for one option authorizes revisions within that preview.
- **Implementation:** if the direction is specified, implement it. If a design choice is still open, compare two directions and carry the selected one through release.

## Previews and comparisons

- Give each option its own worktree and its own free loopback port.
- Each option gets a disposable SQLite database with equivalent synthetic records and the same rules, inputs and provider fixtures.
- For visual comparisons, keep the task sequence and controls identical. For usability comparisons, run the current interaction next to the proposed one.
- Open each option through the [preview toolbar](../../../docs/development.md#local-preview-toolbar) and share the links and the differences you observed.
- **Check each option:** ordinary navigation, HTMX, the no-JS fallback, native forms, keyboard use and a failure path, at widths on both sides of every layout change.
- Retest an option after editing it.
- Leave requested previews running. When a comparison is retired, run `sh ops/worktree-prune` or remove its worktree.
- Include the preview evidence in the PR.
