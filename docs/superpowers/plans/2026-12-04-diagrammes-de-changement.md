# Diagrammes de changement — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `harness diagram` tire du code un diagramme Mermaid (vue packages, vue domaine), le compare à la section `## Diagramme` d'une spec et rend un verdict déterministe ; le flux (`claude/CLAUDE.md`, `stacked-tdd-mr`) l'exige et le consomme.

**Architecture:** le modèle, la lecture Mermaid, la comparaison et le rendu sont du domaine pur (`harness/internal/domain/diagram`). Un cas d'usage (`harness/internal/app/diagram`) assemble : détection de pile (`layout.Detect`), extraction par adaptateur (Go : `go list` + `go/ast` ; Python : script `ast` embarqué lancé par `mise exec -- python -I -`), fichiers modifiés (git), périmètre, comparaison. `harness/cmd/harness/diagram.go` câble le tout.

**Tech Stack:** Go (harness, `go/ast`, `go:embed`), Python 3.14 (`ast`, déclaré `config.toml:46`), tests d'acceptance Go (`harness/acceptance`).

**Spec:** `docs/superpowers/specs/2026-12-04-diagrammes-de-changement-design.md` (DIA-001..DIA-007)

## Global Constraints

- Verdicts et codes de sortie : `IDENTICAL` exit 0, `DIFF` exit 1, `ERROR` exit 2.
- Seuls les blocs ` ```mermaid ` de la section `## Diagramme` sont lus ; plusieurs blocs d'une vue sont réunis.
- Sous-ensemble Mermaid : `flowchart <dir>` / `graph <dir>` avec `X`, `X["l"]`, `X --> Y` ; `classDiagram` avec `class X`, `class X["l"]`, `class X { … }`, `X --> Y`, `Y <|-- X` ; `%%` et lignes vides ignorés ; toute autre ligne → exit 2 en citant la ligne.
- Clé d'un nœud : le libellé s'il existe, sinon l'identifiant ; un identifiant avec deux libellés différents → exit 2.
- Clés : vue packages Go `internal/domain/order`, Python `app.domain.order` (pointé depuis `src/`) ; vue domaine `<package>.<Type>`.
- Packages du domaine : chemin contenant un segment `domain`.
- `--base` obligatoire ; absente, inconnue ou non ancêtre de `HEAD` → exit 2. Périmètre : `git diff --name-only <base>...HEAD`.
- `stack=none` → exit 2.
- Un script qui décide est en Go ; le script Python ne fait qu'extraire (JSON).

## Review Focus

1. Un dépôt Go dont le module a un chemin de module long (`github.com/x/y`) : les clés restent relatives au module (`internal/domain/order`), jamais le chemin d'import complet. → Task 3, test `TestKeysAreModuleRelative`.
2. Un champ Go `map[string][]*Item` : l'arête vers `Item` existe une seule fois. → Task 3, test `TestFieldEdgeThroughCompositeTypes`.
3. Un bloc `classDiagram` avec membres `class X { +id string }` sur plusieurs lignes : les membres ne sont pas pris pour des lignes inconnues. → Task 2, test `TestClassBodyIgnored`.
4. Une spec qui contient un bloc ` ```mermaid ` hors de `## Diagramme` (dans les Approches) : ignoré. → Task 2, test `TestBlocksOutsideSectionIgnored`.
5. Python : `B | None` et `"B"` (chaîne) donnent l'arête vers `B`. → Task 4, test `TestPythonAnnotations`.

---

### Task 1: Spec et ADR

**Criteria:** aucun (docs).

**Files:**
- Create: `docs/adr/0007-les-diagrammes-de-changement-sont-du-mermaid-compare-au-code-par-le-harnais.md` (skill `adr`, format des ADR 0001..0006)
- Add: `docs/superpowers/specs/2026-12-04-diagrammes-de-changement-design.md`, ce plan

- [ ] **Step 1:** Rédiger l'ADR : contexte (revue sans structure approuvée), décision (Mermaid dans la spec, réel généré et comparé par `harness diagram`), options écartées (LikeC4, Opus seul), conséquences (limite aux structures ; Python requis pour les dépôts Python).
- [ ] **Step 2:** `mise run check` vert.
- [ ] **Step 3:** Commit `docs(diagram): spec, plan et ADR des diagrammes de changement`.

### Task 2: Lecture de la section `## Diagramme`

**Criteria:** DIA-004, DIA-005.

**Files:**
- Create: `harness/internal/domain/diagram/model.go`, `parse.go`, `parse_test.go`
- Create: `harness/cmd/harness/diagram.go` ; Modify: `harness/cmd/harness/main.go` (dispatch `diagram` dans `run`, ligne `usage`)

**Interfaces:**
- Produces:
  - `type View string` ; `const Packages View = "packages"`, `Domain View = "domain"`
  - `type EdgeKind string` ; `const Dep EdgeKind = "-->"`, `Inherit EdgeKind = "<|--"`
  - `type Edge struct { From, To string; Kind EdgeKind }` — pour `Inherit`, `From` est la classe fille, `To` la mère (rendu `To <|-- From`).
  - `type Diagram struct { Nodes map[View]map[string]bool; Edges map[View]map[Edge]bool }` ; `func New() Diagram` ; `func (d Diagram) AddNode(v View, key string)` ; `func (d Diagram) AddEdge(v View, e Edge)` (ajoute aussi les deux nœuds).
  - `var ErrNoSection = errors.New("spec has no \"## Diagramme\" section")`
  - `type LineError struct { Line string }` (implémente `error`, message `unsupported mermaid line: <Line>`)
  - `func ParseSpec(markdown string) (Diagram, error)`
  - `func runDiagram(args []string, stdout, stderr io.Writer) int` dans `cmd/harness/diagram.go` : options `--repo` (défaut `.`), `--spec`, `--base` ; à ce stade, sortie `ERROR <message>` exit 2 sur erreur de `ParseSpec`, de `--base` absente ; le reste vient en Task 3.

- [ ] **Step 1: tests unitaires qui échouent** dans `parse_test.go` :
  - `TestNoSection` : `ParseSpec("# T\n## Intention\n")` → `errors.Is(err, ErrNoSection)`.
  - `TestFlowchartWithLabels` : bloc `flowchart LR` avec `o["internal/domain/order"] --> p["internal/domain/price"]` → nœuds `internal/domain/order`, `internal/domain/price` et arête `Dep` entre eux en vue `Packages`.
  - `TestClassDiagramInherit` : `Base <|-- Child` → `Edge{From:"Child", To:"Base", Kind:Inherit}` en vue `Domain`.
  - `TestClassBodyIgnored` : `class X {\n +id string\n}` → un nœud `X`, pas d'erreur.
  - `TestBlocksOutsideSectionIgnored` : bloc mermaid invalide sous `## Approches`, section `## Diagramme` valide → pas d'erreur.
  - `TestBlocksUnion` : deux blocs `flowchart` → union.
  - `TestUnsupportedLine` : `A -.-> B` → `*LineError` avec `Line == "A -.-> B"`.
  - `TestConflictingLabels` : `a["x"]` puis `a["y"]` → erreur.
- [ ] **Step 2:** `mise run test:go` → les tests ci-dessus échouent (package absent).
- [ ] **Step 3:** Implémenter `ParseSpec` : section = de `## Diagramme` jusqu'au prochain titre `## ` ; lignes analysées par expressions régulières ancrées, une par forme admise.
- [ ] **Step 4:** Implémenter `runDiagram` et le dispatch.
- [ ] **Step 5:** `mise run test:go` → PASS (unitaires et acceptance DIA-004/005) ; `mise run check` vert.
- [ ] **Step 6:** Commit `feat(diagram): lecture de la section Diagramme d'une spec`.

### Task 3: Extraction Go, périmètre, comparaison, rendu

**Criteria:** DIA-001, DIA-002, DIA-006.

**Files:**
- Create: `harness/internal/domain/diagram/compare.go`, `compare_test.go`, `render.go`, `render_test.go`
- Create: `harness/internal/app/diagram/diagram.go`, `diagram_test.go`
- Create: `harness/internal/adapters/goextract/extract.go`, `extract_test.go` (fixtures sous `testdata/`)
- Modify: `harness/internal/adapters/git/repo.go` (méthode `ChangedFiles`), `harness/cmd/harness/diagram.go`

**Interfaces:**
- Consumes: `Diagram`, `ParseSpec` (Task 2) ; `layout.Detect(has func(rel string) bool, dir string) []layout.Line` ; `git.Runner.Run(dir string, args ...string) (int, string)`.
- Produces:
  - `type Extraction struct { Diagram Diagram; Files map[string][]string }` (domaine) — `Files` : clé de nœud → fichiers relatifs à `--repo` qui le déclarent.
  - `type Scope struct { Nodes map[View]map[string]bool }`
  - `type Gap struct { Kind string; View View; Node string; Edge *Edge }` (`Kind` = `MISSING` | `EXTRA`) ; `func (g Gap) String() string` → `MISSING node packages internal/domain/x`, `EXTRA edge domain A --> B`.
  - `func ScopeOf(spec Diagram, got Extraction, changed []string) Scope` — nœuds nommés par la spec + nœuds dont un fichier figure dans `changed`.
  - `func Compare(want Diagram, got Diagram, s Scope) []Gap` — trié (vue, nature, texte) ; une arête est comparée seulement si ses deux nœuds sont dans le périmètre.
  - `func Render(d Diagram) string` — un bloc ` ```mermaid ` `flowchart LR` et un `classDiagram`, nœuds et arêtes triés, identifiants `n1..nN` avec libellés.
  - app : `type Extractor interface { Extract(dir string) (diagram.Extraction, error) }` ; `type Changes interface { ChangedFiles(dir, base string) ([]string, error) }` ; `type Service struct { Extractors map[string]Extractor; Changes Changes; Has func(rel string) bool }` ; `func (s Service) Run(dir, specMarkdown, base string) (actual string, gaps []diagram.Gap, err error)`. `Extractors` est indexé par la pile (`stack-go-app`, `stack-py-app`) ; `stack=none` ou pile sans extracteur → erreur.
  - `func (r *Repo) ChangedFiles(dir, base string) ([]string, error)` : `git merge-base --is-ancestor <base> HEAD` puis `git diff --name-only <base>...HEAD`, chemins relatifs à `dir`.
  - `goextract.New() Extractor` : `go list -json ./...` dans `dir` pour les packages et imports internes au module ; `go/parser` + `go/ast` sur les packages du domaine pour les types exportés et les arêtes de champ (pointeur, slice, array, map clé et valeur, arguments de type générique, champ embarqué ; alias suivis ; méthodes d'interface ignorées).
- `runDiagram` imprime `Render(...)`, puis `IDENTICAL` (exit 0) ou `DIFF` + une ligne par `Gap` (exit 1).

- [ ] **Step 1: tests unitaires qui échouent** :
  - `compare_test.go` : `TestIdentical` (aucun écart), `TestMissingNode`, `TestExtraEdge`, `TestOutOfScopeIgnored` (nœud du code hors périmètre → aucun écart), `TestEdgeWithOneEndOutOfScopeIgnored`.
  - `render_test.go` : `TestRenderRoundTrip` — `ParseSpec("## Diagramme\n" + Render(d))` redonne `d`.
  - `extract_test.go` (fixture `testdata/mod` avec module `github.com/x/y`, packages `internal/domain/order`, `internal/domain/price`, `internal/app`) : `TestKeysAreModuleRelative`, `TestImportEdges`, `TestFieldEdgeThroughCompositeTypes` (`map[string][]*Item` → une arête `Order --> Item`), `TestEmbeddedField`, `TestInterfaceMethodsIgnored`, `TestNonDomainTypesAbsent`.
  - `diagram_test.go` (faux `Extractor` et `Changes`) : `TestStackNoneIsError`, `TestScopeFromChangedFiles`.
  - `repo_test.go` : `TestChangedFilesRejectsNonAncestor`.
- [ ] **Step 2:** `mise run test:go` → échec attendu.
- [ ] **Step 3:** Implémenter domaine (`compare.go`, `render.go`), adaptateur `goextract`, `ChangedFiles`, `Service.Run`, câblage dans `runDiagram`.
- [ ] **Step 4:** `mise run test:go` → PASS (dont acceptance DIA-001, DIA-002, DIA-006) ; `mise run check` vert ; `mise run mutation` sans survivant nouveau dans `internal/domain/diagram`.
- [ ] **Step 5:** Commit `feat(diagram): diagramme réel Go et comparaison à la spec`.

### Task 4: Extraction Python

**Criteria:** DIA-003.

**Files:**
- Create: `harness/internal/adapters/pyextract/extract.go`, `extract.py` (embarqué par `//go:embed extract.py`), `extract_test.go`, `testdata/` (projet `pyproject.toml` + `src/app/domain/…`)
- Modify: `harness/cmd/harness/diagram.go` (enregistrer `stack-py-app`)

**Interfaces:**
- Consumes: `Extractor`, `Extraction` (Task 3).
- Produces: `pyextract.New() Extractor` ; lance `mise exec -- python -I -` dans `dir`, script sur l'entrée standard. Le script rend sur stdout un JSON `{"modules": {"app.domain.order": {"file": "src/app/domain/order.py", "imports": ["app.domain.price"], "classes": {"Order": {"bases": ["app.domain.base.Entity"], "fields": ["app.domain.price.Price"]}}}}}` ; la résolution des noms (imports relatifs, `TYPE_CHECKING`, `Optional[B]`, `B | None`, `list[B]`, `dict[K, B]`, `"B"`) est faite par le script ; Go construit `Extraction` (vue domaine seulement pour les modules dont le chemin contient `domain`, classes publiques = nom sans `_` initial). Python ou mise absent, ou exit non nul du script → erreur portant la sortie d'erreur.

- [ ] **Step 1: tests qui échouent** dans `extract_test.go` : `TestPythonImportsIncludingRelativeAndTypeChecking`, `TestPythonInheritance`, `TestPythonAnnotations` (`Optional`, `| None`, `list`, `dict`, chaîne), `TestPrivateClassesAbsent`, `TestPythonMissingIsError` (PATH vidé).
- [ ] **Step 2:** `mise run test:go` → échec attendu.
- [ ] **Step 3:** Écrire `extract.py` (module `ast`, aucune dépendance tierce) et l'adaptateur Go.
- [ ] **Step 4:** `mise run test:go` → PASS (dont acceptance DIA-003) ; `mise run check` vert ; `mise run mutation` sans survivant nouveau dans `pyextract`.
- [ ] **Step 5:** Commit `feat(diagram): diagramme réel Python`.

### Task 5: Le flux exige et consomme le diagramme

**Criteria:** DIA-007.

**Files:**
- Modify: `claude/CLAUDE.md` (section Development), `claude/skills/stacked-tdd-mr/SKILL.md` (étape 8, End)

- [ ] **Step 1:** `claude/CLAUDE.md`, Development, une ligne : une spec d'un dépôt dont `repo-stack` nomme une pile Go ou Python contient une section `## Diagramme` (sous-ensemble Mermaid lu par `harness diagram`), approuvée avec la spec.
- [ ] **Step 2:** `stacked-tdd-mr`, étape 8, avant la revue finale : sur le sommet du stack, `~/.local/bin/harness diagram --repo <dossier de pile> --spec <spec> --base <base du stack>` ; sortie entière dans le rapport d'état (voulu, réel, écarts) et dans le brief de la revue finale ; `DIFF` : chaque écart est expliqué par la revue (code et ligne de spec cités, l'utilisateur tranche dans le rapport) ou devient un `CRITERION-ISSUE` ; `ERROR` : bloquant, ledgeré `Ruling:`.
- [ ] **Step 3:** `mise run test:go` → PASS (acceptance DIA-007) ; `mise run check` vert.
- [ ] **Step 4:** Commit `feat(diagram): le flux exige et consomme le diagramme de changement`.

### Task 6 (fix, issue de la revue finale): un dossier Go et Python est comparé sur les deux extractions

**Branche :** `feat/diagram-py` (la faute apparaît quand l'extracteur Python est enregistré), puis rebase de `feat/diagram-flow`.

## Critères d'acceptation

### DIA-008 — Dossier Go et Python : les deux extractions sont réunies
- **Étant donné** un dépôt de test dont le dossier a `go.mod` avec un package `internal/domain/order` (type `Order`) et `pyproject.toml` + `src/app/domain/invoice.py` (classe `Invoice`), tous ajoutés après la base, et une spec dont la section `## Diagramme` ne nomme que le package Go et `Order`
- **Quand** `harness diagram --repo <dépôt> --spec <spec> --base <base>` est lancé
- **Alors**
  - le code de sortie est 1 et la sortie contient `DIFF`
  - une ligne d'écart `EXTRA` nomme `app.domain.invoice`
  - une ligne d'écart `EXTRA` nomme `app.domain.invoice.Invoice`
- **Frontière** : binaire `harness`
- Cas réel : reproduit par la revue finale (spec, Précisions : « Un dossier Go et Python : les deux extractions sont fusionnées » ; `harness/internal/app/diagram/diagram.go:68-76` rend le premier extracteur seulement, sortie `IDENTICAL` exit 0)
