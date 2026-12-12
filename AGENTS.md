# Working on Kerupuk Atom Narita

Use the MacBook for development, tests, retries and previews. Release by merging to `main` and verifying push CI on the merged revision. GTA deployment is retired.

## Scope the feature

Describe what a visitor or staff member can do, the result they should see and one failure case. Inspect the working tree and trace the existing route, template and storage before editing. Follow the [Feature workflow](.agents/skills/feature/SKILL.md) and honor requests limited to planning, backlog, inspection or preview. Keep each operation on its own branch.

## Coordinate parallel work

- Check active peer sessions, worktrees and open GitHub issues and PRs for overlap. Agree on shared files and interfaces in the relevant issue before editing.
- For work with independent parts, use subagents. Track the outcome in one parent issue and give each contributor a sub-issue, a branch and a separate worktree. Record the owner, acceptance criteria and dependencies. Add the parent and children to the [Narita Projects Board](https://github.com/users/vernanng/projects/9/views/1).
- Use issue comments to claim work, agree on interfaces, flag blockers and hand off a commit or patch with reproduction steps and results. Use PR comments and reviews for feedback on the diff. Keep the board current through Backlog Review, In Progress and Done.
- The coordinator reviews the contributions, resolves overlap and checks the combined workflow. Link completed sub-issues in the integration PR. Keep unfinished work open with its next step recorded.

## Build and preview interfaces

Follow the [Narita design workflow](.agents/skills/narita-design/SKILL.md). Keep customer screens in Bahasa Indonesia and owner tools in English. Compose the customer dashboard from named Go templates with typed view data and scoped ReUI/shadcn-style CSS tokens. Use account and order state to select components. Preserve ordinary links and forms when enhancing them with HTMX.

Run each preview on a dedicated loopback port with disposable SQLite data. Open and share each page and comparison through the [resizable toolbar](README.md#local-preview-toolbar) in Codex @Browser. Leave the requested preview available. See [MacBook development](README.md#develop-on-the-macbook).

## Verify and release

Exercise ordinary browser navigation, HTMX where applicable and a failure case. Run focused checks and `go test ./...`. For stock and money, calculate the expected result independently and inspect the committed SQLite records. For migrations, upgrade a copy of an older database and exercise it with the previous binary.

Document the feature in README.md and update affected operating procedures. Record observed results and recovery steps in the linked PR. Resolve review blockers and wait for required checks on the reviewed revision before merging. Verify push CI on the merged `main` revision and confirm completed issues are Done on the board.

Use `$feature Refresh Feature` to revisit the published workflow research.
