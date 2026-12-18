# Critère prévu — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** une entrée de `TESTS.md` peut porter `- Planned by:` vers un plan suivi qui nomme le critère, au lieu d'une preuve.

**Architecture:** le domaine `internal/domain/criteria` lit `Planned by` dans le registre et juge les trois règles dans `Check` ; le cas d'usage lui donne les IDs que chaque plan nomme ; la commande écrit `PLANNED <n>`.

**Tech Stack:** Go (module `harness/`).

**Spec:** `docs/superpowers/specs/2026-12-18-critere-prevu-design.md`

## Global Constraints

- Un plan est un fichier `.md` suivi par git dont un segment de dossier est `plans`.
- Violations (anglais, comme les autres) : `<chemin>: not a tracked plan`, `<chemin>: does not name <ID>`, `both implemented and planned`. Chacune porte `TESTS.md` et le chemin dans ses fichiers impliqués.
- La dernière ligne de la sortie et le code de sortie de `harness criteria` ne changent pas ; `PLANNED <n>` s'écrit juste avant la dernière ligne, seulement si `n > 0`.
- Les règles existantes (CRT-001 à CRT-00x) ne changent pas pour une entrée sans `Planned by`.
- Les tests d'acceptation sont écrits par `acceptance-writer` dans `harness/acceptance/`, jamais dans ce plan.

## Review Focus

1. Une entrée prévue dont le plan nomme `ABC-0010` mais pas `ABC-001` : l'ID se cherche en mot entier. → `TestCheckPlanned`, cas « prefix of another id ».
2. `- Planned by:` sans chemin entre backticks : l'entrée n'est ni prouvée ni prévue, violation `no Implemented by` comme aujourd'hui. → `TestParseRegistryPlanned`.
3. Avec `--base`, une violation d'entrée prévue est gardée quand le plan ou `TESTS.md` a changé. → `TestCheckPlanned`, champ `Involved`.
4. Deux plans nommés, dont un seul fautif : une violation, pour celui-là. → `TestCheckPlanned`.
5. `Planned by` dans un bloc de code clôturé du registre n'est pas lu. → `TestParseRegistryPlanned`.

---

### Task 1: l'état prévu

**Slug** `critere-prevu`, préfixe `PLN`, branche `feat/critere-prevu` (porte la spec et ce plan), base `fix/pyextract-mise-exec`. **Criteria:** PLN-001, PLN-002, PLN-003, PLN-004. **Frontière** : `harness criteria`. Tâche mise : `test:go`.

**Files:**
- Modify: `harness/internal/domain/criteria/registry.go`, `check.go`, `sources.go` ; Test: `registry_test.go`, `check_test.go`, `sources_test.go`.
- Modify: `harness/internal/app/criteria/criteria.go` (+ test) ; `harness/cmd/harness/criteria.go` (+ test).
- Modify (textes) : `claude/skills/stacked-tdd-mr/templates/acceptance-criteria.md`, `claude/skills/stacked-tdd-mr/SKILL.md`, `claude/agents/acceptance-writer.md`.

**Interfaces:**
- `Entry.Plans []string` (chemins normalisés de `- Planned by:`).
- `func IsPlan(p string) bool` (`.md` sous un segment `plans`) ; `func NamedIDs(text string) []ID` (IDs en mot entier).
- `Input.Named map[string]map[ID]bool` : pour chaque plan suivi lu, les IDs qu'il nomme.
- `func (r Registry) Planned() int` : nombre d'entrées qui portent au moins un plan.
- `Check` : une entrée avec `Plans` et sans `Proofs` ne donne pas `no Implemented by` ; les trois règles des Global Constraints s'appliquent.

- [ ] **Step 1 :** tests du domaine (`TestParseRegistryPlanned`, `TestCheckPlanned` avec les cas de Review Focus, `TestNamedIDs`, `TestIsPlan`) → FAIL.
- [ ] **Step 2 :** implémenter le domaine → PASS.
- [ ] **Step 3 :** cas d'usage (remplit `Named` pour les fichiers où `IsPlan` est vrai) et commande (`PLANNED <n>`), avec leurs tests.
- [ ] **Step 4 :** textes des trois fichiers `claude/` : l'orchestrateur inscrit les critères d'une spec comme prévus (`- Planned by:` vers le plan) dans le commit du plan ; l'acceptance-writer remplace `Planned by` par `Implemented by` pour les critères qu'il couvre.
- [ ] **Step 5 :** `CHECK_BASE=fix/pyextract-mise-exec ~/.local/bin/harness check run` → vert.
- [ ] **Step 6 : commit** `feat(critere-prevu): un critère peut être prévu par un plan avant d'être prouvé`.
