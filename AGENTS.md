# Working on Kerupuk Atom Narita

Use the MacBook for development, tests, retries and previews. Release by merging to `main` and verifying push CI on the merged revision. GTA deployment is retired.

## Scope and claim first

Run `sh ops/work-status` before claiming or editing work to inspect open issues, active board cards, open PRs and touched files, local worktrees, and loopback preview ports. Describe what a visitor or staff member can do, the result they should see, and one failure case. Inspect the working tree and trace the existing route, template, and storage before editing. Follow the [Feature workflow](.agents/skills/feature/SKILL.md) and honor requests limited to planning, backlog, inspection, or preview.

Create or claim a GitHub issue on the [Narita Projects Board](https://github.com/users/vernanng/projects/9/views/1) with observable acceptance criteria and a `Live State` block (see [the feature issue template](.github/ISSUE_TEMPLATE/feature.md)) before creating an implementation branch or editing code. Start ready work in `In Progress` inside an isolated worktree on a branch named `issue-<N>-<short-slug>`, open a linked Draft PR (`Refs #<N>`, using an empty initial commit if needed), and record the owner/tool/model, branch/worktree, PR, claimed files, and preview port in the issue's `Live State` block before editing.

## Coordinate parallel work

- Check active peer sessions, worktrees, and open GitHub issues and PRs via `sh ops/work-status` for overlap. Agree on shared files and interfaces in the relevant issue before editing.
- For work with independent parts, use subagents. Track the outcome in one parent issue and give each contributor a sub-issue, an `issue-<N>-<short-slug>` branch, a linked Draft PR, and a separate worktree. Record the owner, acceptance criteria, claimed files, and dependencies. Add the parent and children to the [Narita Projects Board](https://github.com/users/vernanng/projects/9/views/1), landing shared contracts first when files overlap.
- Update the issue's `Live State` block in place on every status change and before pausing (push a WIP commit to the Draft PR and record `Last checkpoint` and `Next step / Blockers`) so any agent or tool can resume cleanly. Use issue comments for handoff logs and decisions, and PR reviews for feedback on the diff. Keep the board current through Backlog Review, In Progress, and Done.
- State the authoring tool and human-readable model name (e.g., `<tool> / <model-name>`) on every GitHub issue (`Owner / Tool / Model` in `Live State`), pull request (`Author / Model`), and issue comment, PR comment, or PR review (include a brief `— <tool> / <model-name>` attribution line), including the peer reviewer's model name.
- The coordinator reviews the contributions, resolves overlap, and checks the combined workflow. Link completed sub-issues in the integration PR. Keep unfinished work open with its next step recorded.

## Build and preview interfaces

Follow the [Narita design workflow](.agents/skills/narita-design/SKILL.md). Keep customer screens in Bahasa Indonesia and owner tools in English. Compose the customer dashboard from named Go templates with typed view data and scoped ReUI/shadcn-style CSS tokens. Use account and order state to select components. Preserve ordinary links and forms when enhancing them with HTMX.

Run each preview on a dedicated loopback port with disposable SQLite data. Open and share each page and comparison through the [resizable toolbar](README.md#local-preview-toolbar) in Codex @Browser. Leave the requested preview available. See [MacBook development](README.md#develop-on-the-macbook).

## Verify, review, and release

Exercise ordinary browser navigation, HTMX where applicable, and a failure case. Run focused checks and `go test ./...`. For stock and money, calculate the expected result independently and inspect the committed SQLite records. For migrations, upgrade a copy of an older database and exercise it with the previous binary.

Before marking a PR ready, run a fresh-context, read-only peer reviewer agent pass against the PR diff and acceptance criteria; fix findings and re-run checks. Document the feature in README.md and update affected operating procedures. Record observed results, verification evidence, and recovery steps in the linked PR, switching `Refs #<N>` to `Closes #<N>` only for completed scope. Resolve review blockers, mark the PR ready, and wait for required checks on the reviewed revision before merging. Verify push CI on the merged `main` revision, confirm completed issues are Done on the board, and immediately remove finished worktrees (`git worktree remove`) and prune merged local branches.

Use `$feature Refresh Feature` to revisit the published workflow research.
