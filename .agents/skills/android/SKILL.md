---
name: android
description: Use when developing, building, debugging, or testing Narita’s Android (Kotlin, Jetpack Compose), including emulator runs via ops/mobile-slot.
---

Narita workflows take precedence over generic guides. For routine Kotlin or Compose edits, follow nearby code without opening a specialist guide.

| Task | Start here |
| --- | --- |
| Build, run, debug | [Android README](../../../android/README.md), then Android CLI (`android <command> --help`). Use `android-cli` only for gaps. |
| Run existing tests | [Tests](../../../android/README.md#tests). Use `ops/mobile-slot` for emulator suites, not `testing-setup`. |
| Manual emulator work | [Interactive preview](../../../android/README.md#interactive-preview). Run `python3 ops/mobile-slot --hold` and explicitly target the verified emulator serial, even with only one device. |
| Compose jank or recomposition | `jetpack-compose-performance` |
| System bars or insets | `edge-to-edge` |
| Adaptive layouts or window sizes | `adaptive` |

For specialist work, start with the requested or closest topic in `../../android-cli/<topic>/SKILL.md` relative to this router.
List that directory’s topic folders if needed. Check prerequisites and headings first. Read only relevant sections and references, resolving references from the guide’s directory.
