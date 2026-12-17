# Project skills in Codex

Routing follows the task. To select a platform explicitly, start a prompt with `$web`, `$android` or `$apple` and describe the task. You don't need to know a topic name. The routers point routine edits to existing code, builds and tests to the project guides, and specialist questions to the relevant reference.

| Router | Example prompt |
| --- | --- |
| [`$web`](skills/web/SKILL.md) | `$web Check address autofill on the checkout form.` |
| [`$android`](skills/android/SKILL.md) | `$android Check whether the navigation bar covers the checkout button.` |
| [`$apple`](skills/apple/SKILL.md) | `$apple Review the cart quantity controls for VoiceOver.` |

## JEV skill picker

[`$pick`](skills/pick/SKILL.md) lists the three routers locally. With a task, JEV selects a specialist from each requested platform’s installed guides. Use a short task summary approved for OpenRouter. Each platform costs one request and requires `OPENROUTER_API_KEY`.

| Prompt | Catalogs searched |
| --- | --- |
| `$pick apple UI animation` | Apple only |
| `$pick android web UI animation` | Android and web separately |
| `$pick modern animation` | Web, Android and Apple separately |

The picker sends the summary and public topic labels, not guide bodies. It returns the winning guide path or `none` and the provider's confidence per platform. Direct `$web`, `$android` and `$apple` prompts bypass JEV. This works in chat, not in Codex's autocomplete menu.

For terminal commands, see the [Android](../android/README.md) and [iOS](../ios/README.md) guides. Both platforms use the [shared mobile test slot](../CONTRIBUTING.md#mobile-test-slot).

## Modern Web Guidance

The web router uses an unmodified snapshot of [Google Chrome’s Modern Web Guidance](https://github.com/GoogleChrome/modern-web-guidance/tree/583b65a74d801452949eee62242c1e432b804b1e/skills/modern-web-guidance), installed with the [official CLI](https://developer.chrome.com/docs/modern-web-guidance/get-started#modern-web-guidance_cli_recommended) v1.0.4. The [guides](modern-web-guidance/guides/) are available offline under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). Upstream software is licensed under [Apache 2.0](modern-web-guidance/LICENSE).

To refresh, run the installer in a temporary directory and replace the snapshot under `modern-web-guidance/` here, keeping its license. Update the source revision and CLI version here. Keep the Chrome snapshot outside `skills/` so only `$web` handles web work.
