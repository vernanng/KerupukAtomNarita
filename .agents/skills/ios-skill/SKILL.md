---
name: ios-skill
description: Develop, preview, test or diagnose Narita’s native SwiftUI app for iPhone and iPad using MobileBuildMCP first and Xcode as a fallback. Excludes mobile web.
---

# Develop Narita for iOS

Keep reviews read-only and previews local. For implementation follow [Feature](../feature/SKILL.md), including the repository’s Xcode checks.

## Choose guides by task

Open only the relevant guides and their applicable references. Name the guides used.

- For Swift code, concurrency, performance or Swift Testing, use [Write Swift](../../design-library/write-swift/SKILL.md).
- For screen design or critique, follow [Narita Design](../narita-design/SKILL.md) for intent and language. Use SwiftUI and simulator checks for native screens.
- For gestures, sheets, motion or reduced motion, use [Apple Design](../../design-library/apple-design/SKILL.md) for interaction principles. Translate web examples into native behavior.

## Start with MobileBuildMCP

Before the first build, run or test, call `session_show_defaults`. Verify this worktree’s absolute [project path](../../../ios/NaritaApp/Narita.xcodeproj), the shared `Narita` scheme, Debug configuration and the requested simulator. Reuse matching defaults. If missing or stale, pass this worktree’s absolute `projectPath` to `list_schemes` and confirm the simulator with `list_sims`, then use `session_set_defaults` for this session. Prefer incremental builds and reuse build products while inputs are unchanged.

- **Compile only** with `build_sim`. For a preview use `build_run_sim` directly without a separate build, boot or open.
- **Test** with `test_sim`. Scope unit runs to `-only-testing:NaritaTests`. For previews and UI tests follow the [simulator setup](../../../ios/README.md#simulator) with the disposable Go backend, seeded stock and a signed-out simulator. Use Debug on the simulator to keep requests on loopback.
- **Inspect** with `snapshot_ui` and `screenshot`. Use XCUITest for interactions when needed. Exercise success and failure paths and keep preview evidence under `.preview/<name>/`.

## Xcode fallback

Use Xcode only for the affected step when MobileBuildMCP is unavailable, lacks the required capability or still fails after a tooling retry. If discovery fails, check the [toolchain setup](../../../ios/README.md#simulator) before retrying. A failing app test is a result to investigate, not a tooling failure.

For a blocked step, use Instruments for profiling, `xcrun simctl` for simulator controls or `xcodebuild` for builds and tests. Confirm the same project, scheme and simulator from the repository root.

```sh
export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
xcodebuild -list -project ios/NaritaApp/Narita.xcodeproj
xcrun simctl list devices available
```

This selects the toolchain for the current shell only. Resume MobileBuildMCP for supported steps. Report which checks used the fallback and which remain unverified.
