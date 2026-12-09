---
name: narita-design
description: Route Kerupuk Atom Narita UI design, visual exploration, usability, accessibility, motion, and design review requests to the best local guide. Applies to ordinary English and Bahasa Indonesia, including conversational requests and follow-up feedback.
---

# Narita design

Use this skill for the Narita storefront, checkout, account and staff interfaces. Match what the user wants to accomplish in either language, including requests like “the pay button jumps on my phone”, “kok tombol bayarnya suka geser?”, and “coba dua versi yang lebih gampang dipakai”. A request about SQL, storage or business logic with no UI goal belongs to the normal project workflow.

Read the [local guide catalog](../../design-library/CATALOG.md) and [Ask Emil](../../design-library/ask-emil/SKILL.md) to find the best match. Open that guide and any relevant linked reference before recommending a direction or doing the work. Open an additional guide when it answers a separate question. Use the guides as references under the Narita rules below.

Open and share all local previews in Codex’s built-in @Browser through the [local preview toolbar](../../../README.md#local-preview-toolbar).

## Follow the requested outcome

- **Diagnose or review.** When the user asks what is wrong, why it happens, or for a critique, inspect the current UI, code and available measurements read-only. Report what you observed, what you inferred, and suggested fixes. Honor explicit check-only and plan-only constraints.
- **Explore or preview.** When the user asks to see, try or compare ideas, keep changes in isolated previews. A choice, approval of a look, or revision such as “pakai yang kedua, tapi tombolnya lebih jelas” updates that preview. Keep it in preview scope until the user explicitly asks for delivery. Deploy the built preview locally using the [MacBook instructions](../../../README.md#develop-on-the-macbook). Issue, PR and merge steps begin when delivery is requested.
- **Implement or ship.** An explicit request to implement, merge or release a UI change starts the [Feature workflow](../feature/SKILL.md). For an open direction, first run the comparison below and get the user's choice. Then continue delivery of the chosen direction through the Feature workflow without asking for a second ship instruction. If the direction is already specified, proceed directly with Feature. Follow explicit limits on delivery scope.

## Compare an open direction

1. Identify one visitor task and the state each version should reach. Make two genuinely distinct, working previews. Use separate worktrees, loopback ports and disposable SQLite files initialized with identical synthetic data. Use the same task, data, validation and business rules in both. Exercise external service flows with local test doubles or fixtures where needed.
2. For a looks-only comparison, keep the steps, controls and resulting behavior equivalent while changing the presentation. For a usability comparison, keep one version as the current interaction and change the interaction in the other. Compare the same task in both.
3. Use Go's `html/template`, CSS and the project's HTMX conventions. Preserve ordinary links, form submissions and keyboard access, including navigation without JavaScript. Translate compatible guide techniques into the existing stack. An upstream example is insufficient reason to add a framework, dependency or native target.
4. Drag the width while completing the task and check the controls immediately on either side of each layout change. Treat reported widths as examples. Check ordinary navigation as well as any HTMX path. Share both preview URLs, the task to try, and the observed differences. Accept plain-language choices and edits in either language. Retest the changed option after applying feedback.

Keep preview data, preview-only changes and provider credentials separate from production. Use the selected direction as input to the Feature branch when delivery is authorized.

## Reuse approved preferences

Apply feedback to the current request. For a correction that could help future work, consult [Learn Taste](../../design-library/learn-taste/SKILL.md) and propose the exact preference, its scope and its reason. Save only approved wording to `.agents/design-preferences.md`, creating the file on the first approval. Read existing approved preferences when applying this skill. Preview selection and one-off edits are not approval to save a reusable rule.
