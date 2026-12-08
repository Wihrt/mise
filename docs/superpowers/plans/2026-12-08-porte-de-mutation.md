# Porte de mutation fiable — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `harness gate mutation` croise le rapport gremlins avec les lignes changées du diff. Le modèle Go s'en sert et règle le délai de gremlins. Le test d'architecture refuse un paquet dont le nom diffère de son dossier.

**Architecture:** un deuxième mode de `harness gate`, sur le modèle de `coverage`. Le parsing de `cmd/harness/gate.go` est étendu, le cas d'usage va dans `internal/app/gate/mutation.go`, et la lecture du rapport et du diff dans `internal/domain/mutation/`. Git passe par le port `gate.Git` existant, les fichiers par `gate.Files`. Les modèles changent dans `claude/skills/repo-tooling/templates/go/` et `claude/skills/hexagonal-go/templates/arch_test.go`.

**Tech Stack:** Go (module `harness/`), gremlins 0.6.0 (rapport JSON), mise, bash.

**Spec:** `docs/superpowers/specs/2026-12-08-porte-de-mutation-design.md`

## Global Constraints

- Sortie : une ligne par constat (`LIVED <file>:<line> <type>`, `NOT COVERED <file>:<line> <type>`, `SKIPPED ON CHANGED LINE <file>:<line> <type>`), puis une ligne d'information `MUTANTS killed=<n> lived=<n> not_covered=<n> timed_out=<n> not_viable=<n> skipped=<n>`, puis `PASS` (exit 0) ou `FAIL` (exit 1). Erreur d'usage ou d'environnement : `ERROR: <msg>`, `FAIL`, exit 2.
- Sans `--base`, seuls `LIVED` et `NOT COVERED` comptent.
- Les lignes changées sont les lignes ajoutées ou modifiées des fichiers `.go` non `_test.go` de `git -C <repo> diff --relative -U0 --diff-filter=AMR <base> -- '*.go'`, chemins relatifs au module, comme `file_name` dans le rapport.
- Valeur par défaut de `MUTATION_TIMEOUT_COEFFICIENT` : `10`.
- Le domaine n'importe aucun adaptateur ; aucune décision en bash au-delà de l'enchaînement des commandes.
- Les tests d'acceptation sont écrits par `acceptance-writer` à partir des critères, jamais dans ce plan.

## Review Focus

1. Un diff qui ne fait que supprimer des lignes (`@@ -a,b +c,0 @@`) n'ajoute aucune ligne changée. → Task 1, `TestChangedLinesPureDeletion`.
2. Un fichier renommé avec modification (`R`) compte sous son nouveau nom. → Task 1, `TestChangedLinesRename`.
3. Un fichier `_test.go` du diff n'apporte aucune ligne changée. → Task 1, `TestChangedLinesIgnoresTests`.
4. Un rapport `files: null` ou vide passe, sauf survivant ou non couvert. → Task 1, `TestVerdictEmptyReport`.
5. Le mode `MUTATION_FULL=1` du modèle n'appelle pas la porte avec `--base`. → Task 2, vérifié par MUT-005 et par la lecture du modèle en revue.

---

### Task 1: `harness gate mutation`

**Slug** `mutation-gate`, préfixe `MUT`, branche `feat/mutation-gate` (porte déjà le commit de spec). **Criteria:** MUT-001, MUT-002, MUT-003, MUT-004. **Frontière** : binaire `harness`.

**Files:**
- Create: `harness/internal/domain/mutation/report.go` (lecture du rapport), `harness/internal/domain/mutation/diff.go` (lignes changées), `harness/internal/domain/mutation/verdict.go`.
- Test: `harness/internal/domain/mutation/*_test.go`.
- Create: `harness/internal/app/gate/mutation.go` ; test `harness/internal/app/gate/mutation_test.go`.
- Modify: `harness/cmd/harness/gate.go` (mode `mutation`, usage), `harness/cmd/harness/gate_test.go`.

**Interfaces:**
- Produces (domain) : `type Mutant struct { File string; Line int; Type, Status string }` ; `func ParseReport(data []byte) (Report, error)`, avec `Report` portant les mutants et les compteurs `mutants_killed`, `mutants_lived`, `mutants_not_covered`, `mutants_not_viable`, `mutants_total` et le nombre de `TIMED OUT` et de `SKIPPED` comptés dans `files`. `func ChangedLines(diffU0 string) map[string]map[int]bool`. `func Judge(r Report, changed map[string]map[int]bool, withBase bool) (findings []string, pass bool)`.
- Produces (app) : `func (g *Gate) Mutation(o MutationOptions) int`, avec `MutationOptions{Repo, Report, Base string}`.

- [ ] **Step 1 : tests unitaires du domaine qui échouent.**
  - `TestJudgeSkippedOnChangedLine` : un mutant SKIPPED en `pkg/a.go:12`, changed `{pkg/a.go:{12}}`, `withBase` → constat `SKIPPED ON CHANGED LINE pkg/a.go:12 CONDITIONALS_NEGATION`, pass false.
  - `TestJudgeSkippedElsewherePasses` : un mutant SKIPPED en `pkg/a.go:40`, changed `{pkg/a.go:{12}}` → aucun constat, pass true.
  - `TestJudgeLivedAndNotCovered` : un mutant LIVED en `pkg/a.go:7` et un NOT COVERED en `pkg/b.go:3`, avec et sans base → les deux constats, pass false.
  - `TestJudgeWithoutBaseIgnoresSkipped` : un SKIPPED sur une ligne changée, `withBase` false → pass true.
  - `TestVerdictEmptyReport` : `{"files":null,...}` → pass true.
  - `TestChangedLinesPureDeletion`, `TestChangedLinesRename`, `TestChangedLinesIgnoresTests`, `TestChangedLinesHunkRanges` (`+12,3` → 12, 13, 14 ; `+5` → 5).
  - `TestParseReportRejectsGarbage` : un JSON invalide → erreur.
- [ ] **Step 2 :** `go test ./internal/domain/mutation/` → FAIL.
- [ ] **Step 3 : implémenter le domaine.**
- [ ] **Step 4 : tests de l'application qui échouent** (`mutation_test.go`, fakes `Git` et `Files` du paquet) : ordre de sortie (constats, ligne `MUTANTS …`, verdict) ; rapport absent → `ERROR:`, `FAIL`, exit 2 ; `git diff` qui échoue (base inconnue) → `ERROR:`, exit 2 ; sans `Base`, aucun appel à git.
- [ ] **Step 5 : implémenter `Gate.Mutation` et le mode `mutation` de `parseGate`.** `--report` est obligatoire, `--base` facultatif, `--repo` vaut `.` par défaut. Mettre à jour `gateUsage`.
- [ ] **Step 6 :** `go test ./...` dans `harness/` → PASS ; puis `git fetch origin && MUTATION_BASE=origin/main mise run check` → exit 0.
- [ ] **Step 7 : commit** `feat(mutation-gate): harness gate mutation croise le rapport gremlins et le diff`.

---

### Task 2: le modèle Go et la tâche du harnais passent par la porte

**Slug** `mutation-template`, préfixe `MUT`, branche `feat/mutation-template` sur `feat/mutation-gate`. **Criteria:** MUT-005. **Frontière** : tâche mise du modèle.

**Files:**
- Modify: `claude/skills/repo-tooling/templates/go/mise-tasks/mutation/go` : `--timeout-coefficient "${MUTATION_TIMEOUT_COEFFICIENT:-10}"` sur les deux appels de gremlins ; le verdict `jq` est remplacé par `harness gate mutation --report .tdd/mutation-go.json`, avec `--base "$MUTATION_BASE"` hors de `MUTATION_FULL`.
- Modify: `claude/skills/repo-tooling/templates/go/mise.toml` : `[tools."github:Wihrt/mise"]` avec un commentaire d'une ligne (« harness: the verdict of the mutation gate »), version = la release qui suit le merge de Task 1.
- Modify: `mise-tasks/mutation/go` (tâche du harnais) : même verdict via `.tdd/harness gate mutation`, `#MISE depends` sur `build:harness` si la tâche ne l'a pas déjà.
- Modify: `claude/skills/repo-tooling/SKILL.md`, section « Mutation » : une phrase sur la porte et sur `MUTATION_TIMEOUT_COEFFICIENT`.

**Interfaces:**
- Consumes : `harness gate mutation --report <json> [--base <ref>] [--repo <dir>]` (Task 1).

- [ ] **Step 1 : appliquer les modifications ci-dessus.**
- [ ] **Step 2 : version épinglée.** Le jour où la MR est ouverte, lire la dernière release publiée (`gh release list --limit 1`). Si Task 1 n'est pas encore mergée, épingler la version que donne `cog bump --auto --dry-run` sur `feat/mutation-gate` et le signaler à l'orchestrateur, qui la vérifiera avant le merge.
- [ ] **Step 3 :** `MUTATION_BASE=feat/mutation-gate mise run check` → exit 0, et la sortie de `mutation:go` se termine par la porte (`MUTANTS …`, `PASS`).
- [ ] **Step 4 : commit** `feat(mutation-template): le modèle Go passe par harness gate mutation`.

---

### Task 3: le test d'architecture refuse un paquet nommé autrement que son dossier

**Slug** `pkg-dir-name`, préfixe `MUT`, branche `feat/pkg-dir-name` sur `feat/mutation-template`. **Criteria:** MUT-006. **Frontière** : test d'architecture du modèle (`go test`).

**Files:**
- Modify: `claude/skills/hexagonal-go/templates/arch_test.go` : nouveau test `TestARC_PackageNameMatchesDirectory`, qui s'appuie sur la même liste de paquets que les tests ARC existants. Ce test exclut `main` et les paquets dont le nom se termine par `_test`. Le message d'échec nomme le dossier relatif au module et le nom du paquet.
- Modify: `claude/skills/hexagonal-go/SKILL.md` : la règle et sa raison (gremlins associe le paquet de test par le nom du dossier) en deux lignes.

- [ ] **Step 1 : implémenter le test du modèle et la règle du skill.**
- [ ] **Step 2 :** `go vet` sur le modèle, avec la même commande que les autres modèles du dépôt, puis `MUTATION_BASE=feat/mutation-template mise run check` → exit 0.
- [ ] **Step 3 : commit** `feat(pkg-dir-name): le test d'architecture refuse un paquet nommé autrement que son dossier`.
