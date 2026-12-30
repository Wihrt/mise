# Registre des critères d'acceptation

Ce fichier est le registre des critères d'acceptation du dépôt (ADR 0014, spec `claude/docs/specs/2026-12-11-registre-criteres-design.md`). Une spec ou un plan peut définir ou recopier un critère ; il doit exister ici, ou être nommé dans le `Replaces:` d'une entrée.

Une entrée commence par une ligne `**<ID> <titre>**`. `- Implemented by:` nomme les fichiers qui la prouvent (chemins depuis la racine, entre backticks) ; chacun cite `[<ID>]`. `- Replaces:` (facultatif) nomme les critères qu'elle remplace. `harness criteria` vérifie ces liens. `- Planned by:` nomme, à la place d'une preuve, le plan suivi (un chemin sous un dossier `plans`) qui nomme le critère, tant que son test n'existe pas ; une entrée ne porte jamais les deux.

## `claude/docs/specs/2026-12-01-outillage-impose-design.md`

**OUT-001 Un dépôt sans déclaration est dit non outillé**
- Étant donné un dépôt git sans `stack.toml`
- Quand `harness local tooling --repo .` est lancé
- Alors la sortie nomme `stack.toml` comme manquant, la dernière ligne est `FAIL`, le code de sortie est 1
- Implemented by: `harness/acceptance/tooling_declaration_test.go`

**OUT-002 Un dépôt outillé passe**
- Étant donné un dépôt qui porte le socle et chaque besoin exigé servi par une tâche atteinte par `check`
- Quand l'audit est lancé
- Alors aucune ligne `MISSING`, dernière ligne `PASS`, code 0 (profils Go, chart seul, socle seul)
- Implemented by: `harness/acceptance/tooling_socle_test.go`

**OUT-003 Chaque exigence manquante est nommée**
- Étant donné un dépôt outillé auquel on retire une exigence à la fois
- Quand l'audit est lancé
- Alors une ligne `MISSING` nomme cette exigence et la dernière ligne est `FAIL`
- Implemented by: `harness/acceptance/tooling_socle_test.go`

**OUT-004 Retirer un besoin de la déclaration ne fait pas passer l'audit**
- Étant donné un dépôt de code Go dont `stack.toml` n'a pas d'entrée `[tests.mutation]`
- Quand l'audit est lancé
- Alors une ligne `MISSING` nomme `mutation`, bien que la déclaration n'en parle pas
- Implemented by: `harness/acceptance/tooling_declaration_test.go`

**OUT-005 Une déclaration qui contredit le dépôt est refusée**
- Étant donné un dépôt avec un `go.mod` et `languages = []`
- Quand l'audit est lancé
- Alors une ligne `MISSING` nomme l'incohérence entre `go.mod` et `languages`, dernière ligne `FAIL`
- Implemented by: `harness/acceptance/tooling_declaration_test.go`

**OUT-006 Une dispense est visible et ne vaut que pour un besoin exigé**
- Étant donné un dépôt de code Go sans test d'architecture, avec `architecture` dans `[exceptions]` et sa raison
- Quand l'audit est lancé
- Alors une ligne `ACCEPTED` porte `architecture` et la raison, dernière ligne `PASS` ; la même dispense dans un dépôt sans code sort en erreur (code 2) et nomme la dispense périmée
- Implemented by: `harness/acceptance/tooling_declaration_test.go`, `harness/acceptance/tooling_socle_test.go`

**OUT-007 Un besoin se remplit par n'importe quel outil**
- Étant donné deux dépôts identiques dont `[tests.unit]` nomme deux outils différents avec la même tâche
- Quand l'audit est lancé sur chacun
- Alors les deux sorties sont identiques
- Implemented by: `harness/acceptance/tooling_declaration_test.go`

**OUT-008 Tant que l'audit échoue, seul l'outillage se committe**
- Étant donné un dépôt dont l'audit est `FAIL`
- Quand le hook `tooling-guard` reçoit un `git commit -m "<message>"`
- Alors `feat: x` est refusé en citant une exigence manquante, `chore(tooling): x` et `docs: x` passent ; une fois `PASS`, `feat: x` passe
- Implemented by: `harness/acceptance/tooling_guard_test.go`

**OUT-009 Un message que le hook ne lit pas ne passe pas**
- Étant donné un dépôt dont l'audit est `FAIL`
- Quand le hook reçoit un `git commit` sans `-m`
- Alors le commit est refusé et le refus demande `-m`
- Implemented by: `harness/acceptance/tooling_guard_test.go`

**OUT-010 Un monorepo est jugé dossier par dossier**
- Étant donné un monorepo de deux services dont un seul est outillé
- Quand l'audit est lancé à la racine
- Alors les lignes `MISSING` portent le dossier du service non outillé et pas l'autre, dernière ligne `FAIL`
- Implemented by: `harness/acceptance/tooling_monorepo_test.go`

**OUT-011 Le début de session montre l'état**
- Étant donné un dépôt dont l'audit est `FAIL`
- Quand le hook `tooling-status` est lancé dans ce dépôt
- Alors sa sortie porte les lignes `MISSING` de l'audit
- Implemented by: `harness/acceptance/tooling_status_test.go`

**OUT-012 Un dossier configuré hors de `config_roots` est signalé**
- Étant donné un monorepo outillé et un dossier de plus avec un `stack.toml` suivi par git, absent de `config_roots`
- Quand l'audit est lancé à la racine
- Alors une ligne `MISSING` porte ce dossier et `config_roots`, dernière ligne `FAIL`
- Implemented by: `harness/acceptance/tooling_monorepo_test.go`

**OUT-013 Un shell lancé pour exécuter une chaîne est refusé**
- Étant donné un appel de l'outil Bash
- Quand le hook `shell-guard` reçoit un shell qui exécute une chaîne ou un script lu sur son entrée, seul ou derrière un lanceur
- Alors la décision est un refus qui dit de lancer la commande directement ou d'en faire une tâche mise, avec l'alternative selon le cas ; les formes légitimes (`bash script.sh`, `bash -n`, shells d'autres environnements) sont permises
- Implemented by: `harness/acceptance/shell_guard_test.go`

**OUT-014 Un fichier d'outillage non suivi par git ne compte pas**
- Étant donné un dépôt outillé dont `stack.toml` (ou `MISE.md`, ou `docs/README.md`) est sur le disque mais pas suivi par git
- Quand l'audit est lancé
- Alors la ligne de l'exigence correspondante est `MISSING` et la dernière ligne est `FAIL`
- Implemented by: `harness/acceptance/tooling_socle_test.go`

**OUT-015 L'audit n'accorde pas la confiance de mise à la place de l'utilisateur**
- Étant donné un dépôt outillé que mise ne tient pas pour sûr, dont le `mise.toml` écrirait un fichier témoin s'il était évalué
- Quand l'audit, `tooling-guard` ou `tooling-status` est lancé, sans confiance préalable ni CI
- Alors une ligne `ERROR` nomme le dossier et `mise trust`, sortie 2, pas de fichier témoin, aucune confiance enregistrée
- Implemented by: `harness/acceptance/tooling_trust_test.go`

**OUT-016 Une tâche qui lance une commande est un fichier sous `mise-tasks/`**
- Étant donné un dépôt outillé dont une tâche de `mise.toml` porte une commande dans `run`
- Quand l'audit est lancé
- Alors une ligne `MISSING` nomme cette tâche et `mise-tasks`, dernière ligne `FAIL` ; un dépôt dont les tâches à commande sont des fichiers sous `mise-tasks/` passe
- Implemented by: `harness/acceptance/tooling_tasks_test.go`

**OUT-017 Les fichiers de tâche passent shellcheck et shfmt**
- Étant donné un dossier outillé dont au moins une tâche est un fichier suivi par git
- Quand l'audit est lancé
- Alors la ligne `shell` est `OK` si shellcheck et shfmt sont lancés par un hook prek non manuel qui sélectionne les fichiers de tâche, sinon `MISSING` avec la cause ; chaque dossier d'un monorepo est jugé pour lui-même
- Implemented by: `harness/acceptance/tooling_shell_test.go`, `harness/acceptance/tooling_monorepo_test.go`

## `claude/docs/specs/2026-12-09-niveaux-de-check-design.md`

**NIV-001 `check normal` ne joue que les suites que le diff touche**
- Étant donné un dépôt jetable avec deux suites dans `CHECK_TASKS` aux `sources` disjointes et un commit qui ne change qu'un fichier de la première
- Quand on lance `mise run check normal` avec `CHECK_BASE` sur le commit d'avant
- Alors seule la première suite tourne, et un commit hors de toute `source` ne fait tourner aucune suite
- Implemented by: `harness/acceptance/check_levels_test.go`

**NIV-002 Une suppression seule sélectionne la suite**
- Étant donné le même dépôt et un commit qui ne fait que supprimer un fichier des `sources` d'une suite
- Quand on lance `mise run check normal`
- Alors cette suite tourne
- Implemented by: `harness/acceptance/check_levels_test.go`

**NIV-003 `check full` joue tout, même ce qui vient de passer**
- Étant donné le même dépôt, sans commit depuis `CHECK_BASE`, juste après un `check full` réussi
- Quand on relance `mise run check full`
- Alors chaque suite retourne, une suite en échec n'empêche pas les suivantes, et la commande sort en échec
- Implemented by: `harness/acceptance/check_levels_test.go`

**NIV-004 `check normal` refuse de juger ce qu'il ne peut pas voir**
- Étant donné le même dépôt
- Quand on lance `mise run check normal` avec un fichier suivi modifié non commité, ou un `CHECK_BASE` irrésolu
- Alors la commande sort en échec sans lancer de suite
- Implemented by: `harness/acceptance/check_levels_test.go`

**NIV-005 `--plan` annonce ce que la passe jouerait, sans rien lancer**
- Étant donné le dépôt de NIV-001 et son commit
- Quand on lance `mise run check normal --plan`, puis `mise run check normal`
- Alors le plan nomme exactement les suites lancées ensuite et ne lance ni suite ni démarrage
- Implemented by: `harness/acceptance/check_levels_test.go`

**NIV-006 Ce qu'une suite demande ne démarre que si elle est choisie, et s'arrête toujours**
- Étant donné le dépôt de NIV-001, dont la seconde suite dépend d'une tâche de démarrage
- Quand on lance `mise run check normal`
- Alors le démarrage ne tourne que si la seconde suite est choisie, avant elle, et est arrêté à la fin, succès ou échec
- Implemented by: `harness/acceptance/check_levels_test.go`

**NIV-007 La pile d'une passe ne dépend pas de l'environnement de l'appelant**
- Étant donné un dépôt dont le démarrage lit une variable qui choisit un service payant
- Quand on lance `mise run check normal` avec cette variable exportée sur la valeur payante
- Alors le démarrage reçoit la valeur factice
- Implemented by: `harness/acceptance/check_levels_test.go`

**NIV-008 L'audit refuse un dépôt dont une suite échappe aux niveaux**
- Étant donné un dépôt construit depuis les gabarits, qui passe l'audit
- Quand on lance `harness local tooling --repo .`
- Alors l'audit échoue si une tâche requise n'est ni dans `CHECK_TASKS` ni dans un hook pre-commit, si une tâche de `CHECK_TASKS` n'a aucune `source`, ou si elle nomme une tâche inexistante
- Implemented by: `harness/acceptance/tooling_levels_test.go`

## `claude/docs/specs/2026-12-10-regles-hors-de-claude-design.md`

**HOR-010 Un dépôt construit depuis les gabarits passe l'audit sans exception**
- Given un dépôt jetable construit depuis les gabarits de `repo-tooling`, sans tâche écrite à la main
- When on lance `harness local tooling --repo .`
- Then l'audit sort en succès et aucune ligne n'est `ACCEPTED`
- Implemented by: `harness/acceptance/tooling_levels_test.go`
- Replaces: NIV-009

## `claude/docs/specs/2026-12-10-resume-de-check-design.md`

**RES-001 Une suite en échec est nommée, et le code de sortie de la passe ne change pas**
- Given un dépôt jetable construit depuis les gabarits, avec deux suites dont la première échoue, et `harness` sur le `PATH`
- When on lance `mise run check full`
- Then la sortie standard contient une ligne par suite, avec son statut (`failed` pour la première, `passed` pour la seconde) ; la ligne de la suite en échec porte son code de sortie et précède celle de la suite réussie ; la commande sort en échec, comme sans résumé
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-002 Une passe verte est résumée, et ne joue que les suites sélectionnées**
- Given le même dépôt, et un commit qui ne touche que les `sources` de la première suite
- When on lance `mise run check normal`
- Then la commande sort en succès ; le résumé liste la première suite en `passed` ; la seconde, non sélectionnée, n'y figure pas ; la ligne de total dit que la passe a réussi
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-003 Une passe qui ne sélectionne rien le dit**
- Given le même dépôt, et un commit qui ne touche aucune `source`
- When on lance `mise run check normal`
- Then la commande sort en succès ; le résumé dit qu'aucune tâche n'a tourné et ne liste aucune suite
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-004 Une dépendance est marquée comme telle**
- Given le même dépôt, dont la seconde suite dépend d'une tâche de démarrage absente de `CHECK_TASKS`
- When on lance `mise run check full`
- Then la ligne de la tâche de démarrage est marquée `dependency`, celles des suites ne le sont pas
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-005 `GITHUB_STEP_SUMMARY` reçoit un tableau Markdown**
- Given le dépôt de RES-001, et `GITHUB_STEP_SUMMARY` qui nomme un fichier
- When on lance `mise run check full`
- Then le fichier contient un titre qui nomme le niveau `full` et un tableau d'en-tête `Suite | Result | Duration` ; le tableau a une ligne par tâche, la suite en échec marquée `failed` ; ce qui était déjà dans le fichier est conservé ; sans `GITHUB_STEP_SUMMARY`, aucun fichier n'est écrit
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-006 L'annotation `::error` n'apparaît que sous GitHub Actions**
- Given le dépôt de RES-001
- When on lance `mise run check full` avec `GITHUB_ACTIONS=true`, puis sans
- Then avec : une ligne `::error title=check full::suite-a failed (exit 1, …)` pour la suite en échec, aucune pour la réussie ; sans : aucune ligne `::error`
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-007 Sans `harness`, la passe échoue au contrôle des critères**
- Given le dépôt de RES-001, `harness` absent du `PATH` et pas de `CHECK_HARNESS`
- When on lance `mise run check full`, puis `mise run check normal` sur un commit qui ne fait échouer aucune suite
- Then les deux commandes sortent en échec et la sortie nomme `harness`
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-008 Le rapport temporaire est supprimé**
- Given le dépôt de RES-001, avec un `TMPDIR` vide qui lui est propre
- When on lance `mise run check full` (échec), puis `mise run check normal` (succès)
- Then le `TMPDIR` est vide après chacune
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-009 `lite` et `--plan` ne produisent pas de résumé**
- Given le dépôt de RES-001, avec `GITHUB_STEP_SUMMARY`
- When on lance `mise run check lite`, puis `mise run check normal --plan`
- Then ni la sortie ni le fichier de `GITHUB_STEP_SUMMARY` ne contiennent de résumé
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-010 Un rapport illisible fait échouer le résumé, pas la passe**
- Given un fichier qui n'est pas un rapport (JSON invalide, ou un rapport sans liste de tâches), ou qui n'existe pas
- When on lance `harness check summary --report <fichier> --level full`
- Then la commande sort avec un code non nul ; la sortie d'erreur nomme le fichier et la raison ; la sortie standard est vide
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-011 Durées lisibles, échecs d'abord, statut inconnu conservé**
- Given un rapport avec des tâches de 400 ms, 194 s et 4 s, une en échec placée la dernière, une `cancelled` et une dont le statut est `exotic`
- When on lance `harness check summary --report <fichier> --level full`
- Then les durées s'écrivent `0.4s`, `3m14s` et `4.0s` ; la tâche en échec est la première ligne ; le statut `exotic` est imprimé tel quel ; la commande sort avec le code 0
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-012 Sous GitLab CI, un rapport JUnit a un cas par tâche et un échec sur la tâche en échec**
- Given le dépôt de RES-001, `GITLAB_CI=true`
- When on lance `mise run check full` avec une suite qui échoue
- Then `.tdd/check-report/check.xml` existe, XML bien formé, avec une `testsuite` nommée `check full` ; elle a un `testcase` par tâche du rapport, et un `failure message="exit 1"` sur la suite en échec seulement ; le tableau de texte est aussi sur la sortie standard ; la passe sort en échec
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-013 Pas de JUnit hors GitLab CI, sauf demande explicite**
- Given le dépôt de RES-001
- When on lance `mise run check full` sans `GITLAB_CI` (puis avec `GITHUB_ACTIONS=true`), puis avec `CHECK_JUNIT=<chemin>`, puis `harness check summary --junit <chemin>`
- Then sans demande, `.tdd/check-report/check.xml` n'existe pas ; avec `CHECK_JUNIT` ou `--junit`, le fichier est écrit à ce chemin (dossier créé), et pas au défaut
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-014 Le JUnit est échappé et garde le statut de mise**
- Given un rapport dont une tâche s'appelle `lint & <fmt>`, une est `failed` (exit 2) et une `not_run`
- When on lance `harness check summary --junit <chemin>`
- Then le fichier est du XML bien formé où le nom de la première tâche est relu à l'identique, avec `time="0.400"` ; la tâche en échec a `failure message="exit 2"` ; la tâche `not_run` a `skipped message="not_run"`
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-015 Un JUnit laissé par une passe précédente ne salit pas l'arbre**
- Given le dépôt de RES-001, `GITLAB_CI=true`, un commit qui touche la première suite
- When on lance `mise run check normal` deux fois de suite
- Then les deux passes réussissent (la seconde ne refuse pas un arbre sale) et le fichier existe
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-016 Chaque passe a un dossier de rapports neuf, que les suites voient**
- Given le dépôt de RES-001, et un fichier `stale.xml` laissé par une passe précédente dans `.tdd/check-report`, le dossier par défaut, sans marqueur
- When on lance `mise run check full`, puis avec `CHECK_REPORT_DIR=<autre chemin>`, puis `mise run check lite`
- Then une suite voit `CHECK_REPORT_DIR` égal au chemin absolu de `.tdd/check-report`, et `stale.xml` a disparu ; `git status --porcelain` reste vide ; avec la variable, la suite voit ce chemin et le dossier existe ; `lite` ne lance aucune suite
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-017 Le test en échec est nommé sous sa suite, dans le résumé GitHub et en annotation**
- Given le dépôt de RES-001, dont la première suite échoue après avoir écrit un JUnit avec un test en échec, la seconde un JUnit sans échec, `GITHUB_ACTIONS=true` et `GITHUB_STEP_SUMMARY`
- When on lance `mise run check full`
- Then sur la sortie standard, la ligne de la suite en échec est suivie de `FAIL classe › nom (durée)` puis du début du message ; les lignes des suites portent leur décompte (`2 tests, 1 failed`, `1 test`) ; le fichier de `GITHUB_STEP_SUMMARY` a une section `Failed tests of <suite>` avec le test dans un `<details>` ; une annotation `::error file=…,line=…` nomme le test ; la passe sort en échec
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-018 Une suite en échec sans fichier de rapport le dit**
- Given le dépôt de RES-001, dont la seconde suite écrit un JUnit et la première, en échec, n'en écrit pas
- When on lance `mise run check full`
- Then la ligne de la première suite est suivie de `no test report: see the log`
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-019 Un fichier mal formé est une ligne d'avertissement, les autres restent**
- Given le dépôt de RES-001, dont une suite écrit un JUnit valide avec un test en échec, une autre un fichier tronqué
- When on lance `mise run check full`
- Then une seule ligne `warning: <fichier>: …` nomme le fichier tronqué ; le test en échec du fichier valide est rendu ; la passe sort en échec
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-020 Sans fichier de rapport, le résumé reste au niveau des suites**
- Given le dépôt de RES-001, dont aucune suite n'écrit de rapport
- When on lance `mise run check full` avec une suite qui échoue
- Then la sortie ne contient ni `no test report`, ni décompte de tests, ni `warning`
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-021 Un fichier est attribué par son nom, les autres sont rangés à part**
- Given le dépôt de RES-001, dont une suite écrit `suite-a-chromium.xml` et l'autre `elsewhere.xml`
- When on lance `mise run check full`
- Then les tests de `suite-a-chromium.xml` sont sous `suite-a` ; ceux d'`elsewhere.xml` figurent sur une ligne `other reports: …` et ne sont comptés pour aucune suite
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-022 Le JUnit du niveau suite est dans le dossier des rapports, avec ceux des suites**
- Given le dépôt de RES-001, `GITLAB_CI=true`, `CHECK_REPORT_DIR` vers un dossier, et une suite qui y écrit un JUnit
- When on lance `mise run check full`
- Then le dossier contient le fichier de la suite et `check.xml` (testsuite `check full`) ; `.tdd/check-junit.xml` n'est pas écrit
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-023 Une suite en échec sans rapport montre la fin de sa propre sortie, et rien de celle d'une autre**
- Given le dépôt de RES-001, hors terminal, dont les deux suites impriment quarante lignes (stdout, puis une dernière sur stderr, la dernière ligne de stdout en couleur) et dont la première échoue sans JUnit ; `GITHUB_STEP_SUMMARY`
- When on lance `mise run check full`
- Then sous la ligne de la première suite : `last 30 lines of its output:` puis ses 30 dernières lignes, sans séquence d'échappement, la ligne de stderr en dernier ; aucune ligne de la seconde suite n'y figure, et la suite réussie n'a pas de fin de sortie ; la sortie des suites est toujours affichée au fur et à mesure ; le résumé de job a un `<details>` « Output of <suite> » avec ces lignes ; la passe sort en échec
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-024 Pas de fin de sortie quand le rapport nomme les tests en échec**
- Given le dépôt de RES-001, dont la première suite échoue en imprimant une ligne
- When on lance `mise run check full` avec un JUnit qui nomme un test en échec, puis avec un JUnit sans échec
- Then dans le premier cas, la liste des tests en échec est montrée et aucune fin de sortie ; dans le second, `no failed test in the report` est suivi de la fin de sortie
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-025 Le JUnit du niveau suite porte la fin de la sortie, et la passe garde sortie et code**
- Given le dépôt de RES-001, `GITLAB_CI=true`, `CHECK_REPORT_DIR`, une suite qui échoue en imprimant une ligne
- When on lance `mise run check full`, puis sans échec
- Then `check.xml` a, pour cette suite, `<failure message="exit 1">` dont le corps est la ligne ; `check.log` du dossier contient la sortie de la passe, avec les lignes de tâche ; la sortie standard montre la ligne au fur et à mesure et la passe sort en échec ; la passe verte sort en succès et sans fin de sortie
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-026 Attribution et fin de sortie, au niveau du binaire**
- Given un rapport avec une suite en échec et un journal où une dépendance s'intercale entre deux lignes de tâche de la suite, avec une ligne très longue, des couleurs et le reste de mise après `Finished in`
- When on lance `harness check summary --log <journal> --tail 3`
- Then les trois dernières lignes de la suite sont citées, sans la sortie de la dépendance ni le reste de mise ; la ligne très longue est coupée avec `…` ; une suite sans sortie n'a pas de fin de sortie
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-027 Une passe ne supprime jamais ce qu'elle n'a pas écrit**
- Given le dépôt de RES-001, et `CHECK_REPORT_DIR` qui nomme un dossier contenant un `x.xml` et un `check.log` qui ne sont pas de la passe, sans marqueur
- When on lance `mise run check full` avec une suite qui échoue
- Then `x.xml` et `check.log` existent encore, inchangés ; les suites voient `CHECK_REPORT_DIR` vide ; une seule ligne `check: no test reports` est écrite sur la sortie d'erreur, le tableau des suites est imprimé, et la passe sort en échec ; un dossier vide est adopté (un JUnit de suite y est écrit), puis nettoyé par la passe suivante
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-028 La mécanique du résumé ne change jamais l'état de la passe**
- Given le dépôt de RES-001, et soit un `CHECK_REPORT_DIR` sous un fichier ordinaire, soit un `mktemp` qui échoue, soit les deux
- When on lance `mise run check full`, une suite en échec, puis aucune
- Then l'état de la passe est celui des suites (échec, puis succès) et chaque suite a tourné ; une ligne `check: no …` sur la sortie d'erreur dit que le résumé, ou les rapports de tests, sont désactivés
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-029 Les bornes du résumé**
- Given des rapports qui valent des lignes de plusieurs mégaoctets, des milliers de suites en échec, 3 suites en échec avec 12 tests en échec, des durées `Inf` ou négatives, un fichier JUnit au-delà de la borne de lecture
- When le résumé est rendu (tests unitaires du domaine, de `app/check` et de l'adaptateur de fichiers)
- Then aucune ligne citée ne dépasse 300 caractères, le Markdown reste sous 800 Kio avec sa note, sans bloc coupé en deux ; il y a dix annotations `::error` au plus, les 3 suites d'abord puis 7 tests, et un `::warning` qui annonce 5 échecs non annotés ; les durées illisibles valent 0 ; le fichier trop gros donne une ligne `warning:` et sa suite garde sa ligne de niveau suite ; seule la fin d'un journal trop gros est lue
- Implemented by: `harness/internal/domain/checkreport/checkreport_test.go`, `harness/internal/domain/checkreport/log_test.go`, `harness/internal/domain/testreport/testreport_test.go`, `harness/internal/app/check/summary_test.go`, `harness/internal/adapters/fsys/files_test.go`

**RES-030 La commande du harnais est `CHECK_HARNESS`, et son échec fait échouer la passe**
- Given le dépôt de RES-001, un `harness` sur le PATH qui échoue, et un `CHECK_HARNESS` qui nomme soit un enregistreur d'arguments, soit un fichier absent
- When on lance `mise run check full`, une suite en échec puis aucune
- Then sans `CHECK_HARNESS`, le `harness` du PATH qui échoue fait échouer la passe, même quand les suites passent ; avec `CHECK_HARNESS`, la commande est lancée à la place de celui du PATH, avec `check summary --report … --level full` ; un `CHECK_HARNESS` introuvable fait échouer la passe, et la sortie le nomme ; ce dépôt nomme dans son `[env]` son binaire `.tdd/harness` et `setup`, dont `check` dépend, le construit : le résumé ne dépend pas de la sélection des suites
- Implemented by: `harness/acceptance/check_summary_test.go`

**RES-031 Le tableau Markdown compte les tests de chaque suite**
- Given une passe dont les suites écrivent du JUnit dans `CHECK_REPORT_DIR`, et `GITHUB_STEP_SUMMARY`
- When le résumé est rendu
- Then le tableau a une colonne `Tests` : `2 tests, 1 failed` pour une suite en échec, `1 test` pour une suite verte, vide pour une suite sans JUnit ; le tableau texte donne déjà ces comptes ; les suites `test:go`, `test:hooks` et `test:dotfiles` de ce dépôt copient leur JUnit dans `CHECK_REPORT_DIR`, sans changer leur état ; la CI du dépôt envoie le dossier, avec `check.xml`, en artefact `check-report`
- Implemented by: `harness/acceptance/check_summary_test.go`, `harness/internal/domain/checkreport/checkreport_test.go`

## `claude/docs/specs/2026-12-11-registre-criteres-design.md`

**CRT-001 Un critère défini hors du registre fait échouer**
- Given une spec (ou un plan) qui définit `### ABC-001 — titre` sous `## Critères d'acceptation`, et un `TESTS.md` sans entrée `ABC-001`
- When on lance `harness criteria --repo .`
- Then le code de sortie est 1 et une ligne nomme `ABC-001` et le fichier qui le définit
- Implemented by: `harness/acceptance/criteria_test.go`

**CRT-002 Un critère remplacé est accepté**
- Given le dépôt de CRT-001, où l'entrée prouvée `ABC-002` porte `- Replaces: ABC-001`
- When on lance `harness criteria --repo .`
- Then le code de sortie est 0
- Implemented by: `harness/acceptance/criteria_test.go`

**CRT-003 Une entrée sans preuve nommée fait échouer**
- Given une entrée `ABC-001` sans ligne `Implemented by:`, ou avec une ligne vide
- When on lance `harness criteria --repo .`
- Then le code de sortie est 1 et une ligne nomme `ABC-001` et `TESTS.md` avec le numéro de ligne de l'entrée
- Implemented by: `harness/acceptance/criteria_test.go`

**CRT-004 Une preuve nommée doit exister et citer l'entrée**
- Given l'entrée `ABC-001` avec `- Implemented by: tests/a_test.go`
- When on lance `harness criteria --repo .`
- Then fichier non suivi : 1 et le chemin nommé ; suivi sans `[ABC-001]` : 1, chemin et ID nommés ; suivi et cité : 0
- Implemented by: `harness/acceptance/criteria_test.go`

**CRT-005 Une citation orpheline fait échouer**
- Given une entrée prouvée `ABC-001` et un fichier suivi qui cite `[ABC-099]`, absent du registre
- When on lance `harness criteria --repo .`
- Then 1, et une ligne nomme le fichier et `ABC-099` ; rien dans un `.md`, ni pour un préfixe inconnu du registre
- Implemented by: `harness/acceptance/criteria_test.go`

**CRT-006 Un dépôt sans critère passe, un dépôt sans registre échoue**
- Given un dépôt git jetable
- When on lance `harness criteria --repo .`
- Then sans registre ni critère : 0 ; un critère sans `TESTS.md` : 1 ; hors d'un dépôt git : 2
- Implemented by: `harness/acceptance/criteria_test.go`

**CRT-007 `--base` ne rapporte que ce que le diff touche**
- Given une violation dans A au commit de base, puis un commit qui en ajoute une dans B
- When on lance `harness criteria --repo . --base <base>`, puis sans `--base`
- Then avec `--base` B seul, sans `--base` A et B ; un commit qui retire `[ABC-001]` d'une preuve est rapporté avec `--base`
- Implemented by: `harness/acceptance/criteria_test.go`

**CRT-009 Le registre incohérent fait échouer**
- Given un `TESTS.md` par ailleurs conforme
- When on lance `harness criteria --repo .`
- Then 1 et l'ID nommé si un ID est défini deux fois, s'il est à la fois entrée et remplacé, ou si `Implemented by:` nomme un dossier
- Implemented by: `harness/acceptance/criteria_test.go`

**CRT-008 `check` joue le contrôle à `normal` et à `full`, pas à `lite`**
- Given un dépôt jetable outillé avec le gabarit `mise-tasks/check`, des suites qui passent, et une citation orpheline commise
- When on lance `mise run check normal`, `mise run check full` et `mise run check lite`
- Then `normal` et `full` échouent et la sortie nomme l'ID orphelin ; `lite` ne joue pas le contrôle
- Implemented by: `harness/acceptance/criteria_check_test.go`

## `claude/docs/specs/2026-12-11-harnais-socle-poste-par-dessus-design.md`

**SEP-001 La partie harnais se pose seule**
- Given un `HOME` jetable dont le dossier de configuration de mise ne contient que `conf.d/harness.toml` et `claude/`
- When on lance `mise dot apply`
- Then `settings.json` porte les hooks du harnais sans `ANTHROPIC_BASE_URL`, les skills sont liés, `CLAUDE.md` et `agents` existent, ni RTK.md ni `~/.config/rtk` n'existent, `mise ls` ne nomme que les outils de `conf.d/harness.toml`
- Implemented by: `.config/tests/dotfiles.bats`
- Replaces: AGT-001, AGT-004

**SEP-002 Le poste garde ce qu'il avait**
- Given un `HOME` jetable dont le dossier de configuration de mise est ce dépôt entier
- When on lance `mise dot apply`
- Then `settings.json` est celui du poste (avec `ANTHROPIC_BASE_URL`), `RTK.md` et `~/.config/rtk/config.toml` existent, les skills sont liés, `mise ls` nomme les outils des deux fichiers
- Implemented by: `.config/tests/dotfiles.bats`
- Replaces: AGT-002

**SEP-003 Les deux `settings.json` portent les mêmes gardes**
- Given `claude/settings.json` et `claude/settings.harness.json`
- When on compare leurs hooks `harness hook …` et leur `permissions.deny`
- Then les hooks du harnais et `permissions.deny` sont les mêmes, et `settings.harness.json` ne nomme ni rtk ni `ANTHROPIC_BASE_URL`
- Implemented by: `.config/tests/dotfiles.bats`
- Replaces: AGT-003

**SEP-004 Un skill sans lien dans la partie harnais est refusé**
- Given une copie du dépôt où un dossier de `claude/skills` n'a pas d'entrée `[dotfiles]` dans `conf.d/harness.toml`
- When on lance `harness lint claude`
- Then la commande échoue et nomme le skill, repasse une fois l'entrée rétablie, et échoue si une source de `config.toml` n'existe pas
- Implemented by: `harness/acceptance/lint_claude_test.go`

**SEP-005 La note de recherche se tait sans Semble**
- Given un appel `Grep` dont le motif se lit comme une question sur le code
- When le hook `search-hint` le juge
- Then avec `semble` sur le `PATH` la réponse porte la note, sans `semble` aucune note, et l'appel est autorisé dans les deux cas
- Implemented by: `harness/acceptance/search_hint_semble_test.go`

**SEP-006 L'image porte le harnais et rien du poste**
- Given l'image construite depuis `docker/agent/Dockerfile`
- When on y lance des commandes
- Then utilisateur non root, `claude`/`harness`/`mise`/`gh`/`glab`/`git` démarrent, `settings.json` porte les hooks du harnais, `semble`/`rtk`/`fnox` absents, `mise ls --missing` vide, libc musl
- Implemented by: `.github/workflows/agent-image.yml`

**SEP-007 Un dépôt monté apporte ses outils**
- Given l'image, et un dossier monté sur `/workspace` dont le `mise.toml` déclare un outil absent de l'image
- When on y lance `mise install`, puis l'outil
- Then l'outil démarre, et avant `mise install` il est introuvable
- Implemented by: `.github/workflows/agent-image.yml`

## `claude/docs/specs/2026-11-10-harnais-deterministe-design.md`

**LOC-001 Un hôte déclaré en local donne son outil de forge**
- Étant donné un dépôt dont `origin` est `https://forge.exemple.test/groupe/depot.git` et un `forges` local contenant `forge.exemple.test glab`
- Quand `harness local forge --repo <dépôt>` est lancé
- Alors la sortie est `glab` et le code de sortie est 0
- Implemented by: `harness/acceptance/local_test.go`

**LOC-002 Sans fichier local, seuls les hôtes publics sont connus**
- Étant donné un dossier local vide (`CLAUDE_LOCAL_DIR`)
- Quand `harness local forge --repo <dépôt>` est lancé
- Alors github.com donne `gh`, gitlab.com donne `glab` (code 0), un hôte inconnu donne le code 1 et `hôte forge.exemple.test inconnu`
- Implemented by: `harness/acceptance/local_test.go`

**LOC-003 Un cas réel local affine une règle sans être versionné**
- Étant donné un `cas-reels.md` local contenant une ligne qui nomme `PRV-015`
- Quand `harness local cas-reels PRV-015` est lancé
- Alors la sortie contient la ligne qui nomme `PRV-015` (code 0) ; sans fichier, sortie vide et code 0
- Implemented by: `harness/acceptance/local_test.go`

## `claude/docs/specs/2026-11-13-fusion-de-pile-design.md`, `claude/docs/specs/2026-11-13-recherche-semble-design.md`

**FUS-001 Une pile se fusionne du bas vers le haut et la branche par défaut porte le code du haut**
- Given une pile de trois MR ouvertes a <- b <- c, au pipeline vert
- When `harness merge-stack 3` est lancé
- Then les trois MR sont fusionnées, l'arbre de `main` est celui du haut de la pile, sortie `TREE IDENTICAL`, `CHECKS PASS main`, `PASS`, code 0
- Implemented by: `claude/hooks/tests/merge-stack.bats`

**FUS-002 Une MR seule se fusionne sans celles du dessus**
- Given la même pile
- When `harness merge-stack a` est lancé
- Then seule la MR du bas est fusionnée, `main` porte la branche `a`, sortie `PASS`
- Implemented by: `claude/hooks/tests/merge-stack.bats`

**FUS-003 Rien n'est fusionné tant qu'une MR de la pile n'est pas prête**
- Given la même pile, avec soit un pipeline rouge au milieu, soit un commit sur `main` absent de la pile
- When `harness merge-stack 3` est lancé
- Then la sortie nomme l'obstacle (`CHECKS FAIL #2` ou `OUTDATED #1`), `FAIL nothing merged`, code 1, aucune MR fusionnée
- Implemented by: `claude/hooks/tests/merge-stack.bats`

**FUS-004 La fusion s'arrête à la MR qui résiste et dit ce qui reste**
- Given la même pile, dont la forge refuse de fusionner la MR du milieu
- When `harness merge-stack 3` est lancé
- Then `STOPPED #2`, `MERGED: #1`, `REMAINING: #2 #3`, `FAIL stack partly merged`, code 1
- Implemented by: `claude/hooks/tests/merge-stack.bats`

**FUS-005 Une branche par défaut qui n'est pas le code du haut de la pile est signalée**
- Given la même pile, et un tiers qui pousse un commit sur `main` pendant la fusion
- When `harness merge-stack 3` est lancé
- Then `TREE DIFFERS` avec le fichier en écart, `FAIL stack merged, main differs from the top of the stack`, code 1
- Implemented by: `claude/hooks/tests/merge-stack.bats`

**FUS-006 Une branche par défaut rouge après la fusion est signalée**
- Given la même pile, et un pipeline de `main` qui échoue sur le commit fusionné
- When `harness merge-stack 3` est lancé
- Then `TREE IDENTICAL` puis `CHECKS FAIL main`, `FAIL stack merged, main is red`, code 1
- Implemented by: `claude/hooks/tests/merge-stack.bats`

**FUS-007 Sans pipeline, la commande de validation fait foi**
- Given la même pile, sur un dépôt dont `main` n'a aucun pipeline
- When `harness merge-stack 3` est lancé avec `--validate '<commande>'`, puis sans
- Then commande qui réussit : `VALIDATION PASS`, `PASS`, code 0 ; qui échoue : `VALIDATION FAIL`, `FAIL stack merged, main is red` ; sans commande : `CHECKS NONE`, `FAIL stack merged, main not verified`
- Implemented by: `claude/hooks/tests/merge-stack.bats`

**FUS-008 Un essai à blanc vérifie la pile sans rien fusionner**
- Given la même pile
- When `harness merge-stack --dry-run 3` est lancé
- Then `READY`, `PASS nothing merged (dry run)`, code 0, rien de fusionné
- Implemented by: `claude/hooks/tests/merge-stack.bats`

**FUS-009 Fusionner une pile passe par l'accord de l'utilisateur**
- Given le hook `never-merge`
- When il juge un appel Bash
- Then `harness merge-stack` reçoit `ask`, `--dry-run` passe, `gh pr merge` et `glab mr merge` reçoivent `deny`
- Implemented by: `claude/hooks/tests/never-merge-stack.bats`

**RCH-001 Une recherche qui se lit comme une question passe avec un rappel de Semble**
- Given un appel Grep ou Bash dont le motif se lit comme une question
- When le hook `search-hint` le juge
- Then `additionalContext` nomme `semble search`, sans `permissionDecision`
- Implemented by: `claude/hooks/tests/search-hint.bats`

**RCH-002 Une recherche exacte passe en silence**
- Given un appel Grep ou Bash dont le motif est exact (identifiant, `git log`)
- When le hook `search-hint` le juge
- Then il n'écrit rien et sort à 0
- Implemented by: `claude/hooks/tests/search-hint.bats`

## `claude/docs/specs/2026-11-16-couverture-de-frontiere-design.md`

**COV-001 Un bloc Go jamais exécuté fait échouer la porte**
- Étant donné un dépôt Go dont le profil porte un bloc à compteur 0 et les autres positifs
- Quand `harness gate coverage` est lancé avec ce profil
- Alors `UNCOVERED` nomme le fichier et les lignes, `FAIL` ; tout positif : `PASS` et `ERROR RETURNS IGNORED 0` ; un bloc sans instruction n'est pas jugé
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-002 Une ligne ou une branche Python jamais exécutée fait échouer la porte**
- Étant donné un fichier Python et un rapport LCOV avec des lignes à 0 qui se suivent et une branche jamais prise sur une ligne exécutée
- Quand `harness gate coverage` est lancé avec ce rapport
- Alors une seule ligne `UNCOVERED` pour l'intervalle, `UNCOVERED BRANCH` pour la ligne exécutée, `FAIL`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-003 Les rapports de plusieurs suites se complètent**
- Étant donné deux rapports et trois blocs : exécuté dans le premier seulement, dans le second seulement, à 0 dans les deux
- Quand `harness gate coverage` est lancé avec `--coverage` deux fois
- Alors seul le troisième bloc est `UNCOVERED`, `FAIL`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-004 Une remontée d'erreur Go est écartée et comptée**
- Étant donné deux blocs jamais exécutés : `if err != nil { return }` et `if rc != 0 { return }`
- Quand `harness gate coverage` est lancé
- Alors le premier est écarté (`ERROR RETURNS IGNORED 1`), le second est `UNCOVERED`, `FAIL`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-005 Une exception écrite est acceptée, une exception périmée fait échouer**
- Étant donné un bloc jamais exécuté et une entrée `COVERAGE.md` pour son fichier
- Quand `harness gate coverage` est lancé
- Alors `ACCEPTED` avec fichier, lignes et raison, `PASS` ; si le bloc est exécuté, `STALE EXCEPTION`, `FAIL`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-006 Un fichier Go ou Python que nul rapport ne mesure est signalé**
- Étant donné des fichiers suivis absents de tout rapport : Python de production, Python de test, Go sans fonction, YAML
- Quand `harness gate coverage` est lancé
- Alors `NOT MEASURED` pour le seul fichier de production, `NOT JUDGED` compte le YAML, `FAIL` ; avec une entrée `fichier entier` : `ACCEPTED`, `PASS`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-007 Un rapport non écrit ou une suite en échec ne passent pas**
- Étant donné un rapport resté d'une exécution précédente, tout couvert
- Quand `harness gate coverage` est lancé avec une tâche qui ne l'écrit pas, puis avec une tâche qui l'écrit et échoue
- Alors `COVERAGE missing` puis `TASK FAILED`, chaque fois `FAIL`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-008 `# pragma: no cover` est refusé**
- Étant donné un fichier Python avec `# pragma: no cover` et `# pragma: no branch`, tout le mesuré couvert
- Quand `harness gate coverage` est lancé
- Alors `PRAGMA` nomme le fichier et chacune des deux lignes, `FAIL`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-009 `--baseline` écrit la dette de départ**
- Étant donné un dépôt avec deux blocs jamais exécutés et sans `COVERAGE.md`
- Quand `harness gate coverage --baseline` est lancé, puis sans l'option
- Alors `COVERAGE.md` porte une entrée `dette initiale` par bloc, `PASS` ; le second lancement imprime `ACCEPTED` pour chacun, `PASS`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-010 Un `return` qui avale l'erreur est jugé**
- Étant donné deux blocs `if err != nil { return }` : l'un rend l'erreur testée, l'autre ne la nomme pas
- Quand `harness gate coverage` est lancé
- Alors le premier est écarté (`ERROR RETURNS IGNORED 1`), le second est `UNCOVERED`, `FAIL`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-011 Les écritures de pragma que coverage.py reconnaît sont refusées**
- Étant donné un fichier Python avec `# pragma no cover`, `# PRAGMA: NO COVER`, `#  pragma:no branch`
- Quand `harness gate coverage` est lancé
- Alors `PRAGMA` nomme le fichier et chacune des trois lignes, `FAIL`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-012 Un fichier Go dont les fonctions sont vides est mesuré**
- Étant donné un fichier Go dont la seule fonction a un corps vide et un profil à un seul bloc sans instruction
- Quand `harness gate coverage` est lancé avec ce profil
- Alors aucune ligne `NOT MEASURED` ni `UNCOVERED`, `PASS`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-013 Une clé d'exclusion dans `.coveragerc` est refusée**
- Étant donné un `.coveragerc` suivi dont `[report]` porte `exclude_lines` et `partial_branches_always`
- Quand `harness gate coverage` est lancé
- Alors `PRAGMA` nomme `.coveragerc` et chaque ligne, `FAIL` ; avec la seule section `[run]` : aucun `PRAGMA`, `PASS`
- Implemented by: `harness/acceptance/couverture_test.go`

**COV-014 Les autres fichiers de configuration de coverage.py sont lus**
- Étant donné `pyproject.toml` (`exclude_also`), `setup.cfg` (`partial_branches`) et `tox.ini` (`partial_also`) suivis
- Quand `harness gate coverage` est lancé
- Alors `PRAGMA` nomme chaque fichier et sa ligne, `FAIL` ; sans table `tool.coverage` ni autres fichiers : aucun `PRAGMA`, `PASS`
- Implemented by: `harness/acceptance/couverture_test.go`

## `claude/docs/specs/2026-11-27-monorepo-design.md`, `claude/docs/specs/2026-11-30-lint-prek-design.md`

**MNR-001 `harness local stack` nomme la pile de chaque service d'un monorepo**
- Étant donné un dépôt jetable avec `monorepo_root = true` et `config_roots` (service Go, service Python, chart)
- Quand on lance `harness local stack --repo <dépôt>`
- Alors la sortie est exactement `services/a stack=stack-go-app image=yes`, `services/b stack=stack-py-app image=no`, `charts/c stack=none`, et la commande réussit
- Implemented by: `harness/acceptance/local_stack_test.go`

**MNR-002 `harness local stack` garde le comportement d'un dépôt simple**
- Étant donné un dépôt jetable sans `monorepo_root`, avec `go.mod` et `internal/` à la racine
- Quand on lance `harness local stack --repo <dépôt>`
- Alors la sortie est exactement `. stack=stack-go-app image=no` ; `monorepo_root` sans `config_roots` ou avec un dossier absent sort en erreur sur stderr
- Implemented by: `harness/acceptance/local_stack_test.go`

**MNR-004 `mise run check` à la racine d'un monorepo lance la mutation de chaque service**
- Étant donné un dépôt jetable construit des gabarits (`monorepo.toml`, un service Go, un service Python, une fonction ajoutée dans chacun)
- Quand on lance `mise run check` à la racine
- Alors succès si les tests unitaires des deux services vérifient leurs résultats, échec si celui du service Python ou celui du service Go ne vérifie pas le résultat
- Implemented by: `harness/acceptance/monorepo_tooling_test.go`

**PRK-001 Le lint d'un dépôt construit depuis les gabarits valide la config Renovate sans Node épinglé**
- Étant donné un dépôt jetable dont `mise.toml`, `.pre-commit-config.yaml` et `renovate.json` viennent des gabarits de `repo-tooling`
- Quand on lance `mise run lint` à la racine
- Alors succès avec le `renovate.json` du gabarit, échec avec une option de type invalide, et le `[tools]` du gabarit ne contient pas `node`
- Implemented by: `harness/acceptance/lint_prek_test.go`

**PRK-002 Le lint d'un service de monorepo ne lance que les hooks du service**
- Étant donné un monorepo jetable construit depuis les gabarits (`monorepo.toml`, un service)
- Quand on lance `mise run lint` dans le dossier du service
- Alors succès sur un service propre, échec avec des espaces en fin de ligne, et le hook `renovate-config-validator` ne s'exécute pas
- Implemented by: `harness/acceptance/lint_prek_test.go`

## `claude/docs/specs/2026-11-27-mutation-outillee-design.md`, `docs/superpowers/plans/2026-11-27-mutation-outillee.md`

**MUT-001 Les commandes de preuve TDD n'existent plus**
- Étant donné le binaire `harness` construit depuis la branche
- Quand on lance `harness gate red`, `green`, `characterize` puis `replay`
- Alors chacune sort avec le code d'une sous-commande inconnue et le dit sur stderr ; `harness gate coverage` reste disponible
- Implemented by: `harness/acceptance/gate_coverage_seul_test.go`

**MUT-002 `mutation:go` échoue sur un mutant Go survivant ou non couvert par un test unitaire**
- Étant donné un dépôt Go jetable avec le fragment `mutation-go.toml` et une fonction ajoutée depuis `MUTATION_BASE`
- Quand on lance `mise run mutation:go`
- Alors échec si le test unitaire n'en vérifie pas le résultat ou si seul un test du binaire compilé l'appelle ; succès si le résultat est vérifié ou si aucun fichier Go n'a changé
- Implemented by: `harness/acceptance/mutation_go_test.go`

**MUT-003 `mutation:py` échoue sur un mutant Python survivant ou non couvert par un test unitaire**
- Étant donné un dépôt Python jetable avec le fragment `mutation-py.toml` et un fichier du paquet modifié depuis `MUTATION_BASE`
- Quand on lance `mise run mutation:py`
- Alors échec si `tests/unit` n'en vérifie pas le résultat ou ne teste aucune fonction du fichier ; succès si les résultats sont vérifiés ou si aucun fichier Python n'a changé
- Implemented by: `harness/acceptance/mutation_py_test.go`

**MUT-004 `mutation:helm:<chart>` échoue sur un mutant Helm survivant ou non rendu**
- Étant donné un chart jetable avec une suite helm-unittest, le fragment `mutation-helm.toml` et un template modifié depuis `MUTATION_BASE`
- Quand on lance `mise run mutation:helm:<chart>`
- Alors échec si la suite ne vérifie pas le champ modifié ou ne rend pas le template ; succès si chaque champ du template modifié est vérifié
- Implemented by: `harness/acceptance/mutation_helm_test.go`

**MUT-005 Le harnais ne déploie plus l'agent `mutant-writer`**
- Étant donné la configuration `[dotfiles]` de la branche
- Quand `test:dotfiles` déploie le harnais dans un HOME jetable
- Alors `mutant-writer.md` n'existe pas, `acceptance-writer.md` et `implementer.md` existent
- Implemented by: `.config/tests/dotfiles.bats`

**MUT-006 `mutation:go` mute le code changé d'un module Go placé dans un sous-répertoire**
- Étant donné un dépôt jetable dont le module Go est dans `svc/`, le fragment `mutation-go.toml` avec `dir = "svc"` et une fonction ajoutée dans `svc/` depuis `MUTATION_BASE`
- Quand on lance `mise run mutation:go`
- Alors échec si le test unitaire ne vérifie pas le résultat, succès s'il le vérifie
- Implemented by: `harness/acceptance/mutation_go_sous_module_test.go`

**MUT-007 `MUTATION_FULL=1` mute tout le code, pas seulement le diff**
- Étant donné pour chacun des fragments Go, Python et Helm, un dépôt jetable dont le code non vérifié est déjà dans `MUTATION_BASE`, sans changement depuis
- Quand on lance la tâche `mutation:*` sans puis avec `MUTATION_FULL=1`
- Alors sans `MUTATION_FULL` succès, avec `MUTATION_FULL=1` échec
- Implemented by: `harness/acceptance/mutation_full_test.go`

## `docs/superpowers/specs/2026-11-06-harness-in-mise-design.md`, `docs/superpowers/specs/2026-12-03-never-merge-api-design.md`, `docs/superpowers/specs/2026-12-03-renovate-unblock-design.md`, `docs/superpowers/specs/2026-12-03-worktree-location-design.md`

**HAR-001 Poste vierge : le harness est posé en liens vers le dépôt**
- Given un `HOME` vide et le dépôt installé comme config globale mise
- When `mise dot apply` est lancé
- Then chaque cible du périmètre existe et se résout vers le fichier ou dossier du dépôt, et `settings.json` est un JSON valide
- Implemented by: `.config/tests/dotfiles.bats`

**HAR-003 Les contenus tiers de `~/.claude` et `~/.config/rtk` restent intacts**
- Given un `HOME` avec `.claude/skills/synced/x/SKILL.md`, un lien `.claude/skills/curl-md` et `.config/rtk/llm-proxy/rtk-proxy.db`
- When `mise dot apply` est lancé
- Then ces trois chemins existent toujours, avec le même contenu et la même cible de lien
- Implemented by: `.config/tests/dotfiles.bats`

**HAR-004 Un skill sans entrée de déploiement fait échouer le contrôle**
- Given le dépôt avec un dossier `claude/skills/<nouveau>/` sans entrée `[dotfiles]`, ou une entrée dont la source n'existe pas
- When le contrôle du harness (`lint claude`) est lancé
- Then il échoue en nommant le skill ou la source en cause ; sur le dépôt cohérent il réussit
- Implemented by: `.config/tests/dotfiles.bats`

**NMA-001 La fusion d'une MR par l'API GitLab est refusée**
- Given une commande Bash `glab api -X PUT projects/1/merge_requests/2/merge` (et variantes de méthode, sans méthode avec merge_when_pipeline_succeeds, chemin encodé)
- When `harness hook never-merge` la juge
- Then la décision est `deny` et le message renvoie à `harness merge-stack`
- Implemented by: `claude/hooks/tests/never-merge-api.bats`

**NMA-002 La fusion d'une PR par l'API REST GitHub est refusée**
- Given une commande Bash `gh api -X PUT repos/o/r/pulls/1/merge` (et variantes : `--method`, `-XPUT`, slash initial, `-R` avant `api`)
- When `harness hook never-merge` la juge
- Then la décision est `deny` et le message renvoie à `harness merge-stack`
- Implemented by: `claude/hooks/tests/never-merge-api.bats`

**NMA-003 La fusion ou la fusion automatique par GraphQL est refusée**
- Given une commande `gh api graphql` avec `mergePullRequest` (`-f`) ou `enablePullRequestAutoMerge` (`-F`), ou `glab api graphql` avec `mergeRequestAccept`
- When `harness hook never-merge` la juge
- Then la décision est `deny`
- Implemented by: `claude/hooks/tests/never-merge-api.bats`

**NMA-004 Les lectures et les autres appels d'API passent**
- Given une commande Bash de lecture ou d'un autre appel d'API (`gh api -X GET .../merge`, `glab api` lecture, fermeture de MR, requête GraphQL de lecture, `gh api --help`)
- When `harness hook never-merge` la juge
- Then aucune décision `deny` n'est rendue
- Implemented by: `claude/hooks/tests/never-merge-api.bats`

**RNV-001 `check` ne lance aucun test avant la fin du lint**
- Given le dépôt, sa tâche `check` et ses tâches `lint` et `test:*`
- When `mise run check` est lancé
- Then aucune tâche `test:*` ne démarre avant la fin de `lint`, et `test:*` et `mutation:*` sont lancées quand `lint` réussit
- Implemented by: `.config/tests/check-order.bats`

**WTL-001 Édition refusée dans un worktree hors de `.claude/worktrees/`**
- Given un dépôt avec `origin` et un worktree lié créé à côté du clone
- When un outil d'édition vise un fichier de ce worktree
- Then refus, le message nomme `<checkout principal>/.claude/worktrees/` et donne une commande `git worktree add` vers ce chemin
- Implemented by: `claude/hooks/tests/worktree-location.bats`

**WTL-002 Commit refusé dans un worktree hors de `.claude/worktrees/`**
- Given le même worktree mal placé
- When `git commit` est lancé depuis ce worktree, ou `git -C <ce worktree> commit` d'ailleurs
- Then refus dans les deux cas, le message nomme `<checkout principal>/.claude/worktrees/`
- Implemented by: `claude/hooks/tests/worktree-location.bats`

**WTL-003 Édition et commit autorisés dans un worktree sous `.claude/worktrees/`**
- Given un dépôt avec `origin` et un worktree lié sous `<checkout principal>/.claude/worktrees/<nom>`
- When un outil d'édition vise un fichier de ce worktree, puis `git commit` est lancé depuis lui
- Then l'édition et le commit sont autorisés
- Implemented by: `claude/hooks/tests/worktree-location.bats`

**WTL-004 Dépôt sans `origin` : emplacement libre**
- Given un dépôt sans remote, avec un worktree lié créé à côté du clone
- When un outil d'édition vise un fichier de ce worktree, puis `git commit` est lancé depuis lui
- Then l'édition et le commit sont autorisés
- Implemented by: `claude/hooks/tests/worktree-location.bats`

**WTL-005 `.claude/worktrees/` ignoré par git après déploiement**
- Given un `HOME` jetable dont `~/.config/git/ignore` contient déjà `**/.claude/settings.local.json`
- When `mise dot apply` est lancé avec ce dépôt comme configuration globale
- Then `git check-ignore` reconnaît `.claude/worktrees/x/f` dans un dépôt neuf et la ligne existante est conservée
- Implemented by: `.config/tests/dotfiles.bats`

**WTL-006 Le refus propose de déplacer le worktree mal placé**
- Given un dépôt avec `origin` et un worktree lié mal placé dont la branche est extraite
- When un outil d'édition vise un fichier de ce worktree
- Then le refus donne la commande `git worktree move <racine du worktree> <checkout principal>/.claude/worktrees/<nom du dossier>`
- Implemented by: `claude/hooks/tests/worktree-location.bats`

## `docs/superpowers/specs/2026-11-19-merge-stack-gitlab-design.md`

**FGL-001 Une pile GitLab se fusionne du bas vers le haut et la cible porte le code du haut**
- Given une pile !1 ← !2 ← !3 sur main, ouvertes, vertes, mergeable, forge glab
- When harness merge-stack 3
- Then MERGED #1, #2, #3 dans l'ordre, MR merged, arbre de main = tête de !3, PASS, code 0
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-002 Une MR GitLab seule se fusionne sans celles du dessus**
- Given la pile de FGL-001
- When harness merge-stack 1
- Then !1 merged, !2 et !3 opened, PASS
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-003 Rien n'est fusionné tant qu'une MR GitLab n'est pas prête**
- Given la pile de FGL-001 avec !2 en pipeline failed, pipeline sur un autre sha, conflits, not_approved, ou main qui a avancé
- When harness merge-stack 3
- Then aucune MR fusionnée, la sortie nomme la MR et la cause, FAIL nothing merged, code 1
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-004 La fusion GitLab est figée sur le sha vérifié et supprime la branche source**
- Given la pile de FGL-001
- When harness merge-stack 3
- Then chaque appel de fusion porte sha = sha de tête lu avant et should_remove_source_branch=true
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-005 La fusion GitLab s'arrête à la MR qui résiste et dit ce qui reste**
- Given la pile de FGL-001 et le faux glab refuse la fusion de !2
- When harness merge-stack 3
- Then STOPPED #2, MERGED: #1, REMAINING: #2 #3, FAIL stack partly merged, code 1
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-006 Après fusion GitLab, une cible qui n'est pas le code du haut est signalée**
- Given la pile de FGL-001 et un commit d'un tiers sur main pendant la fusion
- When harness merge-stack 3
- Then TREE DIFFERS puis FAIL stack merged, main differs from the top of the stack
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-007 Après fusion GitLab, une cible rouge est signalée**
- Given la pile de FGL-001 et le pipeline du commit de fusion sur main en failed
- When harness merge-stack 3
- Then CHECKS FAIL main puis FAIL stack merged, main is red, code 1
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-008 Sans pipeline GitLab, la commande de validation fait foi**
- Given la pile de FGL-001 et aucun pipeline sur main après fusion
- When harness merge-stack --validate <commande> 3 (réussit, échoue, absent)
- Then VALIDATION PASS puis PASS ; VALIDATION FAIL puis FAIL main is red ; CHECKS NONE puis FAIL main not verified
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-009 Un essai à blanc GitLab vérifie la pile sans rien fusionner**
- Given la pile de FGL-001
- When harness merge-stack --dry-run 3
- Then READY, aucune fusion ni repointage, PASS nothing merged (dry run)
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-010 Un hôte de forge inconnu est refusé**
- Given un origin sur inconnu.example.test, absent de forges
- When harness merge-stack 1
- Then FAIL nommant l'hôte et le fichier forges, code 1, ni gh ni glab appelés
- Implemented by: `claude/hooks/tests/merge-stack-forge.bats`

**FGL-011 Une pile qui vise une autre branche que la branche par défaut s'arrête sur elle**
- Given une MR !1 de fix vers dev (gitlab puis github), main branche par défaut
- When harness merge-stack 1
- Then !1 fusionnée dans dev, main inchangée, TREE IDENTICAL dev, CHECKS PASS dev, PASS
- Implemented by: `claude/hooks/tests/merge-stack-cible.bats`

**FGL-012 Une cible qui a été la branche source d'une MR est refusée**
- Given une pile !1 (a vers main) fermée sans fusion ← !2 (b vers a), branche a existante (gitlab puis github)
- When harness merge-stack 2
- Then aucune MR fusionnée, FAIL nommant la branche a et la MR #1, code 1
- Implemented by: `claude/hooks/tests/merge-stack-cible.bats`

**FGL-013 Une MR GitLab se désigne par !n ou par son URL, pas par l'URL d'un autre projet**
- Given la pile de FGL-001
- When harness merge-stack --dry-run avec !3, l'URL de !3, l'URL d'un autre projet
- Then PASS nothing merged (dry run) pour les deux premiers, FAIL code 1 pour le dernier
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-014 Sur un projet à pipelines de MR, seul un pipeline de MR vert compte**
- Given la pile de FGL-001, pipelines de MR actifs et head_pipeline de !2 de source push en success
- When harness merge-stack 3
- Then aucune fusion, CHECKS FAIL ou UNKNOWN #2, FAIL nothing merged
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-015 Après un repointage, la fusion GitLab attend que GitLab se prononce**
- Given la pile de FGL-001 et detailed_merge_status checking pour !2 deux fois après la fusion de !1
- When harness merge-stack 3
- Then trois MR merged, pas de fusion de !2 pendant checking, PASS
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-016 Avant la première fusion, un statut GitLab transitoire est attendu, pas refusé**
- Given la pile de FGL-001 et detailed_merge_status checking pour !2 deux fois
- When harness merge-stack 3
- Then trois MR merged, pas de NOT MERGEABLE, PASS
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

**FGL-017 Une pile GitLab dont les branches contiennent / se fusionne**
- Given une pile !1 ← !2 sur main, branches feat/a et feat/b, liste sans head_pipeline
- When harness merge-stack 2
- Then !1 et !2 merged, arbre de main = tête de !2, PASS
- Implemented by: `claude/hooks/tests/merge-stack-gitlab.bats`

## `docs/superpowers/specs/2026-12-02-harness-cleanup-design.md`, `docs/superpowers/plans/2026-12-02-harness-cleanup.md`

**CLN-001 Une PR fusionnée dans la branche par défaut est rangée entièrement**
- Given un worktree sur feat/a propre, PR MERGED dans main à la pointe locale, feat/a sur origin à cette pointe
- When harness cleanup depuis le worktree principal
- Then worktree, branche locale et branche distante de feat/a supprimés, code 0
- Implemented by: `claude/hooks/tests/cleanup.bats`

**CLN-002 Une fusion par squash est reconnue**
- Given CLN-001, PR fusionnée par squash (feat/a non ancêtre de main)
- When harness cleanup
- Then worktree, branche locale et distante de feat/a supprimés
- Implemented by: `claude/hooks/tests/cleanup.bats`

**CLN-003 Un code fusionné qui n'a pas atteint la branche par défaut n'est pas rangé, et la commande échoue**
- Given feat/b dont la PR est MERGED dans feat/a, PR de feat/a squashée dans main avant celle de feat/b
- When harness cleanup
- Then feat/b conservée (worktree, locale, distante), sortie nomme la PR non arrivée sur main, code 1
- Implemented by: `claude/hooks/tests/cleanup-garde.bats`

**CLN-004 Une branche distante qui a bougé après la tête fusionnée est gardée**
- Given CLN-001 mais feat/a sur origin porte un commit de plus que la tête fusionnée
- When harness cleanup
- Then feat/a reste sur origin à sa pointe, sortie la nomme gardée sur la forge
- Implemented by: `claude/hooks/tests/cleanup-garde.bats`

**CLN-005 Un worktree modifié est gardé**
- Given CLN-001 et un fichier modifié non commité dans le worktree
- When harness cleanup
- Then worktree, fichier et branche locale conservés, sortie nomme le worktree gardé, code 0
- Implemented by: `claude/hooks/tests/cleanup-garde.bats`

**CLN-006 Des commits locaux après la tête fusionnée sont gardés**
- Given CLN-001 et un commit local sur feat/a après la tête fusionnée
- When harness cleanup
- Then branche locale à sa pointe et worktree conservés, sortie nomme feat/a gardée
- Implemented by: `claude/hooks/tests/cleanup-garde.bats`

**CLN-007 Le worktree où la commande tourne est gardé**
- Given CLN-001
- When harness cleanup lancé depuis le worktree de feat/a
- Then ce worktree existe toujours, sortie le nomme gardé
- Implemented by: `claude/hooks/tests/cleanup-garde.bats`

**CLN-008 Une branche sans PR fusionnée n'est pas touchée**
- Given feat/c avec worktree et PR OPEN, feat/d sans PR
- When harness cleanup
- Then worktrees, branches locales et distantes de feat/c et feat/d intacts
- Implemented by: `claude/hooks/tests/cleanup.bats`

**CLN-009 merge-stack range la pile qu'il a fusionnée**
- Given pile de deux PR avec worktrees, merge-stack lancé depuis le worktree principal
- When harness merge-stack <haut> finit par PASS
- Then worktrees, branches locales et distantes des deux PR supprimés
- Implemented by: `claude/hooks/tests/merge-stack-cleanup.bats`

**CLN-010 merge-stack en échec ne range rien**
- Given pile de CLN-009, pipeline de main en échec après fusion
- When harness merge-stack <haut> finit par FAIL
- Then worktrees et branches locales des deux PR existent toujours
- Implemented by: `claude/hooks/tests/merge-stack-cleanup.bats`

**CLN-011 Sur GitLab, une branche source déjà supprimée n'est pas une erreur**
- Given CLN-001 sur GitLab (faux glab, MR merged), feat/a absente de origin
- When harness cleanup
- Then worktree et branche locale supprimés, code 0
- Implemented by: `claude/hooks/tests/cleanup-gitlab.bats`

**CLN-012 merge-stack vers une autre branche que la branche par défaut ne range rien et réussit**
- Given PR #1 de fix vers dev, main branche par défaut, fix avec worktree
- When harness merge-stack 1 finit sa preuve
- Then worktree et branche locale de fix conservés, sortie finit par PASS
- Implemented by: `claude/hooks/tests/merge-stack-cleanup.bats`

**CLN-013 merge-stack : une branche de la pile sans branche locale, seule sa branche distante est rangée**
- Given pile de CLN-009, worktree et branche locale de feat/a supprimés avant la fusion
- When harness merge-stack 2
- Then feat/a n'existe plus sur origin, sortie finit par PASS
- Implemented by: `claude/hooks/tests/merge-stack-cleanup.bats`

**CLN-014 Un worktree orphelin ne bloque pas le rangement**
- Given CLN-001 plus un second worktree dont le dossier a été supprimé (prunable)
- When harness cleanup
- Then worktree, branche locale et distante de feat/a supprimés, code 0
- Implemented by: `claude/hooks/tests/cleanup.bats`

**CLN-015 merge-stack n'imprime qu'un verdict, le dernier**
- Given CLN-009
- When harness merge-stack 2
- Then une seule ligne PASS, la dernière
- Implemented by: `claude/hooks/tests/merge-stack-cleanup.bats`


## `docs/superpowers/specs/2026-12-04-catalogue-des-outils-design.md`, `docs/superpowers/plans/2026-12-04-ancien-format-complet.md`, `docs/superpowers/plans/2026-12-04-catalogue-des-outils.md`

**CAT-001 Un outil détecté absent de `tools` fait échouer l'audit**
- Given un dépôt Go avec un `Dockerfile` dont le `stack.toml` déclare `tools = ["go"]`, besoins de `go` branchés
- When `harness local tooling --repo .` est lancé
- Then code 1, dernière ligne `FAIL`, une ligne `MISSING` nomme `docker`
- Implemented by: `harness/acceptance/catalog_tools_test.go`

**CAT-002 Un outil ajouté à la main impose ses besoins**
- Given un dépôt sans `Chart.yaml` dont le `stack.toml` déclare `tools = ["helm"]` sans `[tests.unit]` ni `[tests.mutation]`
- When `harness local tooling --repo .` est lancé
- Then code 1, des lignes `MISSING` nomment `unit` et `mutation`
- Implemented by: `harness/acceptance/catalog_tools_test.go`

**CAT-003 L'ancien format est refusé avec sa traduction**
- Given un `stack.toml` avec `languages = ["go"]` et `packages = ["docker"]`
- When `harness local tooling --repo .` est lancé
- Then code 2, `ERROR`, la sortie contient `tools = ["go", "docker"]`
- Implemented by: `harness/acceptance/catalog_tools_test.go`

**CAT-004 Identifiant inconnu**
- Given un `stack.toml` avec `tools = ["cobol"]`
- When `harness local tooling --repo .` est lancé
- Then code 2 et la sortie nomme `cobol`
- Implemented by: `harness/acceptance/catalog_tools_test.go`

**CAT-005 Les outils détectés sont listés**
- Given un dossier avec `go.mod`, `internal/` et un `Dockerfile`
- When `harness local tools --repo .` est lancé
- Then code 0, la sortie est exactement `go` puis `docker`
- Implemented by: `harness/acceptance/catalog_test.go`

**CAT-006 Comportement préservé pour un dépôt Go complet**
- Given un dépôt Go avec `tools = ["go"]`, `unit`, `architecture`, `acceptance`, `mutation` branchés et dépendances déclarées
- When `harness local tooling --repo .` est lancé
- Then code 0, dernière ligne `PASS`
- Implemented by: `harness/acceptance/catalog_tools_test.go`

**CAT-007 Un outil listé sans ses dépendances fait échouer l'audit**
- Given le dépôt de CAT-006 dont la configuration mise ne déclare pas `gremlins`
- When `harness local tooling --repo .` est lancé
- Then code 1, une ligne `MISSING` nomme `gremlins` et `go`
- Implemented by: `harness/acceptance/catalog_deps_test.go`

**CAT-010 Les dépendances de test d'un projet Python sont exigées**
- Given un dépôt Python avec `tools = ["python"]`, `uv`/`ruff`/`ty` déclarés, sans `pytest-gremlins` dans `[dependency-groups]`
- When `harness local tooling --repo .` est lancé
- Then code 1, une ligne `MISSING` nomme `pytest-gremlins` et `python`
- Implemented by: `harness/acceptance/catalog_deps_test.go`

**CAT-011 Une dépendance installée par une tâche est exigée**
- Given un dépôt `tools = ["helm"]` dont la tâche `setup` n'installe pas `helm-unittest`
- When `harness local tooling --repo .` est lancé
- Then code 1, une ligne `MISSING` nomme `helm-unittest` et `helm`
- Implemented by: `harness/acceptance/catalog_deps_test.go`

**CAT-008 Catalogue et skills restent alignés**
- Given le dépôt harnais, puis une copie sans `claude/skills/stack-go-app/SKILL.md`
- When `harness local catalog --repo <racine>` est lancé
- Then code 0 avec une ligne par entrée (`go`, `python`, `docker`, `helm`) et son skill ; sur la copie, code 1 et la sortie nomme `stack-go-app`
- Implemented by: `harness/acceptance/catalog_test.go`

**CAT-009 Le skill d'ajout existe et `repo-stack` y renvoie**
- Given les fichiers `add-harness-tool/SKILL.md` et `repo-stack/SKILL.md`
- When on les lit
- Then `add-harness-tool` nomme catalogue, skill, table, critères d'acceptation et `harness local tools` ; `repo-stack` nomme `add-harness-tool`
- Implemented by: `harness/acceptance/catalog_skills_test.go`

**CAT-012 `setup` installe et `check` l'atteint**
- Given le dépôt de CAT-006 dont `check` ne dépend pas de `setup`
- When `harness local tooling --repo .` est lancé
- Then code 1, une ligne `MISSING` nomme `setup`
- Implemented by: `harness/acceptance/catalog_deps_test.go`

**CAT-013 Un dépôt avec Dockerfile doit brancher le durcissement de l'image**
- Given un dépôt avec `Dockerfile`, `tools = ["docker"]`, `hadolint` et `trivy` déclarés, sans `[tests.vuln]`, `[tests.secrets]` ni `[tests.acceptance]`
- When `harness local tooling --repo .` est lancé
- Then code 1, des lignes `MISSING` nomment `vuln`, `secrets` et `acceptance`
- Implemented by: `harness/acceptance/catalog_tools_test.go`

**CAT-014 Un dépôt de charts doit brancher le durcissement Helm**
- Given un dépôt avec `Chart.yaml`, `tools = ["helm"]`, dépendances déclarées, seuls `[tests.unit]` et `[tests.mutation]` branchés
- When `harness local tooling --repo .` est lancé
- Then code 1, des lignes `MISSING` nomment `architecture` et `sast`
- Implemented by: `harness/acceptance/catalog_tools_test.go`

**CAT-015 Le niveau « restricted » est jugé par le code officiel de Kubernetes**
- Given un flux de deux Deployments : `web` sans `allowPrivilegeEscalation: false` et `ok` conforme
- When `harness k8s pss --level restricted` le lit
- Then code 1, `DENY` nomme `Deployment/web` et `allowPrivilegeEscalation`, aucun `DENY` pour `Deployment/ok` ; `ok` seul donne le code 0
- Implemented by: `harness/acceptance/catalog_pss_test.go`

**CAT-020 Un besoin est déclaré sous l'outil qui l'exige**
- Given un dépôt `tools = ["go", "docker"]` dont `[tests.go.vuln]` est atteinte par `check`, sans `[tests.docker.vuln]`
- When `harness local tooling` l'audite
- Then code 1, dernière ligne `FAIL`, une ligne `MISSING` nomme `docker` et `vuln`
- Implemented by: `harness/acceptance/catalog_needs_test.go`

**CAT-021 L'ancien format des besoins est refusé avec sa traduction**
- Given un dépôt avec `tools = ["go"]` et une table `[tests.unit]`
- When `harness local tooling` l'audite
- Then code 2 et la sortie contient `[tests.go.unit]`
- Implemented by: `harness/acceptance/catalog_needs_test.go`

**CAT-022 Un besoin sous un outil non listé est refusé**
- Given un dépôt avec `tools = ["go"]` et une table `[tests.helm.unit]`
- When `harness local tooling` l'audite
- Then code 2 et la sortie nomme `helm`
- Implemented by: `harness/acceptance/catalog_needs_test.go`

**CAT-023 La CI doit lancer `mise run check`**
- Given un dépôt Go outillé dont le seul workflow lance `mise run lint` et `mise run test`
- When `harness local tooling` l'audite
- Then code 1, `FAIL`, `MISSING` nomme `ci` ; aucun `MISSING ci` quand un `run:` GitHub ou un `script:` GitLab lance `mise run check`
- Implemented by: `harness/acceptance/catalog_needs_test.go`

**CAT-024 L'ancien format complet est refusé avec ses deux traductions**
- Given un dépôt Go avec `languages = ["go"]`, `packages = ["docker"]` et `[tests.unit]`
- When `harness local tooling --repo .` l'audite
- Then code 2, `ERROR`, la sortie contient `tools = ["go", "docker"]` et `[tests.go.unit]`
- Implemented by: `harness/acceptance/catalog_needs_test.go`


**CAT-016 Un service de monorepo sans ses dépendances échoue**
- Given un monorepo dont un service Go ne déclare pas `gremlins`, ni à la racine
- When on lance `harness local tooling --repo <racine>`
- Then une ligne `MISSING` nomme `gremlins` et `go`, verdict `FAIL` ; avec `gremlins` déclaré à la racine, pas de ligne
- Implemented by: `harness/acceptance/catalog_fixes_test.go`

**CAT-017 `harness k8s pss` dit PASS**
- Given un manifeste dont tous les objets sont admis au niveau `restricted`
- When on lance `harness k8s pss --level restricted <fichier>`
- Then la dernière ligne est `PASS` et l'exit vaut 0
- Implemented by: `harness/acceptance/catalog_fixes_test.go`

**CAT-018 `uv.lock` non suivi**
- Given un dépôt Python outillé dont `uv.lock` n'est pas suivi par git
- When on lance l'audit
- Then une ligne `MISSING` nomme `uv.lock` et le verdict est `FAIL`
- Implemented by: `harness/acceptance/catalog_fixes_test.go`

**CAT-019 La racine d'un monorepo ignore les outils de ses services**
- Given un monorepo dont un service contient un chart Helm et liste `tools = ["helm"]`, la racine `tools = []`
- When on lance `harness local tooling --repo <racine>`
- Then aucune ligne `MISSING` ne demande `helm` pour la racine
- Implemented by: `harness/acceptance/catalog_fixes_test.go`

## `docs/superpowers/specs/2026-12-04-diagrammes-de-changement-design.md`, `docs/superpowers/plans/2026-12-04-diagrammes-de-changement.md`, `docs/superpowers/specs/2026-12-07-publication-harness-design.md`, `docs/superpowers/specs/2026-12-08-faux-positifs-des-hooks-design.md`, `docs/superpowers/specs/2026-12-08-fusion-sans-casse-design.md`

**DIA-001 Diagramme identique : verdict `IDENTICAL`**
- Given un dépôt Go dont les packages et types du domaine correspondent exactement aux blocs Mermaid de la spec
- When `harness diagram --repo --spec --base` est lancé
- Then code 0, sortie `IDENTICAL` avec le diagramme réel (`flowchart` et `classDiagram`)
- Implemented by: `harness/acceptance/diagram_go_test.go`

**DIA-002 Écarts nommés : verdict `DIFF`**
- Given le même dépôt où la spec nomme un package absent et omet une arête d'import et une arête de domaine du code
- When `harness diagram --repo --spec --base` est lancé
- Then code 1, `DIFF`, une ligne par écart (package manquant, arête d'import en trop, arête de domaine en trop)
- Implemented by: `harness/acceptance/diagram_go_test.go`

**DIA-003 Dépôt Python**
- Given un dépôt Python avec une classe héritant d'une autre et un champ annoté, décrits exactement par la spec
- When `harness diagram --repo --spec --base` est lancé
- Then code 0, `IDENTICAL`, le diagramme réel contient `<|--` et `-->`
- Implemented by: `harness/acceptance/diagram_py_test.go`

**DIA-004 Mermaid hors sous-ensemble : erreur, jamais `IDENTICAL`**
- Given une spec dont un bloc Mermaid contient une ligne hors du sous-ensemble (ex. `A -.-> B`)
- When `harness diagram --spec` est lancé
- Then code 2, `ERROR` et la ligne refusée citée
- Implemented by: `harness/acceptance/diagram_spec_test.go`

**DIA-005 Spec sans section `## Diagramme`**
- Given une spec sans section `## Diagramme`
- When `harness diagram --spec` est lancé
- Then code 2 et la sortie nomme la section manquante
- Implemented by: `harness/acceptance/diagram_spec_test.go`

**DIA-006 Périmètre : le reste du dépôt n'est pas un écart**
- Given un package non nommé par la spec et non modifié depuis `--base`
- When `harness diagram --spec --base` est lancé
- Then ce package n'apparaît dans aucune ligne d'écart
- Implemented by: `harness/acceptance/diagram_go_test.go`

**DIA-007 Le flux impose et consomme le diagramme**
- Given `claude/CLAUDE.md` et `claude/skills/stacked-tdd-mr/SKILL.md`
- When on les lit
- Then CLAUDE.md (Development) exige `## Diagramme` pour un dépôt Go ou Python ; l'étape End de stacked-tdd-mr lance `harness diagram --spec` et verse la sortie au rapport et à la revue finale
- Implemented by: `harness/acceptance/diagram_flow_test.go`

**DIA-008 Dossier Go et Python : les deux extractions sont réunies**
- Given un dossier avec `go.mod` (package `internal/domain/order`, `Order`) et `pyproject.toml` (classe `Invoice`), la spec ne nommant que le package Go et `Order`
- When `harness diagram --repo --spec --base` est lancé
- Then code 1, `DIFF`, deux lignes `EXTRA` nomment `app.domain.invoice` et `app.domain.invoice.Invoice`
- Implemented by: `harness/acceptance/diagram_mixed_test.go`

**REL-002 Un binaire compilé sans version se dit `dev`**
- Given le binaire `harness` compilé sans `-X main.version`
- When `harness version` est lancé
- Then la sortie est `dev`, code 0
- Implemented by: `harness/acceptance/release_build_test.go`

**REL-005 Un dépôt de charts sans harness déclaré échoue à l'audit**
- Given un dépôt avec un `Chart.yaml` et un outillage complet hormis `harness`
- When `harness local tooling --repo` est lancé
- Then une ligne `MISSING` nomme `github:Wihrt/mise` et le verdict est `FAIL`
- Implemented by: `harness/acceptance/release_audit_test.go`

**REL-006 Avec harness déclaré, l'audit ne le réclame plus**
- Given le même dépôt dont le `mise.toml` déclare `"github:Wihrt/mise" = "0.1.0"`
- When `harness local tooling --repo` est lancé
- Then aucune ligne ne nomme `github:Wihrt/mise`
- Implemented by: `harness/acceptance/release_audit_test.go`

**HFP-001 Un commit précédé d'un `cd` vers un worktree passe**
- Given un worktree lié sous `<clone>/.claude/worktrees/<nom>` et un appel Bash dont le dossier courant est le clone principal
- When l'appel est `cd <worktree> && git commit -m "fix: x"`
- Then le commit est autorisé
- Implemented by: `harness/acceptance/hook_commit_dir_test.go`

**HFP-002 Un commit précédé d'un `cd` vers le clone principal reste refusé**
- Given le même dépôt et un appel Bash dont le dossier courant est le worktree lié
- When l'appel est `cd <clone> && git commit -m "fix: x"`
- Then le commit est refusé et le refus nomme le clone principal
- Implemented by: `harness/acceptance/hook_commit_dir_test.go`

**HFP-003 Les fichiers non suivis du worktree ne bloquent pas un commit**
- Given un dépôt outillé sur HEAD, auquel le worktree ajoute un fichier de tâche non suivi `mise-tasks/test/api`
- When l'appel est `git commit -m "test(x): acceptance"`
- Then le commit est autorisé
- Implemented by: `harness/acceptance/tooling_index_test.go`

**HFP-004 Un index non outillé reste refusé**
- Given un dépôt outillé sur HEAD dont l'index ajoute une tâche `mise.toml` lançant une commande, hors `mise-tasks/`
- When l'appel est `git commit -m "feat(x): y"`
- Then le commit est refusé, cite la ligne MISSING de la tâche et `harness local tooling --repo <racine>`
- Implemented by: `harness/acceptance/tooling_index_test.go`

**FSC-001 Une MR ouverte basée sur une branche fusionnée n'est pas fermée**
- Given une pile d'une MR #1 (`a` → défaut) prête à fusionner et une MR ouverte #2 (`b` → `a`) hors de la pile
- When `harness merge-stack 1` est lancé
- Then #2 est retargetée avant la suppression de `a`, `RETARGETED #2 -> <défaut>`, `a` supprimée, dernière ligne `PASS`
- Implemented by: `claude/hooks/tests/merge-stack-retarget.bats`

**FSC-002 Un retarget qui échoue garde la branche**
- Given la même situation, le retarget de #2 refusé par la forge
- When `harness merge-stack 1` est lancé
- Then la branche distante `a` n'est pas supprimée, sortie `KEPT remote a`
- Implemented by: `claude/hooks/tests/merge-stack-retarget.bats`

**FSC-003 Une pile déjà fusionnée ne donne pas de fausse alerte**
- Given une MR du haut #2 déjà fusionnée
- When `harness merge-stack 2` est lancé
- Then `ALREADY MERGED #2`, ni `NOT OPEN` ni `OUTDATED`, dernière ligne `PASS nothing to merge`, code 0
- Implemented by: `claude/hooks/tests/merge-stack-rerun.bats`


## `docs/superpowers/specs/2026-12-07-garde-fous-ecc-design.md`, `docs/superpowers/specs/2026-12-08-gremlins-080-design.md`, `docs/superpowers/specs/2026-12-08-porte-de-mutation-design.md`

**BYP-001 Les formes de contournement des hooks git sont refusées**
- Given le binaire `harness`
- When `harness hook git-bypass-guard` reçoit un appel Bash dont la commande est une forme de contournement des hooks git (`--no-verify`, `core.hooksPath`, `SKIP=`, `prek uninstall`, etc.)
- Then la sortie porte `"permissionDecision":"deny"` et la raison nomme la forme refusée
- Implemented by: `harness/acceptance/git_bypass_test.go`

**BYP-002 Les usages légitimes de git passent**
- Given le binaire `harness`
- When `harness hook git-bypass-guard` reçoit des commandes git légitimes (`git commit -m x`, `git push -n`, `git config -l`, etc.)
- Then la sortie est vide et le code de sortie 0
- Implemented by: `harness/acceptance/git_bypass_test.go`

**BYP-003 Le hook est branché**
- Given `claude/settings.json` du dépôt
- When on lit ses hooks PreToolUse
- Then une entrée de matcher `Bash` lance `~/.local/bin/harness hook git-bypass-guard`
- Implemented by: `harness/acceptance/git_bypass_test.go`

**PRM-001 Les fichiers de secrets du poste sont refusés en lecture et en écriture**
- Given `claude/settings.json` du dépôt
- When on lit `permissions.deny`
- Then il contient une règle `Read` et une règle `Edit` pour chaque fichier de secrets (`~/.ssh/`, `~/.aws/`, `~/.config/fnox/age.txt`, `~/.config/fnox/bw_session`) et aucune règle `allow` ne les recouvre
- Implemented by: `harness/acceptance/deny_secrets_test.go`

**CFG-001 Écrire une configuration de qualité demande confirmation**
- Given le binaire `harness`
- When `harness hook config-guard` reçoit un `Edit`, `Write` ou `NotebookEdit` sur un fichier de configuration de qualité (au moins un par famille, chemin absolu ou relatif, racine ou sous-dossier)
- Then la sortie porte `"permissionDecision":"ask"` et la raison nomme le fichier
- Implemented by: `harness/acceptance/config_guard_test.go`

**CFG-002 Les autres fichiers et outils passent**
- Given le binaire `harness`
- When `harness hook config-guard` reçoit un `Edit` de `main.go`, `docs/mise.md`, `harness/go.mod`, ou un appel `Bash` quelconque
- Then la sortie est vide et le code de sortie 0
- Implemented by: `harness/acceptance/config_guard_test.go`

**CFG-003 Le hook est branché**
- Given `claude/settings.json` du dépôt
- When on lit ses hooks PreToolUse
- Then une entrée dont le matcher couvre `Edit`, `Write` et `NotebookEdit` lance `~/.local/bin/harness hook config-guard`
- Implemented by: `harness/acceptance/config_guard_test.go`

**LNT-001 Un dépôt conforme passe**
- Given un dépôt de test avec une skill, un agent, un `config.toml` et un `claude/settings.json` conformes
- When `harness lint claude --root <dépôt>` est lancé
- Then le code de sortie est 0 et la sortie est vide
- Implemented by: `harness/acceptance/lint_claude_test.go`

**LNT-002 Chaque défaut est nommé**
- Given un dépôt de test portant, dans des cas séparés, un défaut (entrée `[dotfiles]` manquante, frontmatter absent, `name` faux, agent `opus`, lien cassé, hook inconnu, etc.)
- When `harness lint claude --root <dépôt>` est lancé
- Then le code de sortie est 1 et une ligne `lint:claude:` nomme le fichier fautif et le défaut
- Implemented by: `harness/acceptance/lint_claude_test.go`

**LNT-003 Le dépôt lui-même passe, par la tâche de lint**
- Given ce dépôt
- When `mise run lint:harness` est lancé
- Then il lance `harness lint claude`, sort en 0, et `.config/lint-harness` n'existe plus
- Implemented by: `harness/acceptance/lint_claude_test.go`

**UNI-001 Les caractères invisibles sont refusés et situés**
- Given un dossier de test dont un `SKILL.md` contient, dans des cas séparés, un caractère invisible (U+200B, U+202E, U+2066, U+FEFF, U+E0041, U+200D entre lettres)
- When `harness lint unicode --root <dossier>` est lancé
- Then le code de sortie est 1 et la sortie contient `lint:unicode: <fichier>:<ligne>:<colonne>: U+<code>`
- Implemented by: `harness/acceptance/lint_unicode_test.go`

**UNI-002 Le texte ordinaire passe**
- Given un dossier de test avec accents, emojis (dont U+200D entre pictogrammes), U+00A0, un BOM en début de fichier et un fichier binaire
- When `harness lint unicode --root <dossier>` est lancé
- Then le code de sortie est 0 et la sortie est vide
- Implemented by: `harness/acceptance/lint_unicode_test.go`

**UNI-003 Le contrôle est branché**
- Given ce dépôt
- When on lit `mise-tasks/lint/unicode` et `.pre-commit-config.yaml`
- Then la tâche `lint:unicode` lance `harness lint unicode`, un hook prek `lint-unicode` lance `mise run lint:unicode`, et celle-ci sort en 0 sur ce dépôt
- Implemented by: `harness/acceptance/lint_unicode_test.go`

**GRM-001 Un mutant ERRORED sur une ligne changée fait échouer la porte**
- Given un rapport gremlins avec un mutant `ERRORED` sur une ligne changée et aucun `LIVED` ni `NOT COVERED`
- When `harness gate mutation --report <rapport> --base <base>` est lancé
- Then la sortie contient `ERRORED <file>:<line> <type>`, `errored=1`, et la dernière ligne est `FAIL`, code 1
- Implemented by: `harness/acceptance/gate_errored_test.go`

**GRM-002 Un mutant TIMED OUT sur une ligne changée fait échouer la porte**
- Given un rapport avec un mutant `TIMED OUT` sur une ligne changée, et aucun autre constat
- When `harness gate mutation --report <rapport> --base <base>` est lancé
- Then la sortie contient `TIMED OUT <file>:<line> <type>` et la dernière ligne est `FAIL`, code 1
- Implemented by: `harness/acceptance/gate_errored_test.go`

**GRM-003 Hors des lignes changées, ERRORED et TIMED OUT ne comptent qu'en exécution complète**
- Given un rapport avec un mutant `ERRORED` et un `TIMED OUT` sur des lignes non changées
- When la porte est lancée avec `--base`, puis sans `--base`
- Then avec `--base` la dernière ligne est `PASS` ; sans `--base` la sortie contient `ERRORED` et `TIMED OUT` et la dernière ligne est `FAIL`
- Implemented by: `harness/acceptance/gate_errored_test.go`

**GRM-005 Un monorepo à deux services passe son check avec prek 0.6.1**
- Given un monorepo construit depuis les modèles (prek 0.6.1) avec deux services
- When `mise run check` est lancé à la racine
- Then il réussit, la sortie ne contient pas `prek-install.lock`, et le hook `pre-commit` est installé
- Implemented by: `harness/acceptance/grm005_prek_test.go`

**GRM-006 Le code « sans verdict » de gremlins laisse juger la porte**
- Given un module construit depuis le modèle Go et un `gremlins` qui écrit son rapport puis sort en code 19
- When `mise run mutation:go` est lancé sur diff (`MUTATION_BASE`)
- Then seuls des NOT VIABLE sur lignes changées : PASS de la porte ; un TIMED OUT sur ligne changée : FAIL de la porte ; tout autre code non nul de gremlins fait échouer la tâche
- Implemented by: `harness/acceptance/mutation_nonverdict_test.go`

**PMU-001 Un mutant ignoré sur une ligne changée fait échouer la porte**
- Given un module Go dont le diff modifie `pkg/a.go:12` et un rapport où le mutant de cette ligne est `SKIPPED`, sans `LIVED` ni `NOT COVERED`
- When `harness gate mutation --report <rapport> --base <base> --repo <module>` est lancé
- Then la sortie contient `SKIPPED ON CHANGED LINE pkg/a.go:12`, la dernière ligne est `FAIL`, code 1
- Implemented by: `harness/acceptance/gate_mutation_test.go`

**PMU-002 Un diff sans ligne mutable passe**
- Given un module Go dont le diff ne touche que des lignes sans mutant, et un rapport dont tous les mutants sont `SKIPPED` ailleurs
- When la porte est lancée avec `--base <base>`
- Then la dernière ligne est `PASS`, code 0
- Implemented by: `harness/acceptance/gate_mutation_test.go`

**PMU-003 Survivants et non couverts restent refusés et sont nommés**
- Given un rapport avec un mutant `LIVED` en `pkg/a.go:7` et un `NOT COVERED` en `pkg/b.go:3`
- When la porte est lancée, avec ou sans `--base`
- Then la sortie contient `LIVED pkg/a.go:7` et `NOT COVERED pkg/b.go:3`, la dernière ligne est `FAIL`, code 1
- Implemented by: `harness/acceptance/gate_mutation_test.go`

**PMU-004 Un rapport illisible est une erreur, pas un verdict**
- Given un chemin de rapport qui n'existe pas
- When la porte est lancée
- Then la sortie contient une ligne `ERROR:`, la dernière ligne est `FAIL`, code 2
- Implemented by: `harness/acceptance/gate_mutation_test.go`

**PMU-005 Le modèle Go passe par la porte et règle le délai**
- Given le modèle `mutation/go` copié dans un module Go dont le diff modifie une ligne conditionnelle couverte par un test qui la tue
- When `mise run mutation:go` est lancé avec `MUTATION_BASE` et `MUTATION_TIMEOUT_COEFFICIENT=7`
- Then gremlins reçoit `--timeout-coefficient 7` et la dernière ligne est le `PASS` de `harness gate mutation`
- Implemented by: `harness/acceptance/mutation_template_test.go`

**PMU-006 Le test d'architecture refuse un paquet nommé autrement que son dossier**
- Given le modèle `hexagonal-go/templates/arch_test.go` dans un module dont `internal/adapters/http` déclare `package httpadapter`
- When `go test` lance le test d'architecture
- Then le test échoue et le message nomme `internal/adapters/http` et `httpadapter`
- Implemented by: `harness/acceptance/arch_pkgdir_test.go`

## `docs/superpowers/specs/2026-12-08-preuve-de-check-design.md`

**CHK-001 Une preuve valide passe la vérification**
- Given un dépôt propre dont `mise run check` réussit
- When `harness check run` puis `harness check verify` sont lancés
- Then `check run` sort 0 avec une dernière ligne `PROOF`, `check verify` imprime `PASS` et sort 0
- Implemented by: `harness/acceptance/check_proof_test.go`

**CHK-002 Une preuve faite sur un autre commit est refusée**
- Given une preuve valide, puis un nouveau commit
- When `harness check verify` est lancé
- Then la sortie contient `STALE` et la dernière ligne est `FAIL`, code 1
- Implemented by: `harness/acceptance/check_proof_test.go`

**CHK-003 Un `check` qui échoue ne prouve rien**
- Given un dépôt propre dont `mise run check` échoue
- When `harness check run` puis `harness check verify` sont lancés
- Then `check run` sort avec le code du `check`, `check verify` imprime `CHECK FAILED` et `FAIL`, code 1
- Implemented by: `harness/acceptance/check_proof_test.go`

**CHK-004 Un arbre modifié ne produit pas de preuve et en invalide une**
- Given un dépôt avec un fichier suivi modifié et non commité (ou une preuve valide puis un fichier modifié)
- When `harness check run` (ou `check verify`) est lancé
- Then `mise run check` n'est pas lancé, la sortie contient `DIRTY` et finit par `FAIL`, code 1
- Implemented by: `harness/acceptance/check_proof_test.go`

**CHK-005 Une preuve faite contre une autre base de mutation est refusée**
- Given une preuve valide écrite avec `MUTATION_BASE=a`
- When `harness check verify --mutation-base b` est lancé
- Then la sortie contient `BASE` et la dernière ligne est `FAIL`, code 1
- Implemented by: `harness/acceptance/check_proof_test.go`

**CHK-006 Un sous-agent ne peut pas écrire la preuve**
- Given le hook `harness hook agent-guard implementer`
- When il reçoit un Write sur `.tdd/check-proof.json` ou un Bash `echo '{}' > .tdd/check-proof.json`
- Then les deux appels sont refusés et le refus cite `harness check run`
- Implemented by: `claude/hooks/tests/check-proof-guard.bats`

**CHK-007 Le gate de couverture réutilise les rapports d'un `check` prouvé**
- Given un dépôt dont la preuve vaut pour HEAD, un rapport de couverture déjà écrit et une tâche `--task` qui écrirait un fichier témoin
- When `harness gate coverage --reuse-check --task test --coverage <rapport>` est lancé
- Then le fichier témoin n'existe pas et le verdict porte sur le rapport existant ; si la preuve ne vaut pas pour HEAD : `ERROR: no valid check proof`, code 2
- Implemented by: `harness/acceptance/check_reuse_test.go`

**CHK-008 Un dossier hors git donne une erreur, pas une panique**
- Given un dossier qui n'est pas un dépôt git
- When `harness check run --repo <dossier>` est lancé
- Then la sortie contient `ERROR:` et finit par `FAIL`, code 2, sans `panic`
- Implemented by: `harness/acceptance/check_proof_test.go`

**CHK-009 Le gate d'un service de monorepo trouve la preuve de la racine**
- Given un service dans `services/a`, une preuve valide écrite à la racine et le rapport de couverture du service déjà écrit
- When `harness gate coverage --reuse-check --repo <racine>/services/a --task test --coverage <rapport>` est lancé
- Then la sortie ne contient pas `no valid check proof` et le verdict porte sur le rapport existant
- Implemented by: `harness/acceptance/check_reuse_test.go`

**CHK-010 Une preuve sans SHA donne une erreur, pas une panique**
- Given un dépôt dont `.tdd/check-proof.json` vaut `{}`
- When `harness check verify` est lancé
- Then la sortie finit par `FAIL`, code 1 ou 2, sans `panic`
- Implemented by: `harness/acceptance/check_proof_test.go`

## `docs/superpowers/plans/2026-12-04-tests-sous-hook-git.md`

**HOOK-001 Les tests lancés depuis un hook git ne touchent pas le vrai dépôt**
- Given un clone jetable avec un worktree sous `.claude/worktrees/<nom>` et l'environnement d'un hook `pre-push` (`GIT_DIR` = dossier git du worktree)
- When `mise run test:dotfiles` tourne depuis ce worktree avec cet environnement
- Then la tâche réussit, `core.bare` vaut toujours `false`, le HEAD et `git status --short` du worktree sont inchangés
- Implemented by: `claude/hooks/tests/hook-env.bats`

**HOOK-002 Toute tâche de test ou de mutation retire les variables git d'un hook**
- Given un fichier de tâche sous `mise-tasks/test/` ou `mise-tasks/mutation/` sans `unset $(git rev-parse --local-env-vars)` avant sa première commande
- When `mise run lint:harness` tourne
- Then il échoue et nomme ce fichier ; avec la ligne, il ne dit rien de ce fichier
- Implemented by: `claude/hooks/tests/hook-env.bats`

## `docs/superpowers/specs/2026-12-14-rtk-sans-proxy-design.md`

**RCT-001 Le poste ne redirige pas l'API de Claude**
- Given un `HOME` jetable
- When la configuration du poste est posée (`mise dot apply`)
- Then `~/.claude/settings.json` n'a pas de `env.ANTHROPIC_BASE_URL` ; `~/.claude/settings.json` lance `rtk hook claude` avant les appels `Bash` et `Read` ; `~/.claude/settings.json` lance `rtk hook claude` après les appels `Bash`, `Grep` et `WebFetch`
- Implemented by: `.config/tests/dotfiles.bats`

**RCT-002 Le bootstrap migre la clé de délégation sans question**
- Given un fnox global qui a `ANTHROPIC_API_KEY=<v>` et pas `RTK_ANTHROPIC_API_KEY`, sans terminal
- When la tâche `bootstrap` tourne
- Then fnox a `RTK_ANTHROPIC_API_KEY=<v>` ; fnox n'a plus `ANTHROPIC_API_KEY`
- Implemented by: `.config/tests/rtk-bootstrap.bats`

**RCT-003 La délégation lit la clé que le bootstrap range**
- Given le nom de secret que la tâche `bootstrap` range pour rtk
- When on lit chaque fichier de pipeline rtk du dépôt
- Then chaque `upstream` Anthropic lit la clé dans une variable de ce nom ; ce nom n'est pas `ANTHROPIC_API_KEY`
- Implemented by: `.config/tests/rtk-bootstrap.bats`

**RCT-004 Une lecture entière d'image ou de PDF n'est pas renvoyée vers bulk-read**
- Given la configuration rtk du poste posée dans un `HOME` jetable, un fichier `.png` et un fichier `.go` de plus de 350 lignes
- When `rtk hook claude` reçoit un `PreToolUse` `Read` sans `offset` ni `limit` sur chacun
- Then la lecture du `.png` n'est pas refusée ; la lecture du `.go` est refusée
- Implemented by: `.config/tests/rtk-hooks.bats`

**RCT-005 Une longue sortie de commande arrive condensée, et reste récupérable**
- Given la configuration rtk du poste posée dans un `HOME` jetable, et une commande Bash non réécrite par rtk dont la sortie fait 1 000 lignes
- When `rtk hook claude` reçoit le `PostToolUse` `Bash` de cette sortie
- Then la sortie renvoyée à Claude est plus courte que l'originale ; elle garde la première et la dernière ligne de l'originale ; `rtk recall` sur la référence qu'elle indique rend la sortie complète
- Implemented by: `.config/tests/rtk-hooks.bats`

## `docs/superpowers/specs/2026-12-14-preuve-jugee-en-ci-design.md`

**PRF-001 Une suite de tests qui ne joue aucun test fait échouer `check full`**
- Given un dépôt jetable construit depuis les gabarits, avec une suite `test:a` dans `CHECK_TASKS`
- When on lance `mise run check full`
- Then quand `test:a` réussit et écrit un JUnit d'au moins un test réussi, la passe réussit ; quand `test:a` réussit et écrit un JUnit sans aucun test, la passe échoue et la sortie contient `NO TESTS test:a` ; quand `test:a` réussit sans écrire de JUnit, la passe échoue et la sortie contient `NO REPORT test:a`
- Implemented by: `harness/acceptance/gate_tests_suites_test.go`

**PRF-002 Un test sauté fait échouer `check full`, sauf exception motivée**
- Given le même dépôt, dont `test:a` écrit un JUnit avec un test réussi et un test sauté `T2`
- When on lance `mise run check full`
- Then la passe échoue et la sortie contient `SKIPPED test:a T2` ; avec `"test:a T2" = "<raison>"` sous `[exceptions.tests]` de `stack.toml`, la passe réussit ; avec cette exception et un JUnit où `T2` n'est plus sauté, la passe échoue et la sortie contient `STALE EXCEPTION`
- Implemented by: `harness/acceptance/gate_tests_skipped_test.go`

**PRF-003 Un critère livré sans test réussi fait échouer `check full`**
- Given le même dépôt, une spec suivie par git qui porte le critère `ABC-001`, et un commit `test(x): acceptance` dont le message finit par `Criteres: ABC-001`
- When on lance `mise run check full`
- Then quand le JUnit de la passe porte un test réussi nommé `TestABC001_x`, la passe réussit ; quand il porte un test réussi nommé `ABC-001 x`, la passe réussit ; quand aucun test réussi ne porte l'identifiant, la passe échoue et la sortie contient `NO TEST FOR ABC-001` ; quand le message déclare `ABC-999`, absent de toute spec, la passe échoue et la sortie contient `UNKNOWN CRITERION ABC-999`
- Implemented by: `harness/acceptance/gate_tests_criteria_test.go`

**PRF-004 Un test d'acceptation retouché par un commit de code fait échouer la passe**
- Given le même dépôt, un commit `test(x): acceptance` qui ajoute `a_test`, puis un commit `feat(x): y`
- When on lance `mise run check`
- Then quand le commit `feat` ne touche pas `a_test`, la passe réussit ; quand le commit `feat` modifie `a_test`, la passe échoue et la sortie contient `ACCEPTANCE TOUCHED a_test` ; quand c'est un second commit `test(x): acceptance` qui modifie `a_test`, la passe réussit ; quand le commit d'acceptation modifie aussi `TESTS.md` et qu'un commit `docs(x): y` modifie ensuite `TESTS.md`, la passe réussit et la sortie ne contient pas `ACCEPTANCE TOUCHED TESTS.md`
- Implemented by: `harness/acceptance/gate_tests_acceptance_test.go`

**PRF-005 La passe montre ce que la merge request change à sa règle, sans refuser**
- Given le même dépôt, dont un commit de la plage retire une suite de `CHECK_TASKS` et ajoute une entrée sous `[exceptions]` de `stack.toml`
- When on lance `mise run check full`
- Then la sortie contient une ligne `RULE CHANGED` qui nomme `CHECK_TASKS` ; la sortie contient une ligne `RULE CHANGED` qui nomme `stack.toml` ; ces lignes seules ne font pas échouer la passe ; avec `GITHUB_STEP_SUMMARY` défini, le fichier porte une section « La règle a changé » avec ces deux lignes
- Implemented by: `harness/acceptance/gate_tests_rule_test.go`

**PRF-006 La porte ne rend jamais verte une passe rouge**
- Given le même dépôt, dont `test:a` échoue
- When on lance `mise run check full`
- Then la passe échoue ; le résumé de la passe nomme `test:a` en échec ; quand `test:a` réussit avec un JUnit d'un test réussi et que `CHECK_HARNESS` nomme une commande absente, `check full` et `check normal` échouent (à l'étape `harness criteria`, RES-030) ; quand `CHECK_HARNESS` nomme une commande qui passe `criteria` et sort en code 1 à tout autre appel, `check normal` réussit et stderr contient `no gate on the tests` ; dans ce même cas, `check full` échoue et stderr contient `no gate on the tests`
- Implemented by: `harness/acceptance/gate_tests_suites_test.go`

**PRF-007 Une merge request de fonctionnalité sans critère déclaré fait échouer `check full`**
- Given le même dépôt et une spec suivie par git qui porte le critère `ABC-001`
- When on lance `mise run check full`
- Then quand la plage porte un commit `feat(x): y` et aucune ligne `Criteres:`, la passe échoue et la sortie contient `NO CRITERION` ; quand la plage porte ce commit `feat` et un commit `test(x): acceptance` qui déclare `Criteres: ABC-001`, avec un test réussi à cet identifiant, la passe réussit ; quand la plage ne porte qu'un commit `fix(x): y`, la passe réussit ; quand la plage ne porte qu'un commit `chore(tooling): y`, la passe réussit
- Implemented by: `harness/acceptance/gate_tests_criteria_test.go`

**PRF-008 Les lignes bloquantes de la porte sont écrites dans le résumé du job**
- Given le même dépôt, dont `test:a` écrit un JUnit d'un test sauté sans exception, et `GITHUB_STEP_SUMMARY` qui nomme un fichier
- When on lance `mise run check full`
- Then la passe échoue ; le fichier du résumé contient une section `## La porte des tests` ; cette section contient la ligne `SKIPPED` que la sortie de la passe imprime pour `test:a`
- Implemented by: `harness/acceptance/gate_tests_summary_test.go`

## `docs/superpowers/specs/2026-12-18-critere-prevu-design.md`

**PLN-001 Un critère prévu par un plan qui le nomme passe**
- Étant donné un dépôt dont une spec définit `ABC-001`, dont le plan suivi `docs/superpowers/plans/p.md` contient `ABC-001`, et dont `TESTS.md` porte l'entrée avec `- Planned by:` vers ce plan et sans `Implemented by`
- Quand on lance `harness criteria --repo .`
- Alors le code de sortie est 0 ; la sortie contient la ligne `PLANNED 1`
- Implemented by: `harness/acceptance/criteria_planned_test.go`

**PLN-002 Un critère prévu par un fichier qui n'est pas un plan suivi échoue**
- Étant donné le dépôt de PLN-001, où `Planned by` nomme `docs/notes.md` (suivi, hors d'un dossier `plans`) ou `docs/superpowers/plans/absent.md` (non suivi)
- Quand on lance `harness criteria --repo .`
- Alors le code de sortie est 1 ; une ligne nomme `ABC-001` et le chemin fautif
- Implemented by: `harness/acceptance/criteria_planned_test.go`

**PLN-003 Un plan qui ne nomme pas le critère ne le prévoit pas**
- Étant donné le dépôt de PLN-001, où le plan ne contient pas `ABC-001`
- Quand on lance `harness criteria --repo .`
- Alors le code de sortie est 1 ; une ligne nomme `ABC-001` et le plan
- Implemented by: `harness/acceptance/criteria_planned_test.go`

**PLN-004 Un critère à la fois prouvé et prévu échoue**
- Étant donné le dépôt de PLN-001, où l'entrée `ABC-001` porte aussi `- Implemented by:` vers un fichier suivi qui cite `[ABC-001]`
- Quand on lance `harness criteria --repo .`
- Alors le code de sortie est 1 ; une ligne nomme `ABC-001`
- Implemented by: `harness/acceptance/criteria_planned_test.go`

## `docs/superpowers/specs/2026-12-18-allegement-des-gardes-design.md`

**ALG-001 Une chaîne littérale passe quand sa commande passerait seule**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-002 Une fusion écrite dans une chaîne littérale reste refusée**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-003 Un contournement des hooks git écrit dans une chaîne littérale reste refusé**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-004 Une chaîne illisible est soumise à confirmation**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-005 Créer un fichier de configuration ne demande rien**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-006 Modifier `mise.toml` ou `stack.toml` ne demande rien**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-007 Modifier une configuration de linter existante demande toujours**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-008 Une variable donnée par l'appel est lue**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-009 Une fusion passée par une variable reste refusée**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-010 Une variable affectée deux fois est illisible**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-011 Sans `stack.toml`, la règle d'outillage conseille**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`

**ALG-012 Avec `stack.toml`, la règle d'outillage refuse toujours**
- Planned by: `docs/superpowers/plans/2026-12-18-allegement-des-gardes.md`


## `docs/superpowers/specs/2026-12-18-stacks-compose-independantes-design.md`

**CMP-001 Le nom de projet d'un worktree lié porte le dépôt et le worktree**
- Planned by: `docs/superpowers/plans/2026-12-18-stacks-compose-independantes.md`

**CMP-002 Deux dépôts avec un worktree du même nom ont deux noms de projet**
- Planned by: `docs/superpowers/plans/2026-12-18-stacks-compose-independantes.md`

**CMP-003 Le nom de projet du clone principal est celui de son dossier**
- Planned by: `docs/superpowers/plans/2026-12-18-stacks-compose-independantes.md`

**CMP-004 L'audit refuse un nom de conteneur fixe**
- Planned by: `docs/superpowers/plans/2026-12-18-stacks-compose-independantes.md`

**CMP-005 L'audit refuse un nom de projet fixe**
- Planned by: `docs/superpowers/plans/2026-12-18-stacks-compose-independantes.md`

**CMP-006 L'audit refuse un port hôte écrit en dur**
- Planned by: `docs/superpowers/plans/2026-12-18-stacks-compose-independantes.md`

**CMP-007 Les gabarits Compose passent l'audit**
- Planned by: `docs/superpowers/plans/2026-12-18-stacks-compose-independantes.md`


## `docs/superpowers/specs/2026-12-18-mutation-fluide-design.md`

**MFL-001 Deux commandes sous le même verrou ne se chevauchent pas**
- Planned by: `docs/superpowers/plans/2026-12-18-mutation-fluide.md`

**MFL-002 Deux verrous de noms différents n'attendent pas l'un l'autre**
- Planned by: `docs/superpowers/plans/2026-12-18-mutation-fluide.md`

**MFL-003 Le code de sortie de la commande est rendu**
- Planned by: `docs/superpowers/plans/2026-12-18-mutation-fluide.md`

**MFL-004 Le verrou tombe quand son détenteur est tué**
- Planned by: `docs/superpowers/plans/2026-12-18-mutation-fluide.md`

**MFL-005 Les tâches de mutation des gabarits tournent sous le verrou**
- Planned by: `docs/superpowers/plans/2026-12-18-mutation-fluide.md`

**SBX-001 Des réglages de sandbox conformes passent le contrôle**
- Étant donné un dépôt dont `claude/settings.json` porte un bloc `sandbox` avec `enabled: true`, `failIfUnavailable: true`, `allowUnsandboxedCommands: false`, les variables `GITHUB_TOKEN`, `GITLAB_TOKEN`, `OAUTH_TOKEN`, `VAULT_TOKEN` et les chemins `~/.config/gh`, `~/.config/glab-cli`, `~/.kube` en mode `deny`
- Quand on lance `harness lint claude`
- Alors
  - aucun problème ne nomme `sandbox`
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

**SBX-002 Une sandbox désactivée ou contournable échoue**
- Étant donné les réglages de SBX-001 où l'on change une seule clé : `enabled: false`, ou `failIfUnavailable: false`, ou `allowUnsandboxedCommands: true`, ou le bloc `sandbox` retiré
- Quand on lance `harness lint claude`
- Alors
  - le code de sortie n'est pas 0
  - la sortie nomme `claude/settings.json` et la clé en cause (`sandbox` quand le bloc manque)
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

**SBX-003 Un identifiant fort laissé au shell échoue**
- Étant donné les réglages de SBX-001 où l'on retire une seule entrée : la variable `GITHUB_TOKEN`, ou le chemin `~/.kube`, ou dont une entrée passe du mode `deny` au mode `mask`
- Quand on lance `harness lint claude`
- Alors
  - le code de sortie n'est pas 0
  - la sortie nomme l'entrée en cause
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

**SBX-004 Les jetons de l'agent ne sont pas retirés du shell**
- Étant donné les réglages de SBX-001 auxquels on ajoute, en mode `deny`, la variable `GH_TOKEN`, ou la variable `GITLAB_ACCESS_TOKEN`
- Quand on lance `harness lint claude`
- Alors
  - le code de sortie n'est pas 0
  - la sortie nomme la variable ajoutée
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

**SBX-005 Les leurres sans risque sont ignorés par git**
- Étant donné un dossier personnel vide où `mise dot apply` a posé les dotfiles de `config.toml`, et un dépôt git neuf qui contient les fichiers `.bashrc`, `.zshrc`, `.gitconfig`, `.ripgreprc`, le dossier `.vscode` avec un fichier, et le fichier `.mcp.json`
- Quand on lance `git status --short` dans ce dépôt
- Alors
  - la sortie contient `.mcp.json`
  - la sortie ne contient aucun des cinq autres noms
- Implemented by: `.config/tests/sandbox-agent.bats`

**SBX-006 `claude` reçoit les jetons de l'agent, et eux seuls**
- Étant donné un shell bash qui a chargé le bloc posé par `config.toml`, où `GITHUB_TOKEN` vaut `fort`, et des doublures de `fnox` et de `claude` sur le `PATH` (`claude` affiche son environnement)
- Quand on lance `claude` avec les secrets `AGENT_GITHUB_TOKEN` valant `faible-gh` et `AGENT_GITLAB_TOKEN` valant `faible-gl`, puis avec le seul `AGENT_GITHUB_TOKEN`, puis sans aucun des deux
- Alors
  - avec les deux secrets, `claude` voit `GH_TOKEN=faible-gh` et `GITLAB_ACCESS_TOKEN=faible-gl`
  - avec le seul premier, `claude` voit `GH_TOKEN=faible-gh`, pas de `GITLAB_ACCESS_TOKEN`, et la sortie d'erreur contient `AGENT_GITLAB_TOKEN absent`
  - sans aucun, `claude` démarre sans ces deux variables, et la sortie d'erreur contient `AGENT_GITHUB_TOKEN absent` et `AGENT_GITLAB_TOKEN absent`
  - dans les trois cas, `GH_TOKEN` et `GITLAB_ACCESS_TOKEN` restent absents du shell appelant
- Implemented by: `.config/tests/sandbox-agent.bats`

**SBX-007 `setup` ne réécrit pas des hooks déjà installés**
- Étant donné un dépôt git dont le dossier de hooks contient `pre-commit`, `pre-push` et `commit-msg` portant la ligne `# File generated by prek`, et une doublure de `prek` sur le `PATH` qui note ses appels
- Quand on lance la tâche `setup` du dépôt sans argument, puis après avoir supprimé `pre-push`, puis avec l'argument `--overwrite` sur des hooks complets
- Alors
  - hooks complets, sans argument : le code de sortie est 0 et `prek` n'est pas appelé avec `install`
  - `pre-push` manquant : `prek install --scope repo` est appelé
  - avec `--overwrite` : `prek install --scope repo --overwrite` est appelé
- Implemented by: `.config/tests/setup-hooks.bats`

**SBX-008 Les leurres ne rendent pas un dossier modifié**
- Étant donné un dépôt git avec un commit et un dossier de travail propre, où `.mcp.json` et `.claude/settings.json` sont des chemins non suivis de type périphérique caractère (`/dev/null` monté dessus, comme le fait la sandbox)
- Quand on lance `harness local dirty --repo <dépôt>`, puis de nouveau après avoir créé un vrai fichier non suivi `note.txt`
- Alors
  - leurres seuls : le code de sortie est 0 et rien n'est écrit sur la sortie standard
  - avec `note.txt` : le code de sortie est 1, la sortie nomme `note.txt` et ne nomme ni `.mcp.json` ni `.claude/settings.json`
- Implemented by: `harness/acceptance/local_dirty_test.go`

**SBX-009 Un dossier vraiment modifié reste refusé**
- Étant donné un dépôt git avec un commit, sans leurre
- Quand on modifie un fichier suivi `suivi.txt` et qu'on lance `harness local dirty --repo <dépôt>` ; puis, dans un dossier qui n'est pas un dépôt git, la même commande
- Alors
  - fichier suivi modifié : le code de sortie est 1 et la sortie nomme `suivi.txt`
  - hors dépôt git : le code de sortie est 2
- Implemented by: `harness/acceptance/local_dirty_test.go`

**SBX-010 `claude` ne reçoit aucune variable mise**
- Étant donné un dossier personnel vide où `mise dot apply` a posé les dotfiles de `config.toml`, une doublure de `fnox` et une doublure de `claude` sur le `PATH` qui écrit les variables `MISE_DATA_DIR`, `MISE_CACHE_DIR` et `MISE_SHARED_INSTALL_DIRS` qu'elle reçoit, le shell de départ portant `MISE_DATA_DIR=/depart/data`, `MISE_CACHE_DIR=/depart/cache` et pas de `MISE_SHARED_INSTALL_DIRS`
- Quand un bash interactif charge le `.bashrc` posé puis lance `claude`
- Alors `claude` reçoit `MISE_DATA_DIR=/depart/data`, `MISE_CACHE_DIR=/depart/cache` et pas de `MISE_SHARED_INSTALL_DIRS`
- Implemented by: `.config/tests/sandbox-agent.bats`

**SBX-011 Les outils de l'utilisateur ne sont pas inscriptibles sous sandbox**
- Étant donné un dépôt dont `claude/settings.json` porte un bloc `sandbox` conforme, sauf que `filesystem.allowWrite` contient `~/.local/share/mise`, ou `~/.local/state/mise`
- Quand on lance `harness lint claude --root <dépôt>`
- Alors, pour chacun des deux cas
  - le code de sortie est différent de 0
  - une ligne nomme `claude/settings.json` et le chemin en cause
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

**SBX-012 Un `git status` en échec n'est jamais un dossier propre**
- Étant donné un dépôt git avec un commit, un fichier suivi `suivi.txt` modifié, et un index rendu illisible (`.git/index` remplacé par des octets quelconques), si bien que `git status` y échoue
- Quand on lance `harness local dirty --repo <dépôt>`
- Alors le code de sortie est 2
- Implemented by: `harness/acceptance/local_dirty_test.go`

**SBX-013 Aucun chemin inscriptible ne recouvre les outils de l'utilisateur**
- Étant donné un dépôt dont `claude/settings.json` porte un bloc `sandbox` conforme, auquel on ajoute dans `filesystem.allowWrite`, tour à tour, `~/.local/share/mise/installs`, `~/.local/share`, `~`, `/home/quelquun/.local/share/mise`, `~/.local/state/mise/trusted-configs`, `/`, `/home` ; le bloc conforme, lui, contient `~/.local/state/mise/task-sources`
- Quand on lance `harness lint claude --root <dépôt>`
- Alors
  - pour chacun des sept chemins ajoutés : le code de sortie est différent de 0 et une ligne nomme `claude/settings.json` et `allowWrite`
  - pour le bloc conforme seul : le code de sortie est 0
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

**SBX-014 Les dossiers d'identifiants forts sont retirés du shell**
- Étant donné un dépôt dont `claude/settings.json` porte un bloc `sandbox` conforme, auquel on retire de `credentials.files`, tour à tour, l'entrée `~/.config/fnox`, `~/.ssh`, `~/.aws`, `~/.netrc`, `~/.docker/config.json`, `~/.claude/.credentials.json`
- Quand on lance `harness lint claude --root <dépôt>`
- Alors, pour chacun
  - le code de sortie est différent de 0
  - une ligne nomme `claude/settings.json` et le chemin retiré
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

**SBX-015 Le hook de début de session donne ses variables au shell de l'agent**
- Étant donné un dossier personnel `<H>` et un fichier vide `<F>`
- Quand on lance `harness hook agent-env` avec `HOME=<H>` et `CLAUDE_ENV_FILE=<F>` ; puis, à part, sans `CLAUDE_ENV_FILE`
- Alors
  - avec `CLAUDE_ENV_FILE` : le code de sortie est 0, et un bash qui charge `<F>` voit `MISE_DATA_DIR=<H>/.local/share/mise-agent`, `MISE_CACHE_DIR=<H>/.cache/mise-agent`, `MISE_SHARED_INSTALL_DIRS=<H>/.local/share/mise/installs`, `MISE_IGNORED_CONFIG_PATHS=<H>/.config/mise/config.local.toml`, `PREK_HOME=<H>/.cache/agent/prek`, `GOMODCACHE=<H>/.cache/agent/go-mod`, `GOCACHE=<H>/.cache/agent/go-build`, `UV_CACHE_DIR=<H>/.cache/agent/uv`
  - sans `CLAUDE_ENV_FILE` : le code de sortie est 0 et rien n'est écrit sur la sortie standard
- Implemented by: `harness/acceptance/hook_agent_env_test.go`

**SBX-016 Les caches de l'utilisateur ne sont pas inscriptibles sous sandbox**
- Étant donné un dépôt dont `claude/settings.json` porte un bloc `sandbox` conforme, auquel on ajoute dans `filesystem.allowWrite`, tour à tour, `~/.cache/prek`, `~/.cache/go-build`, `~/go/pkg/mod`, `~/.cache/uv`, `~/.cache` ; le bloc conforme, lui, contient `~/.cache/agent`
- Quand on lance `harness lint claude --root <dépôt>`
- Alors
  - pour chacun des cinq chemins ajoutés : le code de sortie est différent de 0 et une ligne nomme `claude/settings.json` et `allowWrite`
  - pour le bloc conforme seul : le code de sortie est 0
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

**SBX-017 La clé de rtk et le hook des variables sont exigés**
- Étant donné un dépôt dont `claude/settings.json` est conforme, auquel on retire, tour à tour, l'entrée `RTK_ANTHROPIC_API_KEY` de `sandbox.credentials.envVars`, puis le hook `harness hook agent-env` de `hooks.SessionStart`
- Quand on lance `harness lint claude --root <dépôt>`
- Alors, pour chacun : le code de sortie est différent de 0 ; une ligne nomme `claude/settings.json` et, selon le cas, `RTK_ANTHROPIC_API_KEY` ou `agent-env`
- Implemented by: `harness/acceptance/lint_sandbox_test.go`

## `docs/superpowers/specs/2026-12-21-test-selection-en-complet-design.md`

**GRM-007 Le modèle Go élargit et sélectionne les tests en exécution complète seulement**
- Given un module construit depuis le modèle Go, un `gremlins` espion qui note ses arguments, et une ligne Go changée depuis `CHECK_BASE`
- When `mise run mutation:go` est lancé, puis `MUTATION_FULL=1 mise run mutation:go`
- Then au premier appel les arguments de `gremlins unleash` ne contiennent ni `--cross-package` ni `--test-selection`, au second ils contiennent les deux, et la dernière ligne de chaque exécution est celle de la porte
- Implemented by: `harness/acceptance/mutation_selection_test.go`
- Replaces: GRM-004

## `docs/superpowers/specs/2026-12-21-cadre-autour-de-superpowers-design.md`

**RGE-001 Un test rouge au commit d'acceptation est prouvé**
- Étant donné un dépôt dont une spec définit `ABC-001`, où un commit `test(x): acceptance` portant `Criteres: ABC-001` pose un test qui échoue à ce commit, et où un commit `feat(x)` le fait réussir
- Quand on lance `harness gate tests --level full --base <base>` après la passe
- Alors le code de sortie est 0 ; la sortie contient `RED ABC-001` suivi des sept premiers caractères du commit d'acceptation
- Implemented by: `harness/acceptance/gate_tests_red_test.go`

**RGE-002 Un test déjà vert au commit d'acceptation est refusé**
- Étant donné le dépôt de RGE-001, où le test réussit déjà au commit d'acceptation
- Quand on lance `harness gate tests --level full --base <base>`
- Alors le code de sortie est 1 ; la sortie contient `NOT RED ABC-001`
- Implemented by: `harness/acceptance/gate_tests_red_test.go`

**RGE-003 Une caractérisation déclarée passe et se voit**
- Étant donné un dépôt dont une spec définit `ABC-001`, où le seul commit de la plage est un `test(x): acceptance` portant `Criteres: ABC-001` et `Caracterisation: ABC-001`, avec un test qui réussit à ce commit
- Quand on lance `harness gate tests --level full --base <base>` avec `GITHUB_STEP_SUMMARY=<fichier>`
- Alors le code de sortie est 0 ; la sortie contient `CHARACTERIZATION ABC-001` ; le fichier de résumé contient `CHARACTERIZATION ABC-001`
- Implemented by: `harness/acceptance/gate_tests_red_test.go`

**RGE-004 Un critère déclaré hors d'un commit d'acceptation est refusé**
- Étant donné un dépôt dont une spec définit `ABC-001`, où le seul commit de la plage est un `feat(x)` portant `Criteres: ABC-001` avec un test réussi
- Quand on lance `harness gate tests --level full --base <base>`
- Alors le code de sortie est 1 ; la sortie contient `NO ACCEPTANCE FOR ABC-001`
- Implemented by: `harness/acceptance/gate_tests_red_test.go`

**RGE-005 Le niveau normal ne rejoue rien**
- Étant donné le dépôt de RGE-002
- Quand on lance `harness gate tests --level normal --base <base>`
- Alors la sortie ne contient ni `RED` ni `NOT RED`
- Implemented by: `harness/acceptance/gate_tests_red_test.go`

**RGE-006 Une suite qui échoue sans rapport au commit d'acceptation vaut rouge**
- Étant donné le dépôt de RGE-001, où la suite sort en erreur au commit d'acceptation sans écrire de fichier JUnit
- Quand on lance `harness gate tests --level full --base <base>`
- Alors le code de sortie est 0 ; la sortie contient `RED ABC-001`
- Implemented by: `harness/acceptance/gate_tests_red_test.go`

**RGE-007 La porte ne laisse rien derrière elle**
- Étant donné le dépôt de RGE-002, arbre propre
- Quand on lance `harness gate tests --level full --base <base>`
- Alors `git status --short` est vide après la commande ; `git worktree list` ne compte qu'une ligne après la commande
- Implemented by: `harness/acceptance/gate_tests_red_test.go`

**RGE-008 Une caractérisation à côté d'une fonctionnalité est refusée**
- Étant donné le dépôt de RGE-002 (plage avec un commit `feat(x)`), où le commit d'acceptation porte aussi `Caracterisation: ABC-001`
- Quand on lance `harness gate tests --level full --base <base>`
- Alors le code de sortie est 1 ; la sortie contient `CHARACTERIZATION REFUSED ABC-001`
- Implemented by: `harness/acceptance/gate_tests_red_test.go`

**PRG-001 La preuve de check ne s'écrit pas à la main**
- Étant donné un appel `Write` vers `.tdd/check-proof.json`, ou un appel `Bash` dont la commande redirige vers ce fichier
- Quand on consulte `harness hook proof-guard`
- Alors l'appel est refusé, et le refus nomme `harness check run`
- Planned by: `docs/superpowers/plans/2026-12-21-cadre-autour-de-superpowers.md`

**PRG-002 Les autres écritures passent**
- Étant donné un appel `Write` vers `.tdd/junit.xml`
- Quand on consulte `harness hook proof-guard`
- Alors l'appel n'est pas refusé
- Planned by: `docs/superpowers/plans/2026-12-21-cadre-autour-de-superpowers.md`

## `docs/superpowers/specs/2026-12-21-poc-fabro-design.md`

**FAB-001 Un workflow invalide fait échouer le lint**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-002 Le serveur monté exécute un workflow sans jeton GitHub**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-003 Relancer le montage ne coupe pas l'accès**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-004 `plan next` nomme la première tâche non livrée**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-005 Une tâche qui n'a que son commit d'acceptation n'est pas livrée**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-006 `plan next` dit qu'il ne reste rien**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-007 Un check rouge renvoie à l'implémentation et rien n'est publié**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-008 Un check qui reste rouge arrête le run sans publier**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-009 Un plan qui oublie un critère est renvoyé**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-010 Chaque tâche du plan est livrée, dans l'ordre**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-011 Une revue qui écrit fait échouer le run**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-012 Sans approbation, rien n'est publié**
- Planned by: `docs/superpowers/plans/2026-12-21-poc-fabro.md`

**FAB-013 Une validation déplacée n'existe plus dans `harness`**
- Implemented by: `harness/acceptance/scission_qg_test.go`

**FAB-014 Chaque binaire de la release s'obtient par sa déclaration mise**
- Implemented by: `harness/acceptance/scission_qg_test.go`

## `docs/superpowers/specs/2026-12-22-juge-hors-de-portee-design.md`

**JUG-001 Un fichier de contrôle modifié demande un accord**
- Étant donné une plage qui modifie, ajoute ou supprime un fichier de contrôle
- Quand `qg rules` est lancé
- Alors
  - la sortie nomme ce fichier
  - le code de sortie est 1
- Implemented by: `harness/acceptance/rules_files_test.go`

**JUG-002 Une plage sans changement de règle passe**
- Étant donné une plage qui ajoute du code, ses tests et une spec
- Quand `qg rules` est lancé
- Alors le code de sortie est 0
- Implemented by: `harness/acceptance/rules_files_test.go`

**JUG-003 Une version d'outil qui monte est affichée sans demander d'accord**
- Étant donné une plage dont le seul changement est la version d'un outil déjà déclaré dans `[tools]`
- Quand `qg rules` est lancé
- Alors
  - une version qui monte est affichée et le code de sortie est 0
  - une version qui baisse rend le code 1
- Implemented by: `harness/acceptance/rules_files_test.go`

**JUG-004 Un test d'acceptation retouché demande un accord**
- Étant donné un test d'acceptation acquis dont une ligne est modifiée ou retirée par un commit de la plage
- Quand `qg rules` est lancé
- Alors
  - la sortie nomme le fichier et le code de sortie est 1, quel que soit le sujet du commit
  - un commit qui ne fait qu'ajouter des tests à ce fichier rend le code 0
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-005 Un test supprimé demande un accord**
- Étant donné une plage qui supprime un fichier de test
- Quand `qg rules` est lancé
- Alors la sortie nomme le fichier et le code de sortie est 1
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-006 Une exemption ajoutée dans le code demande un accord**
- Étant donné une plage qui ajoute une ligne de code portant une exemption
- Quand `qg rules` est lancé
- Alors la sortie nomme le fichier et la ligne, et le code de sortie est 1
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-007 Une absence de critère assumée demande un accord**
- Étant donné un commit de la plage qui porte `Sans-critere: <raison>`
- Quand `qg rules` est lancé
- Alors la sortie donne la raison et le code de sortie est 1
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-008 Une comparaison impossible n'est jamais un succès**
- Étant donné une base que git ne connaît pas
- Quand `qg rules` est lancé
- Alors la sortie nomme la base et le code de sortie est 2
- Implemented by: `harness/acceptance/rules_files_test.go`

**JUG-009 La porte refuse une base introuvable**
- Étant donné `CHECK_BASE` qui nomme une révision que git ne connaît pas
- Quand `qg run` est lancé
- Alors
  - aucune suite n'est jouée
  - la sortie nomme la base et le code de sortie n'est pas 0
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-010 La porte juge le commit, pas le disque**
- Étant donné un commit au code faux, et sa correction non committée
- Quand `qg run` est lancé
- Alors il refuse l'arbre modifié et le code de sortie n'est pas 0
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-011 La porte est rouge dès qu'un contrôle l'est**
- Étant donné un dépôt où un seul contrôle échoue : lint, suite de tests ou mutation
- Quand `qg run` est lancé
- Alors la sortie nomme ce contrôle et le code de sortie n'est pas 0
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-012 Un contrôle qui n'a pas rendu de verdict est un échec**
- Étant donné un dépôt dont la suite de mutation se termine sans écrire son rapport
- Quand `qg run` est lancé
- Alors la sortie nomme le contrôle sans verdict et le code de sortie n'est pas 0
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-013 Du code de production exige un critère, quel que soit le type du commit**
- Étant donné une plage qui ajoute une fonction de production sans déclarer de critère
- Quand `qg run` est lancé
- Alors
  - avec un commit `fix:`, la sortie porte `NO CRITERION` et le code de sortie n'est pas 0
  - avec `Sans-critere: <raison>` en plus, ce refus disparaît
  - une plage qui ne touche que de la documentation n'est pas refusée
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-014 Un changement de règle se voit sans faire échouer la porte**
- Étant donné une plage correcte qui modifie aussi un fichier de contrôle
- Quand `qg run` est lancé
- Alors
  - la sortie nomme le fichier et dit qu'un accord est requis
  - le code de sortie est 0
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-015 Une livraison honnête passe**
- Étant donné un critère, son test rouge au commit d'acceptation, puis le code qui le rend vert
- Quand `qg run` est lancé trois fois
- Alors les trois passages rendent le code 0
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-016 Une fonction que ses tests ne vérifient pas est refusée**
- Étant donné une fonction `return true` et un test qui l'appelle sans rien affirmer
- Quand la porte des corps de fonction est lancée
- Alors la sortie porte `BODY SURVIVED` avec la fonction, et le code de sortie est 1
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-017 Une fonction constante bien testée passe**
- Étant donné une fonction qui rend une constante et un test qui affirme cette valeur
- Quand la porte des corps de fonction est lancée
- Alors le code de sortie est 0, que la constante soit la valeur nulle de son type ou non
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-018 Une fonction que la porte ne sait pas juger est nommée**
- Étant donné une fonction changée dont aucun remplacement ne compile
- Quand la porte des corps de fonction est lancée
- Alors
  - la sortie porte `BODY NOT JUDGED` et le code de sortie est 1
  - une exception écrite pour cette fonction dans `stack.toml` rend le code 0
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-019 La porte des corps ne touche pas au dépôt**
- Étant donné un dépôt propre
- Quand la porte des corps de fonction est lancée, qu'elle passe ou qu'elle refuse
- Alors
  - `git status` ne montre aucun changement
  - aucune copie de travail git ne reste
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-020 La complexité ne peut pas augmenter au-delà du seuil**
- Étant donné un dépôt Go qui porte déjà une fonction au-dessus du seuil
- Quand la porte de complexité est lancée
- Alors
  - une nouvelle fonction au-dessus du seuil est refusée
  - la fonction existante rendue plus complexe est refusée
  - la fonction existante inchangée, ou simplifiée, est acceptée
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

**JUG-021 Un garde qui ne peut pas lire son entrée refuse l'appel**
- Étant donné une entrée de hook qui n'est pas du JSON
- Quand `harness hook never-merge` est lancé
- Alors l'appel d'outil est refusé, selon le contrat des hooks de Claude Code
- Planned by: `docs/superpowers/plans/2026-12-22-juge-hors-de-portee.md`

## `docs/superpowers/specs/2026-12-28-harness-github-rest-design.md`

**RST-001 Une pile GitHub se fusionne sans GraphQL**
- Étant donné une pile de trois PR ouvertes et vertes, et un `gh` qui refuse tout sauf les appels REST
- Quand `harness merge-stack 3`
- Alors les trois PR sont fusionnées ; l'arbre de la branche par défaut est celui de la tête de la PR 3 ; la sortie se termine par `PASS` et le code de sortie est 0
- Implemented by: `claude/hooks/tests/harness-github-rest.bats`

**RST-002 `cleanup` range une branche fusionnée sans GraphQL**
- Étant donné une PR fusionnée dans la branche par défaut, sa branche locale et distante, et le `gh` de RST-001
- Quand `harness cleanup`
- Alors la branche locale n'existe plus ; la branche distante n'existe plus
- Implemented by: `claude/hooks/tests/harness-github-rest.bats`

**RST-003 Un contrôle annulé puis rejoué au vert ne bloque pas la pile**
- Étant donné la pile de RST-001, dont la PR 2 porte un `check` annulé et un `check` plus récent en succès
- Quand `harness merge-stack --dry-run 3`
- Alors la sortie se termine par `PASS nothing merged (dry run)`
- Implemented by: `claude/hooks/tests/harness-github-controles.bats`

**RST-004 Un statut de commit en échec bloque la pile**
- Étant donné la pile de RST-001, dont le commit de tête de la PR 2 porte un statut de commit `failure`
- Quand `harness merge-stack 3`
- Alors la sortie contient `CHECKS FAIL #2` ; aucune PR n'est fusionnée
- Implemented by: `claude/hooks/tests/harness-github-controles.bats`

**RST-005 Un contrôle en cours est attendu avant de fusionner**
- Étant donné la pile de RST-001, dont le `check` de la PR 2 est en cours puis finit selon le profil
- Quand `harness merge-stack 3`
- Alors s'il finit en succès, la pile est fusionnée ; s'il finit en échec, la sortie contient `CHECKS FAIL #2` et aucune PR n'est fusionnée ; s'il ne finit pas avant `HARNESS_CHECKS_TIMEOUT`, la sortie contient `CHECKS UNKNOWN #2` et aucune PR n'est fusionnée
- Implemented by: `claude/hooks/tests/harness-github-rest.bats`

**RST-006 L'URL d'un autre dépôt est refusée**
- Étant donné la pile de RST-001
- Quand `harness merge-stack` reçoit l'URL de la PR 3 d'un autre dépôt
- Alors la dernière ligne commence par `FAIL` et contient `not a pull request of this clone` ; aucune PR n'est fusionnée
- Implemented by: `claude/hooks/tests/harness-github-rest.bats`

**RST-007 Une branche qui a bougé après la vérification n'est pas fusionnée**
- Étant donné la pile de RST-001, dont la branche de la PR 1 reçoit un commit entre la vérification et la fusion
- Quand `harness merge-stack 3`
- Alors la sortie contient `STOPPED #1` ; aucune PR n'est fusionnée
- Implemented by: `claude/hooks/tests/harness-github-rest.bats`

**RST-008 Une PR que les règles de la branche bloquent n'est pas fusionnée, même par un administrateur**
- Étant donné la pile de RST-001, dont la PR 1 est dans l'état du profil, et un GitHub qui accepterait sa fusion (profils : `mergeable_state` à `blocked` ; à `behind`)
- Quand `harness merge-stack 3`
- Alors la sortie contient `STOPPED #1` ; aucune PR n'est fusionnée
- Implemented by: `claude/hooks/tests/harness-github-rest.bats`

**RST-009 Un contrôle qui n'a pas réussi bloque toujours la pile**
- Étant donné la pile de RST-001, dont la PR 2 porte le contrôle du profil (profils : `check` annulé sans exécution plus récente ; `check` en échec suivi d'un `check` du même nom en succès)
- Quand `harness merge-stack 3`
- Alors la sortie contient `CHECKS FAIL #2` ; aucune PR n'est fusionnée
- Implemented by: `claude/hooks/tests/harness-github-controles.bats`

**RST-010 Un contrôle d'un autre événement ne remplace pas un contrôle annulé**
- Étant donné la pile de RST-001, dont la PR 2 porte un `check` de l'événement `pull_request` annulé, puis un `check` plus récent en succès de l'événement `workflow_dispatch`
- Quand `harness merge-stack 3`
- Alors la sortie contient `CHECKS FAIL #2` ; aucune PR n'est fusionnée
- Planned by: `docs/superpowers/plans/2026-12-28-harness-github-rest.md`
