---
name: codex-collab
description: Pair Antigravity with Codex CLI on Narita work; choose solo, pair or factory mode, split roles by model, and run Codex sessions and cross-model reviews through ops/codex-run.
---

# Antigravity + Codex collaboration

Use the [Feature workflow](../feature/SKILL.md) for claim, sub-issues, checks, review and release. This skill adds only routing and Codex mechanics.

## Routing

| Tier | When | Pattern |
|---|---|---|
| Solo | Under 15 min, 1–2 files | Antigravity edits; `sh ops/codex-run review --uncommitted` before the PR |
| Pair | Go/SQLite plus templates/CSS/browser | Freeze the contract, then Antigravity (UI, browser QA, integration) and one warm Codex `astra` session (`internal/`, `db/`, tests) work in parallel worktrees |
| Factory | Large multi-module epic | Freeze the contract, then Codex fans out across `gpt-6.2-sol` subagents (`max_threads = 4`) while Antigravity builds the UI and runs browser QA |

## Models by task

- **Stateless text, diff/log summaries, copy drafts:** `sh ops/deepseek-run` (`deepseek-flash` via `.env`); if unavailable or failing, fall back to `ops/codex-run sol` or a Flash subagent.
- **Scans, triage, browser checks, research:** the lightest model. This means `sh ops/codex-run sol …`, or Flash-class subagents in Antigravity.
- **Backend architecture, handlers, SQLite, money and stock invariants, Go tests:** `sh ops/codex-run astra --write -C <worktree> …`.
- **Final cross-model review:** use the strongest available model on the side that did *not* write the code.

## `ops/codex-run`

Sessions persist per branch and worktree under `.git/codex-sessions/` and resume automatically, which avoids cold-start tokens. New sessions start read-only. Add `--write` for edits. `--session <key>` separates concurrent sessions, `--new` resets one, and `--ephemeral` runs a one-off query.

- `sh ops/codex-run sol "Scan internal/httpserver for …"`: fast, read-only
- `sh ops/codex-run astra --write -C <wt> "…"`: write-enabled backend task
- `sh ops/codex-run astra --new --json-schema schema.json -o out.json "…"`: structured handoff
- `sh ops/codex-run review --base origin/main`: diff review
- `sh ops/codex-run review "Review git diff origin/main...HEAD against: <criteria>"`: acceptance-criteria review. `--base` cannot be combined with a custom prompt.
- `sh ops/codex-run queue --thread <id> --message "…"`, `sh ops/codex-run session [show|list|clear]`
