# Niveaux de check : `mise run check lite|normal|full`, le diff choisit

Date : 2026-12-09. Statut : proposé. Chantier 2 de `2026-12-01-outillage-impose-design.md`. ADR : `docs/adr/0010-une-tache-check-a-trois-niveaux-et-le-diff-choisit-par-les-sources.md`. Pilote : neon-drifters, PR #171 (sélection par prek) ; ce document en garde les niveaux et change le moteur.

## Intention

Une porte de livraison trop lente est contournée, et ne garantit alors plus rien. Le pilote a montré qu'on la rend utilisable en jouant « la plus petite suite qui valide le changement » : trois niveaux, du moins cher au plus sûr, et le diff choisit ce qui tourne.

Le pilote a fait choisir prek, y compris pour les suites lourdes, et l'a payé :
- des hooks `stages: [manual]` que l'audit ne voit pas, donc neuf `[exceptions]` ;
- un binaire qui lit la sortie texte d'un dry-run pour savoir s'il faut une base de données ;
- un trou accepté : prek ne passe aucun fichier supprimé à un filtre ;
- quatorze tâches qui s'appellent entre elles (`check:tree`, `check:up`, `check:prek`, `check:pass`, `check:plan`, les variantes `*:gate`), dont plusieurs font deux lignes.

`mise run --affected` fait la même sélection sur les `sources` des tâches, voit les suppressions et répond en JSON. On veut que le harnais impose ces niveaux dans chaque dépôt, par un gabarit que l'audit vérifie, comme il impose déjà mise et prek.

## Objectifs

- Une seule tâche d'entrée, `check`, dont l'argument est le niveau : `lite`, `normal`, `full`.
- `check normal` ne joue que les tâches que le diff depuis `CHECK_BASE` touche ; `check full` les joue toutes, quel que soit le diff et quel que soit ce qui a déjà passé.
- Les suites sont les tâches `lint:*` et `test:*` que le dépôt a déjà : aucune tâche enveloppe, aucun préfixe réservé.
- Une tâche qui a besoin d'une pile ou d'une base le déclare par une dépendance mise ; `check` ne calcule pas ce qu'il faut démarrer.
- L'audit vérifie les niveaux en interrogeant mise.
- `check lite` et `check normal` ne font jamais d'appel payant.

## Non-objectifs

- Remplacer prek au commit : `lite` juge des fichiers, prek leur passe la liste et ne juge que l'index.
- Écrire les suites d'un projet à sa place : le gabarit pose `check`, le dépôt possède ses tâches et leurs `sources`.
- Décider quelles suites d'un projet coûtent de l'argent : le projet les rend facultatives par une option, le gabarit n'en connaît aucune.
- La release, les gabarits de CI.

## Anti-objectifs

- Un vert parce qu'une suite a été sautée sans le dire : faute de `sources`, par un cache, ou parce que la base du diff ne se résout pas.
- Deux listes de suites à tenir alignées, une par niveau.
- Un niveau dont le contenu dépend de l'environnement de l'appelant (une variable qui rend la pile payante).
- Des tâches qui n'existent que pour en appeler d'autres.

## Ce que les essais ont établi (mise 2026.11.10)

Faits vérifiés dans des dépôts jetables, à ne pas redécouvrir :

- `mise run --affected --affected-base REV --affected-head HEAD a ::: b` lance, parmi les tâches nommées, celles dont une `source` a changé entre `REV` et HEAD. Un fichier supprimé compte. Les exclusions (`!**/*_test.go`) fonctionnent. Le fichier de la tâche lui-même compte ; `mise.toml` sélectionne toutes les tâches qu'il définit.
- Sans `--affected-head`, mise prend pour tête le commit que la CI annonce (`GITHUB_SHA`, le commit de fusion), que le dépôt n'a pas forcément : `git rev-parse` échoue. Le gabarit passe `--affected-head HEAD`, la tête que juge aussi le `git diff` et prek.
- Une tâche sans `sources` est sélectionnée dès que le diff n'est pas vide. Un diff vide ne sélectionne rien.
- Un fichier que la tâche lit sans le déclarer (une bibliothèque shell sourcée) ne la sélectionne pas.
- `--affected-json` imprime les tâches et la raison de chacune sans rien lancer. `--affected-explain` les donne en clair mais lance aussi les tâches : `--plan` utilise le JSON.
- mise saute une tâche dont les `sources` n'ont pas changé depuis son dernier succès (« sources up-to-date, skipping »), avec ou sans `--affected`. `--force` la rejoue.
- `--jobs 1` joue en série et s'arrête au premier échec ; l'ordre n'est pas celui de la liste : mise joue d'abord les tâches sans `depends`, puis celles qui en ont (vérifié le 2026-12-10, voir `2026-12-10-resume-de-check-design.md`) ; `--continue-on-error` joue tout et rend un code d'échec.
- `--affected` sur une tâche qui en compose d'autres sélectionne la tâche entière, pas ses enfants : il faut nommer les tâches.
- Une dépendance (`depends`) d'une tâche sélectionnée tourne, et seulement dans ce cas.
- mise n'a pas d'option pour écarter une tâche.
- Une variable exportée par l'appelant ne l'emporte pas sur le même nom écrit en dur dans `[env]` de `mise.toml` ; elle l'emporte quand `[env]` la lit par `get_env(name=…, default=…)`.
- Sous un `monorepo_root`, `--affected` sur des tâches nommées depuis un service ne sélectionne rien (`"projects": [], "tasks": []`).

Non vérifié : qu'un `depends_post` tourne toujours après l'échec d'une tâche (le pilote a vu le contraire et a gardé un piège d'arrêt).

## Conception

### Une tâche, trois niveaux

`mise-tasks/check` prend le niveau en argument (doublé de `CHECK_LEVEL`) et l'option `--plan`.

| Commande | Ce qu'elle fait |
|---|---|
| `mise run check lite` | `prek run` sur l'index. C'est `normal` qui lance prek depuis `CHECK_BASE` : `[env]` donne toujours une valeur à la base, `lite` ne peut pas savoir si l'appelant en a voulu une |
| `mise run check normal` | refuse un arbre non commité et une base qui ne se résout pas ; `prek run --from-ref $CHECK_BASE` ; puis les tâches de `CHECK_TASKS` que le diff touche, une à la fois (celles sans `depends` d'abord, puis celles qui en ont, sans que l'ordre de la liste soit tenu), arrêt au premier échec ; arrête ce qui a été démarré |
| `mise run check full` | `mise run lint` (prek sur tous les fichiers), qui arrête la passe s'il échoue ; puis toutes les tâches de `CHECK_TASKS`, sans s'arrêter à la première suite qui échoue ; arrête ce qui a été démarré |
| `mise run check <niveau> --plan` | dit ce qui tournerait et pourquoi, sans rien lancer |

`CHECK_BASE` vaut `origin/main` par défaut ; il remplace `MUTATION_BASE`, que les tâches de mutation des gabarits lisaient. `--force` est mis aux deux niveaux : une passe rejoue ce que le diff sélectionne, sans cache. `check` dépend de `setup` (`#MISE depends=["setup"]`, ligne de son fichier de tâche) : l'audit exige que `check` atteigne `setup` (ligne `setup` de l'audit), donc chaque niveau, `--plan` compris, installe d'abord l'environnement ; `setup` est idempotent. `mise run check` sans argument est `normal`. La CI appelle `mise run check full` : sur un push de la branche par défaut, `CHECK_BASE` vaut HEAD, `normal` n'a aucun diff à juger, le dit et sort 0 sans jouer de suite. Un dépôt qui adopte les niveaux remplace `mise run check` par `mise run check full` dans sa CI.

Les étapes d'une passe (refuser l'arbre sale, lancer prek, lancer les tâches, arrêter) sont des fonctions de ce fichier, pas des tâches.

### La liste des suites

`CHECK_TASKS`, dans `[env]` du `mise.toml` du dépôt, nomme les tâches que les niveaux jouent (l'ordre de la liste n'est pas celui du jeu : mise joue les tâches sans `depends` avant celles qui en ont) : `"vuln test:go test:api test:e2e test:mutation"`. Écrite une fois, lue par les deux niveaux et par l'audit.

Chaque nom est une tâche qui lance une commande, pas une tâche qui en compose d'autres (`test:go`, pas `test`) : `--affected` ne filtre pas les enfants d'une tâche composée. Chaque tâche de la liste déclare des `sources` non vides. Une tâche qui doit tourner à chaque passe déclare `sources = ["**"]` : c'est écrit, pas un oubli.

### Ce qui diffère d'un niveau à l'autre

Ce qui diffère est un comportement de la tâche, pas une autre tâche. `check` exporte `CHECK_LEVEL` ; une tâche qui en dépend le lit : les tests d'IHM jouent les parcours sur un navigateur en `normal`, toute la suite sur tous les navigateurs en `full`. Une tâche qui ne fait rien à un niveau le dit sur sa sortie et rend 0.

Une suite payante propre à un projet est une tâche de la liste que sa variable d'environnement écarte ; la CI la pose (le `SKIP=claude` du pilote).

### Ce qu'une suite demande

Une tâche déclare ce qu'elle demande par `depends` : `test:api` dépend de la tâche qui démarre la pile, `test:go` de celle qui démarre les dépendances. Ces tâches de démarrage sont idempotentes. mise ne les lance que si la suite est sélectionnée : `check` ne calcule rien, et `mise run test:api` seul démarre ce qu'il lui faut. Les variantes `*:gate`, qui n'existaient que pour exiger la pile, disparaissent.

Deux variables facultatives de `[env]`, à côté de `CHECK_TASKS`, disent le reste :

- `CHECK_DOWN` nomme la tâche qui arrête ce que les démarrages ont lancé. `check` la joue à la fin de `normal` et de `full`, que la passe ait réussi ou non.
- `CHECK_ENV` liste des affectations `NOM=valeur` que `check` exporte avant de lancer quoi que ce soit, et qui l'emportent sur l'environnement de l'appelant. C'est là qu'un projet fixe sa pile factice (`GAME_MASTER=scripted IMAGE_GENERATOR=fake`). Elles l'emportent sur l'appelant pour les noms que `[env]` laisse libres ou lit par `get_env` ; un nom que `[env]` écrit en dur est le choix du dépôt et gagne.

### Ce que l'audit vérifie

Nouvelles lignes de `harness local tooling`, lues par la commande `mise` comme les autres :

- `check` : la tâche `check` accepte les trois niveaux.
- `check tasks` : `CHECK_TASKS` est défini et non vide ; chaque nom est une tâche qui existe et qui déclare des `sources` non vides.
- `needs` : la tâche d'un besoin requis de `[tests.*]` figure dans `CHECK_TASKS`, ou est lancée par un hook prek de l'étape pre-commit (étape par défaut comprise) : ce sont les hooks que `lint` et `check lite` jouent, alors qu'un hook pre-push n'est joué ni par `check full` ni par la CI. Cela remplace « atteinte par `check` ou un hook », qui suivait les `run` et `depends`.

Conséquences : plus de hooks `manual` dans les dépôts, donc plus les exceptions qu'ils imposaient. Un dépôt d'avant ce chantier échoue à l'audit jusqu'à son commit `chore(tooling)`, comme pour toute règle ajoutée.

## Migration

1. Ce dépôt : gabarits (`claude/skills/repo-tooling/templates/`), règles de l'audit, ADR, et son propre `check`, puisqu'il doit passer son audit.
2. neon-drifters, après la fusion de la PR #171 : les suites reçoivent les `sources` des filtres prek actuels ; les neuf tâches `check*`, les variantes `*:gate`, `cmd/gate needs` et ses captures, les hooks `manual` et les neuf exceptions partent ; les tests CHK qui épinglent la sélection sur la sortie de prek sont réécrits sur `--plan`.

## Risques

- **`sources` incomplètes** : une suite ne tourne pas alors qu'un fichier qu'elle lit a changé. Même faiblesse que les filtres prek ; `check full` en CI reste le filet.
- **Dépendance à une option récente de mise** : `--affected` impose une version minimale, à épingler dans le gabarit.
- **La mutation ne suit pas les fichiers de test** : ses `sources` les excluent, parce qu'elle mute les lignes de production changées et qu'un diff de tests seuls ne donne aucun mutant. Un test affaibli sans toucher au code n'est donc vu que par `check full` avec `MUTATION_FULL`.
- **Arrêt après un échec** : à vérifier sur une vraie pile avant de retirer le piège du pilote.
- **Deux cibles pour une même suite** : dans le pilote, `test:api` vise la pile docker et `test:api:gate` la pile locale. Avec une tâche, la cible devient une variable.

## Hors périmètre

Les monorepos, jusqu'à un chantier propre : pour `layout = "monorepo"` (racine et services), l'audit n'a ni la ligne `check` ni la ligne `check tasks`, ne lit pas `CHECK_TASKS`, et un besoin est couvert quand la tâche `check` du dossier (par `depends`, `run`) ou un hook de l'étape pre-commit atteint sa tâche, comme avant ce chantier. Le gabarit `monorepo.toml` garde son `check` d'agrégat.

## Questions ouvertes

1. Monorepo : le `check` de ce document ne vaut que pour un dépôt simple. Dans un service de monorepo il ne sélectionnerait rien et passerait sans jouer de suite : les services gardent leur `check` d'avant (`lint`, `test`, `mutation`) jusqu'à un chantier propre, qui partira de la sélection par projet que mise fait sous `monorepo_root`.
2. `--force` en `normal` : mis au départ ; le retirer quand les `sources` auront fait leurs preuves.

## Critères d'acceptation

### NIV-001 — `check normal` ne joue que les suites que le diff touche
- **Étant donné** un dépôt jetable construit depuis les gabarits, avec deux suites dans `CHECK_TASKS` dont les `sources` ne se recouvrent pas, et un commit qui ne change qu'un fichier de la première
- **Quand** on lance `mise run check normal` avec `CHECK_BASE` sur le commit d'avant
- **Alors**
  - la première suite tourne
  - la seconde ne tourne pas
  - un commit qui ne change qu'un fichier hors de toute `source` ne fait tourner aucune des deux
- **Frontière** : `mise run check` dans un dépôt git jetable

### NIV-002 — Une suppression seule sélectionne la suite
- **Étant donné** le même dépôt, et un commit qui ne fait que supprimer un fichier des `sources` d'une suite
- **Quand** on lance `mise run check normal`
- **Alors** cette suite tourne
- **Frontière** : `mise run check` dans un dépôt git jetable
- **Cas réel** : neon-drifters PR #171, « deletions-only » accepté comme trou de la sélection par prek

### NIV-003 — `check full` joue tout, même ce qui vient de passer
- **Étant donné** le même dépôt, sans aucun commit depuis `CHECK_BASE`, juste après un `check full` réussi
- **Quand** on relance `mise run check full`
- **Alors**
  - chaque suite de `CHECK_TASKS` tourne de nouveau
  - une suite qui échoue n'empêche pas les suivantes de tourner
  - la commande sort en échec dès qu'une suite a échoué
- **Frontière** : `mise run check` dans un dépôt git jetable

### NIV-004 — `check normal` refuse de juger ce qu'il ne peut pas voir
- **Étant donné** le même dépôt
- **Quand** on lance `mise run check normal`
- **Alors**
  - avec un fichier suivi modifié et non commité, la commande sort en échec sans lancer de suite
  - avec un `CHECK_BASE` qui ne se résout pas, la commande sort en échec sans lancer de suite
- **Frontière** : `mise run check` dans un dépôt git jetable
- **Cas réel** : neon-drifters CHK-007 et CHK-017

### NIV-005 — `--plan` annonce ce que la passe jouerait, sans rien lancer
- **Étant donné** le dépôt de NIV-001 et son commit
- **Quand** on lance `mise run check normal --plan`, puis `mise run check normal`
- **Alors**
  - le plan nomme exactement les suites que la passe lance ensuite
  - le plan ne lance aucune suite ni aucun démarrage
- **Frontière** : `mise run check` dans un dépôt git jetable

### NIV-006 — Ce qu'une suite demande ne démarre que si elle est choisie, et s'arrête toujours
- **Étant donné** le dépôt de NIV-001, dont la seconde suite dépend d'une tâche de démarrage
- **Quand** on lance `mise run check normal`
- **Alors**
  - sur un commit qui ne touche que la première suite, le démarrage ne tourne pas
  - sur un commit qui touche la seconde, le démarrage tourne avant elle
  - ce qui a été démarré est arrêté à la fin, que la suite ait réussi ou échoué
- **Frontière** : `mise run check` dans un dépôt git jetable
- **Cas réel** : neon-drifters `c030829`, une passe en échec laissait la pile tourner

### NIV-007 — La pile d'une passe ne dépend pas de l'environnement de l'appelant
- **Étant donné** un dépôt dont le démarrage lit une variable qui choisit un service payant
- **Quand** on lance `mise run check normal` avec cette variable exportée sur la valeur payante
- **Alors** le démarrage reçoit la valeur factice
- **Frontière** : `mise run check` dans un dépôt git jetable
- **Cas réel** : neon-drifters CHK-022 (`IMAGE_GENERATOR=gemini` traversait `check:up`)

### NIV-008 — L'audit refuse un dépôt dont une suite échappe aux niveaux
- **Étant donné** un dépôt construit depuis les gabarits, qui passe l'audit
- **Quand** on lance `harness local tooling --repo .`
- **Alors**
  - l'audit échoue quand la tâche d'un besoin requis n'est ni dans `CHECK_TASKS` ni lancée par un hook de l'étape pre-commit
  - l'audit échoue quand une tâche de `CHECK_TASKS` ne déclare aucune `source`
  - l'audit échoue quand `CHECK_TASKS` nomme une tâche qui n'existe pas
- **Frontière** : `harness local tooling` sur un dépôt git jetable

### NIV-009 — Un dépôt construit depuis les gabarits passe l'audit sans exception
- **Étant donné** un dépôt jetable construit depuis les gabarits de `repo-tooling`, sans tâche écrite à la main
- **Quand** on lance `harness local tooling --repo .`
- **Alors**
  - l'audit sort en succès
  - aucune ligne n'est `ACCEPTED`
- **Frontière** : `harness local tooling` sur un dépôt git jetable
