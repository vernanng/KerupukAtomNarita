---
name: apple
description: Use for Narita iOS development, SwiftUI, Xcode, and simulator tests.
---

Narita workflows take precedence over generic guides. For routine Swift edits, follow nearby code without opening a specialist guide.

| Task | Start here |
| --- | --- |
| Build, run, debug | [iOS README](../../../ios/README.md). MobileBuildMCP CLI only, no MCP server. Check `mobilebuildmcp --help` and session defaults; prefer `simulator build-and-run` for launches. |
| Run existing tests | [Simulator](../../../ios/README.md#simulator) via `ops/mobile-slot`, not `modernize-tests`. |
| Manual simulator work | [Interactive preview](../../../ios/README.md#interactive-preview). Run `python3 ops/mobile-slot --hold` before launching. Release the slot after cleanup and before automated suites, which acquire it themselves. |
| SwiftUI implementation or review | `swiftui-specialist` → matching reference, e.g. `references/dataflow.md` for state and bindings |
| VoiceOver, text scaling or contrast | Matching `accessibility-*` topic below |
| Profile performance or investigate traces | `xctrace` |

For specialist work, start with the requested or closest topic in `../../xcode/<topic>/SKILL.md` relative to this router.
Check prerequisites and headings first. Read only relevant sections and references, resolving references from the guide’s directory.

Work directly by default. For substantial independent research, delegate only if a fresh-context subagent is available and worthwhile. Send the question, constraints and resolved paths; request brief findings with sources.

## Xcode topic folders

```text
accessibility-dynamic-type-specialist
accessibility-sufficient-contrast-specialist
accessibility-voiceover-specialist
adopt-c-bounds-safety
app-intents-specialist
app-intents-whats-new-27
app-resizability
audit-xcode-security-settings
building-document-based-swiftui-applications
device-interaction
modernize-tests
swiftui-specialist
swiftui-whats-new-27
translation
translation-coordinator
xctrace
```
