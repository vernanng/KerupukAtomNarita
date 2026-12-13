# Working on Kerupuk Atom Narita

Develop, test, retry and preview on the MacBook. Releasing means merging to `main` with green push CI on the merged revision. GTA deployment is retired.

- **Preview files:** Keep all local preview artifacts under `.preview/<name>/`. Never create sibling preview directories at the repository root.
- **Deliver work** with the [Feature workflow](.agents/skills/feature/SKILL.md): issue-first claim, Draft PR, checks, peer review, release and cleanup, using the `ops/` helpers. Follow narrower requests (plan, backlog, check, local or preview only) to the point the user asked for.
- **One mobile test at a time** — All agents share [one MacBook slot](README.md#mobile-test-slot) across Android and iOS. Acquire it before booting or using a virtual device, including retries and previews.
- **Native tests** — From the root use `python3 ops/mobile-slot --ios-unit` for iOS units. Only opt in to `--ios-ui` or `--android-ui` for disposable integration tests. These commands lock automatically. Never nest them inside a manual hold.
- **Native iOS** — Use [$mobilebuildmcp-cli](ios/README.md#simulator) for development, previews, tests and diagnosis. Read [Write Swift](.agents/design-library/write-swift/SKILL.md) for Swift changes and [Apple Design](.agents/design-library/apple-design/SKILL.md) for native interaction and motion.
- **Native Android** — Use the [Android CLI plugin](android/README.md) for development, previews, tests and diagnosis. Target the disposable emulator explicitly. Use Gradle for JVM tests and APKs.
- **Native tooling gaps** — If the MobileBuildMCP CLI, Android CLI or a required guide is unavailable, continue supported checks and report what was missing and which checks remain unverified.
- **Interfaces:** use the [Narita design workflow](.agents/skills/narita-design/SKILL.md). Customer screens are in Bahasa Indonesia and owner tools in English. On the web, build with Go templates, typed view data and scoped CSS tokens. Ordinary links and forms keep working when HTMX enhances them.
- **Money, stock and migrations:** calculate expected results independently and inspect the committed SQLite records. For a migration, also run the previous binary against an upgraded copy of an older database.
- **Attribution:** every issue, PR, comment and review states `<tool> / <human-readable model>`.
