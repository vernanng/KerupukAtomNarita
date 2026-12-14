---
name: pick
description: Use for explicit $pick requests or JEV specialist selection across web, Android and Apple. Do not invoke for ordinary tasks.
---

# Pick specialist guides with JEV

With no task, list [web](../web/SKILL.md), [Android](../android/SKILL.md) and [Apple](../apple/SKILL.md) locally. Do not call a model.

For a task, use the picker below, not your own file search. Send only a short sanitized summary approved for OpenRouter. Ask first if sharing is not approved. Never forward raw prompts, code, files, credentials or customer data.

- For explicit platform names, pass `--platform` once per requested catalog (`web`, `android`, `apple`; map iOS to `apple`).
- Without a platform, omit `--platform` to evaluate all three independently. Do not guess a platform or ask for one first.
- Run once from the repository root. Substitute the approved summary as one safely quoted argument. Examples:

```sh
sh ops/decide-run --preset skills --platform apple "UI motion design"
sh ops/decide-run --preset skills "UI motion design"
```

Report each platform’s returned `choice`, `path` and `confidence`. `none` means no specialist matched. Report failures explicitly; do not substitute local guesses or another provider. For already authorized work, follow the corresponding platform router once and use the chosen guide. Picking a guide does not authorize implementation.
