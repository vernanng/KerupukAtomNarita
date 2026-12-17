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
| `sh ops/decide-run --preset route "summary"` | Optional [OpenRouter advice](#github-triage). Combines intake and platform classification (`--preset platforms`) without scanning specialist catalogs. Use only approved, sanitized inputs. Run `--help` for other presets and input formats. |

## GitHub triage

If PR runs show **Startup failure** before any jobs start while issue runs succeed, open the failed run summary and check the event policy message. A blocked event never reaches `ops/triage.py`. Use the manual run below to recover missed labels.

GitHub [blocks `pull_request_target` by default](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target) on public repositories. For automatic PR labeling, scope the Actions event policy to `.github/workflows/triage.yml` alone and allow `issues`, `pull_request_target` and `workflow_dispatch`. Keep both checkouts on trusted `main` and never execute PR content. Remove this exception to restore the default block.

Triage runs on open, edit and reopen for issues and main-bound PRs, plus PR pushes. It reads the current title and up to 100 changed paths. Only trusted main code runs with the temporary repository token. The labeling job has issue and PR write access. Board credentials stay on the Mac.

Automatic events only label items. For optional advice, select the advice checkbox on a manual run from main after checking the title is safe to share. A separate read-only job requests advice only if type or area is still missing after labeling. Only human authors marked OWNER, MEMBER or COLLABORATOR qualify. OpenRouter receives up to 256 title characters and fixed questions. Keep private data out of titles. Set repository secrets `OPENROUTER_API_KEY` and `OPENROUTER_DECISION` (default `typesafe/jev-1.14`). Calls can cost money. Only the advice step receives the secrets. View its type, area and reviewer suggestions in the Actions summary. No fallback runs and missing credentials or provider errors leave labels intact.

Create the seven `area:*` labels listed in [triage.py](../triage.py) and `triage:manual` once. Existing type labels win. Labels are additive, so remove obsolete suggestions by hand. Apply `triage:manual` before correcting a persistent mismatch. Duplicate, invalid, wontfix and closed items are skipped. Retry from Actions → Triage → Run workflow on main with an issue or PR number. Disable Triage there to pause labeling.

From the repository root with local `gh` project access, run `python3 -IB ops/triage.py`, then repeat with `--sync` to apply moves. This is on demand. The board must already have added the issue. Unassigned cards without status start in Backlog. A checklist moves intake straight to Backlog Review unless it looks like the template, names a blocking issue or repeats another open title. Assigned, claimed, reviewed and active cards stay put. Review duplicate hints manually. Restore a card with `sh ops/board-status N Backlog` and apply `triage:manual` to hold it. If access fails, fix local project access and preview again. Avoid concurrent board edits as GitHub reads and writes are separate.

Priority and Codex model hints are advisory. For ambiguous cases only, send an approved sanitized summary with `sh ops/decide-run --preset route --model typesafe/jev-1.14 --no-fallback "approved summary"`. This contacts OpenRouter. Never pipe issue bodies or secrets. Neither command starts coding, changes priorities, closes work or waives checks.
