# Règles hors de Claude : la preuve dit son niveau, l'audit et le pre-push vivent dans le dépôt

Date : 2026-12-10. Statut : proposé. ADR : `docs/adr/0012-les-regles-de-livraison-vivent-dans-le-depot-les-hooks-claude-gardent-l-appel-d-outil.md`. Suite de `2026-12-09-niveaux-de-check-design.md` et de `docs/superpowers/specs/2026-12-08-preuve-de-check-design.md`.

## Intention

Le harnais impose un outillage et demande des preuves. Une revue du 2026-12-10 a montré trois endroits où la règle ne tient que si l'agent tourne sur le poste, avec `~/.claude/settings.json` :

- La preuve de `check` ne dit pas ce qu'elle prouve. `harness check run` passe ses arguments à `mise run check` (`harness/internal/app/check/check.go:103`), mais `Proof` ne garde ni le niveau ni les suites jouées (`harness/internal/domain/proof/proof.go:11-20`). Une preuve faite par `check run -- lite` ou `-- normal --plan` a `exit_code` 0 et passe `check verify`.
- L'audit d'outillage n'est lancé que par un hook Claude (`tooling-guard`, `tooling-status`) ou par la consigne d'un skill (`repo-tooling/SKILL.md:48`, `stacked-tdd-mr/SKILL.md:40`). Aucune tâche mise, aucun hook prek, aucun job de CI ne l'appelle. Un agent sans ces hooks ne le rencontre jamais.
- Le hook prek `pre-push` lance `mise run test` en `always_run` (`.pre-commit-config.yaml`, hook `test`, et le gabarit) : toutes les suites, à chaque push, quel que soit le diff, juste après un `check normal` qui a déjà sa preuve.

S'y ajoute la règle de CI de l'audit : `RunsCheck` accepte toute ligne `mise run check …` (`harness/internal/domain/tooling/ci.go:20-31`), donc une CI qui ne lance que `check lite`.

Cas réel : la session cloud du 2026-12-10 qui a fait cette revue tournait sur `Wihrt/mise` sans `mise`, sans `prek`, sans `harness` et sans aucun hook du harnais (`which mise harness prek` vide, pas de `~/.claude/settings.json`).

Répartition voulue des niveaux (décision d'Arnaud, 2026-12-10) : `lite` au commit, `normal` avant le push, `full` en CI sur chaque merge request.

## Objectifs

- La preuve porte le niveau de la passe et les suites jouées ; `check verify` peut exiger un niveau minimal.
- Le hook `pre-push` relit la preuve et ne joue `check normal` que si elle ne vaut pas.
- L'audit d'outillage est une tâche du dépôt, jouée par `check normal`, `check full` et la CI.
- La règle « seuls `chore(tooling)` et `docs` passent tant que l'audit échoue » est tenue par un hook prek de l'étape `commit-msg`.
- L'audit exige ce qui précède, et une étape de CI qui lance `check full`.

## Non-objectifs

- Changer les règles de la forge (checks requis, protection de branche) : elles appartiennent au dépôt, pas au harnais.
- Retirer les hooks Claude `tooling-guard` et `tooling-status` : ils restent le seul garde d'un dépôt qui n'a encore ni prek ni `stack.toml`.
- Durcir les gardes contre un contournement volontaire (plomberie git, écriture de la preuve par un autre moyen) : ce sont des gardes contre l'erreur, la CI rattrape le reste.
- La mutation et le câblage d'une sandbox : chantiers suivants, voir « Hors périmètre ».

## Anti-objectifs

- Une preuve `lite`, ou faite avec `--plan`, acceptée là où `normal` est demandé.
- Un push qui rejoue des suites alors qu'une preuve vaut pour HEAD.
- Un dépôt outillé où un commit de fonctionnalité passe alors que l'audit échoue, parce que l'agent n'a pas les hooks Claude.
- Un hook de commit qui interdit le commit `chore(tooling)` censé réparer l'audit.

## Ce que les essais ont établi

- Un `~/.claude/settings.json` écrit dans le conteneur par le script de setup d'un environnement cloud est lu par la session : son hook `SessionStart` et son hook `PreToolUse` ont tourné, et le `~/.claude/CLAUDE.md` écrit de la même façon est dans le contexte (environnement `sonde-settings-claude`, session `session_01Maxv1p4NmhEUCfRoMxWoQM`, 2026-12-10). Le harnais peut donc être posé dans une sandbox par son environnement ; ce n'est pas l'objet de ce document, mais cela confirme le partage des rôles de l'ADR 0012.
- `harness local tooling --repo .` sans `mise` sur le `PATH` imprime `ERROR: mise not found in PATH` puis `FAIL` (essai du 2026-12-10 dans la même session).

Non vérifié :
- qu'un `prek run --from-ref` lancé par `check normal` fonctionne quand `check normal` est lui-même lancé par un hook prek `pre-push` ;
- ce que la tâche `check` voit de l'environnement qu'un hook git exporte (`GIT_DIR`), au-delà de ce que `test:go` et `mutation:go` neutralisent déjà.

Le premier lot du plan commence par ces deux essais.

## Conception

### La preuve dit ce qu'elle prouve

`harness check run` ajoute à `.tdd/check-proof.json` :

| Champ | Valeur |
|---|---|
| `level` | `lite`, `normal` ou `full` : le niveau donné à `mise run check`, `normal` quand aucun n'est donné |
| `plan` | vrai quand la passe a été lancée avec `--plan` |
| `suites` | les tâches que mise a planifiées, chacune avec son nom et son statut, lues dans le rapport `--report-file` de la passe ; vide quand la passe n'en a joué aucune |

Le format du rapport de mise est déjà lu par `internal/domain/checkreport`. La tâche `check` du gabarit en garde une copie dans le dossier de rapports de la passe ; `check run` supprime la copie d'une passe précédente avant de lancer la tâche.

`harness check verify` reçoit `--min-level <niveau>`. Avec cette option il ajoute trois raisons de refus :

- `LEVEL <niveau de la preuve>, want <niveau demandé>` quand le niveau de la preuve est inférieur (`lite` < `normal` < `full`) ;
- `LEVEL unknown, want <niveau demandé>` pour une preuve sans champ `level`, écrite par un `harness` d'avant ce chantier ;
- `PLAN ONLY` quand `plan` est vrai.

Sans `--min-level`, `verify` juge comme aujourd'hui. `harness gate coverage --reuse-check` exige `normal`.

Les suites ne font pas l'objet d'un refus : un diff qui ne touche aucune `source` donne légitimement une passe `normal` sans suite. Elles sont écrites pour que la revue et le rapport de statut lisent ce qui a tourné sans relancer.

Règles écrites qui suivent : `stacked-tdd-mr` passe `--min-level normal` à chaque `check verify`, et `--min-level full` pour une merge request `chore(tooling)`.

### Le pre-push relit la preuve

Le hook `test` de l'étape `pre-push` est remplacé, dans ce dépôt et dans le gabarit, par un hook qui lance une tâche `hook:pre-push` :

1. `harness check verify --min-level normal` ;
2. s'il passe, le push continue sans rien jouer ;
3. sinon `harness check run` (niveau `normal`), dont le code de sortie est celui du hook.

La tâche ne fait qu'enchaîner : elle reste en bash. Elle appelle `${CHECK_HARNESS:-harness}`, comme `check`. La base de la passe est `CHECK_BASE` ; une preuve faite sur la branche N-1 d'une pile vaut pour le push, c'est la CI qui juge contre la vraie cible.

`check run` refuse un arbre sale : un push avec des modifications non commitées et sans preuve valide est refusé, avec son message `DIRTY`.

### L'audit est une tâche du dépôt

Deux pièces, parce qu'un hook de l'étape `pre-commit` qui échoue interdirait aussi le commit `chore(tooling)` qui répare :

- **Au commit**, un hook prek de l'étape `commit-msg` lance `hook:tooling`, qui appelle `harness local tooling --repo . --commit-msg <fichier>`. La commande juge l'index, comme `tooling-guard`. Elle sort 0 quand l'audit passe, ou quand le message est `chore(tooling)` ou `docs` (`domain.ToolingOrDocs`) ; sinon elle imprime les lignes `MISSING` et sort 1.
- **Dans les niveaux**, une tâche `lint:tooling` lance `harness local tooling --repo .`. Elle figure dans `CHECK_TASKS` avec `sources = ["**"]` : `check normal` la joue dès que le diff n'est pas vide, `check full` et la CI toujours.

Le binaire vient du dépôt : `"github:Wihrt/mise"` dans `[tools]` de son `mise.toml` (ADR 0009). Ce dépôt-ci garde son propre binaire, compilé par `setup` (`CHECK_HARNESS`).

### Ce que l'audit vérifie en plus

Nouvelles lignes de `harness local tooling`, pour un dépôt simple :

- `harness` : `github:Wihrt/mise` est déclaré dans `[tools]`. Aujourd'hui le catalogue ne l'exige que là où le contrôle PSS s'applique (`harness/internal/domain/catalog/catalog.go:119`).
- `tooling hook` : un hook de l'étape `commit-msg` lance `hook:tooling`.
- `tooling task` : `lint:tooling` figure dans `CHECK_TASKS`.
- `pre-push` : un hook de l'étape `pre-push` lance `hook:pre-push`.
- `ci` : une étape lance `mise run check full`. `check lite`, `check normal` ou `check --plan` seuls ne suffisent plus.

Chaque ligne accepte une exception motivée dans `[exceptions]` de `stack.toml`, comme les lignes existantes. Un dépôt d'avant ce chantier échoue à l'audit jusqu'à son commit `chore(tooling)`, comme pour toute règle ajoutée.

### Ce qui change dans ce dépôt

- `harness/` : champs de la preuve, `--min-level`, `--commit-msg`, lignes d'audit.
- `mise-tasks/` : `hook/pre-push`, `hook/tooling`, `lint/tooling` ; `check` garde la copie du rapport de mise.
- `.pre-commit-config.yaml`, `.config/mise.toml` (`CHECK_TASKS`), `MISE.md`.
- `claude/skills/repo-tooling/templates/` : les mêmes tâches et hooks.
- `claude/skills/stacked-tdd-mr/SKILL.md`, `claude/skills/repo-tooling/SKILL.md`, `README.md`.

## Migration

1. Ce dépôt, qui doit passer son propre audit.
2. Les dépôts déjà outillés : un commit `chore(tooling)` chacun, depuis les gabarits.

## Risques

- **Deux versions de `harness`** : le hook Claude appelle `~/.local/bin/harness`, les tâches du dépôt la version épinglée. Une règle d'audit ajoutée entre les deux donne `FAIL` d'un côté et `PASS` de l'autre. Renovate monte la version épinglée ; l'écart dure le temps de sa merge request.
- **prek non installé** : dans une sandbox où `mise run setup` n'a pas tourné, ni le hook `commit-msg` ni le `pre-push` ne jouent. `lint:tooling` dans `check full` rend alors la CI rouge : c'est le filet.
- **Push refusé sur un arbre sale** : voir « Le pre-push relit la preuve ».
- **Durée du push sans preuve** : une passe `normal` complète. C'est le coût d'aujourd'hui, payé seulement quand la preuve manque.

## Hors périmètre

Deux chantiers, chacun avec sa spec :

- **Mutation.** Un diff qui ne touche que des fichiers de test ne produit aucun mutant (`mise-tasks/mutation/go`, sortie 0) ; la mutation complète (`MUTATION_FULL`) n'a qu'un déclenchement manuel (`.github/workflows/mutation-full.yml`). À spécifier : muter les paquets des tests changés en `normal`, un déclenchement planifié dans le gabarit, une ligne d'audit qui exige le job, et un job qui publie ses survivants dans une issue. Demande des essais sur gremlins, pytest-gremlins et helm-mutation-test.
- **Sandbox.** Fait en partie par la séparation du harnais et du poste (`conf.d/harness.toml`, `claude/settings.harness.json`, `docker/agent/Dockerfile` ; spec `2026-12-11-harnais-socle-poste-par-dessus-design.md`) : une machine d'agent ne reçoit que la partie harnais. Essais du 2026-12-10 dans une session cloud : `rtk-proxy` 1.3.0 ne sort pas par `HTTPS_PROXY`, et une session hébergée ignore `env.ANTHROPIC_BASE_URL` de `settings.json` (0 requête vue par le proxy) ; le proxy rtk ne se place donc pas devant Claude dans une telle session, et la partie harnais ne l'installe pas. Reste à spécifier : les hooks `rtk hook claude` sans proxy, et la publication de l'image.

Les monorepos restent hors des niveaux, comme dans `2026-12-09-niveaux-de-check-design.md`.

## Questions ouvertes

1. `check verify` refuse un arbre sale au moment où il juge. Pour un push, seul HEAD part : faut-il que le `pre-push` ignore l'état courant de l'arbre quand la preuve vaut pour HEAD ? Laissé tel quel faute de cas réel.
2. `tooling-guard` et le hook `commit-msg` font le même jugement dans un dépôt outillé. Garder les deux coûte un audit de plus par commit sur le poste.

## Diagramme

```mermaid
flowchart LR
  n1["cmd/harness"]
  n2["internal/app/check"]
  n3["internal/app/tooling"]
  n4["internal/domain"]
  n5["internal/domain/checkreport"]
  n6["internal/domain/proof"]
  n7["internal/domain/tooling"]
  n1 --> n2
  n1 --> n3
  n1 --> n4
  n2 --> n5
  n2 --> n6
  n3 --> n4
  n3 --> n7
```

```mermaid
classDiagram
  class n1["internal/domain/proof.Proof"]
  class n2["internal/domain/proof.Suite"]
  class n3["internal/domain/proof.Verdict"]
  n1 --> n2
```

### Laissé au constructeur

- Par où la copie du rapport de mise parvient à `check run` (nom du fichier, variable).
- Le rangement de `--commit-msg` : option de `local tooling` ou sous-commande voisine, tant que la frontière des critères tient.

## Critères d'acceptation

### HOR-001 — La preuve nomme le niveau et les suites de la passe
- **Étant donné** un dépôt jetable construit depuis les gabarits, avec deux suites dans `CHECK_TASKS` dont la seconde échoue
- **Quand** on lance `harness check run -- full`
- **Alors**
  - `.tdd/check-proof.json` porte `level` à `full`
  - ses `suites` nomment les deux suites, la première réussie, la seconde en échec
  - une preuve écrite ensuite par `harness check run -- lite` porte `level` à `lite` et aucune suite
- **Frontière** : binaire `harness` sur un dépôt git jetable ; le fichier de preuve est le contrat lu par `check verify` et `gate coverage`
- **Cas réel** : `claude/skills/stacked-tdd-mr/SKILL.md:50`, `harness check run -- full`

### HOR-002 — `check verify --min-level` refuse une preuve d'un niveau inférieur
- **Étant donné** le même dépôt, dont toutes les suites réussissent
- **Quand** on lance `harness check verify --min-level normal`
- **Alors**
  - après `harness check run`, la dernière ligne est `PASS`, code 0
  - après `harness check run -- full`, la dernière ligne est `PASS`, code 0
  - après `harness check run -- lite`, la sortie contient `LEVEL lite, want normal`, la dernière ligne est `FAIL`, code 1
  - après `harness check run -- normal --plan`, la sortie contient `PLAN ONLY`, la dernière ligne est `FAIL`, code 1
- **Frontière** : binaire `harness` sur un dépôt git jetable

### HOR-003 — Une preuve d'avant ce chantier ne vaut pour aucun niveau
- **Étant donné** un dépôt propre et une preuve sans champ `level`, par ailleurs valide pour HEAD
- **Quand** on lance `harness check verify`, puis `harness check verify --min-level normal`
- **Alors**
  - le premier imprime `PASS`, code 0
  - le second contient `LEVEL unknown, want normal`, dernière ligne `FAIL`, code 1
- **Frontière** : binaire `harness` sur un dépôt git jetable
- **Cas réel** : toute preuve écrite par `harness` jusqu'à la version courante (`harness/internal/domain/proof/proof.go:11-20`)

### HOR-004 — La couverture ne réutilise qu'une preuve `normal` ou `full`
- **Étant donné** un dépôt dont la preuve valide pour HEAD a été faite par `harness check run -- lite`
- **Quand** on lance `harness gate coverage --reuse-check` sur ce dépôt
- **Alors**
  - la sortie contient `no valid check proof`
  - la dernière ligne est `FAIL`, code 2
- **Frontière** : binaire `harness` sur un dépôt git jetable

### HOR-005 — Un push dont la preuve vaut ne rejoue rien
- **Étant donné** un dépôt jetable construit depuis les gabarits, hooks installés, un commit, et `harness check run` réussi sur ce commit
- **Quand** on pousse la branche vers un dépôt distant jetable
- **Alors**
  - le push réussit
  - aucune suite de `CHECK_TASKS` ne tourne pendant le push
- **Frontière** : `git push` dans un dépôt git jetable construit depuis les gabarits

### HOR-006 — Un push sans preuve joue `normal`, et un échec le refuse
- **Étant donné** le même dépôt, un commit qui touche les `sources` d'une suite, et aucune preuve pour ce commit
- **Quand** on pousse la branche
- **Alors**
  - la suite touchée tourne, et le push réussit quand elle réussit
  - après le push, `harness check verify --min-level normal` imprime `PASS`
  - quand la suite échoue, le push est refusé
- **Frontière** : `git push` dans un dépôt git jetable construit depuis les gabarits

### HOR-007 — Sans les hooks Claude, un commit de fonctionnalité est refusé tant que l'audit échoue
- **Étant donné** un dépôt jetable construit depuis les gabarits, hooks installés, dont on retire une exigence de l'audit, et aucun hook Claude Code
- **Quand** on lance `git commit` avec un fichier indexé
- **Alors**
  - avec le message `feat: x`, le commit est refusé et la sortie cite la ligne `MISSING`
  - avec le message `chore(tooling): x`, le commit passe
  - avec le message `docs: x`, le commit passe
  - une fois l'exigence rétablie dans l'index, `feat: x` passe
- **Frontière** : `git commit` dans un dépôt git jetable construit depuis les gabarits
- **Cas réel** : session cloud du 2026-12-10 sur `Wihrt/mise`, sans aucun hook du harnais

### HOR-008 — `check full` échoue quand l'audit échoue
- **Étant donné** le même dépôt, dont l'exigence retirée est commitée par un commit `chore(tooling)`
- **Quand** on lance `mise run check full`
- **Alors**
  - la commande sort en échec
  - le résumé de la passe nomme `lint:tooling` en échec
- **Frontière** : `mise run check` dans un dépôt git jetable

### HOR-009 — L'audit refuse un dépôt qui ne porte pas ces règles
- **Étant donné** un dépôt construit depuis les gabarits, qui passe l'audit
- **Quand** on lance `harness local tooling --repo .`
- **Alors**
  - l'audit échoue quand `github:Wihrt/mise` n'est pas dans `[tools]`
  - l'audit échoue quand aucun hook de l'étape `commit-msg` ne lance `hook:tooling`
  - l'audit échoue quand `lint:tooling` n'est pas dans `CHECK_TASKS`
  - l'audit échoue quand aucun hook de l'étape `pre-push` ne lance `hook:pre-push`
  - l'audit échoue quand la seule étape de CI qui lance `check` lance `mise run check lite`
  - l'audit passe quand cette étape lance `mise run check full`
- **Frontière** : `harness local tooling` sur un dépôt git jetable

### HOR-010 — Un dépôt construit depuis les gabarits passe l'audit sans exception
- **Étant donné** un dépôt jetable construit depuis les gabarits de `repo-tooling`, sans tâche écrite à la main
- **Quand** on lance `harness local tooling --repo .`
- **Alors**
  - l'audit sort en succès
  - aucune ligne n'est `ACCEPTED`
- **Frontière** : `harness local tooling` sur un dépôt git jetable
- **Remplace** : NIV-009
