# Débloquer les PR Renovate — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** les quatre PR Renovate rouges (#129, #130, #134, #141) ne sont plus bloquées par le dépôt.

**Architecture:** trois PR empilées : ordre des tâches de `check` (`.config/mise.toml`), options Renovate (`renovate.json`), passage à shellcheck 0.12.0 (`.config/mise.toml`, `tasks/bootstrap`, `.github/workflows/ci.yml`).

**Tech Stack:** mise (tâches), bats (acceptance), Renovate, shellcheck.

**Spec:** `docs/superpowers/specs/2026-12-03-renovate-unblock-design.md` (RNV-001)

## Global Constraints

- `check` : `lint` fini avant tout `test:*` ; `test` et `mutation` restent lancés par `check`, en parallèle entre eux.
- `renovate.json` : `"postUpdateOptions": ["gomodTidy", "gomodUpdateImportPaths"]`, rien d'autre ne change.
- shellcheck : `0.12.0` exactement dans `.config/mise.toml`.
- Le dépôt ne s'appuie jamais sur la config mise globale du poste.

## Review Focus

- `lint` en échec : `check` échoue et ne lance pas les tests (comportement de `depends` actuel, à garder).
- `mise run test` seul (sans `check`) : ne lance pas `lint` (le développeur garde une boucle de test rapide).
- `MUTATION_BASE=<branche> mise run check` : la variable parvient toujours à `mutation:go`.

---

### Task 1: `check` lance le lint avant les tests (RNV-001)

**Files:**
- Modify: `.config/mise.toml` (`[tasks.check]`, au besoin `[tasks.test]`)
- Acceptance: nouveau fichier bats sous `.config/tests/` ou `claude/hooks/tests/`, lancé par une tâche `test:*` existante (choix de l'acceptance-writer)

- [ ] **Step 1: acceptance (acceptance-writer)** — RNV-001, rouge sur `main` ; commit `test(check-lint-first): acceptance`.
- [ ] **Step 2: implémenter** l'ordre dans `.config/mise.toml` ; acceptance verte ; `mise run check` vert.
- [ ] **Step 3: commit** `feat(check-lint-first): lint avant les tests`.

### Task 2: Renovate exécute `go mod tidy` (sans critère)

**Files:**
- Modify: `renovate.json`

- [ ] **Step 1: implementer, "no behaviour change"** — ajouter `postUpdateOptions` (Global Constraints) ; `prek run renovate-config-validator --all-files` passe ; `mise run check` vert.
- [ ] **Step 2: commit** `fix(ci): renovate lance go mod tidy`.

### Task 3: shellcheck 0.12.0 (sans critère)

**Files:**
- Modify: `.config/mise.toml` (`shellcheck = "0.12.0"`), `tasks/bootstrap:97`, `.github/workflows/ci.yml:27`

- [ ] **Step 1: implementer, "no behaviour change"** — passer la version ; `tasks/bootstrap:97` sans pipe vers `grep -qx` (entrée `<<<`) ; `ci.yml:27` `cp -r` → `cp -R` ; corriger toute autre alerte 0.12 que `mise run lint` signale.
- [ ] **Step 2: vérifier** `mise run lint` vert et `mise exec shellcheck -- shellcheck tasks/bootstrap` exit 0.
- [ ] **Step 3: commit** `fix(ci): shellcheck 0.12.0`.
