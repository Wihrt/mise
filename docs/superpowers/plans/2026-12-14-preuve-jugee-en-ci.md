# La preuve d'une merge request est jugée en CI — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `mise run check full` échoue quand une suite de tests n'a pas tourné ou n'a joué aucun test, quand un test est sauté sans exception, quand un critère livré n'a pas de test, ou quand un test d'acceptation est retouché ; il montre ce que la merge request change à sa règle.

**Architecture:** une commande `harness gate tests`, appelée par la tâche `check` après les suites et avant le résumé. Le jugement est un paquet de domaine pur (`internal/domain/evidence`) ; `internal/app/gate` lit le rapport de mise, les JUnit, `stack.toml` et git par ses ports existants. Le script `check` enchaîne et transmet le code de sortie, il ne juge rien.

**Tech Stack:** Go 1.27 (module `harness/`), mise 2026.12.6 (`--report-file`), bash (`mise-tasks/check`), gotestsum et bats pour les JUnit.

**Spec:** `docs/superpowers/specs/2026-12-14-preuve-jugee-en-ci-design.md` · **ADR:** `docs/adr/0014-la-preuve-d-une-merge-request-est-ce-que-la-ci-a-juge.md`

## Global Constraints

- Exécution par `stacked-tdd-mr` : une tâche = une branche = une merge request, empilées. La spec, l'ADR et ce plan sont le commit `docs(spec)` de la première.
- Aucun code de test d'acceptation dans ce plan : chaque tâche nomme ses critères, l'acceptance-writer écrit les tests dans `harness/acceptance/`, un fichier par tâche.
- Frontière de tous les critères : `mise run check` dans un dépôt git jetable construit depuis les gabarits (`tooledRepo`, `harness/acceptance/helpers_test.go:371`), le binaire donné par `CHECK_HARNESS`.
- Lignes de sortie, exactement : `NOT RUN <tâche>`, `NO REPORT <tâche>`, `NO TESTS <tâche>`, `SKIPPED <tâche> <test>`, `STALE EXCEPTION <clé>`, `NO TEST FOR <ID>`, `UNKNOWN CRITERION <ID>`, `NO CRITERION`, `ACCEPTANCE TOUCHED <fichier> <sha court>`, `RULE CHANGED <quoi> <fichier>`. Dernière ligne `PASS` ou `FAIL`. Codes 0, 1, et 2 pour une erreur d'usage ou d'environnement.
- Une suite de tests est une tâche de `CHECK_TASKS` dont le nom commence par `test:`.
- Niveaux : `NOT RUN`, `SKIPPED`, `STALE EXCEPTION`, `NO TEST FOR`, `UNKNOWN CRITERION`, `NO CRITERION` en `full` seulement ; `NO REPORT`, `NO TESTS`, `ACCEPTANCE TOUCHED` en `normal` et `full`. `lite` n'appelle pas la porte.
- Plage de commits : `git log --no-merges <base>..HEAD`.
- `harness check summary` ne change toujours pas le statut de la passe.
- `mise-tasks/check` et `claude/skills/repo-tooling/templates/mise-tasks/check` restent identiques à leur différence près d'aujourd'hui : toute modification de l'un va dans l'autre, dans le même commit.
- La porte ne rend jamais verte une passe rouge : son code de sortie n'est lu que pour faire échouer.

## Review Focus

- **`CHECK_REPORT_DIR` désactivé pour la passe** (dossier non vide que `check` ne possède pas, `prepare_reports` renvoie 1). Attendu en `full` : `NO REPORT` pour chaque suite, la passe échoue, et le message de `check` sur le dossier reste lisible juste au-dessus. Test unitaire en tâche 1 (`TestsOptions.Reports` vide).
- **`harness` plus ancien que la porte** (dépôt outillé pas encore migré : `gate tests` y sort 2). Attendu : `check full` échoue avec `check: no gate on the tests: …`, `check normal` avertit et garde son statut. Le cas « commande absente » est une clause de PRF-006 ; le cas « commande présente qui sort 2 » reçoit un test bats dans `harness/hooks` ou un test unitaire du script en tâche 1, avec un faux `harness`.
- **Plage vide ou `CHECK_BASE` introuvable** (push sur la branche par défaut, `check full` en CI sur `main`). Attendu : aucune ligne tirée de l'historique, les lignes tirées des rapports restent jugées. Test unitaire en tâche 3 (`Commits` vide).
- **Un même identifiant déclaré par deux commits d'acceptation** (changement de critère, `stacked-tdd-mr` étape 5). Attendu : jugé une fois. Test unitaire en tâche 3.
- **JUnit illisible ou tronqué** (suite tuée par un délai). Attendu : `NO REPORT <tâche>` et non un code 2, pour que la ligne nomme la suite. Test unitaire en tâche 1.

---

### Task 0: Relevés avant la porte

**Critères :** aucun (relevé, commit `docs(spec)`).

**Files:**
- Modify: `docs/superpowers/specs/2026-12-14-preuve-jugee-en-ci-design.md`, section « Ce qui est établi ».

- [ ] **Step 1:** lire l'artefact `check-report` de la dernière passe `tooling` verte sur `main` (`gh api repos/Wihrt/mise/actions/runs?branch=main`, puis l'artefact). Compter les tests sautés par suite, relever leurs noms.
- [ ] **Step 2:** relever, dans les gabarits et les skills de pile (`stack-py-app`, `helm-chart-authoring`, `acceptance-writer.md`), le nom de test que pytest, helm-unittest, Bruno et Playwright écrivent dans leur JUnit pour un test nommé d'après un critère. Un outil sans exemple dans le dépôt est noté « non relevé », sans essai inventé.
- [ ] **Step 3:** écrire les deux relevés dans la spec, à la place de « Non vérifié », et commit `docs(spec): relevés des tests sautés et des noms de tests`.
- [ ] **Step 4:** si plus de cinq tests sont sautés en CI, s'arrêter et le dire à Arnaud avant la tâche 2 (la spec prévoit alors `--baseline`, qui n'est pas dans ce plan).

### Task 1: La porte des suites

**Critères :** PRF-001, PRF-006 · **Fichier de test :** `harness/acceptance/gate_tests_suites_test.go`.

**Files:**
- Create: `harness/internal/domain/evidence/evidence.go`, `harness/internal/domain/evidence/suites.go` (+ `_test.go`)
- Create: `harness/internal/app/gate/tests.go` (+ `_test.go`)
- Modify: `harness/cmd/harness/gate.go` (mode `tests`, usage), `harness/cmd/harness/gate_test.go`
- Modify: `mise-tasks/check`, `claude/skills/repo-tooling/templates/mise-tasks/check`
- Modify: `claude/skills/repo-tooling/SKILL.md` (paragraphe de `check`), `README.md`

**Interfaces:**
- Produces, `evidence` :
  - `type Finding struct{ Kind, Subject, Detail string }` ; `func (f Finding) Line() string` (les trois champs non vides, séparés par une espace) ; `func (f Finding) Blocking() bool` (faux pour `RULE CHANGED`).
  - constantes `NotRun = "NOT RUN"`, `NoReport = "NO REPORT"`, `NoTests = "NO TESTS"`.
  - `func TestSuites(checkTasks []string) []string`
  - `func Suites(report checkreport.Report, tests testreport.Set, suites []string, full bool) []Finding`
- Produces, `gate` :
  - `type TestsOptions struct{ Repo, Report, Reports, Level, Base string; CheckTasks []string; Summary string }` (`Summary` : chemin de `GITHUB_STEP_SUMMARY`, vide hors GitHub).
  - `func (g *Gate) Tests(o TestsOptions) int`
- Produces, ligne de commande : `harness gate tests --report FILE --level normal|full [--reports DIR] [--base REV] [--repo DIR]` ; `CHECK_TASKS` et `GITHUB_STEP_SUMMARY` lus dans l'environnement par `cmd/harness`.
- Consumes: `checkreport.Parse`, `checkreport.Task{Name, Status}`, `testreport.Build`, `testreport.Set.ByTask`, ports `gate.Files` et `gate.Git`.

- [ ] **Step 0:** inventaire des critères antérieurs que la porte change (spec, « Critères antérieurs que cette spec change ») : `rg -n '"full"' harness/acceptance` puis, pour chaque test qui attend un succès de `check full`, noter s'il a un `harness` et si ses suites `test:*` écrivent un JUnit. Connus : RES-007 et RES-030 (`check_summary_test.go:747-780`). La liste va dans le registre comme `Criterion change:` et dans le bloc « Critères modifiés » de la merge request ; chaque test concerné est repris par un nouveau commit d'acceptation, jamais par l'implementer.
- [ ] **Step 1:** commit d'acceptation PRF-001 et PRF-006 par l'acceptance-writer. `mise run test:go` : ces tests échouent, et seulement eux.
- [ ] **Step 2:** `evidence.Suites` avec ses tests unitaires : suite réussie avec un test ; JUnit sans test ; pas de JUnit ; JUnit illisible ; suite absente du rapport en `full` et en `normal` ; tâche hors `test:` ignorée.
- [ ] **Step 3:** `gate.Tests` et le mode `tests` de `cmd/harness` ; test unitaire du cas `Reports` vide.
- [ ] **Step 4:** dans les deux fichiers `check`, une fonction `judge` appelée dans `run_suites` entre les suites et `summarize` :
  - elle lance `"$harness" gate tests --report "$report" --level "$level" --base "$CHECK_BASE" ${CHECK_REPORT_DIR:+--reports "$CHECK_REPORT_DIR"}` ;
  - code 1 : la passe échoue si elle réussissait ;
  - `harness` absent, ou code 2 : en `full` la passe échoue avec `check: no gate on the tests: <raison>` sur stderr ; en `normal` la même ligne, et le statut de la passe est gardé.
- [ ] **Step 5:** `mise run test:go` et `mise run test:hooks` verts ; `mise run check full` vert sur ce dépôt (ses trois suites `test:*` écrivent déjà leur JUnit).
- [ ] **Step 6:** documentation, puis commit `feat(preuve): check full échoue quand une suite de tests ne joue aucun test`.

### Task 2: Les tests sautés et leurs exceptions

**Critères :** PRF-002 · **Fichier de test :** `harness/acceptance/gate_tests_skipped_test.go`.

**Files:**
- Create: `harness/internal/domain/evidence/exceptions.go` (+ `_test.go`)
- Modify: `harness/internal/domain/tooling/declaration.go` (+ test) : `tests` devient une table réservée de `[exceptions]`, comme `ci` (`declaration.go:97-113`) ; ses clés sont libres, sa raison obligatoire.
- Modify: `harness/internal/app/gate/tests.go`
- Modify: `stack.toml` (les exceptions que le relevé de la tâche 0 justifie, aucune autre), `claude/skills/repo-tooling/SKILL.md`

**Interfaces:**
- Consumes: `evidence.Finding`, `evidence.Suites` (tâche 1).
- Produces:
  - constantes `Skipped = "SKIPPED"`, `Stale = "STALE EXCEPTION"`.
  - `type Exceptions map[string]string` (clé `<tâche>` ou `<tâche> <test>`, valeur : la raison).
  - `func Skips(tests testreport.Set, suites []string) []Finding` (`Subject` la tâche, `Detail` le `Name` du test).
  - `func Excuse(findings []Finding, ex Exceptions, full bool) []Finding` : retire ce qu'une exception couvre ; en `full`, ajoute un `STALE EXCEPTION <clé>` par exception qui n'a rien couvert. Une clé `<tâche>` couvre `NOT RUN`, `NO REPORT` et `NO TESTS` de cette suite, jamais `SKIPPED`.

- [ ] **Step 1:** commit d'acceptation PRF-002. Échec attendu, lui seul.
- [ ] **Step 2:** `Skips` et `Excuse` avec leurs tests unitaires, dont : deux tests de même nom couverts par une exception ; exception de suite qui ne couvre pas un test sauté ; `full` faux, aucune ligne `STALE EXCEPTION`.
- [ ] **Step 3:** `declaration.go` accepte `[exceptions.tests]` ; une raison vide est refusée comme pour les autres exceptions.
- [ ] **Step 4:** `gate.Tests` lit `stack.toml` du dépôt (absent : aucune exception) et applique `Skips` en `full`, puis `Excuse`.
- [ ] **Step 5:** `mise run check full` sur ce dépôt ; commit `feat(preuve): un test sauté sans exception fait échouer check full`.

### Task 3: Les critères livrés

**Critères :** PRF-003, PRF-007 · **Fichier de test :** `harness/acceptance/gate_tests_criteria_test.go`.

**Files:**
- Create: `harness/internal/domain/evidence/criteria.go` (+ `_test.go`)
- Modify: `harness/internal/app/gate/tests.go`
- Modify: `claude/agents/acceptance-writer.md` (la ligne `Criteres:` en fin de message), `claude/skills/stacked-tdd-mr/SKILL.md` (étapes 3 et 3b, et « Direct fix » : la porte ne demande aucun critère à une plage sans `feat`)

**Interfaces:**
- Produces:
  - `type Commit struct{ SHA, Subject string; Criteria []string; Files []string }` (du plus ancien au plus récent ; `Files` : chemins ajoutés, modifiés ou supprimés).
  - `func ParseCriteria(message string) []string` : identifiants des lignes `Criteres:` du message, séparés par des espaces ou des virgules.
  - `func SpecIDs(markdown string) []string` : les `<ID>` des titres `### <ID> — …` placés sous un titre `## Critères d'acceptation` ou `## Acceptance criteria`, jusqu'au `## ` suivant.
  - `func Normalize(s string) string` : minuscules, lettres et chiffres seuls.
  - `func Criteria(commits []Commit, known []string, tests testreport.Set) []Finding` : `UNKNOWN CRITERION`, `NO TEST FOR`, et `NO CRITERION` quand un `Subject` commence par `feat` et qu'aucun commit ne déclare de critère. Un test compte s'il a réussi et si `Normalize(nom)` contient `Normalize(ID)`.
- Consumes, dans `gate.Tests` : `git log --no-merges --reverse --format=… <base>..HEAD` avec `--name-status`, et `git ls-files '*.md'` pour les specs.

- [ ] **Step 1:** commit d'acceptation PRF-003 et PRF-007. Échec attendu, eux seuls.
- [ ] **Step 2:** `criteria.go` avec ses tests unitaires, dont : `TestABC001_x`, `ABC-001 x` et `[ABC-001] x` trouvés ; test échoué ou sauté qui ne compte pas ; identifiant déclaré deux fois jugé une fois ; plage vide ; plage `fix` seule ; `feat` avec critère.
- [ ] **Step 3:** `gate.Tests` construit les `Commit` et la liste des identifiants connus ; ces lignes en `full` seulement ; `Base` vide ou introuvable : aucune ligne d'historique.
- [ ] **Step 4:** agent et skill ; commit `feat(preuve): un critère livré sans test réussi fait échouer check full`.
- [ ] **Step 5:** le commit d'acceptation de cette tâche et des suivantes porte lui-même sa ligne `Criteres:`.

### Task 4: Les tests d'acceptation ne sont pas retouchés

**Critères :** PRF-004 · **Fichier de test :** `harness/acceptance/gate_tests_acceptance_test.go`.

**Files:**
- Create: `harness/internal/domain/evidence/acceptance.go` (+ `_test.go`)
- Modify: `harness/internal/app/gate/tests.go`, `claude/skills/stacked-tdd-mr/SKILL.md` (étape 3b : « Nothing checks this order any more » devient la règle que la porte tient)

**Interfaces:**
- Consumes: `evidence.Commit` (tâche 3).
- Produces:
  - `func IsAcceptance(subject string) bool` : vrai pour `test(<slug>): acceptance`, suivi ou non d'un texte.
  - `func Acceptance(commits []Commit) []Finding` : pour chaque fichier d'un commit d'acceptation, un `ACCEPTANCE TOUCHED <fichier> <sha court>` par commit postérieur non d'acceptation qui le touche.

- [ ] **Step 1:** commit d'acceptation PRF-004. Échec attendu, lui seul.
- [ ] **Step 2:** `acceptance.go` avec ses tests unitaires : `feat` qui ne touche pas le fichier ; `feat` qui le modifie ; `feat` qui le supprime ; second commit d'acceptation qui le modifie ; commit antérieur au commit d'acceptation ignoré.
- [ ] **Step 3:** `gate.Tests` l'applique en `normal` et en `full`.
- [ ] **Step 4:** skill ; commit `feat(preuve): un test d'acceptation retouché par un commit de code fait échouer la passe`.

### Task 5: Ce que la merge request change à sa règle

**Critères :** PRF-005 · **Fichier de test :** `harness/acceptance/gate_tests_rule_test.go`.

**Files:**
- Create: `harness/internal/domain/evidence/rule.go` (+ `_test.go`)
- Modify: `harness/internal/app/gate/tests.go`, `README.md`, `claude/skills/repo-tooling/SKILL.md`

**Interfaces:**
- Produces:
  - constante `RuleChanged = "RULE CHANGED"`.
  - `type FileChange struct{ Path string; Deleted bool; Before, After string }` (contenus à `base` et à `HEAD`, vides quand le fichier n'existe pas).
  - `func RuleChanges(changes []FileChange) []Finding`, `Subject` parmi `CHECK_TASKS`, `sources`, `exceptions`, `hooks`, `ci`, `test`, `Detail` le chemin :
    - `CHECK_TASKS` : la valeur de `CHECK_TASKS` diffère dans `mise.toml` ou `.config/mise.toml` ;
    - `sources` : une ligne `#MISE sources=` diffère dans un fichier sous `mise-tasks/` ;
    - `exceptions` : la table `[exceptions]` de `stack.toml` diffère, `COVERAGE.md` change, ou un fichier sous `mise-tasks/mutation/` change ;
    - `hooks` : `.pre-commit-config.yaml` change ;
    - `ci` : un fichier sous `.github/workflows/` ou `.gitlab-ci.yml` change ;
    - `test` : un fichier supprimé dont le nom finit par `_test.go` ou `.bats`, commence par `test_`, ou se trouve sous un dossier `tests/`.
- Consumes: `git diff --name-status <base>...HEAD`, `git show <rev>:<chemin>`.

- [ ] **Step 1:** commit d'acceptation PRF-005. Échec attendu, lui seul.
- [ ] **Step 2:** `rule.go` avec un test unitaire par `Subject`, et le cas d'un `mise.toml` modifié sans que `CHECK_TASKS` change (aucune ligne).
- [ ] **Step 3:** `gate.Tests` imprime ces lignes avant les lignes bloquantes ; elles ne comptent pas dans le verdict. Avec `Summary` non vide, il y ajoute une section `## La règle a changé`, une ligne par `Finding`.
- [ ] **Step 4:** `mise run check full` sur ce dépôt : la branche de cette pile modifie `mise-tasks/check`, aucune des catégories ci-dessus ; la sortie attendue ne porte donc de ligne `RULE CHANGED` que pour `stack.toml`, si la tâche 2 y a posé une exception.
- [ ] **Step 5:** documentation ; commit `feat(preuve): check montre ce que la merge request change à sa règle`.

## Après la pile

- Revue finale, diagramme (`harness diagram --spec` sur la spec) et couverture, comme `stacked-tdd-mr` étape 8.
- Les dépôts outillés reçoivent la porte par leur commit `chore(tooling)`, après la release de `harness` qui la contient : hors de ce plan.
