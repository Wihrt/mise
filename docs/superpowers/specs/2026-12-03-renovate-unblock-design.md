# Débloquer les PR Renovate

## Intention

Quatre PR Renovate sont rouges le 2026-12-03, chacune pour une cause distincte, prouvée par reproduction (diagnostic : doc « Harnais : pistes d'amélioration », section Chantier 2).

- #129 (`jdx/mise-action` v5.5.0) : `end-of-file-fixer` → `failed to open file claude/hooks/tests/fake-forge/glab: Text file busy (os error 26)`. `check` lance `lint`, `test` et `mutation` en parallèle (`.config/mise.toml`, `[tasks.check]`) ; les fixers de prek ouvrent en écriture les scripts que `test:hooks` exécute. Pendant l'`execve` d'un script, Linux refuse l'ouverture en écriture et l'inverse. Repro jetable : 3000 exécutions d'un script contre 20000 ouvertures en lecture-écriture → 401 ouvertures refusées, 16 exécutions refusées.
- #130 (`mvdan.cc/sh/v3` v3.15.0) : `lint:go` → `go mod tidy -diff` non vide. Renovate n'exécute pas `go mod tidy` (`renovate.json` sans `postUpdateOptions`).
- #134 (`go.yaml.in/yaml` v3 → v4) : tidy retire `yaml/v4`, qu'aucun fichier Go n'importe (mise à jour majeure sans réécriture des imports).
- #141 (shellcheck 0.12.0) : nouvelles alertes SC2337 (`tasks/bootstrap:97`) et SC2336 (`.github/workflows/ci.yml:27`).

## Objectifs

- `mise run check` ne lance aucun test tant que le lint n'est pas fini.
- Renovate exécute `go mod tidy` et réécrit les imports Go lors d'une mise à jour de module.
- Le dépôt passe à shellcheck 0.12.0 et ses scripts n'ont aucune alerte de cette version.

## Non-objectifs

- Migrer le code vers `yaml/v4` si l'API a changé : migration à part, après que Renovate a refait #134.
- `bats-gather-tests` en parallèle (`test:hooks` contre `test:dotfiles`) : vu en local seulement, absent des échecs CI, non diagnostiqué.
- `HAR-001` en local (connu, voir `2026-12-03-worktree-location-design.md`).

## Approches

1. **Retenue** : `lint` avant les tests dans `check`, puis `test` et `mutation` en parallèle. Supprime la course pour tout fichier présent ou futur. Coût : la durée du lint (~45 s) s'ajoute au CI.
2. Exclure `claude/hooks/tests/` des fixers de prek : ces fichiers ne seraient plus lintés, et la course revient au premier script exécuté par un test ailleurs.
3. Job CI séparé pour le lint : la course reste en local.

## Design

- PR 1 : `check` enchaîne `lint` puis `test` et `mutation` (forme mise laissée au constructeur : `depends`, `wait_for`, `run` de tâches). `mutation:go` n'exécute que du Go et ne touche aucun fichier que le lint réécrit ; il reste parallèle à `test`.
- PR 2 : `renovate.json` reçoit `"postUpdateOptions": ["gomodTidy", "gomodUpdateImportPaths"]`. Configuration seule, sans critère : seul `renovate-config-validator` la juge. Preuve après fusion : Renovate refait #130 et #134.
- PR 3 : `.config/mise.toml` passe `shellcheck` à `0.12.0` ; `tasks/bootstrap:97` lit la liste des groupes sans pipe vers `grep -q` (`<<<`) ; `ci.yml:27` `cp -r` → `cp -R`. Aucun changement de comportement, sans critère : `mise run check` vert. Renovate ferme alors #141.

## Décisions

- Pas d'ADR : ordre de tâches, configuration Renovate et version d'outil, aucune décision d'architecture.

## Critères d'acceptation

### RNV-001 — `check` ne lance aucun test avant la fin du lint
- **Étant donné** le dépôt, sa tâche `check` et ses tâches `lint` et `test:*`
- **Quand** `mise run check` est lancé
- **Alors**
  - aucune tâche `test:*` ne démarre avant que la tâche `lint` soit terminée
  - `test:*` et `mutation:*` sont lancées quand `lint` réussit
- **Frontière** : `mise run check`
- Cas réel : PR #129, job `tooling`, run 46891123357 : `end-of-file-fixer` → `failed to open file claude/hooks/tests/fake-forge/glab: Text file busy (os error 26)` pendant que `test:hooks` exécutait FGL-001..007
