# Le juge hors de portée — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** une seule commande, `mise run quality-gate`, rend le verdict d'une merge request, et tout changement d'une règle qui la juge attend l'accord d'Arnaud sur GitHub.

**Architecture:** `qg rules` compare deux révisions git sans rien exécuter ; le workflow `regle`, lu depuis `main`, le lance et demande l'accord. `qg run` remplace l'enchaînement bash de `check full` et appelle toutes les portes, dont deux nouvelles : corps de fonction et complexité.

**Tech Stack:** Go (module `harness/`), mise, GitHub Actions ; `github.com/fzipp/gocyclo` v0.6.0 et `github.com/uudashr/gocognit` v1.3.0 (nouvelles dépendances).

**Spec:** `docs/superpowers/specs/2026-12-22-juge-hors-de-portee-design.md` ; ADR 0021.

## Préalables

La scission (#254, #258) et la preuve du rouge (#249, #250) sont sur `main` : la première depuis le 2026-12-22, la seconde depuis le 2026-12-23. La v0.21.0 publie `qg`, encore sans la preuve du rouge.

- Réglages d'Arnaud, indépendants du code : ruleset de `mise` (exiger `check`, `tooling`, `release-build`), ruleset de `devkit` (activer, exiger `check`), jeton de l'agent à portée fine.

## Global Constraints

- Codes de sortie de `qg` : 0 vert, 1 refus (`qg rules` : accord requis), 2 impossible de conclure. Une commande git qui échoue rend 2, jamais une liste vide.
- `qg rules` n'exécute, n'extrait et n'importe rien du dépôt jugé : il lit des objets git.
- Lignes de sortie en anglais ; dernière ligne `PASS` ou `FAIL`, sauf `qg rules` : `PASS`, `APPROVAL REQUIRED` ou `FAIL`.
- Seuils : 10 en complexité cyclomatique, 15 en complexité cognitive.
- Toute exception s'écrit dans `stack.toml`, avec sa raison ; une raison vide est refusée.
- Les tests d'acceptation sont écrits par `acceptance-writer` dans `harness/acceptance/`, jamais dans ce plan. Un test existant à reprendre l'est dans le commit d'acceptation de la tâche.
- Le texte des critères déjà inscrits dans `TESTS.md` n'est pas réécrit.
- Une tâche mise ajoutée ou renommée régénère `MISE.md` (`mise generate task-docs > MISE.md`).
- Les paquets `domain` sont purs : ni git, ni fichiers, ni processus.
- Chaque tâche se termine par `mise run test:go`, `mise run lint` et `harness check run`, tous verts, puis son commit.

## Décisions prises par ce plan

- **Corps de fonction :** le remplacement passe par `go test -overlay`, sans copie de travail. Essai du 2026-12-22 : le code muté est compilé et testé, le dépôt reste intact, un remplacement mal typé échoue à la compilation.
- **Complexité :** mesurée par les deux bibliothèques, sans lancer golangci-lint. Même jour, sur le code de production de `main` : 48 fonctions au-dessus d'un seuil, contre 50 pour golangci-lint ; `cyclop` et `gocyclo` ne comptent pas `default` de la même façon.
- **`pyproject.toml` :** seule une différence dans `[tool]` est une règle, sinon chaque dépendance ajoutée demanderait l'accord.
- **Titre ou texte de la merge request modifié :** le workflow repart sous le nom `regle (information)`. Il ne touche pas au check `regle` déjà rendu pour ce commit.

## Review Focus

1. Un `.gitattributes` qui déclare `*.go -diff` rend le diff « binaire » et cacherait une exemption : elle est vue quand même → Task 2, `TestDiffIgnoresAttributes`.
2. Un nom de fichier ou une raison qui contient un saut de ligne, un accent ou `::error` : une seule ligne de sortie, échappée, sans commande de workflow → Task 1, `TestLineEscapesControl`.
3. `main` a avancé depuis la création de la branche : les changements de règle faits par `main` ne sont pas imputés à la merge request → Task 1, `TestRulesUsesMergeBase`.
4. Un nouveau commit poussé entre la lecture de l'événement et le `git fetch` : `compare` échoue au lieu de juger un autre commit → Task 8, étape 2.
5. Un remplacement qui boucle sans fin : il compte comme détecté, et la porte se termine → Task 5, `TestJudgeBodyTimeout`.

---

### Task 1: `qg rules`, les fichiers de contrôle

**Slug** `qg-rules`, préfixe `JUG`, branche `feat/qg-rules`, sur `main`. **Criteria:** JUG-001, JUG-002, JUG-003, JUG-008. **Frontière** : `qg rules`. Tâche mise : `test:go`.

**Files:**
- Create: `harness/internal/domain/rules/{files,tools,change}.go`, `harness/internal/app/rules/rules.go`, `harness/cmd/qg/rules.go`, et leurs `_test.go`.
- Modify: `harness/cmd/qg/main.go` (cas `rules`, usage).
- Test: `harness/acceptance/rules_files_test.go`.

**Interfaces:**
- Produces, `domain/rules` :
  - `type Change struct { Kind, Subject, Detail string }` ; `func (c Change) Line() string` ; `func (c Change) NeedsApproval() bool` (faux pour `ToolRaised` seul).
  - Genres : `ControlFile = "RULE FILE"`, `ToolRaised = "TOOL RAISED"`, `ToolChanged = "TOOL CHANGED"`.
  - `func IsControlFile(path string, extra []string) bool` ; `func CompareMise(decode Unmarshal, path, before, after string) []Change` ; `func ToolTableChanged(decode Unmarshal, before, after string) bool` (pour `pyproject.toml`).
- Produces, `app/rules` :
  - `type Git interface { Run(dir string, args ...string) (code int, stdout string) }` ; `func New(Git) *Service`.
  - `func (s *Service) Changes(repo, base, head string) ([]rules.Change, error)`.
- Commande : `qg rules --base <rev> [--head <rev>] [--repo <dir>]`, `--head` valant `HEAD`.

Sont des fichiers de contrôle, à toute profondeur :
- **mise :** `mise.toml`, `.mise.toml`, `mise.*.toml`, `.mise.*.toml`, `.tool-versions`, `mise.lock`, `mise.*.lock`, `.mise.lock`, `.mise.*.lock`, `.env` (chargé par `_.file`) ; tout ce qui est sous `mise-tasks/`, `.mise-tasks/`, `.mise/`, `.config/mise/`, ainsi que `.config/mise.toml` et `.config/mise.*.toml` ; `mise/config.toml`, `mise/config.*.toml`, tout ce qui est sous `mise/conf.d/` et `mise/tasks/` ; `.miserc.toml` et `.config/miserc.toml`, qui choisissent l'environnement chargé (vérifié avec mise le 2026-12-23) ; un fichier ou un lien nommé `mise` ou `.config`, qui remplacerait le dossier. Le reste d'un dossier `mise/` n'est pas une règle (`harness/internal/adapters/mise/`) ;
- **qg :** `stack.toml`, `COVERAGE.md` ;
- **forge :** `.github/`, `.gitlab-ci.yml`, `.gitlab/` ;
- **outils :** `.pre-commit-config.yaml`, `.pre-commit-config.yml`, `prek.toml` (prioritaire sur le précédent), `.prekignore`, `zizmor.yml`, `zizmor.yaml`, `shellcheckrc`, `.mypy.ini`, `.coveragerc.toml`, `.pytest.ini`, `pytest.toml`, `.pytest.toml`, `pyrightconfig.json`, `.golangci.*`, `.gremlins.*`, `typos.toml`, `_typos.toml`, `.typos.toml`, `.editorconfig`, `.editorconfig-checker.json`, `.ecrc`, `.shellcheckrc`, `.gitleaks.toml`, `.gitleaksignore`, `.yamllint*`, `cog.toml`, `ruff.toml`, `.ruff.toml`, `mypy.ini`, `.coveragerc`, `setup.cfg`, `tox.ini`, `pytest.ini`, et `pyproject.toml` si `[tool]` change ;
- **les motifs** de `[rules] files` (syntaxe de `path.Match`, chemin entier) lus dans le `stack.toml` **de la base**.

Règles que les signatures ne disent pas :
- La base est `git merge-base <base> <head>`. Révision inconnue ou sans ancêtre commun : `ERROR: <révision> …`, code 2.
- La liste vient de `git diff --no-renames --name-status -z` : un renommage est une suppression et un ajout.
- `CompareMise` : si seul `[tools]` diffère, chaque outil est jugé seul. Une version monte quand les deux valeurs ont le même nombre de segments numériques séparés par des points et que la seconde est plus grande. Tout le reste (`latest`, préversion, liste, autre attribut changé, outil ajouté ou retiré) est `TOOL CHANGED`. Si autre chose que `[tools]` diffère, ou si le TOML est illisible : `RULE FILE`. L'ordre compte, car mise évalue `[env]` dans l'ordre du fichier : une version qui monte ne passe que si le reste du texte, commentaires et lignes vides exclus, est identique ligne à ligne. Sinon : `RULE FILE`.
- Un argument en trop rend 2. L'erreur d'une commande git nomme ses arguments.
- Un fichier inclus par `task_config.includes` ou chargé sous un autre nom que `.env` se déclare dans `[rules] files`.

- [ ] **Step 1 :** tests du domaine : `TestIsControlFile` (une ligne par famille ci-dessus, plus `services/api/mise.toml` vrai, `internal/mise.go` et `docs/mise-tasks.md` faux) ; `TestCompareMise` (`1.27.4`→`1.27.5` : `TOOL RAISED` ; `1.10.0`→`1.9.0`, `1.2`→`latest`, retrait, ajout : `TOOL CHANGED` ; `[env]` changé : `RULE FILE` ; commentaire seul : rien) ; `TestToolTableChanged` ; `TestLineEscapesControl` (`"a\n::error::x"` → une ligne, sans `::` en tête). → FAIL.
- [ ] **Step 2 :** implémenter le domaine → PASS.
- [ ] **Step 3 :** tests de `Changes` sur de vrais dépôts git temporaires : `TestRulesUsesMergeBase`, `TestRulesUnknownBase` (erreur qui contient le nom), `TestRulesExtraFromBase` (un motif retiré par la merge request s'applique encore) → FAIL, puis implémenter → PASS.
- [ ] **Step 4 :** `runRules` et `TestRunRulesExitCodes` (0, 1, 2 ; `--base` absent → 2).
- [ ] **Step 5 : commit** `feat(qg-rules): qg rules nomme les fichiers de contrôle changés`.

### Task 2: `qg rules`, exemptions, tests acquis et absence de critère

**Slug** `qg-rules-code`, préfixe `JUG`, branche `feat/qg-rules-code`, sur la branche de Task 1. **Criteria:** JUG-004, JUG-005, JUG-006, JUG-007. **Frontière** : `qg rules`. Tâche mise : `test:go`.

**Files:**
- Create: `harness/internal/domain/rules/{exemption,acceptance}.go`, `harness/internal/domain/evidence/waiver.go`, et leurs `_test.go`.
- Modify: `harness/internal/app/rules/rules.go`.
- Test: `harness/acceptance/rules_code_test.go`.

**Interfaces:**
- Consumes: `rules.Change`, `Service.Changes` (Task 1) ; `criteria.ParseRegistry`, `coverage.IsTestPath`, `evidence.IsAcceptance` (existants).
- Produces: `func Exemption(path, line string) (marker string, ok bool)` ; `func ParseWaiver(message string) []string` dans `evidence` (raisons non vides des lignes `Sans-critere:`) ; genres `Exemption = "EXEMPTION"`, `TestTouched = "ACCEPTED TEST CHANGED"`, `TestDeleted = "TEST DELETED"`, `Waiver = "NO CRITERION ACCEPTED"`.

Règles que les signatures ne disent pas :
- **Exemptions :** lignes ajoutées des fichiers `.go`, `.py` et `.pyi`. Marqueurs : `//nolint`, `//go:build`, `# noqa`, `# type: ignore`, `# pragma: no cover`, `# pragma: no branch`, `# pragma: no mutate`, et les autres commentaires que les mêmes outils respectent : `#nosec`, `//lint:ignore`, `//lint:file-ignore`, `//revive:disable`, `# pyright: ignore`, `# mypy: ignore-errors`, `gitleaks:allow`, `//gocyclo:ignore`, `//gocognit:ignore`, l'en-tête `// Code generated … DO NOT EDIT.` (golangci-lint ignore alors le fichier), `# ruff: disable`, tout `# mypy:`, et `# pyright:` suivi de `ignore`, `basic`, `off` ou d'un réglage `report…=` ; espaces et casse indifférents. Sujet : `<fichier>:<ligne>`.
- Le diff se lit avec `--text --no-ext-diff --no-textconv -U0`.
- **Tests acquis :** pour un fichier nommé par `Implemented by` dans le `TESTS.md` de la base, comparer l'ancêtre commun à la tête. Pour un fichier touché par un commit d'acceptation de la plage, comparer ce commit à la tête. Une ligne retirée suffit. La comparaison porte sur l'état final : un commit de fusion ne peut rien cacher.
- **Fichiers d'aide :** les fichiers de `IsTestPath` du même dossier qu'un test nommé par le registre, son sous-dossier `testdata/` et les `conftest.py` des dossiers au-dessus suivent la même règle : vider un helper vide les tests qui l'appellent.
  - **Python :** un fichier de test voisin (`test_*.py`, `*_test.py`) n'est un fichier d'aide que si un autre fichier Python du dossier ou un `conftest.py` au-dessus contient son nom de module ; sinon il est libre. Un fichier d'aide suit la règle d'ajout ci-dessous, en entier.
  - **Go :** dans un `_test.go` voisin, seules comptent les déclarations qui ne sont pas des tests. Est un test : `Test…`, `Benchmark…`, `Fuzz…` avec leur unique paramètre, `Example…` sans paramètre ni résultat, dont le nom n'apparaît dans aucun autre fichier du dossier et n'est utilisé nulle part dans le sien, commentaires exclus. `TestMain` n'en est pas un.
  - **`testdata/` :** rien n'y est libre, quel que soit le nom du fichier.
- **Changement venu de `main` :** aucune excuse. Un test acquis dans la plage puis changé par `main` et repris par une fusion demande l'accord : rare, et toute excuse essayée ouvrait un contournement.
- **Ajout dans un test acquis :** seul un nouveau test, ou un nouveau helper en Go, est un ajout. Une ligne insérée dans un test existant (`return`, `t.Skip()`) le vide : c'est `ACCEPTED TEST CHANGED`.
  - **Go :** chaque déclaration de premier niveau d'avant garde son texte exact et ses imports (`go/parser` ; fichier illisible : changé). Une nouvelle déclaration `init`, `TestMain` ou `var` est un changement.
  - **Python :** l'ancien texte est conservé tel quel et la suite est ajoutée à la fin ; seules des lignes `import …` ou `from … import …` sans `*`, en colonne 0, peuvent s'y insérer. À la fin, toute ligne en colonne 0 est vide, un commentaire, un import, un décorateur, `def test…`, `async def test…`, `class Test…` ou une parenthèse fermante. Un nom déjà défini ou importé avant, repris par l'ajout, est un changement. Python normalise les identifiants (NFKC) : les lettres latines accentuées se comparent telles quelles, tout autre caractère non ASCII dans un nom est un changement.
  - **Ailleurs :** aucune ligne retirée suffit.
- **Test supprimé :** tout fichier de `IsTestPath` présent à l'ancêtre et absent à la tête. Un même fichier ne donne qu'une ligne, `TEST DELETED`.

- [ ] **Step 1 :** tests du domaine : `TestExemption` (chaque marqueur ; `//nolint` dans un `.md` : non) ; `TestParseWaiver` (raison vide ignorée) → FAIL, implémenter → PASS.
- [ ] **Step 2 :** tests de `Changes` : `TestDiffIgnoresAttributes` ; `TestAcceptanceAppendOnly` (nouveau test, avec ou sans nouvel import : rien ; `return` inséré dans un test Go ou Python, décorateur ajouté : `ACCEPTED TEST CHANGED`) ; `TestAcceptanceTouchedByAnySubject` (retouche dans un commit nommé `test(x): acceptance` : `ACCEPTED TEST CHANGED`) ; `TestAcceptanceTouchedInMergeCommit` ; `TestDeletedTest` → FAIL, implémenter → PASS.
- [ ] **Step 3 : commit** `feat(qg-rules-code): exemptions, tests acquis et absence de critère demandent l'accord`.

### Task 3: `qg run`

**Slug** `qg-run`, préfixe `JUG`, branche `feat/qg-run`, sur la branche de Task 2. **Criteria:** JUG-009, JUG-010, JUG-011, JUG-012, JUG-014, JUG-015. **Frontière** : `qg run`. Tâche mise : `test:go`.

**Files:**
- Create: `harness/internal/app/quality/{run,suites}.go`, `harness/cmd/qg/run.go`, `harness/cmd/qg/verdict.go`, `mise-tasks/quality-gate`, et les `_test.go`.
- Modify: `harness/internal/app/gate/tests.go` (`history` et `ruleChanges` rendent une erreur quand git échoue ; `judgeTests` exposé) ; `harness/internal/app/gate/mutation.go` ; `harness/cmd/qg/main.go` ; `mise-tasks/mutation/go` ; les gabarits `mutation/go`, `mutation/py`, `mutation/helm/<chart>` et `mise-tasks/quality-gate` de `claude/skills/repo-tooling/templates/` ; `MISE.md`.
- Test: `harness/acceptance/run_test.go`.

**Interfaces:**
- Consumes: `app/rules.Service.Changes` (Task 1).
- Produces:
  - `type Control struct { Name string; Run func() Verdict }` ; `type Verdict struct { State State; Lines []string }` ; `State` : `Pass`, `Fail`, `NoVerdict`. Les Tasks 4, 5 et 6 ajoutent chacune un `Control`.
  - `func (s *Service) Run(o Options) int` ; `type Options struct { Repo, Base string; Tasks []string }`.
  - `func (g *Gate) JudgeTests(o TestsOptions) ([]evidence.Finding, error)`.
  - `qg gate verdict --pass <texte>` : écrit `$CHECK_REPORT_DIR/<tâche>.verdict`, où `<tâche>` est `$MISE_TASK_NAME` avec `-` pour `:`. `qg gate mutation` l'écrit aussi (`PASS` ou `FAIL`) quand les deux variables existent.
- Commande : `qg run --base <rev> [--repo <dir>]`. Tâche `quality-gate` : dépend de `setup`, exécute `"${CHECK_QG:-qg}" run --base "$CHECK_BASE"`.

Règles que les signatures ne disent pas :
- **Avant toute suite, code 2 :** base inconnue, arbre modifié (fichiers non suivis compris), `CHECK_TASKS` vide, `mise` ou `git` absent.
- **Ordre :** règles (affichées, avec `approval required on GitHub`), `mise run lint`, registre des critères, suites, portes, résumé. Un contrôle rouge n'arrête pas les suivants. Aucune suite ne commence avant la fin du lint.
- **Suites :** `mise run --jobs 1 --force --continue-on-error --report-file`, dans un dossier de rapports neuf. `CHECK_ENV`, `CHECK_DOWN` (toujours lancé, son échec rend rouge), `CHECK_REPORT_DIR`, `CHECK_JUNIT`, les annotations et le résumé GitHub gardent leur sens de `mise-tasks/check`.
- **Verdict absent :** une suite de `CHECK_TASKS` absente du rapport, une suite `test:*` sans JUnit, une suite `mutation:*` sans fichier `.verdict` donnent `NO VERDICT <contrôle>` et le code 1.
- Une tâche de mutation sans fichier à muter lance `qg gate verdict --pass "nothing to mutate since <base>"` au lieu de `exit 0`. Si le `git diff` de cette tâche échoue, elle échoue.

- [ ] **Step 1 :** tests de `quality` avec des contrôles factices : `TestRunNamesEveryFailedControl` (deux rouges, deux noms) ; `TestRunNoVerdictFails` ; `TestRunPreconditions` (table des quatre cas, aucune suite appelée) ; `TestRunRulesDoNotFail` ; `TestDownAlwaysRuns` → FAIL.
- [ ] **Step 2 :** implémenter `quality` → PASS.
- [ ] **Step 3 :** `TestHistoryGitError` et `TestRuleChangesGitError` (base inconnue : erreur ; base vide : rien, comme aujourd'hui) → FAIL, corriger `tests.go` → PASS.
- [ ] **Step 4 :** `qg gate verdict`, écriture par `qg gate mutation`, puis les trois gabarits et `mise-tasks/mutation/go`.
- [ ] **Step 5 :** `mise run quality-gate` sur ce dépôt : trois passages, code 0 chaque fois ; noter la durée dans la merge request.
- [ ] **Step 6 : commit** `feat(qg-run): qg run rend le verdict de tous les contrôles`.

### Task 4: le critère exigé par le diff

**Slug** `critere-du-diff`, préfixe `JUG`, branche `feat/critere-du-diff`, sur la branche de Task 3. **Criteria:** JUG-013. **Frontière** : `qg run`. Tâche mise : `test:go`.

**Files:**
- Modify: `harness/internal/domain/evidence/criteria.go` (`Criteria` regarde aussi le code ajouté, quel que soit le type du commit), `harness/internal/app/gate/tests.go`, `claude/CLAUDE.md` et `claude/skills/stacked-tdd-mr/SKILL.md` (« fix direct » et refactoring : ligne `Sans-critere: <raison>`, accord requis), avec les tests unitaires.
- Test: `harness/acceptance/run_criterion_test.go`.

**Interfaces:**
- Consumes: `evidence.ParseWaiver` (Task 2).
- Produces: `func AddsProduction(path, before, after string, added []string) bool` dans `evidence` : le changement ajoute-t-il du code de production à un `.go`, `.py` ou `.pyi` hors `IsTestPath` ?
  - **Go :** les lexèmes de `go/scanner` (points-virgules automatiques compris : après une chaîne sur plusieurs lignes, eux seuls montrent une fin de ligne retirée) sont groupés par ligne, les lignes sans lexème ignorées. Le changement ajoute du code dès que les groupes d'après ne sont pas une sous-suite de ceux d'avant : retirer une ligne est libre, retirer un `!` dans une ligne ne l'est pas. Comptent comme des lexèmes : les directives (`//go:`, `//export`, `//line`, `// +build`) et, dans un fichier qui importe `"C"`, tout commentaire. Un fichier que le lexeur refuse ajoute du code.
  - **Python :** toute ligne ajoutée non vide compte, sauf un commentaire sûr : une ligne qui commence par `#`, sans `\`, sans triple guillemet, sans déclaration d'encodage (PEP 263, deux premières lignes du fichier), et qui ne suit pas une ligne finie par `\`.
  - `IsTestPath` : pour un `.go` ou un `.py`, `_test` doit finir le nom (`add_test.impl.go` est du code de production).

Une plage qui ajoute du code de production, sans `Criteres:` ni `Sans-critere:`, donne `NO CRITERION <fichier>` pour chaque fichier concerné. Une plage qui ne fait que retirer du code passe.

Le refus d'un commit `feat` sans critère reste (PRF-007, test acquis) : quand aucun fichier n'est nommé, la ligne porte le sujet du commit, comme aujourd'hui. `Sans-critere: <raison>` lève les deux refus. Les lignes ajoutées sont celles du diff `<base>...HEAD`, pas celles des commits : une fusion qui apporte du code est vue. Un diff que git ne peut pas donner est une erreur, jamais une plage vide.

- [ ] **Step 1 :** `TestAddsProduction` (code, commentaire seul, test, `.md`, code caché dans un faux commentaire) et `TestCriteriaFromDiff` (`fix:` refusé ; avec raison, accepté ; retrait pur, accepté) → FAIL, implémenter → PASS.
- [ ] **Step 2 :** textes de `claude/`.
- [ ] **Step 3 : commit** `feat(critere-du-diff): du code de production exige un critère, quel que soit le commit`.

### Task 5: la porte des corps de fonction

**Slug** `corps-de-fonction`, préfixe `JUG`, branche `feat/corps-de-fonction`, sur la branche de Task 4. **Criteria:** JUG-016, JUG-017, JUG-018, JUG-019. **Frontière** : `qg gate bodies`. Tâche mise : `test:go`.

**Files:**
- Create: `harness/internal/domain/gofunc/{funcs,replace}.go`, `harness/internal/app/gate/bodies.go`, l'adaptateur `harness/internal/adapters/gotool/`, et les `_test.go`.
- Modify: `harness/cmd/qg/gate.go` (mode `bodies`), `harness/cmd/qg/run.go` (contrôle `bodies`), le lecteur de `stack.toml` (table `[exceptions.bodies]`).
- Test: `harness/acceptance/gate_bodies_test.go`.

**Interfaces:**
- Produces, `domain/gofunc` :
  - `type Func struct { File, Name string; Line int; Source string }`, `Name` valant `Type.Méthode` pour une méthode.
  - `func Parse(file, src string) ([]Func, error)` ; `func Changed(before, after []Func) []Func` : absentes avant, ou `Source` différente, commentaires exclus.
  - `type Replacement struct { Label, Source string }` ; `func Replacements(src string, f Func) ([]Replacement, error)` : le fichier entier, muté.
- Produces, `app/gate` : `type GoTool interface { Build(dir, pkg, overlay string) bool; Test(dir, pkg, overlay string, timeout time.Duration) (passed bool, err error); Compiles(dir, file string) (bool, error) }`.
- Commande : `qg gate bodies --base <rev> [--repo <dir>]`.

Algorithme du remplacement, que la signature ne détermine pas : insérer en tête du corps une instruction et garder le corps d'origine derrière, pour que les imports et les paramètres restent utilisés.

```go
if true { return *new(T1), *new(T2) } // « zero » : *new(T) vaut pour tout type, générique compris
if true { return 1, qgerrors.New("qg") } // « set » : une valeur non nulle par résultat
if true { return }                    // « empty » : fonction sans résultat
```

- Valeur « set » d'un type : `true` pour `bool`, `1` pour un type numérique, `"qg"` pour `string`, `qgerrors.New("qg")` pour `error` (import `qgerrors "errors"` ajouté), `T{*new(E)}` pour une tranche, `new(E)` pour un pointeur. Pour un type nommé, essayer `1`, `"qg"`, `true` et garder la première qui compile ; à défaut, `*new(T)`.
- Un remplacement qui ne compile pas est écarté. Un test rouge ou un délai dépassé (dix fois la durée des tests sans mutation, au moins 10 s) compte comme détecté.
- Au moins un détecté : la fonction passe. Aucun détecté : `BODY SURVIVED <fichier>:<ligne> <fonction>`.
- `BODY NOT JUDGED` : aucun remplacement ne compile, le fichier est exclu par ses contraintes de compilation, ou seule la valeur nulle compile alors que le corps se réduit à un `return`.
- Exceptions : `[exceptions.bodies]`, clé `<fichier> <fonction>`, valeur la raison ; elles ne valent que pour `BODY NOT JUDGED`.
- Les tests d'un paquet déjà rouges sans mutation donnent le code 2. Module Go : le `go.mod` le plus proche au-dessus du fichier. Exclues : `main`, `init`, les fichiers de `IsTestPath`.

- [ ] **Step 1 :** `TestChanged` (nouvelle, modifiée, commentaire seul, déplacée sans changement) ; `TestReplacements` (chaque type ci-dessus, résultats nommés, générique, méthode, import `errors` déjà présent) : chaque source produite est relue par `go/parser` → FAIL, implémenter → PASS.
- [ ] **Step 2 :** `TestJudgeBody…` avec un `GoTool` factice : `Survived`, `KilledByOne`, `NotJudged`, `Excepted`, `Timeout`, `RedBaseline` → FAIL, implémenter → PASS.
- [ ] **Step 3 :** adaptateur `gotool` : `go build -overlay`, `go test -vet=off -count=1 -overlay`, `go list -json` ; les fichiers d'overlay vivent dans le dossier temporaire du système et sont retirés à la fin.
- [ ] **Step 4 :** `qg gate bodies --base <base de la pile>` sur ce dépôt : traiter chaque ligne par un test ; noter la durée. Au-delà de dix minutes, paralléliser par paquet avant de livrer.
- [ ] **Step 5 : commit** `feat(corps-de-fonction): une fonction que ses tests ne vérifient pas est refusée`.

### Task 6: la porte de complexité

**Slug** `complexite`, préfixe `JUG`, branche `feat/complexite`, sur la branche de Task 5. **Criteria:** JUG-020. **Frontière** : `qg gate complexity`. Tâche mise : `test:go`.

**Files:**
- Create: `harness/internal/domain/gofunc/complexity.go`, `harness/internal/app/gate/complexity.go`, et les `_test.go`.
- Modify: `harness/go.mod`, `harness/go.sum`, `harness/cmd/qg/gate.go`, `harness/cmd/qg/run.go`, `claude/skills/{hexagonal-go,hexagonal-py,repo-tooling}/SKILL.md`.
- Test: `harness/acceptance/gate_complexity_test.go`.

**Interfaces:**
- Consumes: `gofunc.Parse` (Task 5).
- Produces: `type Measure struct { Func Func; Cyclomatic, Cognitive int }` ; `func Measures(file, src string) ([]Measure, error)` ; `func Worse(before, after []Measure) []Measure`. Commande : `qg gate complexity --base <rev> [--repo <dir>]`.

`Worse` rend une fonction quand une mesure dépasse son seuil (10, 15) **et** qu'elle est absente avant ou que cette mesure a augmenté. Une fonction déplacée d'un fichier à l'autre du même paquet se compare à elle-même. Sortie : `TOO COMPLEX <fichier>:<ligne> <fonction> cyclomatic=<n> cognitive=<n>`. Les tests sont exclus.

- [ ] **Step 1 :** `TestWorse` (nouvelle à 11 ; 14→20 ; 14→14 ; 20→12 ; 9→10 ; déplacée) → FAIL, implémenter → PASS.
- [ ] **Step 2 :** commande, contrôle dans `qg run`.
- [ ] **Step 3 :** les skills prescrivent déjà `cyclop`, `gocognit` et `C901` aux dépôts sans dette. Y remplacer la consigne « ne pas les activer » des dépôts Go qui ont une dette par `qg gate complexity`, qui la tolère sans la laisser grossir. En Python, la consigne reste.
- [ ] **Step 4 : commit** `feat(complexite): une fonction ne peut pas dépasser le seuil ni s'aggraver`.

### Task 7: `check full` disparaît, et un garde illisible refuse

**Slug** `bascule-quality-gate`, préfixe `JUG`, branche `feat/bascule-quality-gate`, sur la branche de Task 6. **Criteria:** JUG-021. **Frontières** : `harness hook never-merge` ; tâches mise `check` et `quality-gate`. Tâches mise : `test:go`, `test:hooks`, `test:dotfiles`.

**Files:**
- Modify: `harness/cmd/harness/main.go` (entrée illisible : écrire `domain.Denied("harness: unreadable hook input: <erreur>")`, code 0, qui est la forme de refus déjà utilisée ; `tooling-status` ne change pas) et son test.
- Modify: `mise-tasks/check` et son gabarit (niveau `full` retiré), `harness/internal/app/check/check.go` (`harness check run` lance `quality-gate`, tout argument est refusé avec le code 2), `harness/internal/domain/tooling/ci.go` et `socle.go` (l'audit exige `mise run quality-gate`), `mise-tasks/factory/check`.
- Modify: `.github/workflows/ci.yml` (job `tooling` renommé `quality-gate`), `README.md`, `docs/README.md`, `claude/agents/acceptance-writer.md`, `claude/skills/{repo-init,repo-tooling,stacked-tdd-mr}/SKILL.md`, `.fabro/workflows/factory/prompts/acceptation.md` si la pile Fabro est fusionnée.
- Test: `harness/acceptance/hook_unreadable_test.go`. Reprises dans le commit d'acceptation, `check full` devenant `quality-gate` : `check_levels_test.go`, `check_summary_test.go`, `gate_tests_suites_test.go`, `tooling_levels_test.go`, `helpers_test.go`, `.config/tests/check-gate.bats`, `.config/tests/check-order.bats`.

**Interfaces:**
- Consumes: la tâche `quality-gate` (Task 3).

- [ ] **Step 1 :** `TestRunUnreadableInputDenies` (table : `never-merge`, `config-guard`, entrée vide, entrée non JSON) → FAIL, corriger → PASS.
- [ ] **Step 2 :** retirer `full`, basculer les appelants, puis `git grep -n 'check full'` ne cite plus que `TESTS.md`, `docs/` et `claude/docs/`.
- [ ] **Step 3 :** prévenir Arnaud dans la merge request : le ruleset doit exiger `quality-gate` à la place de `tooling` au moment de fusionner, sinon la merge request attend un check qui n'existe plus.
- [ ] **Step 4 : commit** `feat(bascule-quality-gate): quality-gate remplace check full, un garde illisible refuse`.

### Task 7 bis: les angles morts trouvés par la relecture finale

**Slug** `angles-morts`, préfixe `JUG`, branche `fix/juge-sans-angle-mort`, sur `feat/bascule-quality-gate`. Critères : JUG-022 à JUG-026.

- **Base (JUG-022) :** `qg` refuse un nom que git résout vers plusieurs références (code 2). `ci.yml`, les gabarits et les skills nomment `refs/remotes/origin/<branche>` ; le défaut local aussi.
- **Commits jugés (JUG-023) :** `qg run` fige l'empreinte de la base et de la tête avant la première suite et ne donne que des empreintes aux portes. `stack.toml` et le registre sont lus dans la tête figée, jamais sur le disque. La complexité, qui n'exécute rien, est jugée avant les suites. Seul le dossier des rapports est lu sur le disque.
- **Dossiers de tests (JUG-024) :** ligne `TEST CODE IN PRODUCTION <fichier> <import>`, sur tous les fichiers Go de production de la tête, tous modules compris. Aucune exception. Python reste une limite documentée.
- **Mutants (JUG-025) :** `FLAKY` et tout statut inconnu refusent ; `RUN TIMED OUT` compte dans `timed_out` et s'affiche.
- **Règles (JUG-026) :** `TEST DELETED` aussi pour un fichier de tests qui perd toutes ses fonctions de test ; `TEST CHANGED` pour un chemin retiré des `Implemented by`, sauf si le critère lui-même est remplacé selon les règles du registre et que le chemin y reste nommé.
- **Gabarits :** `test/go` et `test/py` copient leur JUnit dans `$CHECK_REPORT_DIR/<tâche>.xml` quand la variable est fixée ; sans cela leur suite ne rend aucun verdict sous `quality-gate`.
- **Affichage :** `qg run` imprime l'empreinte de la base et le nombre de commits jugés. `--help` rend 0 pour chaque sous-commande ; l'aide générale nomme `gate bodies` et `gate complexity`. `qg lint unicode --root` sur un dossier absent rend 2. La mutation se calcule depuis l'ancêtre commun, comme les autres portes.
- **Textes :** `repo-tooling/SKILL.md` : `NO CRITERION` vaut pour tout type de commit ; la parenthèse monorepo devient « (`quality-gate` cannot conclude there) ».

### Task 8: le juge publié et le check `regle`

**Slug** `check-regle`, préfixe `JUG`, branche `ci/check-regle`, sur `main` une fois les Tasks 1 à 7 fusionnées et la release publiée. Aucun critère : la frontière est GitHub, prouvée par l'essai réel ; le commit porte `Sans-critere: workflow GitHub, prouvé par l'essai réel` s'il touche du code de production.

**Files:**
- Create: `.github/workflows/regle.yml`.
- Modify: `.config/mise.toml` (`qg` épinglé sur la release par un alias `github:Wihrt/mise` et son `asset_pattern` ; `CHECK_QG` retiré), `mise-tasks/mutation/go` et `mise-tasks/lint/*` (le juge est `qg`, plus `.tdd/qg`), `README.md` (une section : donner l'accord).

Contenu de `regle.yml` :
- `on: pull_request_target`, types `opened`, `synchronize`, `reopened`, `edited`. `permissions: contents: read`.
- **`compare` :** extrait la branche par défaut (`persist-credentials: false`), installe `qg` seul (`mise install qg`), récupère `refs/pull/<n>/head` et la base comme références, sans les extraire. Il échoue si la tête récupérée n'est pas `github.event.pull_request.head.sha`. Code 0 : `changed=false` ; 1 : `changed=true` ; autre : échec. La sortie de `qg rules` va au résumé dans un bloc de code ; aucune valeur de la merge request n'est interpolée dans un script, tout passe par `env`.
- **`accord` :** `environment: regle`, seulement si `changed == 'true'` et si le check rendu est `regle`.
- **`regle` :** `if: always()` ; vert si `compare` a réussi et que `changed` vaut `false` ou que `accord` a réussi. Son nom est `regle` quand la base est la branche par défaut et que l'événement n'est pas un `edited` sans changement de base ; sinon `regle (information)`, vert si `compare` a réussi.
- `concurrency` par numéro de merge request et par nom de check rendu, avec annulation : un nouveau commit annule l'accord en attente, un titre modifié non.

- [ ] **Step 1 :** épingler `qg` ; `mise run quality-gate` → code 0 avec le `qg` publié.
- [ ] **Step 2 :** écrire le workflow ; `actionlint` et `zizmor` verts, l'exception `dangerous-triggers` portant sa raison (aucun code de la merge request n'est extrait).
- [ ] **Step 3 : commit** `ci(check-regle): un changement de règle attend l'accord d'Arnaud`. Arnaud fusionne, puis crée l'environnement `regle` (relecteur : lui-même ; branches : `main` seule).
- [ ] **Step 4 :** essai réel, sur des merge requests jamais fusionnées : les cinq cas de la spec, plus un titre modifié après l'accord (le check `regle` reste vert). Écrire chaque résultat dans la spec, commit `docs(spec)`.
- [ ] **Step 5 :** si un job `regle` ajouté par une merge request permet de fusionner, s'arrêter : le check n'est pas rendu obligatoire, et la publication par une application GitHub dédiée fait l'objet d'un nouveau plan.
- [ ] **Step 6 :** sinon, Arnaud rend `quality-gate` et `regle` obligatoires, source attendue GitHub Actions.
