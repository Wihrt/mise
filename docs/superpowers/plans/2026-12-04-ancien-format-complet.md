# Ancien format complet : le message liste les clés — correctif

> REQUIRED SUB-SKILL: Use stacked-tdd-mr. Tâche de correction, spec : `docs/superpowers/specs/2026-12-04-catalogue-des-outils-design.md` (CAT-003, CAT-021).

**Cause prouvée (2026-12-04, neon-drifters `ef0d257`).** Un `stack.toml` entièrement à l'ancien format (`languages`/`packages` et `[tests.<besoin>]`) donne `ERROR: stack.toml: needs are declared under the tool that requires them: write ` sans aucune clé. `harness/internal/adapters/stacktoml/reader.go:85` construit la traduction des besoins à partir de `project.tools`, vide sur ce format ; ni `tools = [...]` ni les clés `[tests.<outil>.<besoin>]` ne sont donnés.

**Slug** `legacy-msg`, préfixe `CAT` (suite de la spec), branche `fix/legacy-needs-message`.

## Critères d'acceptation

### CAT-024 — L'ancien format complet est refusé avec ses deux traductions

- **Étant donné** un dépôt Go (`go.mod`, `cmd/`) dont le `stack.toml` déclare `languages = ["go"]`, `packages = ["docker"]` et une table `[tests.unit]` avec `task = "test:go"`
- **Quand** `harness local tooling --repo .` l'audite
- **Alors**
  - le code de sortie est 2 et la sortie contient `ERROR`
  - la sortie contient `tools = ["go", "docker"]`
  - la sortie contient `[tests.go.unit]`
- **Frontière** : binaire `harness`
