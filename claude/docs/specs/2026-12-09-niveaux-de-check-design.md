# Niveaux de check : `lite`, `normal`, `full`, choisis par le diff

Date : 2026-12-09. Statut : proposé. Chantier 2 de `2026-12-01-outillage-impose-design.md`. Pilote : neon-drifters, PR #171 (sélection par prek) ; ce document en garde les niveaux et change le moteur de sélection.

## Intention

Une porte de livraison trop lente est contournée, et ne garantit alors plus rien. Le pilote a montré qu'on la rend utilisable en jouant « la plus petite suite qui valide le changement » : trois niveaux, du moins cher au plus sûr, et le diff choisit ce qui tourne.

Le pilote a fait choisir prek, y compris pour les étapes lourdes. Cela a coûté : des hooks `stages: [manual]` que l'audit ne voit pas (neuf `[exceptions]`), un binaire qui lit la sortie texte d'un dry-run pour savoir s'il faut une base de données, et un trou accepté (prek ne passe aucun fichier supprimé à un filtre). `mise run --affected` fait la même sélection sur les `sources` des tâches, voit les suppressions, et répond en JSON.

On veut que le harnais impose ces niveaux dans chaque dépôt, par un gabarit que l'audit vérifie, comme il impose déjà mise et prek.

## Objectifs

- Trois niveaux dans chaque dépôt, aux mêmes noms : `check:lite`, `check:normal`, `check:full`.
- `check:normal` ne joue que les étapes que le diff depuis `CHECK_BASE` touche ; `check:full` les joue toutes, quel que soit le diff et quel que soit ce qui a déjà passé.
- Une étape lourde est une tâche mise d'un espace de noms réservé, qui déclare ses `sources`.
- L'audit vérifie les niveaux en interrogeant mise, sans lire la sélection dans la configuration de prek.
- `check:lite` et `check:normal` ne font jamais d'appel payant.

## Non-objectifs

- Remplacer prek au commit : `lite` juge des fichiers (formatage, lint, secrets, tests des paquets touchés), prek leur passe la liste et ne juge que l'index.
- Écrire les étapes d'un projet à sa place : le gabarit pose les niveaux, le dépôt possède ses étapes et leurs `sources`.
- Décider quelles étapes d'un projet coûtent de l'argent : le projet les rend facultatives par une option, le gabarit n'en connaît aucune.
- La release, les gabarits de CI.

## Anti-objectifs

- Un vert parce qu'une étape a été sautée sans le dire : sans `sources`, par un cache, ou parce que la base du diff ne se résout pas.
- Deux listes d'étapes à tenir alignées, une par niveau : il n'y en a qu'une.
- Un niveau dont le contenu dépend de l'environnement de l'appelant (une variable qui rend la pile payante).

## Ce que les essais ont établi (mise 2026.11.10)

Faits vérifiés dans des dépôts jetables, à ne pas redécouvrir :

- `mise run --affected --affected-base REV <motif>` lance les tâches du motif dont une `source` a changé entre `REV` et HEAD. Un fichier supprimé compte. Les exclusions (`!**/*_test.go`) fonctionnent. Le fichier de la tâche lui-même compte comme source ; `mise.toml` sélectionne toutes les tâches qu'il définit.
- Une tâche sans `sources` est sélectionnée dès que le diff n'est pas vide. Un diff vide ne sélectionne rien.
- Un fichier que la tâche lit sans le déclarer (une bibliothèque shell sourcée) ne la sélectionne pas.
- `--affected-json` imprime les tâches et la raison de chacune sans rien lancer ; `--affected-explain` la donne en clair.
- mise saute une tâche dont les `sources` n'ont pas changé depuis son dernier succès (« sources up-to-date, skipping »), avec ou sans `--affected`. `--force` la rejoue.
- `--jobs 1` joue en série et s'arrête au premier échec ; `--continue-on-error` joue tout et rend un code d'échec.
- `*` ne traverse pas un `:` (`gate:*` ne prend pas `gate:full:e2e`), `**` oui. Plusieurs motifs se donnent séparés par `:::`.
- `--affected` sur une tâche qui en compose d'autres sélectionne la tâche entière, pas ses enfants : il faut un motif.
- Une dépendance (`depends`) d'une tâche sélectionnée tourne même si le diff ne la touche pas.
- mise n'a pas d'option pour écarter une tâche d'un motif.

Non vérifié : qu'un `depends_post` tourne toujours après l'échec d'une étape (le pilote a vu le contraire dans une autre forme de tâche et a gardé un piège d'arrêt).

## Conception

### Les étapes : une seule liste

Une étape lourde est une tâche `gate:<étape>`. Il n'y a qu'une liste, commune aux deux niveaux : ce qui diffère d'un niveau à l'autre est un comportement de la tâche, pas une autre tâche.

- Le niveau exporte `CHECK_LEVEL` (`normal` ou `full`). Une étape qui en dépend le lit : les tests d'IHM jouent les parcours sur un navigateur en `normal`, toute la suite sur tous les navigateurs en `full` ; le scan des secrets lit les commits du diff en `normal`, l'historique en `full`.
- Une étape peut aussi prendre une option, doublée d'une variable d'environnement (l'audit exige déjà `env=` sur chaque argument) : c'est par là qu'un projet rend une étape payante facultative, et que sa CI l'écarte.
- Une étape qui ne fait rien à un niveau le dit sur sa sortie et rend 0 : jamais un saut muet.

Chaque tâche `gate:*` déclare des `sources` non vides. Une étape qui doit tourner à chaque passe déclare `sources = ["**"]` : c'est écrit, pas un oubli. L'ordre vient de `depends` quand une étape en exige une autre, sinon de l'ordre des noms.

### Les niveaux, posés par le gabarit

| Tâche | Contenu |
|---|---|
| `check:lite` | `prek run`, sur l'index ou depuis `CHECK_BASE` |
| `check:normal` | refuse un arbre non commité et une base qui ne se résout pas ; démarre ce que les étapes sélectionnées demandent ; `CHECK_LEVEL=normal mise run --jobs 1 --force --affected --affected-base $CHECK_BASE 'gate:*'` ; arrête ce qu'il a démarré |
| `check:full` | `CHECK_LEVEL=full mise run --jobs 1 --force --continue-on-error 'gate:*'`, entre le même démarrage et le même arrêt |
| `check:plan -- <niveau>` | `--affected-explain` du niveau, sans rien lancer |
| `check` | `check:normal` (l'audit et la CI des dépôts existants l'appellent) |

`CHECK_BASE` vaut `origin/main` par défaut. `--force` est mis aux deux niveaux : une passe rejoue ce que le diff sélectionne, sans cache. Le retirer de `normal` est une décision ultérieure, quand les `sources` auront fait leurs preuves.

### Ce qu'une étape demande

Aujourd'hui un binaire du pilote lit le plan de prek pour répondre `nothing`, `dependencies` ou `stack`. Ici le dépôt déclare, pour chaque étape qui en a besoin, ce qu'elle demande ; le niveau lit `--affected-json` et démarre le plus fort des besoins sélectionnés. Où cette déclaration vit (une clé de `stack.toml` à côté de `[tests.*]`, ou une convention de nom) est la première question du plan : elle dépend de ce que mise expose d'une tâche en JSON.

La pile d'une passe est toujours factice : le niveau fixe lui-même les variables qui choisissent un service payant, quoi qu'exporte l'appelant.

### Ce que l'audit vérifie

Nouvelles lignes de `harness local tooling`, lues par `mise tasks ls --json` comme les autres :

- `levels` : `check:lite`, `check:normal`, `check:full`, `check:plan` existent.
- `steps` : il existe au moins une tâche `gate:*` ; chaque tâche `gate:*` déclare des `sources` non vides.
- `needs` : la tâche d'un besoin requis de `[tests.*]` est une tâche `gate:*`, ou une tâche qu'un hook prek actif lance. La règle actuelle, « atteinte par `check` ou un hook », est remplacée : elle suivait les `run` et `depends`, que les niveaux n'utilisent plus.

Conséquences : les hooks `manual` disparaissent des dépôts, donc les exceptions qu'ils imposaient aussi. Un dépôt d'avant ce chantier échoue à l'audit jusqu'à son commit `chore(tooling)`, comme pour toute règle ajoutée.

### La CI et le payant

La CI lance `mise run check:full`. Une étape payante propre à un projet (le vrai game master de neon-drifters) est une étape comme les autres, que sa variable d'environnement écarte : la CI la pose, comme le `SKIP=claude` du pilote, et le projet lui garde son propre job. Le gabarit ne connaît aucune étape payante.

## Migration

1. Ce dépôt : gabarits (`claude/skills/repo-tooling/templates/`), règles de l'audit, ADR, et ses propres niveaux, puisqu'il doit passer son audit.
2. neon-drifters, après la fusion de la PR #171 : les hooks lourds deviennent des tâches `gate:*` avec les `sources` des filtres actuels ; `cmd/gate needs`, ses captures de test, les hooks `manual` et les neuf exceptions partent ; les tests CHK qui épinglent la sélection sur la sortie de prek sont réécrits sur `--affected-json`.

## Risques

- **`sources` incomplètes** : une étape ne tourne pas alors qu'un fichier qu'elle lit a changé. Même faiblesse que les filtres prek ; `check:full` en CI reste le filet, et un test du dépôt épingle la sélection sur des diffs types.
- **Dépendance à une option récente de mise** : `--affected` impose une version minimale de mise, à épingler dans le gabarit.
- **Arrêt de la pile après un échec** : à vérifier sur une vraie pile avant de retirer le piège du pilote.

## Questions ouvertes

1. Où une étape déclare ce qu'elle demande (rien, les dépendances, la pile).
2. Le préfixe : `gate:` est proposé ; le dépôt a déjà `test:*` et `mutation:*`, qu'on ne peut pas réutiliser tels quels (ils contiennent des tâches qui ne sont pas des étapes de la porte).
3. Monorepo : les niveaux à la racine, et `--affected` qui choisit les services touchés (mise le prévoit sous `monorepo_root`, non essayé).
