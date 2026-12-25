# Copilot Instructions

## Planning Requirements

Every plan must include the following considerations:

### Documentation
- Identify any documentation (READMEs, doc files, inline godoc, etc.) that is affected by the proposed changes and include a todo to update it.

### Testing
- Always test using `task dev` after any implementation, to ensure all tests pass
- Include a todo for creating or updating unit tests for every new or modified function.
- Use parameterized (table-driven) tests whenever multiple inputs or scenarios are being validated to avoid duplicating test logic.
- **CI filesystem safety:** Containerized builds (`LOCAL_BUILD_ARG=`) may run tests inside a read-only Docker container at `/app/`. Never rely on the working directory being writable. Any test that creates files or directories (artifact dirs, build output, temp configs) must use `t.TempDir()` for all paths — including fields like `ArtifactDir` that default to CWD-relative paths when left empty. A test that passes locally but writes outside the temp dir will fail there with "permission denied".

### Code Quality
- Ensure any new code written has a code coverage of at least 85%
- Keep the cognitive complexity of any implemented function under 15. If a function would exceed this threshold, break it into smaller, well-named helper functions.
- All return values must be handled. For intentionally discarded values (e.g. `fmt.Fprintf` to stderr), use the blank identifier explicitly: `_, _ = fmt.Fprintf(...)`.
- `switch` statements on typed constants (especially `iota` enums) must be exhaustive — include a case for every constant, even if the handler is a no-op comment. This prevents GoLand/SonarQube "missing case" warnings.
- After a nil-guard `if err == nil { t.Error/t.Fatal }`, always use `t.Fatal` (not `t.Error`) or add an explicit `return` so that subsequent lines cannot dereference the nil value. GoLand flags this as "potential nil dereference".

### Execution Strategy
- When the plan contains independent tasks, instruct the use of a fleet of parallel sub-agents to execute them concurrently rather than sequentially.
- **Version bumps must only be performed by the primary agent**, never by sub-agents or fleet agents. Sub-agents are unaware of version changes made by other agents and will create conflicting bumps.
- **Versioning follows semver relative to the `main` branch.** Check `main`'s `version.yaml` as the baseline:
  - **Feature branch adding a feature:** bump minor once from main's version (e.g. main is 0.14.1 → branch sets 0.15.0). Bug fixes within that branch do NOT bump patch again — the feature version has not been released yet.
  - **Feature branch fixing a bug on main:** bump patch once from main's version (e.g. main is 0.14.1 → branch sets 0.14.2). Additional fixes in the same branch do NOT bump again.
  - **Only bump the version once per branch**, on the first meaningful change. Skip the bump if the user has already modified `version.yaml`.
