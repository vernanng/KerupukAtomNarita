# Working on Narita

Narita sells fish crackers from Moro. The Go server handles orders, stock, shipping and payments for the storefront and mobile clients. See the [repository map](CONTRIBUTING.md#repository-map).

## Scope

The owner has infrastructure experience. Be direct, explain unfamiliar programming details when relevant and challenge assumptions with evidence. For questions and investigations, inspect and report without editing. For clear implementation requests, verify the problem and proceed within scope. Ask when ambiguity affects the result or a high-impact change goes beyond authorization.

Keep changes focused. Search before reading large files and work directly by default. Follow nearby patterns for routine changes. Report the cause, changes, relevant risks, exact checks and any gaps. Distinguish observed results from estimates.

## Platform guidance

Use the relevant router once for [web UI](.agents/skills/web/SKILL.md), [Android](.agents/skills/android/SKILL.md) or [iOS](.agents/skills/apple/SKILL.md). Open specialist references only as needed. Use the [JEV picker](.agents/skills/pick/SKILL.md) only on explicit request with a sanitized summary approved for OpenRouter.

## Development and verification

Use a [disposable HTTP preview](CONTRIBUTING.md#run-a-macbook-preview) with synthetic data. Reserve private HTTPS for [provider tests](CONTRIBUTING.md#sign-in-and-payment-previews). Follow the [shared device slot and port rules](CONTRIBUTING.md#mobile-test-slot) for emulators and simulators. Keep secrets and live services out of development checks.

Run focused tests while editing. Use `sh ops/check --plan PATH...` to preview coverage and `sh ops/check` for affected changes. Check visible web changes at desktop and phone widths. For checkout, independently compare stored totals, quantities and stock movements. Verify repeated payments apply once. Test [schema changes](CONTRIBUTING.md#schema-changes) on fresh and previous database copies, including balances and foreign keys.

## GitHub

For Codex-assisted commits, set `NARITA_AGENT=Codex` and use `sh ops/commit -m "…"`. Preserve the configured Git author. Use only the tool name in issues and PRs.

Before opening an issue or draft or claiming work, run `sh ops/work-status --task "specific task"` (include `#N` for an existing issue). On REVIEW compare scope and reuse equivalent work; ask if ambiguous. On BLOCKED or UNKNOWN stop and report. Only a verified owner may retry or expand the same blocked claim on its recorded branch via `ops/claim`. Never bypass a failed claim, take over active work or create a second draft. Use `sh ops/claim` for authorized drafts.

For authorized GitHub work follow [issue through merge](CONTRIBUTING.md#from-issue-to-merge), including the templates, Live State, review and recorded checks. Creating a draft leaves merge and cleanup for later authorization.
