# Feature workflow

Throughout development, use Codex’s built-in @Browser to open and share every local Narita site preview through the resizable toolbar, including individual pages and each comparison option. Start or reuse a toolbar pointed at the correct storefront port and keep it available while the user works. See [Local preview toolbar](README.md#local-preview-toolbar).

For Narita UI design, usability, motion, visual review or preview requests, read the [Narita design skill](.agents/skills/narita-design/SKILL.md) automatically in English or Bahasa Indonesia. Follow the requested preview, review or delivery scope and use Feature for delivery.

Use the project-local [Feature skill](.agents/skills/feature/SKILL.md) when someone describes a feature in plain English or names an issue to implement. The same request covers intake, backlog review, implementation, local verification, PR review, merge and verification of push CI on main. Reuse the matching issue and open PR. Open a new implementation PR after local verification when needed. Honor explicit plan-only, backlog-only and check-only requests at their stated scope.

To recheck the published sources and update the skill, type `$feature Refresh Feature`.

- Use one chat and one feature branch per visitor or business operation. Start with a concrete action, its expected result, and a relevant failure case.
- Check the branch and working changes, then trace the closest existing flow. Implement the feature end to end across the layers it needs.
- Document every feature in README.md in the same change. Explain how to use it and what to expect. Update any affected setup or operations guide and verify the documented steps.
- Use a separate worktree when independent work must proceed concurrently. Deploy each preview locally using the [MacBook preview instructions](README.md#develop-on-the-macbook).
- Run the affected tests and `go test ./...`. For a visitor-facing change, verify the flow in @Browser through the toolbar, including ordinary navigation when the feature supports an HTMX fallback.
- For changes to money or stock, check persisted results against an independently calculated example in a disposable database. For migrations, test upgrading an older database copy and running the previous binary against it.
- In the PR, report the observed result, checks run, and any recovery steps. Codex decides when to merge and merges once the scoped acceptance criteria are met, required checks pass on the latest revision, and review blockers are resolved. Code, test and preview on the MacBook. Verify push CI on the merged revision. GTA deployment is retired.
