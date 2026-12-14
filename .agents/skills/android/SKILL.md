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
Check prerequisites and headings first. Read only relevant sections and references, resolving references from the guide’s directory.

Work directly by default. For substantial independent research, delegate only if a fresh-context subagent is available and worthwhile. Send the question, constraints and resolved paths; request brief findings with sources.

## android-cli topic folders

```text
adaptive
agp-9-upgrade
android-cli
android-for-cars-parked-apps
android-intent-security
android-jni-security
android-permissions-security
android-profiler
anr-audit-and-fix
appfunctions
camerax
credential-holder
credential-issuer
credential-verifier
display-glasses-with-jetpack-compose-glimmer
edge-to-edge
engage-sdk-integration
glance-appwidget-updates-and-memory
glance-canonical-layouts
ink-app-builder
ink-custom-brush-builder
ios-to-android
jetpack-compose-performance
leanback-to-compose-tv-migration
litert-lm
litert-runtime
media3-cast-integration
migrate-xml-views-to-jetpack-compose
ml-kit-genai-decision
ml-kit-genai-embedding
ml-kit-genai-prompt-api
mlkit-agent-api
navigation-3
navigation-event
phone-number-verification
play-billing-library-version-upgrade
play-policy-insights
projected-hardware
r8-analyzer
restore-credentials
testing-setup
verified-email
wear-compose-m3
wear-widgets
```
