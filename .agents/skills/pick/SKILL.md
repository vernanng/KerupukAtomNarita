---
name: pick
description: Use when the user asks JEV to pick Narita platform skills or explicitly invokes $pick. Do not invoke for ordinary tasks.
---

# Pick platform skills with JEV

With no task, list `$web`, `$android` and `$apple` locally. Do not call a model.

For a task, send only a short, approved, sanitized summary to OpenRouter. If external sharing is not approved, ask first. Never forward a raw prompt, code, files, credentials or customer data. Run once from the repository root, passing the summary as a single safely quoted argument in place of the example:

```sh
sh ops/decide-run --preset skills --model typesafe/jev-1.14 --no-fallback "Review web and iOS cart labels"
```

Read each result’s `choice` independently. Report all `use` matches: `web` → [web](../web/SKILL.md), `android` → [Android](../android/SKILL.md), `apple` → [iOS](../apple/SKILL.md). Skip `skip`; if all are skipped, no platform skill applies. Clarify material `unclear` results. If JEV fails, report that and offer local selection, not a second provider.

A suggestion does not authorize implementation. For an already authorized task, follow the selected routers once. Never route back to `$pick`.
