# Working on Kerupuk Atom Narita

Use the MacBook checkout for development, retries, tests and previews. The release target is a verified merge to main with passing push CI. GTA deployment has been retired.

## Start a change

Describe the visitor or staff action, the visible result and one failure case. Inspect the working tree and trace the existing route through its template and storage before editing. Follow the [Feature workflow](.agents/skills/feature/SKILL.md) for issue intake, the project board, implementation and release. Keep each operation on its own branch. Give parallel contributors separate worktrees. Honor requests limited to planning, backlog, inspection or preview.

## Show the result

For interface work in English or Bahasa Indonesia, use the [Narita design workflow](.agents/skills/narita-design/SKILL.md). Build each preview on a dedicated port with disposable SQLite data. Open and share each page and comparison through the resizable toolbar in Codex @Browser. Leave the toolbar available for the user. See [MacBook development](README.md#develop-on-the-macbook) and the [preview toolbar](README.md#local-preview-toolbar).

## Verify and release

Exercise the ordinary browser path, the HTMX interaction where applicable and a failure case. Run focused checks and `go test ./...`. For stock and money, independently calculate the expected result and inspect the committed SQLite records. For migrations, upgrade a copy of an older database and exercise it with the previous binary.

Document the feature in README.md and update affected operating procedures. Link the issue and record the observed results and recovery steps in the PR. Resolve review blockers and wait for required checks on the current head before merging. Verify push CI for the resulting main SHA.

Use `$feature Refresh Feature` to revisit the published workflow research.
