# Étape Refactor du TDD — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: `stacked-tdd-mr` (wrapper over superpowers:subagent-driven-development). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** une étape Refactor obligatoire à chaque tâche de stack, par un agent `refactorer` (Sonnet) qui ne traite que les constats mesurés par `harness refactor findings`, sous le contrôle de `harness gate refactor` ; plus le passage du task reviewer en Sonnet (fix direct).

**Architecture:** deux commandes du binaire `harness`. `harness gate refactor` vit dans `harness/internal/app/gate` (mode `refactor` à côté de `coverage`) ; `harness refactor findings` dans un nouveau `harness/internal/app/refactor`, exposé par `harness/cmd/harness/refactor.go`. Toute la logique pure (parseurs de rapports, classement, filtre, plage de commits, fichiers d'acceptation, modules Go) est dans `harness/internal/domain/refactor`. Les deux apps atteignent git, mise et le système de fichiers par leurs ports, comme `gate`.

**Tech Stack:** Go (module `harness/`), mise file tasks, golangci-lint, `deadcode`, `vulture`, `ruff`, `pylint`.

**Spec:** `docs/superpowers/specs/2026-12-07-etape-refactor-design.md` — ADR `docs/adr/0009-l-etape-refactor-du-tdd-est-faite-par-un-agent-dedie-pilote-par-des-mesures.md`.

## Global Constraints

- Sorties et formats exactement ceux de la spec (`DEAD`, `DUPLICATE`, `COMPLEX`, suffixe ` ACCEPTANCE`, `FINDINGS <n>`, `NOT REFACTOR`, `ACCEPTANCE TOUCHED`, `EXCEPTIONS TOUCHED`, `PASS`/`FAIL`, `ERROR:`) ; codes 0, 1, 2 comme `harness gate coverage`.
- `domain` n'importe que la bibliothèque standard et `domain` (depguard, `harness/.golangci.yml`) ; `app` n'importe aucun adaptateur.
- Types imposés par le diagramme de la spec : `refactor.Finding`, `refactor.Report`, `refactor.RefactorRange` dans `harness/internal/domain/refactor`.
- Sujet d'un commit d'acceptation : `^test\([^)]+\): acceptance$`. Sujet d'un refactor : `^refactor(\([^)]+\))?: `.
- Seuils de départ : `gocognit` 15, `dupl` 100, `C901` 10, défauts ruff pour `PLR09xx`, pylint `--min-similarity-lines=6`.
- Rapports sous `.tdd/refactor/` : `go-deadcode.txt`, `go-lint.txt`, `py-vulture.txt`, `py-ruff.txt`, `py-dup.txt`.
- Acceptation dans `harness/acceptance/`, écrite par `acceptance-writer` à partir des critères, jamais dans ce plan.
- Toute décision en Go a ses tests unitaires (mesurés par `mise run mutation`).

## Review Focus

1. Un commit de fusion entre `--base` et `--head` n'est pas un commit de passe : il est ignoré (`--no-merges`), pas `NOT REFACTOR`. → Task 2, `TestRangeIgnoresMergeCommits`.
2. Un fichier d'acceptation renommé ou supprimé par le refactor est `ACCEPTANCE TOUCHED` sous son ancien chemin. → Task 2, `TestRangeFlagsRenamedAcceptanceFile`.
3. Noms Go à receveur ou génériques (`(*run).coverage`, `Map[K, V]`, `(T[E]).Do`) sont lus entiers dans `go-lint.txt` et `go-deadcode.txt`. → Task 3, `TestParseGoNamesWithReceiversAndGenerics`.
4. `vulture` signale aussi `unused import 'os' (90% confidence)` et `unreachable code after 'return'` : les deux deviennent `DEAD` (nom `os`, nom `return`). → Task 3, `TestParseVultureKinds`.
5. pylint nomme les modules (`==a:[2:25]`, `==src.app.a:[2:25]`), pas les fichiers : le module est ramené au fichier suivi `.py` dont le chemin finit par le module en `/` ; un module sans fichier unique est ignoré. → Task 3, `TestPylintModuleToTrackedFile`.

---

### Task 1: task reviewer en Sonnet (fix direct)

**Mode** : fix direct demandé par l'utilisateur (« Direct fix » de `stacked-tdd-mr`) : aucun critère, aucun test d'acceptation. Branche `fix/reviewer-sonnet` depuis `origin/main`, hors de la stack ; sa propre PR. **Criteria:** aucun.

**Files:**
- Modify: `claude/skills/stacked-tdd-mr/SKILL.md:26` (étape 6, « Models »)

- [ ] **Step 1:** réécrire l'étape 6 : `Acceptance-writer, implementer: sonnet (or haiku). Task reviewer and scoped re-reviews: sonnet, never haiku.` ; le reste de l'étape inchangé.
- [ ] **Step 2:** `git diff --name-only origin/main..HEAD` ne nomme aucun fichier de test ; `mise run check` vert (citer la dernière ligne).
- [ ] **Step 3:** commit `fix(stacked-tdd-mr): task reviewer en Sonnet` ; PR dont le corps commence par « Fix direct, sans test d'acceptation » ; CI verte.

### Task 2: `harness gate refactor`

**Slug** `refactor-gate`, préfixe `RFG`, branche `feat/refactor-gate` (sur `feat/refactor-pass`). **Criteria:** RFG-001, RFG-002, RFG-003, RFG-004, RFG-005. **Frontière** : binaire `harness`.

**Files:**
- Create: `harness/internal/domain/refactor/range.go`, `range_test.go`
- Create: `harness/internal/domain/refactor/acceptance.go`, `acceptance_test.go`
- Create: `harness/internal/app/gate/refactor.go`, `refactor_test.go`
- Modify: `harness/internal/app/gate/gate.go` (`Options.Mode`, `Base`, `Head`), `harness/cmd/harness/gate.go` (mode `refactor`, usage), `gate_test.go`

**Interfaces:**
- Produces (domain) :
  - `func AcceptanceFiles(log string) map[string]bool` — lit la sortie de `git log --format=%x00%s --name-only <rev>` ; garde les fichiers des commits dont le sujet est un commit d'acceptation. Réutilisé par la Task 3.
  - `type Commit struct { SHA, Subject string }`
  - `type RefactorRange struct { Commits []Commit; Changed []string }` — `Changed` contient anciens et nouveaux chemins (renommages, suppressions).
  - `func (r RefactorRange) Violations(acceptance map[string]bool) []string` — lignes `NOT REFACTOR <sha court> <sujet>`, `ACCEPTANCE TOUCHED <f>`, `EXCEPTIONS TOUCHED COVERAGE.md`, dans cet ordre, chemins triés.
- Produces (CLI) : `harness gate refactor --base SHA [--head SHA] [--repo DIR]` ; `--head` vaut `HEAD`.

- [ ] **Step 1: tests unitaires du domaine**, dans `range_test.go` et `acceptance_test.go` : `TestAcceptanceFilesKeepsOnlyAcceptanceCommits` (sujets `test(x): acceptance` gardé, `test(x): unit` et `feat(x): …` écartés), `TestRangeAcceptsRefactorSubjects` (`refactor: a`, `refactor(x): b` → aucune violation), `TestRangeRejectsOtherTypes` (`feat(x): y`, `revert: z` → `NOT REFACTOR <7 car.> <sujet>`), `TestRangeFlagsAcceptanceAndCoverage`, `TestRangeFlagsRenamedAcceptanceFile` (Review Focus 2), `TestRangeIgnoresMergeCommits` (Review Focus 1 : la plage est construite sans fusions ; le test porte sur l'app, voir Step 3).
- [ ] **Step 2:** `go test ./internal/domain/refactor/...` (dans `harness/`) → FAIL, puis implémenter `range.go` et `acceptance.go` → PASS.
- [ ] **Step 3: app.** Dans `internal/app/gate/refactor.go`, `run.refactor()` : `git rev-parse --verify <base>^{commit}` et `<head>` (échec → `failure`, code 2) ; `git log --no-merges --format=%H%x00%s <base>..<head>` ; `git diff --name-status <base> <head>` (colonnes `R`/`C` : deux chemins) ; `git log --format=%x00%s --name-only <base>` → `AcceptanceFiles`. Imprime chaque violation, puis `PASS` ou `FAIL`. Tests avec un faux `Git` dans `refactor_test.go`, dont `TestRangeIgnoresMergeCommits` (vérifie l'argument `--no-merges`).
- [ ] **Step 4:** `parseGate` accepte `refactor` (`--base` requis, sinon erreur d'usage code 2) ; ligne d'usage ajoutée ; tests de `gate_test.go` étendus.
- [ ] **Step 5:** `mise run test:go` et `mise run lint` → PASS ; commit `feat(refactor-gate): …`.

### Task 3: `harness refactor findings`

**Slug** `refactor-findings`, préfixe `FND`, branche `feat/refactor-findings` (sur Task 2). **Criteria:** FND-001 à FND-010. **Frontière** : binaire `harness`.

**Files:**
- Create: `harness/internal/domain/refactor/finding.go`, `finding_test.go` (`Finding`, `Report`, classement, filtre, limite, rendu)
- Create: `harness/internal/domain/refactor/parse.go`, `parse_test.go` (un parseur par format)
- Create: `harness/internal/domain/refactor/modules.go`, `modules_test.go`
- Create: `harness/internal/app/refactor/findings.go`, `ports.go`, `findings_test.go`
- Create: `harness/cmd/harness/refactor.go`, `refactor_test.go` ; Modify: `harness/cmd/harness/main.go` (dispatch `refactor`)

**Interfaces:**
- Consumes: `refactor.AcceptanceFiles` (Task 2).
- Produces (domain) :
  - `type Kind int` avec `Dead`, `Duplicate`, `Complex` (ordre du classement).
  - `type Finding struct { Kind Kind; File string; Line int; Name string; Other string; OtherLine int; Score, Threshold int; Acceptance bool }`
  - `func (f Finding) String() string` — `DEAD f:l name`, `DUPLICATE f:l other:ol`, `COMPLEX f:l name score>(seuil)`, suffixe ` ACCEPTANCE`.
  - `func ParseReport(content string) ([]Finding, error)` — reconnaît le format par le contenu ; rapport vide → `nil, nil` ; aucune ligne reconnue dans un rapport non vide → erreur `unknown refactor report format`. Les lignes non reconnues d'un rapport reconnu sont ignorées.
  - `func ModuleDirs(tracked []string) []string` et `func ToRepoPath(p string, dirs []string, tracked map[string]bool) (string, bool)` — un chemin relatif à un module (`go.mod` en sous-dossier) est ramené au chemin suivi ; pour pylint, un module pointé (`src.app.a`) est ramené au fichier suivi unique qui finit par `src/app/a.py`.
  - `type Report struct { Findings []Finding }` ; `func (r Report) Ranked() []Finding` (genre, puis score décroissant pour `Complex`, puis fichier, ligne) ; `func (r Report) Only(files []string) Report` (doublon : l'un des deux fichiers suffit) ; `func (r Report) Limit(n int) Report` (`n <= 0` : pas de limite).
- Produces (CLI) : `harness refactor findings --task T [--repo DIR] [--files F ...] [--limit N] [--timeout SECONDS]` ; `--timeout` 540 par défaut comme `gate`.

- [ ] **Step 1: tests des parseurs**, avec les lignes exactes du tableau de la spec : `TestParseGoDeadcode`, `TestParseGoLintGocognit` (`(*run).coverage`, 57, seuil 30), `TestParseGoNamesWithReceiversAndGenerics` (Review Focus 3), `TestParseVulture`, `TestParseVultureKinds` (Review Focus 4), `TestParseRuffComplexity` (`C901` 11/10 ; `PLR0911` `Too many return statements (11 > 6)` → nom = code de règle `PLR0911`, score 11, seuil 6, car le message ne nomme pas la fonction), `TestParsePylintDuplicate` (bloc `==a:[2:25]` / `==b:[2:25]` → un `Duplicate`), `TestParseUnknownFormat`, `TestParseEmpty`. Le format `dupl` est relevé sur un vrai doublon (deux fonctions copiées dans un dossier temporaire, `golangci-lint run --enable-only dupl`) ; le test `TestParseGoLintDupl` cite la ligne réelle relevée.
- [ ] **Step 2: tests du domaine** : `TestRankedOrder` (DEAD, DUPLICATE, COMPLEX ; complexité décroissante), `TestOnlyKeepsDuplicateIfEitherFile`, `TestLimit`, `TestStringAcceptanceSuffix`, `TestModuleDirsAndToRepoPath` (module sous `svc/`), `TestPylintModuleToTrackedFile` (Review Focus 5).
- [ ] **Step 3:** `go test ./internal/domain/refactor/...` → FAIL, puis implémenter → PASS.
- [ ] **Step 4: app.** `internal/app/refactor/ports.go` : `Git`, `Files` (`Read`, `Remove`, `List(dir) []string`), `Tasks` (même forme que `gate`). `findings.go` : `git ls-files` (non git → code 2), vide `.tdd/refactor/`, `mise run T` (échec → `TASK FAILED T`, code 1), lit chaque fichier, `ParseReport` (erreur → `ERROR: <fichier>: …`, code 2), `ToRepoPath`, ne garde que les fichiers suivis, marque `Acceptance` par `AcceptanceFiles` sur `git log --format=%x00%s --name-only HEAD`, `Only`/`Limit`, imprime les lignes puis `FINDINGS <n>`, code 0. Tests avec faux ports.
- [ ] **Step 5: CLI** `cmd/harness/refactor.go` sur le modèle de `gate.go` ; `main.go` route `refactor` ; tests d'analyse des flags (mode inconnu, `--task` manquant → usage, code 2).
- [ ] **Step 6:** `mise run test:go` et `mise run lint` → PASS ; commit `feat(refactor-findings): …`.

### Task 4: besoin `refactor` au catalogue, outillage, adoption par ce dépôt

**Slug** `refactor-need`, préfixe `CAT`, branche `feat/refactor-need` (sur Task 3). **Criteria:** CAT-001, CAT-002. **Frontière** : binaire `harness`.

**Files:**
- Modify: `harness/internal/domain/tooling/declaration.go:17-33` (besoin `Refactor Need = "refactor"` ; `Deadcode` retiré de la liste et des constantes ; commentaire L17 mis à jour)
- Modify: `harness/internal/domain/catalog/catalog.go:82-105` (`Needs` go et python + `refactor` ; go `Requires` + `mise("deadcode")` ; python + `{Pyproject, "vulture"}`, `{Pyproject, "pylint"}`), `catalog_test.go`
- Modify: les fixtures d'acceptation existantes qui décrivent un dépôt Go ou Python complet (`harness/acceptance/catalog_deps_test.go`, et toute autre que `mise run test:go` fait échouer) : leur dépôt factice gagne l'entrée et l'outil ; lister ces fichiers en « Critères modifiés (frontière seule) » dans la PR.
- Create: `mise-tasks/lint/refactor` (écrit `.tdd/refactor/go-deadcode.txt` et `go-lint.txt` depuis `harness/`, `#MISE dir="{{config_root}}/harness"`, tolère le code de sortie de golangci-lint quand le rapport est écrit) ; Modify: `.config/mise.toml` (`"go:golang.org/x/tools/cmd/deadcode" = "<version exacte, mise ls-remote>"`), `stack.toml` (`[tests.go.refactor] task = "lint:refactor"`), `.gitignore` si `.tdd/` n'y est pas déjà.
- Create: `claude/skills/repo-tooling/templates/go/mise-tasks/lint/refactor`, `claude/skills/repo-tooling/templates/py/mise-tasks/lint/refactor` (vulture, ruff, pylint, rapports du tableau) ; Modify: `claude/skills/repo-tooling/SKILL.md`, `claude/skills/stack-go-app/SKILL.md`, `claude/skills/stack-py-app/SKILL.md` (citer la tâche et le besoin).

**Interfaces:**
- Consumes: `harness refactor findings` (Task 3) pour la vérification de l'adoption.

- [ ] **Step 1: tests unitaires** : `catalog_test.go` (go et python listent `refactor` et leurs outils), test de `declaration` (`refactor` connu, `deadcode` inconnu).
- [ ] **Step 2:** implémenter → `go test ./...` PASS.
- [ ] **Step 3:** tâche `lint:refactor`, outil mise, entrée `stack.toml` ; `~/.local/bin/harness local tooling --repo .` (binaire de cette branche : `.tdd/harness`) ne signale plus rien sur `refactor`.
- [ ] **Step 4:** `.tdd/harness refactor findings --task lint:refactor --repo .` → liste citée dans le rapport de tâche (attendu : `DEAD harness/internal/domain/shellstring.go:184 RunsShellString` et les `COMPLEX` à 15) ; dernière ligne `FINDINGS <n>`, code 0.
- [ ] **Step 5:** gabarits Go et Python, skills mis à jour ; `mise run check` vert ; commit `feat(refactor-need): …`.

### Task 5: agent `refactorer` et workflow Red/Green/Refactor

**Mode** : « Work without a test » non comportemental (prose de skills et d'agents, aucun critère dans la spec) : l'`implementer` seul, brief « no behaviour change », commit `docs`. Branche `feat/refactor-workflow` (sur Task 4). **Criteria:** aucun ; contrôle : `mise run lint` (dont `lint:harness`, qui valide agents et skills) et `mise run check` verts.

**Files:**
- Create: `claude/agents/refactorer.md` (frontmatter `name: refactorer`, `model: sonnet`, `tools: Read, Grep, Glob, Edit, Write, Bash` ; corps = section « Agent `refactorer` » de la spec : brief, liste seule, interdits, lots, réponse `REFACTORED`/`NOTHING`/`DONE`/`SKIPPED`/`CRITERION-ISSUE … — proposé : …`/`NOTE`)
- Modify: `claude/agents/implementer.md:30-33` (retirer « Refactor (optional) » ; réponse `DONE <feat sha>` ; les `UNTESTED` restent, rattachés au Green ; L17-19 « no behaviour change » inchangé)
- Modify: `claude/skills/stacked-tdd-mr/SKILL.md` : étape 2 (ordre Red, Green, Refactor) ; étape 4 (`DONE <feat sha>` seul ; nouvelle sous-étape Refactor : fichiers de la tâche = `git diff --name-only <branche N-1>..HEAD`, brief avec la sortie de `harness refactor findings --task <tâche refactor> --files …`, puis `harness gate refactor --base <sha de l'implementer>`, puis `findings` relancé et cité, chaque constat restant couvert par un `SKIPPED` tranché `Ruling:`, puis `mise run check`) ; étape 5 (une `CRITERION-ISSUE` du `refactorer` se tranche comme les autres ; acceptée seulement si chaque clause `Alors` retirée reste couverte par un autre critère cité) ; étape 6 (`refactorer` : `sonnet`) ; étape 8 (le rapport final liste contestations, `SKIPPED` et `NOTE`) ; « Commit order » (`refactor(<slug>)` après `feat(<slug>)`).

- [ ] **Step 1:** écrire `refactorer.md` et modifier `implementer.md`, `stacked-tdd-mr/SKILL.md` comme ci-dessus.
- [ ] **Step 2:** `mise run lint` → PASS (citer `lint:harness`) ; `mise run check` → PASS ; commit `docs(refactor-workflow): étape Refactor par le refactorer`.
