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
| Unfamiliar SwiftUI patterns or specialist review | `swiftui-specialist` → matching reference, e.g. `references/dataflow.md` for state and bindings |
| VoiceOver, text scaling or contrast | Matching `accessibility-*` topic |
| Profile performance or investigate traces | `xctrace` |

For specialist work, start with the requested or closest topic in `../../xcode/<topic>/SKILL.md` relative to this router.
List that directory’s topic folders if needed. Check prerequisites and headings first. Read only relevant sections and references, resolving references from the guide’s directory.
