# GitHub workflow

Follow [issue through merge](../../CONTRIBUTING.md#from-issue-to-merge) for authorization and review. Run from the repository root. For Codex-assisted work, set `NARITA_AGENT=Codex`. `sh ops/commit -m "…"` preserves the Git author and adds a Codex co-author trailer. Claims use the same trailer on the start commit. Issues and PRs show only the tool. Use a GitHub CLI with named project fields (`gh project item-edit --help` should show `--field` and `--value`). Project access is required for card updates.

## Inspect and plan

Use `gh issue list`, `gh pr list` and `gh project item-list 9 --owner vernanng` for planning. Create issues with `gh issue create --template feature.md` and label them with `gh issue edit N --add-label LABEL`. Use `gh pr view PR` and `gh pr checks PR` for progress.

Run `sh ops/work-status` for PR overlaps, worktrees and preview listeners. The compact view covers up to 50 PRs. Use `--verbose` for all returned files or `--offline` for local state alone.

## Reserve work

Run `sh ops/claim N slug --files "path/a, path/b" --port P` with an optional preview port. Use `--here` for a clean current checkout. Otherwise the worktree goes under `NARITA_WORKTREE_ROOT` or the sibling KerupukAtomNarita-worktrees directory.

Claim checks dependencies, existing reservations and PR paths including renames. It reserves files before pushing an empty start commit and opening a draft. Retry with the same issue and slug after an interruption. The lock covers worktrees in one clone. Coordinate separately across machines.

Use `Depends on: #12, #34` for blocking issues. Both issues must explicitly list the same exact path under `Shared files` to share it. Re-run claim with the complete file list when changing scope. Use `sh ops/live-state N port=P` for port changes. Record progress in the PR. Older issue fields are preserved. To resume interrupted work, check the claimed branch and its open PR with the owner. An old heartbeat does not establish that a claim is abandoned.

## Verify and release

Run `sh ops/check --plan PATH...` for coverage and `sh ops/check` for affected tests. For an authorized merge, include current main and run `sh ops/check --record` on the clean reviewed commit. Record the SHA from review and pass it explicitly to `sh ops/finish N --merge REVIEWED_SHA`. Refresh, review and record again after any head or base change.

Finish serializes merges in this clone, verifies local evidence, marks the PR ready, checks the applicable workflows and registered checks, and pins the head at merge. For an already merged PR use `sh ops/finish N`. Both paths verify the merged revision and applicable push CI before marking Done. Dirty worktrees and branches with extra commits are kept. Use `sh ops/worktree-prune --dry-run` to inspect stale worktrees.

The [board](board.md) uses Backlog, In Progress, In Review, Blocked and Done. Run `sh ops/board-status --sync-reviews` after PR readiness changes. Claim and finish call `sh ops/board-status N "In Progress"` or its Done equivalent. The default owner and project are configurable with `NARITA_WORK_STATUS_OWNER` and `NARITA_WORK_STATUS_PROJECT`. Finish reports Live State, board status and cleanup separately. If a card update fails, restore project access, then retry claim for an open draft or run `sh ops/finish N` without `--merge` for an already merged PR. Keep Done tied to passing push CI.

The [specialist picker](../../.agents/README.md#jev-skill-picker) is available only for explicitly requested, approved summaries.
