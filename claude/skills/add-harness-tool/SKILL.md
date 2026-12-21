---
name: add-harness-tool
description: Use when adding a tool to the harness, an application stack (Go, Python, HTMX...) or a cross-cutting tool (Docker, Helm, Lighthouse...) - one ordered procedure from the ADR to the migration of the repositories, so that no place is forgotten.
---

A tool of the harness is one entry of the catalogue (`harness/internal/domain/catalog`), its skill and its acceptance criteria. The catalogue is the single source: detection, required needs, dependencies, skill and diagram all read it. `harness local catalog --repo .` (task `lint:catalog`, reached by `check`) fails when the catalogue and the skills disagree.

Follow the steps in this order.

1. **Framing.** Brainstorming, then a spec. Adding a tool is an architecture decision: write an ADR (skill `adr`) in the same merge request as the spec.
2. **Catalogue entry.** In `harness/internal/domain/catalog`, one `Tool`:
   - `ID`, `Kind` (`Stack` or `Transverse`);
   - `Rule` (its text, shown in the audit) and `Detect(Inputs)`: files present, plus `exposes` and `layout` of the declaration;
   - `Needs`: the needs it requires, each declared by repositories under `[tests.<tool>.<need>]` (a need new to the closed list is added to it);
   - `Requires`: its runtime and test dependencies, each with its source: `Mise` (a pinned tool in `[tools]`), `MiseKey` (a tool whose whole declared key is named, such as `github:owner/repo`), `Pyproject` (a package of the project manifest) or `Setup` (installed by the `setup` task, `Install` names the word searched in its script);
   - `Skill` (the skill of the tool), `Diagram` and `Image` when they apply.
3. **Skill of the tool.** `claude/skills/<skill>/SKILL.md`, saying which mise tasks and tests fill each need and when each fails, and the idempotent install line of every `Setup` dependency. Model: `docker-build-strategies`, `helm-chart-authoring`.
4. **For a stack:** its line in the table of `## Detect` in `claude/skills/repo-stack/SKILL.md` (a line starting with `|` that holds the skill in backticks), and its diagram extractor, registered under the tool `ID` in `extractorsByTool` of `harness/cmd/harness/diagram.go` when `Diagram` is true.
5. **Acceptance criteria.** In the spec, `Critères d'acceptation` (template of `stacked-tdd-mr`): detection, needs required, dependencies required. Acceptance tests are written from them (skill `acceptance-tests`); unit tests of the entry are written with the code.
6. **Migration of the repositories.** In each repository concerned, `harness local tools --repo .` lists the detected tools; copy the list into `tools` of `stack.toml` (the old `languages` and `packages` keys are an ERROR that prints the translation), then run `harness local tooling --repo .`. Its lines say what is missing: `MISSING declaration: tool <id> detected by <Rule>`, `MISSING dependency: <name> (<source>, for <id>)`, `MISSING setup: ...`. Fix them in a `chore(tooling)` merge request (skills `repo-init`, `repo-tooling`).

Done when `harness local catalog --repo .` prints `PASS`, `mise run check` is green, and a repository migrated by step 6 passes `harness local tooling`.
