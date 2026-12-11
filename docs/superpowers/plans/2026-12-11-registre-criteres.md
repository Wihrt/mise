# Registre des critères — plan de mise en œuvre

> **For agentic workers:** REQUIRED SUB-SKILL: `stacked-tdd-mr` (wrapper over superpowers:subagent-driven-development). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `harness criteria` vérifie que chaque critère d'acceptation est au registre `TESTS.md` et prouvé par un fichier qui cite `[ID]`, et la tâche `check` le joue à `normal` et `full`.

**Architecture:** Domaine pur (`internal/domain/criteria`) : lecture du registre, des définitions, des citations, et les règles, sur des textes. Application (`internal/app/criteria`) : liste les fichiers suivis, les lit, filtre par le diff, à travers trois ports. Commande `harness criteria` câblée comme `harness diagram`. Le dépôt mise migre ses 262 critères par lots, puis `check` appelle la commande.

**Tech Stack:** Go (module `harness/`), bash (`mise-tasks/check`), mise, prek.

**Spec:** `claude/docs/specs/2026-12-11-registre-criteres-design.md` (ADR 0014).

## Global Constraints

- ID : `[A-Z][A-Z0-9]*-[0-9]+[a-z]?`. Entrée du registre : ligne `**<ID> <titre>**`, jusqu'à l'entrée suivante ou au prochain titre Markdown ; blocs de code clôturés ignorés.
- Champs lus : `- Implemented by:` (chemins entre backticks, séparés par des virgules) et `- Replaces:` (IDs séparés par des virgules). Le reste est libre.
- Définitions : titres `### <ID> — …` sous `## Critères d'acceptation` ou `## Acceptance criteria`, dans les `.md` suivis dont un segment de chemin est `specs` ou `plans`.
- Citation : la chaîne `[<ID>]` dans un fichier suivi ; la règle 4 ignore les `.md` et les préfixes absents du registre.
- Sortie : `<fichier>:<ligne>: <ID>: <raison>` par violation, puis `PASS` ou `FAIL`. Codes : 0, 1 (tout défaut de contenu), 2 (erreur d'exécution : pas un dépôt git, base inconnue, fichier illisible).
- Fichiers suivis : `git ls-files`, lus dans l'arbre de travail. `--base` : `git diff --name-only base...HEAD` (adapter existant).
- Commits en français, conventional commits. Un critère par test d'acceptation, écrit par `acceptance-writer` ; ce plan ne contient aucun code de test d'acceptation.

## Review Focus

- Un fichier suivi binaire ou très gros (image, archive) : il ne doit ni faire échouer la lecture ni ralentir ; ignorer les fichiers qui ne sont pas de l'UTF-8 valide et ceux de plus de 1 Mio. Test unitaire dans la tâche 1.
- `TESTS.md` avec des fins de ligne CRLF ou des espaces en fin de ligne : les entrées et les champs sont reconnus quand même. Test unitaire dans la tâche 1.
- Un chemin d'`Implemented by:` écrit `./tests/a.go` ou suivi d'un point final : normalisé (`path.Clean`, ponctuation finale retirée) avant comparaison. Test unitaire dans la tâche 1.
- Un ID qui en contient un autre (`[ABC-1]` et `[ABC-10]`) : la citation de l'un ne vaut pas pour l'autre (les crochets délimitent). Test unitaire dans la tâche 1.
- Un fichier de preuve supprimé dans l'arbre mais encore suivi (index) : violation « n'existe pas », pas une erreur 2. Test unitaire dans la tâche 1.

---

## Pile

| MR | Contenu | Base |
|---|---|---|
| 1 | Spec, ADR 0014, plan (commit `96c0c23` + ce plan) | `main` |
| 2 | Tâche 1 : `harness criteria`, non câblé | MR 1 |
| 3a–3d | Tâches 2 à 5 : migration de mise, un lot par MR | MR précédente |
| 4 | Tâche 6 : câblage dans `check`, méthode mise à jour | MR 3d |

---

### Task 1: La commande `harness criteria`

**Critères :** CRT-001, CRT-002, CRT-003, CRT-004, CRT-005, CRT-006, CRT-007, CRT-009.

**Files:**
- Create: `harness/internal/domain/criteria/id.go`, `registry.go`, `sources.go`, `check.go` (+ `_test.go` de chacun)
- Create: `harness/internal/app/criteria/criteria.go` (+ `criteria_test.go`)
- Modify: `harness/internal/adapters/git/repo.go` (+ test) : `TrackedFiles`
- Create: `harness/cmd/harness/criteria.go` (+ `criteria_test.go`)
- Modify: `harness/cmd/harness/main.go` : dispatch `criteria` et la ligne d'usage `harness criteria [--repo <dir>] [--base <rev>]`

**Interfaces (Produces):**

```go
package criteria // internal/domain/criteria

type ID string
func (id ID) Prefix() string                    // "ABC" pour "ABC-001"

type Entry struct { ID ID; Line int; Proofs []string; Replaces []ID }
type Registry struct { Entries []Entry }
func ParseRegistry(text string) Registry

type Definition struct { ID ID; File string; Line int }
func IsDefinitionSource(path string) bool       // .md avec un segment "specs" ou "plans"
func ParseDefinitions(file, text string) []Definition

type Citation struct { ID ID; File string; Line int }
func FindCitations(file, text string) []Citation

type Input struct {
    Registry    *Registry        // nil : pas de TESTS.md
    Definitions []Definition
    Citations   []Citation       // de tous les fichiers suivis lus, .md compris
    Files       map[string]bool  // fichiers suivis présents dans l'arbre
    Dirs        map[string]bool  // dossiers qui contiennent un fichier suivi
}
type Violation struct { File string; Line int; ID ID; Reason string; Involved []string }
func (v Violation) String() string             // "<File>:<Line>: <ID>: <Reason>"
func Check(in Input) []Violation               // trié par File puis Line
func Select(vs []Violation, changed []string) []Violation // garde celles dont un Involved est dans changed
```

```go
package criteria // internal/app/criteria
type Tracked interface { TrackedFiles(dir string) ([]string, error) }
type Reader  interface { Read(path string) (string, error) }
type Changes interface { ChangedFiles(dir, base string) ([]string, error) }
type Service struct { Tracked Tracked; Files Reader; Changes Changes; IsFile func(path string) bool }
func (s Service) Run(dir, base string) ([]criteria.Violation, error) // base "" : tout
```

```go
// internal/adapters/git
func (r *Repo) TrackedFiles(dir string) ([]string, error) // git ls-files -z, chemins relatifs à dir
```

- [ ] **Step 1 : tests unitaires du domaine, en échec.** Dans `registry_test.go`, `sources_test.go`, `check_test.go` : un cas par règle (1 à 6 de la spec), et un cas par ligne de la Review Focus. Valeurs : IDs `ABC-001`, `ABC-002`, `ABC-099`, `XYZ-001` ; raisons attendues `not in TESTS.md`, `no Implemented by`, `<path>: not a tracked file`, `<path>: does not cite [ABC-001]`, `cited but not in TESTS.md`, `defined twice`, `both an entry and replaced`, `no TESTS.md`.
- [ ] **Step 2 :** `cd harness && go test ./internal/domain/criteria/...` → FAIL (package absent).
- [ ] **Step 3 : écrire le domaine** selon les signatures. `Check` construit l'index des entrées et des IDs remplacés, puis applique les règles 1 à 6 ; `Involved` : règle 1 → [définition, `TESTS.md`] ; règles 2, 6 → [`TESTS.md`] ; règle 3 → [`TESTS.md`, chemin de preuve] ; règle 4 → [fichier qui cite, `TESTS.md`].
- [ ] **Step 4 :** `go test ./internal/domain/criteria/...` → PASS.
- [ ] **Step 5 : `TrackedFiles` et `Service.Run`, tests d'abord.** `criteria_test.go` avec des faux ports : `Run` lit `TESTS.md` s'il est suivi, lit les fichiers suivis (sauf > 1 Mio ou non UTF-8), passe `base` à `Changes` seulement s'il n'est pas vide, applique `Select`. Une erreur d'un port remonte enveloppée (`%w`).
- [ ] **Step 6 : la commande.** `runCriteria(args []string, stdout, stderr io.Writer) int` dans `cmd/harness/criteria.go`, drapeaux `--repo` (défaut `.`) et `--base` ; une erreur → `ERROR <err>` sur stdout et 2 (comme `runDiagram`) ; sinon les violations, puis `PASS`/`FAIL`, 0/1. Dispatch dans `main.go`.
- [ ] **Step 7 :** `mise run test:go` → PASS ; `mise run lint:go` → PASS.
- [ ] **Step 8 : commit** `feat(harness): harness criteria vérifie le registre des critères`, puis la preuve (`harness check run`) et la mutation de `stacked-tdd-mr`.

---

### Tasks 2 à 5 : migration de mise, un lot par MR

**Critères :** aucun nouveau. Garde : `harness criteria --repo .` (construit par `mise run setup` dans `.tdd/harness`) ne rapporte plus aucune violation sur les préfixes du lot.

| Tâche | Lot | Fichiers (préfixes) |
|---|---|---|
| 2 | Crée `TESTS.md` (en-tête : rôle du registre, lien vers la spec) | `claude/docs/specs/2026-12-*` (NIV, TOFU, HELM, HOR, RES, SEP, CRT) |
| 3 | | `claude/docs/specs/2026-11-*` (FRM, LOC, PRV, RPL, FUS, RCH, COV, MNR, MUT, PRK, OUT) |
| 4 | | `docs/superpowers/specs/*` (BYP, CFG, LNT, PRM, UNI, REL, HFP, FSC, GRM, PMU, CHK et les autres du dossier) |
| 5 | | `docs/superpowers/plans/*` (MUT, CLN, CAT, DIA, HOOK et les autres du dossier) |

Procédure par critère du lot (chaque spec peut être confiée à un sous-agent Sonnet, en parallèle) :

- [ ] **Step 1 : trouver la preuve.** Chercher le test qui vérifie le critère : nom `Test<PFX><NNN>_…` (forme actuelle des tests d'acceptation, `harness/acceptance/diagram_spec_test.go:21`), puis `semble search` sur le titre du critère.
- [ ] **Step 2a : preuve trouvée.** Ajouter l'entrée `**<ID> <titre>**` à `TESTS.md` (Given/When/Then repris de la spec, abrégés) avec `- Implemented by:` ; ajouter `// [<ID>]` au-dessus de la fonction de test (Go) ou `# [<ID>]` (shell).
- [ ] **Step 2b : pas de preuve.** Le critère est retiré : supprimé de la spec, ou nommé dans `- Replaces:` de son successeur s'il en a un. Chaque retrait est listé dans la description de la MR avec sa raison (ledger `Ruling:`), pour arbitrage d'Arnaud ; écrire un test manquant n'est pas l'objet de ce lot.
- [ ] **Step 3 :** `mise run setup && .tdd/harness criteria --repo . | grep -E '\b(<préfixes du lot>)-[0-9]'` → aucune ligne.
- [ ] **Step 4 :** `mise run check normal` → vert.
- [ ] **Step 5 : commit** `docs(tests): registre des critères, lot <n> (<préfixes>)`.

---

### Task 6: `check` joue le contrôle, la méthode l'exige

**Critères :** CRT-008.

**Files:**
- Modify: `mise-tasks/check` (fonctions `normal()` :179, `full()` :190, `plan()` :91) et sa copie `claude/skills/repo-tooling/templates/mise-tasks/check` (identiques, `cmp`)
- Modify: `claude/skills/stacked-tdd-mr/SKILL.md:47`, `claude/skills/stacked-tdd-mr/templates/acceptance-criteria.md`, `claude/agents/acceptance-writer.md`
- Modify: `claude/skills/repo-tooling/SKILL.md:10` (une phrase : `check` joue `harness criteria` à `normal` et `full`)

- [ ] **Step 1 : prérequis.** `.tdd/harness criteria --repo .` → `PASS`.
- [ ] **Step 2 : `check`.** Fonction `criteria()` : `"$harness" criteria --repo . ${1:+--base "$1"}`. `normal()` l'appelle avec `$CHECK_BASE` juste après `prek run …`, avant `trap down EXIT` ; `full()` sans argument juste après `mise run lint`. `plan()` ajoute `harness criteria` à ce qu'il annonce. Recopier dans le gabarit ; `cmp` → identiques.
- [ ] **Step 3 : la méthode.** `SKILL.md:47` : le critère d'un correctif s'écrit au registre `TESTS.md` (et dans la spec de la fonctionnalité), le plan peut le reprendre. Gabarit des critères : chaque critère accepté devient une entrée de `TESTS.md`. `acceptance-writer.md` : chaque test d'acceptation cite `[<ID>]` (commentaire au-dessus du test ou dans son titre) et ajoute son fichier à `Implemented by:` de l'entrée.
- [ ] **Step 4 :** `mise run test:go` (le test des gabarits `harness/acceptance/templates_test.go:31` inclus) → PASS ; `mise run check normal` → vert, et la sortie montre `PASS` de `harness criteria`.
- [ ] **Step 5 : commit** `feat(check): normal et full jouent harness criteria`.
