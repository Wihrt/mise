# `--test-selection` en mutation complète Go — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** l'exécution complète de `mutation:go` (`MUTATION_FULL=1`) passe `--test-selection` à `gremlins unleash`, l'exécution sur diff ne change pas.

**Architecture:** un drapeau ajouté à l'appel complet de `gremlins unleash`, dans le gabarit Go et dans la tâche de ce dépôt. Le critère GRM-007 remplace GRM-004 et réutilise son fichier de test.

**Tech Stack:** bash (tâches mise), gremlins 0.8.0, Go (test d'acceptation dans `harness/acceptance/`).

**Spec:** `docs/superpowers/specs/2026-12-21-test-selection-en-complet-design.md`

## Global Constraints

- Appel complet : `gremlins unleash --cross-package --test-selection …`, le reste de la ligne inchangé.
- Appel sur diff : inchangé, ni `--cross-package` ni `--test-selection`.
- Aucune variable d'activation.
- `mutation:py` et `mutation:helm` ne changent pas.
- Le test d'acceptation se trouve dans `harness/acceptance/` ; écrit par `acceptance-writer`, jamais dans ce plan.
- La spec `docs/superpowers/specs/2026-12-08-gremlins-080-design.md` n'est pas modifiée.

## Review Focus

1. Les deux fichiers de tâche divergent (le drapeau dans le gabarit, pas dans `mise-tasks/mutation/go`) : GRM-007 ne voit que le gabarit. → Task 1, relecture des deux lignes côte à côte.
2. La mutation complète de ce dépôt (`.github/workflows/mutation-full.yml`, hebdomadaire et à la demande) change de durée ou de verdict avec le drapeau : aucun test ne le couvre, par décision (spec, Non-objectifs). → Task 1, la merge request le dit et nomme le workflow à lancer après fusion.
3. Le plan `docs/superpowers/plans/2026-12-18-mutation-fluide.md` (MFL-005) modifiera les mêmes lignes pour les mettre sous `harness lock` : conflit de fusion attendu, sans effet sur le comportement. → Task 1, la merge request le signale.

Aucun autre cas : la tâche n'a pas d'entrée nouvelle.

---

### Task 1: le drapeau en exécution complète

**Slug** `test-selection-complet`, préfixe `GRM`, branche `feat/test-selection-complet`, sur `main`. **Criteria:** GRM-007 (remplace GRM-004). **Frontière** : tâche `mutation:go` du modèle.

**Files:**
- Modify: `claude/skills/repo-tooling/templates/go/mise-tasks/mutation/go` (ligne 13, appel complet).
- Modify: `mise-tasks/mutation/go` (ligne 17, appel complet).
- Modify: `claude/skills/repo-tooling/SKILL.md` (ligne 91, « Go: the verdict is… »).
- Test: `harness/acceptance/mutation_selection_test.go` (réécrit par `acceptance-writer` pour `[GRM-007]`).
- Modify: `TESTS.md` (entrée GRM-004 retirée ; entrée GRM-007 : `- Implemented by:` à la place de `- Planned by:`, et `- Replaces: GRM-004`).

**Interfaces:**
- Consumes: rien.
- Produces: rien pour une autre tâche.

- [ ] **Step 1 :** `acceptance-writer` réécrit `harness/acceptance/mutation_selection_test.go` depuis GRM-007 ; commit `test(test-selection-complet): acceptance`.

- [ ] **Step 2 :** vérifier que le test échoue.

Run: `cd harness && go test ./acceptance/ -run 'GRM007' -count=1`
Expected: FAIL, l'appel complet ne contient pas `--test-selection`.

- [ ] **Step 3 :** dans les deux fichiers de tâche, l'appel complet devient `gremlins unleash --cross-package --test-selection --timeout-coefficient …` ; l'appel sur diff reste tel quel.

- [ ] **Step 4 :** dans `claude/skills/repo-tooling/SKILL.md`, la phrase « only the `MUTATION_FULL=1` call passes `--cross-package` (…) » dit que cet appel passe `--cross-package` et `--test-selection` (seuls les tests qui exécutent la ligne mutée tournent pour chaque mutant) ; la fin de la phrase sur l'exécution sur diff ne change pas.

- [ ] **Step 5 :** vérifier que le test passe.

Run: `cd harness && go test ./acceptance/ -run 'GRM007' -count=1`
Expected: PASS.

- [ ] **Step 6 :** dans `TESTS.md`, retirer l'entrée GRM-004 ; l'entrée GRM-007 porte `- Implemented by: \`harness/acceptance/mutation_selection_test.go\`` à la place de `- Planned by:`, puis `- Replaces: GRM-004`. Les deux changements vont ensemble : `harness criteria` refuse un critère à la fois inscrit et remplacé (`both an entry and replaced`), et refuse un test qui cite un critère absent du registre (`cited but not in TESTS.md`).

Run: `harness criteria --repo .`
Expected: code 0.

- [ ] **Step 7 :** `harness check run`, puis commit `feat(test-selection-complet): --test-selection en mutation complète Go`.
