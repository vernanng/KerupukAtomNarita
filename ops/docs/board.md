# Project board

[Development](https://github.com/users/vernanng/projects/9/views/1) tracks issues, not PRs. Keep new issues in Backlog. `ops/claim` moves them to In Progress. Set Priority manually (P0 incident, P1 release blocker, P2 normal, P3 improvement).

After changing PR readiness, run `sh ops/board-status --sync-reviews` from the repository with a project-enabled `gh` supporting `project item-list --query` and `project item-edit --field`. This is an on-demand reconciliation, not a background job. Each open issue card in In Progress or In Review with exactly one same-repository `issue-N-*` PR targeting main moves to In Review for ready PRs or In Progress for drafts. This works for `Refs` and `Closes`. More than 100 open PRs or active cards stops the sync. Re-run after an interrupted update.

For a dependency, comment on the issue with the next action and use `sh ops/board-status N Blocked`. [Needs Attention](https://github.com/users/vernanng/projects/9/views/3) shows these cards alongside In Review. Restore with `sh ops/board-status N 'In Progress'` when unblocked. Avoid simultaneous manual moves during sync; it reads a snapshot. Re-running claim also resets the status to In Progress.

In project Workflows, auto-add issues only, set new and reopened cards to Backlog, and disable Item closed and Pull request merged. Keep Done tied to `ops/finish` after push CI. Auto-archive Done cards after 30 days of inactivity.
