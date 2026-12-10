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

`harness check summary` fait six choses :

- sur la sortie standard, un tableau de texte : une ligne par tâche du rapport (nom, statut, durée lisible : `0.4s`, `3m14s`), les échecs d'abord, puis une ligne de total ;
- si `GITHUB_STEP_SUMMARY` est défini, il y ajoute un tableau Markdown `Suite | Result | Duration` sous un titre qui nomme le niveau ;
- si `GITHUB_ACTIONS` vaut `true`, une ligne `::error title=check <niveau>::<suite> failed (exit <n>, <durée>)` par tâche en échec, que GitHub affiche en annotation ;
- sous GitLab CI (`GITLAB_CI=true`), il écrit aussi un rapport JUnit, que GitLab montre dans le widget de la merge request et l'onglet Tests du pipeline (voir ci-dessous) ;
- il ajoute un second niveau, les tests en échec dans la suite en échec, à partir des fichiers JUnit que les suites ont écrits (voir « Deux niveaux ») ;
- pour une suite en échec dont aucun test en échec n'est connu, il cite la fin de sa propre sortie (voir « La fin de la sortie »).

Une tâche du rapport qui n'est pas dans `CHECK_TASKS` (variable d'environnement de la passe) est une dépendance ; elle est marquée comme telle. Un statut inconnu de ce document est montré tel quel, jamais écarté : une version future de mise ne rend pas le résumé muet.

### Deux niveaux : la suite, puis le test

Avec 2 400 tests Go dans une seule suite, savoir quelle suite a échoué ne suffit pas. Le harnais pose une convention, chaque dépôt y adhère suite par suite :

- `check` (`normal` et `full`) crée un dossier pour la passe et l'exporte aux suites comme `CHECK_REPORT_DIR`, comme il exporte déjà `CHECK_LEVEL` ; il y efface les `.xml` et le `check.log` que la passe précédente y a écrits. Défaut : `.tdd/check-report` à la racine du dépôt, chemin absolu. Il survit jusqu'au résumé (le résumé le lit avant que `check` ne se termine), il est ignoré par git (`.tdd/` est dans le gabarit `gitignore`), donc il ne salit pas l'arbre que `check normal` refuse sale, et c'est un chemin stable qu'un job de CI téléverse en artefact. `CHECK_REPORT_DIR` déjà défini par l'appelant l'emporte (chemin absolu conseillé ; un chemin relatif est pris depuis la racine). La passe ne supprime que ce qu'elle a écrit : elle ne nettoie qu'un dossier qu'elle possède, c'est-à-dire le dossier par défaut, ou un dossier créé par elle ou trouvé vide et marqué par un fichier `.check-report`. Un dossier qui contient d'autres fichiers (`pom.xml`, `tests/results`…) reste intact : une ligne `check: no test reports: …` sur la sortie d'erreur, les suites ne reçoivent pas `CHECK_REPORT_DIR`, le résumé reste au niveau des suites. Tout ce que la passe fait pour le résumé est au mieux : pas de fichier temporaire (`mktemp` échoue) ou pas de dossier utilisable, pas de `--report-file`, de `CHECK_REPORT_DIR` ni de `tee`, une ligne sur la sortie d'erreur, et l'état de la passe est celui des suites.
- Une suite qui veut le détail par test écrit des fichiers JUnit XML dans `$CHECK_REPORT_DIR`. Une suite qui n'écrit rien garde sa seule ligne.
- Un fichier appartient à la tâche dont le nom, avec `:` écrit `-`, est le début de son nom de fichier, suivi de `.xml` ou de `-` et de n'importe quoi : `test-go.xml` est à `test:go`, `test-e2e-local-chromium.xml` à `test:e2e:local` ; la tâche au nom le plus long l'emporte. Un fichier sans tâche est rangé sous « other reports ».

`harness check summary --reports DIR` lit tous les `.xml` du dossier (`<testsuites>` ou `<testsuite>` nu, suites imbriquées, `failure` et `error` comptés en échec, `skipped`). Un fichier mal formé fait une ligne `warning:` et ne cache pas les autres. Rendu :

- texte : sous chaque suite en échec, ses tests en échec (`classe › nom (durée)` et les trois premières lignes du message, dix tests au plus, puis `… and N more`) ; pour les autres suites, le décompte dans la ligne (`2452 tests, 2 skipped`) ; une suite en échec sans fichier dit `no test report: see the log` ;
- GitHub : après le tableau des suites, une section par suite en échec avec ses tests en échec, message dans un `<details>`, et une annotation `::error` par test en échec (avec `file=` et `line=` quand le JUnit les porte, dans la limite de dix annotations en tout) ;
- GitLab : rien à fusionner. Le job déclare `artifacts: {when: always, paths: [.tdd/check-report/], reports: {junit: .tdd/check-report/*.xml}}` : GitLab montre les fichiers des suites à côté de `check.xml`, le JUnit du niveau suite, que le résumé écrit dans le même dossier.

Un dossier absent ou sans fichier laisse la passe comme avant (niveau suite seul) ; le résumé ne change jamais l'état de la passe. Les fichiers sont lus par un lecteur JUnit pur du domaine (`internal/domain/testreport`), essayé sur des sorties réelles de gotestsum, Playwright, `node --test` et Bruno.

Bornes, pour qu'un résumé ne coûte ni la mémoire ni la passe : toute ligne citée (texte, Markdown, annotation, corps du `<failure>`) et tout libellé de test est coupé à 300 caractères avec `…` ; le Markdown ajouté par une passe ne dépasse pas 800 Kio (GitHub refuse un résumé de job au-delà de 1 Mio) : les sections qui ne tiennent pas sont remplacées par une note `Output truncated` ; au plus dix annotations `::error` en tout, les suites en échec d'abord, les tests avec ce qui reste, et un `::warning` qui compte exactement les échecs non annotés ; seule la fin du journal (8 Mio) est lue, un fichier JUnit de plus de 20 Mio n'est pas lu (une ligne `warning:`, la suite garde sa ligne) ; une durée de test illisible, infinie ou négative vaut 0. Tout ce que le résumé écrit est en anglais, comme la sortie des autres outils (`Suite | Result | Duration`, `dependency`, `Total`).

Pour que les suites écrivent leur JUnit :

| Exécuteur | Option |
|---|---|
| gotestsum | `--junitfile "$CHECK_REPORT_DIR/test-go.xml"` |
| Playwright | `--reporter=junit` avec `PLAYWRIGHT_JUNIT_OUTPUT_FILE="$CHECK_REPORT_DIR/test-e2e.xml"` |
| Bruno | `bru run --reporter-junit "$CHECK_REPORT_DIR/test-api.xml"` |
| node:test | `node --test --test-reporter=junit --test-reporter-destination="$CHECK_REPORT_DIR/test-js.xml"` |
| helm unittest | `helm unittest -t JUnit -o "$CHECK_REPORT_DIR/test-helm.xml"` |

### La fin de la sortie, pour les suites qui ne savent pas écrire du JUnit

`tsc`, `govulncheck`, une mutation, un contrôle maison : pas de JUnit. Leur suite reste au niveau suite, mais le résumé cite la fin de leur propre sortie sous leur ligne, pour voir l'erreur de type ou le mutant survivant sans ouvrir le journal.

Faits vérifiés (mise 2026.11.10, dépôt jetable, `--jobs 1`) :

- dans son mode de sortie par défaut, mise écrit avant chaque tâche une ligne `[tâche] $ commande` (en couleur sur un terminal), puis laisse la tâche écrire sur ses descripteurs ; les dépendances ont la leur, entre celles des suites, et une tâche à plusieurs commandes a une ligne par commande. Après la dernière tâche, mise écrit `Finished in <durée>` puis `ERROR n task(s) failed:` et ses lignes `[tâche] …` : ce reste n'est à aucune suite ;
- stdout et stderr d'une tâche arrivent dans le même ordre quand le processus les écrit sur le même tube (`2>&1`) ;
- `--output prefix` préfixerait chaque ligne, mais il passe par des tubes : les suites ne voient plus de terminal (`[ -t 1 ]` faux, plus de couleurs ni de barre de progression), alors qu'avec le mode par défaut sur un terminal elles gardent leur tty. `--output` n'est donc pas forcé.

Décisions :

- hors terminal (une CI), `check` garde la sortie de la passe, flux fusionnés, dans `$CHECK_REPORT_DIR/check.log` en l'affichant au fur et à mesure (`tee`) ; l'état de la passe est celui de mise (`PIPESTATUS`). Sur un terminal, la sortie de mise n'est pas touchée et le journal n'est pas gardé : la personne a la sortie sous les yeux, et un `tee` ferait perdre aux suites leur terminal ;
- `harness check summary --log FICHIER [--tail N]` attribue les lignes par les lignes `[tâche] $ `, après avoir retiré les séquences ANSI et les retours chariot, et ignore ce qui suit le dernier `Finished in`. N vaut 30 par défaut ; une ligne de plus de 300 caractères est coupée avec `…` ;
- pour chaque suite en échec sans fichier JUnit, ou dont le JUnit ne montre aucun test en échec, le texte donne `last N lines of its output:` et les lignes ; GitHub les met dans un `<details>` du résumé de job ; le `check.xml` de GitLab les porte comme corps du `<failure>` de la suite. Une suite dont le JUnit nomme des tests en échec n'a pas de fin de sortie dans le texte ni dans GitHub (pas de doublon) ; une suite réussie n'en a jamais.

### GitLab : un rapport JUnit

GitLab n'a pas de résumé de job : son équivalent de « quelle suite a échoué, d'un coup d'œil » est un rapport JUnit déclaré par `artifacts:reports:junit`. Le fichier a un `<testsuite name="check <niveau>">` et un `<testcase name="<tâche>" time="<secondes>">` par tâche du rapport ; une tâche `failed` porte `<failure message="exit <n>">`, `skipped`, `not_run`, `cancelled` et tout statut inconnu portent `<skipped message="<statut mise>">`. Le XML est échappé (un nom avec `&` ou `<` reste bien formé).

Le chemin est, dans l'ordre, l'option `--junit FICHIER`, la variable `CHECK_JUNIT`, puis sous `GITLAB_CI=true` seulement `check.xml` dans le dossier des rapports (`.tdd/check-report/check.xml` par défaut), ou `.tdd/check-junit.xml` quand le résumé n'a pas de dossier. Ce défaut est sous `.tdd/`, que le gabarit `gitignore` ignore : `check normal` refuse un arbre dont `git status --porcelain` n'est pas vide, fichiers non suivis compris, et un rapport laissé par une passe précédente ne doit pas le faire refuser. Le job GitLab déclare : `artifacts: { when: always, paths: [.tdd/check-report/], reports: { junit: .tdd/check-report/*.xml } }` (`when: always`, sinon un job rouge, celui qu'on veut lire, n'envoie rien). Dans le journal du job, le même tableau de texte que partout ; `check` n'enveloppe pas la sortie des suites.

Les sorties sont de petits rendus derrière une interface (`renderer`, `internal/app/check`) choisis d'après l'environnement : le tableau de texte toujours, les annotations (`GITHUB_ACTIONS`), le résumé de job (`GITHUB_STEP_SUMMARY`), le JUnit. Un rendu qui échoue n'empêche pas les autres.

### Ce que l'ordre de jeu est vraiment

La spec 2026-12-09 disait que les suites tournent « en série, dans l'ordre de la liste ». C'est faux et la phrase est corrigée : avec `--jobs 1`, mise joue d'abord les tâches qui n'ont pas de `depends`, puis celles qui en ont, chacune après ses dépendances ; l'ordre de `CHECK_TASKS` n'est tenu qu'entre tâches de même rang. Le résumé liste les tâches dans l'ordre du rapport, c'est-à-dire l'ordre où mise les a jouées.

## Non-objectifs

- Lire le rapport pour décider du code de sortie : c'est celui de mise, et le résumé ne l'influence pas.
- Un résumé de `lite` ou de `--plan`, qui ne jouent pas de suite.
- Le détail de la sortie d'une suite qui échoue : le journal le garde, le résumé dit seulement laquelle.
- Lancer les suites avec un exécuteur qui écrit du JUnit : c'est le choix de chaque dépôt (tableau ci-dessus) ; seul `test:go` de ce dépôt s'y met ici.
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
  n5["internal/domain/testreport"]
  n1 --> n2
  n1 --> n3
  n3 --> n4
  n3 --> n5
  n4 --> n5
```

```mermaid
classDiagram
  class n1["internal/domain/checkreport.Report"]
  class n2["internal/domain/checkreport.Task"]
  class n3["internal/domain/testreport.Case"]
  class n4["internal/domain/testreport.Set"]
  class n5["internal/domain/testreport.File"]
  n1 --> n2
  n4 --> n3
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
  - le fichier contient un titre qui nomme le niveau `full` et un tableau d'en-tête `Suite | Result | Duration`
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
  - `.tdd/check-report/check.xml` existe, XML bien formé, avec une `testsuite` nommée `check full`
  - elle a un `testcase` par tâche du rapport, et un `failure message="exit 1"` sur la suite en échec seulement
  - le tableau de texte est aussi sur la sortie standard
  - la passe sort en échec
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-013 — Pas de JUnit hors GitLab CI, sauf demande explicite
- **Étant donné** le dépôt de RES-001
- **Quand** on lance `mise run check full` sans `GITLAB_CI` (puis avec `GITHUB_ACTIONS=true`), puis avec `CHECK_JUNIT=<chemin>`, puis `harness check summary --junit <chemin>`
- **Alors**
  - sans demande, `.tdd/check-report/check.xml` n'existe pas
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

### RES-016 — Chaque passe a un dossier de rapports neuf, que les suites voient
- **Étant donné** le dépôt de RES-001, et un fichier `stale.xml` laissé par une passe précédente dans `.tdd/check-report`, le dossier par défaut, sans marqueur
- **Quand** on lance `mise run check full`, puis avec `CHECK_REPORT_DIR=<autre chemin>`, puis `mise run check lite`
- **Alors**
  - une suite voit `CHECK_REPORT_DIR` égal au chemin absolu de `.tdd/check-report`, et `stale.xml` a disparu
  - `git status --porcelain` reste vide
  - avec la variable, la suite voit ce chemin et le dossier existe
  - `lite` ne lance aucune suite
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-017 — Le test en échec est nommé sous sa suite, dans le résumé GitHub et en annotation
- **Étant donné** le dépôt de RES-001, dont la première suite échoue après avoir écrit un JUnit avec un test en échec, la seconde un JUnit sans échec, `GITHUB_ACTIONS=true` et `GITHUB_STEP_SUMMARY`
- **Quand** on lance `mise run check full`
- **Alors**
  - sur la sortie standard, la ligne de la suite en échec est suivie de `FAIL classe › nom (durée)` puis du début du message
  - les lignes des suites portent leur décompte (`2 tests, 1 failed`, `1 test`)
  - le fichier de `GITHUB_STEP_SUMMARY` a une section `Failed tests of <suite>` avec le test dans un `<details>`
  - une annotation `::error file=…,line=…` nomme le test
  - la passe sort en échec
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-018 — Une suite en échec sans fichier de rapport le dit
- **Étant donné** le dépôt de RES-001, dont la seconde suite écrit un JUnit et la première, en échec, n'en écrit pas
- **Quand** on lance `mise run check full`
- **Alors** la ligne de la première suite est suivie de `no test report: see the log`
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-019 — Un fichier mal formé est une ligne d'avertissement, les autres restent
- **Étant donné** le dépôt de RES-001, dont une suite écrit un JUnit valide avec un test en échec, une autre un fichier tronqué
- **Quand** on lance `mise run check full`
- **Alors**
  - une seule ligne `warning: <fichier>: …` nomme le fichier tronqué
  - le test en échec du fichier valide est rendu
  - la passe sort en échec
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-020 — Sans fichier de rapport, le résumé reste au niveau des suites
- **Étant donné** le dépôt de RES-001, dont aucune suite n'écrit de rapport
- **Quand** on lance `mise run check full` avec une suite qui échoue
- **Alors** la sortie ne contient ni `no test report`, ni décompte de tests, ni `warning`
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-021 — Un fichier est attribué par son nom, les autres sont rangés à part
- **Étant donné** le dépôt de RES-001, dont une suite écrit `suite-a-chromium.xml` et l'autre `elsewhere.xml`
- **Quand** on lance `mise run check full`
- **Alors**
  - les tests de `suite-a-chromium.xml` sont sous `suite-a`
  - ceux d'`elsewhere.xml` figurent sur une ligne `other reports: …` et ne sont comptés pour aucune suite
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-022 — Le JUnit du niveau suite est dans le dossier des rapports, avec ceux des suites
- **Étant donné** le dépôt de RES-001, `GITLAB_CI=true`, `CHECK_REPORT_DIR` vers un dossier, et une suite qui y écrit un JUnit
- **Quand** on lance `mise run check full`
- **Alors**
  - le dossier contient le fichier de la suite et `check.xml` (testsuite `check full`)
  - `.tdd/check-junit.xml` n'est pas écrit
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-023 — Une suite en échec sans rapport montre la fin de sa propre sortie, et rien de celle d'une autre
- **Étant donné** le dépôt de RES-001, hors terminal, dont les deux suites impriment quarante lignes (stdout, puis une dernière sur stderr, la dernière ligne de stdout en couleur) et dont la première échoue sans JUnit ; `GITHUB_STEP_SUMMARY`
- **Quand** on lance `mise run check full`
- **Alors**
  - sous la ligne de la première suite : `last 30 lines of its output:` puis ses 30 dernières lignes, sans séquence d'échappement, la ligne de stderr en dernier
  - aucune ligne de la seconde suite n'y figure, et la suite réussie n'a pas de fin de sortie
  - la sortie des suites est toujours affichée au fur et à mesure
  - le résumé de job a un `<details>` « Output of <suite> » avec ces lignes
  - la passe sort en échec
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-024 — Pas de fin de sortie quand le rapport nomme les tests en échec
- **Étant donné** le dépôt de RES-001, dont la première suite échoue en imprimant une ligne
- **Quand** on lance `mise run check full` avec un JUnit qui nomme un test en échec, puis avec un JUnit sans échec
- **Alors**
  - dans le premier cas, la liste des tests en échec est montrée et aucune fin de sortie
  - dans le second, `no failed test in the report` est suivi de la fin de sortie
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-025 — Le JUnit du niveau suite porte la fin de la sortie, et la passe garde sortie et code
- **Étant donné** le dépôt de RES-001, `GITLAB_CI=true`, `CHECK_REPORT_DIR`, une suite qui échoue en imprimant une ligne
- **Quand** on lance `mise run check full`, puis sans échec
- **Alors**
  - `check.xml` a, pour cette suite, `<failure message="exit 1">` dont le corps est la ligne
  - `check.log` du dossier contient la sortie de la passe, avec les lignes de tâche
  - la sortie standard montre la ligne au fur et à mesure et la passe sort en échec
  - la passe verte sort en succès et sans fin de sortie
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-026 — Attribution et fin de sortie, au niveau du binaire
- **Étant donné** un rapport avec une suite en échec et un journal où une dépendance s'intercale entre deux lignes de tâche de la suite, avec une ligne très longue, des couleurs et le reste de mise après `Finished in`
- **Quand** on lance `harness check summary --log <journal> --tail 3`
- **Alors**
  - les trois dernières lignes de la suite sont citées, sans la sortie de la dépendance ni le reste de mise
  - la ligne très longue est coupée avec `…`
  - une suite sans sortie n'a pas de fin de sortie
- **Frontière** : binaire `harness`

### RES-027 — Une passe ne supprime jamais ce qu'elle n'a pas écrit
- **Étant donné** le dépôt de RES-001, et `CHECK_REPORT_DIR` qui nomme un dossier contenant un `x.xml` et un `check.log` qui ne sont pas de la passe, sans marqueur
- **Quand** on lance `mise run check full` avec une suite qui échoue
- **Alors**
  - `x.xml` et `check.log` existent encore, inchangés
  - les suites voient `CHECK_REPORT_DIR` vide
  - une seule ligne `check: no test reports` est écrite sur la sortie d'erreur, le tableau des suites est imprimé, et la passe sort en échec
  - un dossier vide est adopté (un JUnit de suite y est écrit), puis nettoyé par la passe suivante
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-028 — La mécanique du résumé ne change jamais l'état de la passe
- **Étant donné** le dépôt de RES-001, et soit un `CHECK_REPORT_DIR` sous un fichier ordinaire, soit un `mktemp` qui échoue, soit les deux
- **Quand** on lance `mise run check full`, une suite en échec, puis aucune
- **Alors**
  - l'état de la passe est celui des suites (échec, puis succès) et chaque suite a tourné
  - une ligne `check: no …` sur la sortie d'erreur dit que le résumé, ou les rapports de tests, sont désactivés
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-029 — Les bornes du résumé
- **Étant donné** des rapports qui valent des lignes de plusieurs mégaoctets, des milliers de suites en échec, 3 suites en échec avec 12 tests en échec, des durées `Inf` ou négatives, un fichier JUnit au-delà de la borne de lecture
- **Quand** le résumé est rendu (tests unitaires du domaine, de `app/check` et de l'adaptateur de fichiers)
- **Alors**
  - aucune ligne citée ne dépasse 300 caractères, le Markdown reste sous 800 Kio avec sa note, sans bloc coupé en deux
  - il y a dix annotations `::error` au plus, les 3 suites d'abord puis 7 tests, et un `::warning` qui annonce 5 échecs non annotés
  - les durées illisibles valent 0
  - le fichier trop gros donne une ligne `warning:` et sa suite garde sa ligne de niveau suite
  - seule la fin d'un journal trop gros est lue
- **Frontière** : tests unitaires (pas de processus)

### RES-030 — La commande du résumé est `CHECK_HARNESS`, et son échec coûte une ligne
- **Étant donné** le dépôt de RES-001, un `harness` sur le PATH qui échoue (une cale mise sans version), et un `CHECK_HARNESS` qui nomme soit un enregistreur d'arguments, soit un fichier absent
- **Quand** on lance `mise run check full`, une suite en échec puis aucune
- **Alors**
  - sans `CHECK_HARNESS`, la passe écrit une seule ligne `check: no summary of the suites: harness check summary failed (exit 1)`, garde la sortie d'erreur de la commande, et son état est celui des suites
  - avec `CHECK_HARNESS`, la commande est lancée à la place de celui du PATH, avec `check summary --report … --level full`
  - un `CHECK_HARNESS` introuvable est dit en une ligne qui le nomme, sans changer l'état de la passe
  - ce dépôt nomme dans son `[env]` son binaire `.tdd/harness` et `setup`, dont `check` dépend, le construit : le résumé ne dépend pas de la sélection des suites
- **Frontière** : `mise run check` dans un dépôt git jetable

### RES-031 — Le tableau Markdown compte les tests de chaque suite
- **Étant donné** une passe dont les suites écrivent du JUnit dans `CHECK_REPORT_DIR`, et `GITHUB_STEP_SUMMARY`
- **Quand** le résumé est rendu
- **Alors**
  - le tableau a une colonne `Tests` : `2 tests, 1 failed` pour une suite en échec, `1 test` pour une suite verte, vide pour une suite sans JUnit
  - le tableau texte donne déjà ces comptes
  - les suites `test:go`, `test:hooks` et `test:dotfiles` de ce dépôt copient leur JUnit dans `CHECK_REPORT_DIR`, sans changer leur état ; la CI du dépôt envoie le dossier, avec `check.xml`, en artefact `check-report`
- **Frontière** : `mise run check` dans un dépôt git jetable
