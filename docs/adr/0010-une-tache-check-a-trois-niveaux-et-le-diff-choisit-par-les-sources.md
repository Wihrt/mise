# 10. Une tâche check à trois niveaux, et le diff choisit par les sources des tâches

Date : 2026-12-09

## Statut

Proposé

## Contexte

`check` jouait tout, à chaque fois. Sur un dépôt qui a des tests d'API, d'IHM et de mutation, la passe dure assez longtemps pour être contournée, et une porte contournée ne garantit rien.

Le pilote (neon-drifters, PR #171) a posé trois niveaux et fait choisir prek, par ses groupes et ses filtres de fichiers. Les niveaux tiennent ; le moteur a coûté : des hooks `stages: [manual]` que l'audit ne voit pas (neuf `[exceptions]`), un binaire qui lit la sortie texte d'un dry-run pour savoir quoi démarrer, les fichiers supprimés invisibles pour un filtre, et quatorze tâches qui n'existent que pour s'appeler.

`mise run --affected` choisit des tâches par leurs `sources`, voit les suppressions et répond en JSON (mise 2026.11.10, essais dans la spec).

Spec : `claude/docs/specs/2026-12-09-niveaux-de-check-design.md` (NIV-001 à NIV-009).

## Décision

Un dépôt a une tâche `check` dont l'argument est le niveau.

- `lite` : prek sur les fichiers changés. prek reste le moteur de ce niveau et du commit, parce qu'il juge des fichiers et ne lit que l'index.
- `normal` : les tâches de `CHECK_TASKS` dont une `source` a changé depuis `CHECK_BASE`, par `mise run --affected`.
- `full` : toutes les tâches de `CHECK_TASKS`, quel que soit le diff.

`CHECK_TASKS`, dans `[env]` de `mise.toml`, est la seule liste des suites. Ce sont les tâches `lint:*` et `test:*` du dépôt : pas de préfixe réservé, pas de tâche enveloppe. Chacune déclare ses `sources`, et par `depends` ce qu'elle demande pour tourner. Ce qui diffère d'un niveau à l'autre est un comportement de la tâche, qu'elle lit dans `CHECK_LEVEL`.

Le gabarit de `repo-tooling` pose `check` ; `harness local tooling` vérifie que la tâche existe, que `CHECK_TASKS` nomme des tâches qui existent et déclarent des `sources`, et que la tâche de chaque besoin requis y figure ou est lancée par un hook de l'étape pre-commit.

## Conséquences

- La règle « atteinte par `check` ou un hook », qui suivait les `run` et `depends`, est remplacée par la lecture de `CHECK_TASKS`.
- Deux langages de filtre coexistent : `files:` de prek pour `lite`, `sources` de mise pour les suites.
- Des `sources` incomplètes laissent passer un changement en `normal` ; `check full`, que la CI lance, est le filet.
- Les deux niveaux lancent mise avec `--force` : sans lui, mise saute une tâche dont les sources n'ont pas changé depuis son dernier succès, et `full` ne jouerait pas tout.
- mise ne sait pas écarter une tâche : une suite payante propre à un projet s'écarte par sa propre variable d'environnement.
- Le gabarit épingle une version de mise qui connaît `--affected`.
- Un dépôt d'avant cette décision échoue à l'audit jusqu'à son commit `chore(tooling)`.
