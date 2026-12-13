---
name: android-skill
description: Develop, run, test, or diagnose Narita’s native Kotlin and Compose app using Android CLI and task-specific Android skills. Excludes mobile web.
---

# Develop Narita with Android CLI

Start with the requested outcome. Keep reviews read-only and previews local. For implementation follow [Feature](../feature/SKILL.md). For UI decisions use [Narita Design](../narita-design/SKILL.md) for intent and language, with native Compose controls and emulator checks in place of web mechanics.

## Share the MacBook

Follow the [mobile test slot](../../../README.md#mobile-test-slot) before boot, launch, device tests, capture or retries. Android and iOS share one lock. For multi-step work keep `python3 ops/mobile-slot --hold` alive in a separate interactive terminal from **ACQUIRED** through cleanup. Release before `sh ops/check`, which locks its own simulator tests.

## Load the skills

Read and apply `android-cli` first, then only the specialists below that match the task. Follow their relevant references relative to each guide. Name the guides actually used.

Look for each `<id>/SKILL.md` under `.agents/skills/android-skill/` or `.agents/skills/` in this checkout. In a linked worktree also check the primary checkout (first path in `git worktree list`) for those guides, read-only. Reuse any copy already loaded under `.preview/android-guides/.agents/skills/`.

If missing, use `android skills list` to confirm the ID. For development, fetch just that guide from the repository root and read the resulting file:

```sh
mkdir -p .preview/android-guides
id=android-cli # Substitute the selected specialist ID when needed.
android skills add "$id" --agent=codex --project="$PWD/.preview/android-guides"
```

For read-only requests skip installation. If the CLI or a guide is unavailable, report the gap, continue supported checks and distinguish them from CLI verification.

| Task | Skill ID |
| --- | --- |
| Window resizing, foldables, tablet layouts | `adaptive` |
| Content hidden by system bars or cutouts | `edge-to-edge` |
| Navigation 3 stacks, scenes or deep links | `navigation-3` |
| Predictive Back or gesture interception | `navigation-event` |
| Recomposition or Compose scrolling jank | `jetpack-compose-performance` |
| Measure CPU, memory or frame timing with traces | `android-profiler` |
| ANR risk or unresponsive app stack dumps | `anr-audit-and-fix` |
| Set up test infrastructure or harnesses | `testing-setup` |

## Development loop

- Run `android info` and check the relevant subcommand’s `--help`. Work in [android/](../../../android/) with the existing Gradle wrapper. Use `android docs` for API questions.
- Use `android build '?app:assembleDebug'` from `android/`. For explicit Gradle tasks use `./gradlew :app:assembleDebug :app:testDebugUnitTest`. See the [Android setup and test instructions](../../../README.md#android-app).
- For interactive checks, select a disposable emulator with `android emulator list` and confirm its serial with `adb devices`. Confirm the AVD with `adb -s SERIAL emu avd name` and wait for `adb -s SERIAL shell getprop sys.boot_completed` to return `1`. Check that System UI responds before launch.
- Run `android run --device=<serial> app/build/outputs/apk/debug/app-debug.apk`. Pass that serial explicitly to layout, input and screen capture using each command’s device selector.
- Pin installs and instrumentation to that serial, especially with phones connected. Run the [account test](../../../README.md#android-app) only against a verified disposable backend on port 8080.
- If the system stops responding, check the focused window and Android event log before diagnosing the app. Stop the run, let load settle and retry on one lightweight emulator (720 × 1440, two cores, no boot animation). Record both results. Never clear someone else’s app data.
- Inspect `android layout`, drive the normal and failure paths with `android input`, and inspect again. For visual evidence use `android screen capture` and view the PNG. Keep captures under the repository’s `.preview/<name>/` with synthetic data. Report which paths ran and any missing device coverage.
