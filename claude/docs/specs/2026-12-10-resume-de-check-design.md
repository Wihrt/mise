# Résumé de check : quelle suite a échoué, d'un coup d'œil

Date : 2026-12-10. Statut : proposé. Prolonge `2026-12-09-niveaux-de-check-design.md` et l'ADR `docs/adr/0010-une-tache-check-a-trois-niveaux-et-le-diff-choisit-par-les-sources.md`, sans en changer la décision : pas de nouvel ADR, la décision de 0010 (une tâche, trois niveaux, le diff choisit) tient, et ce document ajoute un affichage.

## Contexte

Le propriétaire garde un seul job de CI, `check full`. Quand il rougit, le journal est une suite de sorties de suites mises bout à bout : il faut le lire pour savoir laquelle a échoué, et `--continue-on-error` en a peut-être fait échouer plusieurs.

`mise run --report-file <chemin>` (mise 2026.11.10) écrit, à la fin de la passe, qu'elle réussisse, échoue, soit interrompue ou arrête sur un délai, un JSON `{"version":1,"status":"failed","duration_ms":…,"tasks":[{"name":"b","args":[],"status":"failed","exit_code":3,"duration_ms":1381,…}]}`. Faits vérifiés dans un dépôt jetable :

- le statut d'une tâche est `passed`, `failed`, `cancelled`, `skipped`, `cached` ou `not_run` ; `exit_code` et `duration_ms` valent `null` pour une tâche qui n'a pas tourné ;
- le rapport liste chaque tâche que la passe a planifiée, dépendances comprises (`up`, démarrage d'une suite) ;
- avec `--affected`, une suite non sélectionnée est absente du rapport (pas `skipped`) ; si rien n'est sélectionné, `"tasks": []` et `"status": "passed"` ;
- avec `--jobs 1` sans `--continue-on-error`, les suites après le premier échec sont `not_run` ;
- un rapport est écrit même quand mise échoue avant de lancer quoi que ce soit (`"tasks": []`, `"status": "failed"`), et un fichier vide existant est réécrit.

## Décision

`check normal` et `check full` passent `--report-file` à l'appel qui joue les suites, vers un fichier temporaire, et quand la passe se termine, verte ou rouge, appellent `harness check summary --report <fichier> --level <niveau>`. Le résumé ne change jamais le code de sortie de la passe : un `harness` absent ou une commande qui échoue coûte une ligne sur la sortie d'erreur. `lite` et `--plan` ne changent pas.

`check` ne fait que séquencer : il ne lit pas le rapport. La lecture, la mise en forme et le choix des sorties sont du Go testé (`internal/domain/checkreport`, `internal/app/check`), parce que c'est une décision à partir d'un fichier.

`harness check summary` fait quatre choses :

- sur la sortie standard, un tableau de texte : une ligne par tâche du rapport (nom, statut, durée lisible : `0.4s`, `3m14s`), les échecs d'abord, puis une ligne de total ;
- si `GITHUB_STEP_SUMMARY` est défini, il y ajoute un tableau Markdown `Suite | Résultat | Durée` sous un titre qui nomme le niveau ;
- si `GITHUB_ACTIONS` vaut `true`, une ligne `::error title=check <niveau>::<suite> failed (exit <n>, <durée>)` par tâche en échec, que GitHub affiche en annotation ;
- sous GitLab CI (`GITLAB_CI=true`), il écrit aussi un rapport JUnit, que GitLab montre dans le widget de la merge request et l'onglet Tests du pipeline (voir ci-dessous).

Une tâche du rapport qui n'est pas dans `CHECK_TASKS` (variable d'environnement de la passe) est une dépendance ; elle est marquée comme telle. Un statut inconnu de ce document est montré tel quel, jamais écarté : une version future de mise ne rend pas le résumé muet.

### GitLab : un rapport JUnit

GitLab n'a pas de résumé de job : son équivalent de « quelle suite a échoué, d'un coup d'œil » est un rapport JUnit déclaré par `artifacts:reports:junit`. Le fichier a un `<testsuite name="check <niveau>">` et un `<testcase name="<tâche>" time="<secondes>">` par tâche du rapport ; une tâche `failed` porte `<failure message="exit <n>">`, `skipped`, `not_run`, `cancelled` et tout statut inconnu portent `<skipped message="<statut mise>">`. Le XML est échappé (un nom avec `&` ou `<` reste bien formé).

Le chemin est, dans l'ordre, l'option `--junit FICHIER`, la variable `CHECK_JUNIT`, puis sous `GITLAB_CI=true` seulement `.tdd/check-junit.xml`. Ce défaut est sous `.tdd/`, que le gabarit `gitignore` ignore : `check normal` refuse un arbre dont `git status --porcelain` n'est pas vide, fichiers non suivis compris, et un rapport laissé par une passe précédente ne doit pas le faire refuser. Le job GitLab le déclare : `artifacts: { when: always, paths: [.tdd/check-junit.xml], reports: { junit: .tdd/check-junit.xml } }` (`when: always`, sinon un job rouge, celui qu'on veut lire, n'envoie rien). Dans le journal du job, le même tableau de texte que partout ; `check` n'enveloppe pas la sortie des suites.

Les sorties sont de petits rendus derrière une interface (`renderer`, `internal/app/check`) choisis d'après l'environnement : le tableau de texte toujours, les annotations (`GITHUB_ACTIONS`), le résumé de job (`GITHUB_STEP_SUMMARY`), le JUnit. Un rendu qui échoue n'empêche pas les autres.

### Ce que l'ordre de jeu est vraiment

La spec 2026-12-09 disait que les suites tournent « en série, dans l'ordre de la liste ». C'est faux et la phrase est corrigée : avec `--jobs 1`, mise joue d'abord les tâches qui n'ont pas de `depends`, puis celles qui en ont, chacune après ses dépendances ; l'ordre de `CHECK_TASKS` n'est tenu qu'entre tâches de même rang. Le résumé liste les tâches dans l'ordre du rapport, c'est-à-dire l'ordre où mise les a jouées.

## Non-objectifs

- Lire le rapport pour décider du code de sortie : c'est celui de mise, et le résumé ne l'influence pas.
- Un résumé de `lite` ou de `--plan`, qui ne jouent pas de suite.
- Le détail de la sortie d'une suite qui échoue : le journal le garde, le résumé dit seulement laquelle.
- Un format de rapport propre au harnais : le JSON de mise est lu tel quel, version 1 seule.
- Un gabarit de CI GitLab : le dépôt n'en fournit pas, la déclaration des `artifacts` est documentée dans `repo-tooling` ; la ligne `ci` de l'audit ne l'exige pas (suite possible : l'exiger).
- Les monorepos (voir la spec 2026-12-09).

## Diagramme

```mermaid
flowchart LR
  n1["cmd/harness"]
  n2["internal/adapters/fsys"]
  n3["internal/app/check"]
  n4["internal/domain/checkreport"]
  n1 --> n2
  n1 --> n3
  n3 --> n4
```

```mermaid
classDiagram
  class n1["internal/domain/checkreport.Report"]
  class n2["internal/domain/checkreport.Task"]
  n1 --> n2
```

## Critères d'acceptation

### RES-001 — Une suite en échec est nommée, et le code de sortie de la passe ne change pas
- **Étant donné** un dépôt jetable construit depuis les gabarits, avec deux suites dont la première échoue, et `harness` sur le `PATH`
- **Quand** on lance `mise run check full`
- **Alors**
  - la sortie standard contient une ligne par suite, avec son statut (`failed` pour la première, `passed` pour la seconde)
  - la ligne de la suite en échec porte son code de sortie et précède celle de la suite réussie
  - la commande sort en échec, comme sans résumé
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-002 — Une passe verte est résumée, et ne joue que les suites sélectionnées
- **Étant donné** le même dépôt, et un commit qui ne touche que les `sources` de la première suite
- **Quand** on lance `mise run check normal`
- **Alors**
  - la commande sort en succès
  - le résumé liste la première suite en `passed`
  - la seconde, non sélectionnée, n'y figure pas
  - la ligne de total dit que la passe a réussi
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-003 — Une passe qui ne sélectionne rien le dit
- **Étant donné** le même dépôt, et un commit qui ne touche aucune `source`
- **Quand** on lance `mise run check normal`
- **Alors**
  - la commande sort en succès
  - le résumé dit qu'aucune tâche n'a tourné et ne liste aucune suite
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-004 — Une dépendance est marquée comme telle
- **Étant donné** le même dépôt, dont la seconde suite dépend d'une tâche de démarrage absente de `CHECK_TASKS`
- **Quand** on lance `mise run check full`
- **Alors** la ligne de la tâche de démarrage est marquée `dependency`, celles des suites ne le sont pas
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-005 — `GITHUB_STEP_SUMMARY` reçoit un tableau Markdown
- **Étant donné** le dépôt de RES-001, et `GITHUB_STEP_SUMMARY` qui nomme un fichier
- **Quand** on lance `mise run check full`
- **Alors**
  - le fichier contient un titre qui nomme le niveau `full` et un tableau d'en-tête `Suite | Résultat | Durée`
  - le tableau a une ligne par tâche, la suite en échec marquée `failed`
  - ce qui était déjà dans le fichier est conservé
  - sans `GITHUB_STEP_SUMMARY`, aucun fichier n'est écrit
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-006 — L'annotation `::error` n'apparaît que sous GitHub Actions
- **Étant donné** le dépôt de RES-001
- **Quand** on lance `mise run check full` avec `GITHUB_ACTIONS=true`, puis sans
- **Alors**
  - avec : une ligne `::error title=check full::suite-a failed (exit 1, …)` pour la suite en échec, aucune pour la réussie
  - sans : aucune ligne `::error`
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-007 — Sans `harness`, la passe garde son code de sortie
- **Étant donné** le dépôt de RES-001, `harness` absent du `PATH`
- **Quand** on lance `mise run check full`, puis `mise run check normal` sur un commit qui ne fait échouer aucune suite
- **Alors**
  - la première commande sort en échec, la seconde en succès, comme sans résumé
  - chacune écrit une ligne sur la sortie d'erreur qui dit qu'il n'y a pas de résumé
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-008 — Le rapport temporaire est supprimé
- **Étant donné** le dépôt de RES-001, avec un `TMPDIR` vide qui lui est propre
- **Quand** on lance `mise run check full` (échec), puis `mise run check normal` (succès)
- **Alors** le `TMPDIR` est vide après chacune
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-009 — `lite` et `--plan` ne produisent pas de résumé
- **Étant donné** le dépôt de RES-001, avec `GITHUB_STEP_SUMMARY`
- **Quand** on lance `mise run check lite`, puis `mise run check normal --plan`
- **Alors** ni la sortie ni le fichier de `GITHUB_STEP_SUMMARY` ne contiennent de résumé
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-010 — Un rapport illisible fait échouer le résumé, pas la passe
- **Étant donné** un fichier qui n'est pas un rapport (JSON invalide, ou un rapport sans liste de tâches), ou qui n'existe pas
- **Quand** on lance `harness check summary --report <fichier> --level full`
- **Alors**
  - la commande sort avec un code non nul
  - la sortie d'erreur nomme le fichier et la raison
  - la sortie standard est vide
- **Frontière** : binaire `harness`

### RES-011 — Durées lisibles, échecs d'abord, statut inconnu conservé
- **Étant donné** un rapport avec des tâches de 400 ms, 194 s et 4 s, une en échec placée la dernière, une `cancelled` et une dont le statut est `exotic`
- **Quand** on lance `harness check summary --report <fichier> --level full`
- **Alors**
  - les durées s'écrivent `0.4s`, `3m14s` et `4.0s`
  - la tâche en échec est la première ligne
  - le statut `exotic` est imprimé tel quel
  - la commande sort avec le code 0
- **Frontière** : binaire `harness`

### RES-012 — Sous GitLab CI, un rapport JUnit a un cas par tâche et un échec sur la tâche en échec
- **Étant donné** le dépôt de RES-001, `GITLAB_CI=true`
- **Quand** on lance `mise run check full` avec une suite qui échoue
- **Alors**
  - `.tdd/check-junit.xml` existe, XML bien formé, avec une `testsuite` nommée `check full`
  - elle a un `testcase` par tâche du rapport, et un `failure message="exit 1"` sur la suite en échec seulement
  - le tableau de texte est aussi sur la sortie standard
  - la passe sort en échec
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-013 — Pas de JUnit hors GitLab CI, sauf demande explicite
- **Étant donné** le dépôt de RES-001
- **Quand** on lance `mise run check full` sans `GITLAB_CI` (puis avec `GITHUB_ACTIONS=true`), puis avec `CHECK_JUNIT=<chemin>`, puis `harness check summary --junit <chemin>`
- **Alors**
  - sans demande, `.tdd/check-junit.xml` n'existe pas
  - avec `CHECK_JUNIT` ou `--junit`, le fichier est écrit à ce chemin (dossier créé), et pas au défaut
- **Frontière** : `mise run check` dans un dépôt git jetable, et binaire `harness`

### RES-014 — Le JUnit est échappé et garde le statut de mise
- **Étant donné** un rapport dont une tâche s'appelle `lint & <fmt>`, une est `failed` (exit 2) et une `not_run`
- **Quand** on lance `harness check summary --junit <chemin>`
- **Alors**
  - le fichier est du XML bien formé où le nom de la première tâche est relu à l'identique, avec `time="0.400"`
  - la tâche en échec a `failure message="exit 2"`
  - la tâche `not_run` a `skipped message="not_run"`
- **Frontière** : binaire `harness`

### RES-015 — Un JUnit laissé par une passe précédente ne salit pas l'arbre
- **Étant donné** le dépôt de RES-001, `GITLAB_CI=true`, un commit qui touche la première suite
- **Quand** on lance `mise run check normal` deux fois de suite
- **Alors** les deux passes réussissent (la seconde ne refuse pas un arbre sale) et le fichier existe
- **Frontière** : `mise run check` dans un dépôt git jetable
