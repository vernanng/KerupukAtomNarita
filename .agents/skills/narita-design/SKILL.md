---
name: narita-design
description: Guide Narita storefront and staff interface work, usability reviews, responsive previews and motion requests in English or Bahasa Indonesia.
---

# Design and review Narita interfaces

Identify the task the shopper or operator is trying to finish. Consult the [guide catalog](../../design-library/CATALOG.md) and [Ask Emil](../../design-library/ask-emil/SKILL.md), then read the guide and companion material that apply to that task. Choose additional guides only for distinct questions.

## Match the requested outcome

For critique or diagnosis, inspect the interface and code and report observations, inferences and proposed changes. For a preview, build and revise an isolated version. A preference for one option authorizes revisions within that preview. Begin the [Feature delivery workflow](../feature/SKILL.md) when the user requests implementation or release. A specified direction can go straight to implementation. When delivery starts with an open design choice, compare two directions and carry the selected design through release.

## Compare working designs

Give each option its own worktree, loopback port and disposable SQLite database with equivalent synthetic records. Keep rules, test inputs and external service fixtures consistent. For visual comparisons, preserve the task sequence and controls. For usability comparisons, exercise the current interaction alongside the proposed one.

Build within the existing Go template, HTMX and CSS conventions. Check ordinary navigation, native forms and keyboard operation. Resize across layout changes while performing the task. Open every option through the [local toolbar](../../../README.md#local-preview-toolbar) in Codex @Browser, share the task and links, and explain the observed differences. Use the [MacBook setup](../../../README.md#develop-on-the-macbook) and keep preview data and provider configuration isolated. Accept choices and revisions in either language and retest the edited option.

## Design preferences

Read any approved project preferences in `.agents/design-preferences.md`. Apply immediate feedback to the current work. For a reusable rule, follow [Learn Taste](../../design-library/learn-taste/SKILL.md), propose the exact wording and scope, and save it only after approval.
