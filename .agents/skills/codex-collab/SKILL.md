---
name: codex-collab
description: Coordinate Antigravity and Codex (gpt-6.3-astra medium and gpt-6.2-sol) with contract-first parallelism, warm sessions, and cross-model peer review.
---

# Antigravity + Codex 100x Collaboration Workflow

Use this workflow on Kerupuk Atom Narita when coordinating Antigravity with OpenAI Codex CLI (`codex`). It complements [the Feature workflow](../feature/SKILL.md) and [AGENTS.md](../../../AGENTS.md).

## 1. Routing Matrix (Zero Wasted Overhead)

| Tier | When to Use | Execution Pattern |
|---|---|---|
| **Solo** | Small fix (< 15 min, 1–2 files) | Antigravity edits alone, then runs `sh ops/codex-run review --uncommitted` before PR |
| **Cross-Model Pair** | Feature touching Go/SQLite + templates/CSS/browser | Contract-First Freeze → Antigravity (UI/browser/coordinator) + 1 warm Codex `astra` session (`internal/`, `db/`, tests) in **parallel** worktrees |
| **Factory Mode** | Large multi-module epic | Antigravity freezes contracts → Codex fans out internally across `gpt-6.2-sol` subagents (`max_threads = 4`) while Antigravity builds UI + runs live Browser QA |

## 2. Asymmetric Role Split & Model Tiers

- **Antigravity (Coordinator + Frontend + Live QA):** Owns issue intake, Contract-First Freeze, `web/templates/`, `web/static/`, HTMX, [ops/local-preview](../../../ops/local-preview), Browser QA (normal, HTMX, no-JS, failure paths), integration, and merge.
- **Codex `gpt-6.3-astra` (`medium`) (`sh ops/codex-run astra`):** Backend architecture, Go handlers, SQLite queries/migrations, financial/stock invariants, Go tests, and fresh-context cross-model peer reviews (`sh ops/codex-run review`).
- **Codex `gpt-6.2-sol` (`medium`) (`sh ops/codex-run sol`):** Fast codebase scans, narrow helper edits, test triage, and Codex's internal parallel subagents.

## 3. Six-Stage Execution Loop

1. **Preflight & Claim:** Run `sh ops/work-status` (or `--offline` without network). Check `== Collision & Hygiene Warnings ==` for overlapping PR files, merged stale worktrees, and active preview listeners. Claim an issue with `Live State`, create an `issue-<N>-<short-slug>` worktree, and open a Draft PR (`Refs #<N>`).
2. **Contract-First Freeze:** Before launching parallel edits, agree on and commit only shared interfaces (routes, Go view structs, SQLite schema/errors, output formats, acceptance criteria) so neither agent guesses the other's contract.
3. **True Parallel Build (Warm Sessions):**
   - For independent parallel parts, track the outcome in a parent issue and give each Codex contributor its own sub-issue, Narita board card (`In Progress`), `issue-<N>-<short-slug>` branch, linked Draft PR (`Refs #<sub-issue>`), and separate worktree with strict file ownership, then launch it in the background (`--write -C <codex-worktree>`).
   - Build Antigravity's slice simultaneously in the coordinator's worktree.
   - Reuse the branch's warm Codex session automatically via `sh ops/codex-run sol|astra` (which persists the session ID and sandbox mode per branch/worktree under `.git/codex-sessions/`, falling back to `codex exec resume`), avoiding cold-start token overhead. Use `--session <key>` to separate concurrent read-only and write sessions, `--new` to reset, or `--ephemeral` for one-off queries.
4. **Integrate & Reality-Check:** Merge Codex's branch into the integration worktree, link completed sub-issues in the integration PR, remove finished helper worktrees immediately, and run `go vet ./...`, `go test ./...`, `sh ops/test-codex-run`, `sh ops/test-work-status`, SQLite checks, and live Browser QA.
5. **Fresh-Context Cross-Model Peer Review:** Before marking the PR ready, run both the diff check and an acceptance-criteria check (`codex exec review` does not allow `--base` together with a custom prompt):
   ```sh
   sh ops/codex-run review --base origin/main
   sh ops/codex-run review "Review git diff origin/main...HEAD against these acceptance criteria: <criteria>"
   ```
   Resolve valid findings, re-run all checks, and record `Codex / GPT-6.3 Astra (medium)` in the PR's `Peer Agent Review` section.
6. **Zero-Bloat Release & Cleanup:** Switch `Refs #<N>` to `Closes #<N>` for completed scope, merge on green CI, verify `main` push CI, confirm the board card is `Done`, and immediately run `git worktree remove` + stop preview listeners.

## 4. `ops/codex-run` Quick Reference

- `sh ops/codex-run sol "Scan internal/httpserver for ..."` — read-only fast query (`gpt-6.2-sol`, `medium`)
- `sh ops/codex-run astra --write -C <wt> "..."` — write-enabled backend task (`gpt-6.3-astra`, `medium`), reusing branch session
- `sh ops/codex-run astra --new --json-schema schema.json -o out.json "..."` — fresh structured JSON handoff
- `sh ops/codex-run review --base origin/main` — fresh, read-only cross-model PR diff review (or `sh ops/codex-run review "Review against acceptance criteria ..."` for custom instructions without `--base`)
- `sh ops/codex-run queue --thread <id-or-name> --message "..."` — push work to an existing Codex thread
- `sh ops/codex-run session [show|list|clear]` — inspect or reset the saved per-branch Codex session ID
