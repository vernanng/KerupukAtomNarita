# Feature workflow

Use the project-local [Feature skill](.agents/skills/feature/SKILL.md) for feature requests. In a project chat, type `$feature` followed by the behavior you want. Codex adds the idea to the backlog, opens or reuses a linked draft PR, and returns both links for the decision to start or defer. Codex records a backlog review on the issue before implementation. To start implementation and verification, ask `$feature Implement #42` using the actual issue number.

To recheck the published sources and update the skill, type `$feature Refresh Feature`.

- Use one chat and one feature branch per visitor or business operation. Start with a concrete action, its expected result, and a relevant failure case.
- Check the branch and working changes, then trace the closest existing flow. Implement the feature end to end across the layers it needs.
- Document every feature in README.md in the same change. Explain how to use it and what to expect. Update any affected setup or operations guide and verify the documented steps.
- Use a separate worktree when independent work must proceed concurrently. Give each running preview its own SQLite database and port.
- Run the affected tests and `go test ./...`. For a visitor-facing change, try the flow in a browser, including ordinary navigation when the feature supports an HTMX fallback.
- For changes to money or stock, check persisted results against an independently calculated example in a disposable database. For migrations, test upgrading an older database copy and running the previous binary against it.
- In the PR, report the observed result, checks run, and any recovery steps. Codex decides when to merge and merges once the scoped acceptance criteria are met, required checks pass on the latest revision, and review blockers are resolved. A merge to `main` becomes eligible for deployment on gta once push CI passes. See [the deployment guide](ops/README.md).
