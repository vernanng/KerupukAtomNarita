# GitHub workflow

## Agent workflow helpers

Run from the repository root. See [issue through merge](../../CONTRIBUTING.md#from-issue-to-merge) for review and recorded checks. Set `NARITA_AGENT='<tool> / <model-name>'` for attribution.

| Command | Does |
| --- | --- |
| `sh ops/work-status [--offline] [--verbose]` | Preflight. Runs GitHub queries in parallel and prints each open issue with its status on the configured board, PRs (files only when they overlap or are on the current branch), active worktrees, listeners and collision warnings. Merged stale worktrees are folded into a count. `--verbose` prints full detail and the board list. |
| `sh ops/claim <N> <slug> [--here] [--port P] [--files "a, b"]` | Creates or reuses `issue-<N>-<slug>` in `${NARITA_WORKTREE_ROOT:-<primary-parent>/KerupukAtomNarita-worktrees}` (or the current clean worktree with `--here`). Adds an empty start commit, pushes, opens a Draft PR from the template, moves the card to In Progress and fills `Live State`. Safe to re-run. |
| `sh ops/live-state <N> key=value...` | Edits `Live State` lines in place. Keys: `status owner branch pr files port checkpoint next`. |
| `sh ops/board-status <N> <Backlog\|Backlog Review\|In Progress\|Done>` | Adds the issue to the board if needed and sets Status. Uses `NARITA_WORK_STATUS_OWNER` and `NARITA_WORK_STATUS_PROJECT`. |
| `sh ops/check --plan PATH...` | Lists checks and review hints for repository-relative files without reading the worktree, calling a model or running tests. Confirm the scope in the code. |
| `sh ops/check [--affected] [--base REF] [--all]` | Selects checks from changed paths (gofmt, `go vet`, `go test`, `ops/test-*`, node tests, iOS, Android) and prints `PASS/FAIL/SKIP <step> (<s>s)`, adding the output tail only on failure. Missing tools fail affected checks. Explicit `--all` reports unavailable tooling as SKIP for diagnostics. On macOS the Android checks can use Android Studio’s bundled Java and the default SDK. |
| `sh ops/finish <N> [--merge]` | With `--merge`, requires `sh ops/check --record` on the clean revision, marks the PR ready, waits for required checks and merges with a merge commit. Then waits for the `go-ci.yml` push run on the merge SHA, sets Live State and the board to Done, and removes the worktree, branch and previews. It keeps a dirty worktree or one with commits outside `origin/main`, and for the current worktree it prints the removal command. |
| `sh ops/worktree-prune [--dry-run]` | Removes clean worktrees with no commits outside `origin/main`, never the primary or current one. Stops their loopback `narita`/`preview` listeners and deletes merged local branches that have no worktree. Refuses to run when `origin` cannot be fetched (except `--dry-run`). |
| `sh ops/decide-run --preset skills [--platform web] "summary"` | [JEV specialist picker](../../.agents/README.md#jev-skill-picker). Repeat `--platform` for any subset of `web`, `android`, `apple`. Defaults to all three. One OpenRouter request per selected catalog, pinned to `typesafe/jev-1.14` with no fallback. `--raw` returns the provider response per platform. |
