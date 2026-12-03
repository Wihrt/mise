# `never-merge` refuse la fusion par l'API — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `harness hook never-merge` refuse `gh api` / `glab api` qui fusionne une PR/MR (REST) ou l'active en fusion automatique (GraphQL), et laisse passer les autres appels.

**Architecture:** dans `NeverMerge.Evaluate` (`harness/internal/app/nevermerge.go`), les cas `gh` et `glab` appellent, en plus de `forgeMerge`, une fonction `forgeAPI` quand le premier opérande est `api`. La lecture des options passe par `domain.Invocation` ; une méthode `FlagValues` (toutes les valeurs d'un drapeau répété) s'y ajoute.

**Tech Stack:** Go (harness), bats (acceptance, `claude/hooks/tests/`).

**Spec:** `docs/superpowers/specs/2026-12-03-never-merge-api-design.md` (NMA-001..NMA-004)

## Global Constraints

- Message de refus : celui de `gh pr merge` pour `gh`, celui de `glab mr merge` pour `glab` (même texte, renvoie à `harness merge-stack`).
- Endpoint REST refusé : chemin sans query string qui finit par `merge_requests/<x>/merge` (glab) ou `pulls/<x>/merge` (gh), slash initial toléré.
- Méthode : seule `GET` explicite (casse indifférente ; `-X GET`, `-XGET`, `--method GET`, `--method=GET`) laisse passer ; absente → refus.
- GraphQL : refus si une valeur de `-f`, `-F`, `--raw-field`, `--field` contient `mergePullRequest` ou `enablePullRequestAutoMerge` (gh) ou `mergeRequestAccept` (glab).
- Options à valeur de `api` : `-X`, `--method`, `-f`, `-F`, `--raw-field`, `--field`, `-H`, `--header`, `--hostname`, `--input`, `-q`, `--jq`, `-t`, `--template`, `-p`, `--preview`, `--cache`, plus `-R`, `--repo` déjà connus.
- `--help` / `-h` laisse passer.
- `claude/settings.json` ne change pas.

## Review Focus

- `glab api -X PUT "projects/1/merge_requests/2/merge?squash=true"` (query string) → refus attendu ; test unitaire en tâche 1.
- `gh api repos/o/r/pulls/1/merges` ou `…/merge/extra` (faux amis) → pas de refus ; test unitaire en tâche 1.
- `gh api -X GET repos/o/r/pulls/1/merge -f x=y` (GET explicite + champ) → passe : la méthode explicite prime ; test unitaire en tâche 1.
- Commande composée `gh pr view 1 && glab api -X PUT projects/1/merge_requests/2/merge` → refus (le parseur rend chaque invocation) ; test unitaire en tâche 1.
- `gh api graphql -f query=@file.graphql` (valeur lue d'un fichier) → passe, la requête n'est pas lisible (non-objectif `--input` étendu) ; test unitaire en tâche 2.

---

### Task 1: refus REST (NMA-001, NMA-002, NMA-004)

**Files:**
- Modify: `harness/internal/domain/invocation.go` (ajout `FlagValues`)
- Modify: `harness/internal/app/nevermerge.go`
- Test: `harness/internal/domain/invocation_test.go`, `harness/internal/app/nevermerge_test.go`
- Acceptance: `claude/hooks/tests/never-merge-api.bats` (écrit par acceptance-writer)

**Interfaces:**
- Produces: `func (i Invocation) FlagValues(names ...string) []string` — toutes les valeurs, dans l'ordre, des formes `--flag value`, `--flag=value` et, pour un nom court d'une lettre (`-X`), `-Xvalue` collé.
- Produces: `func forgeAPI(inv domain.Invocation, restPath *regexp.Regexp, reason string) domain.Decision` dans `nevermerge.go`, et `var apiFlags []string` (liste des Global Constraints).

- [ ] **Step 1: acceptance (acceptance-writer)** — NMA-001, NMA-002, NMA-004 ; rouge sur NMA-001/002 ; commit `test(never-merge-api): acceptance`.
- [ ] **Step 2: test unitaire rouge de `FlagValues`** — `TestFlagValuesCollectsEveryForm` : `gh api x -f a=1 --field=b=2 -Xput -F c=3` → `FlagValues("-f","--field","-F")` = `["a=1","b=2","c=3"]` ; `FlagValues("-X")` = `["put"]` ; absent → `nil`.
- [ ] **Step 3: implémenter `FlagValues`**, `go test ./harness/internal/domain/...` vert.
- [ ] **Step 4: tests unitaires rouges de `forgeAPI`** dans `nevermerge_test.go`, table : les profils de NMA-001/002/004 et les quatre premières lignes de Review Focus, chacun avec la décision attendue (`Deny`/`Allow`).
- [ ] **Step 5: implémenter `forgeAPI`** et l'appeler depuis les cas `gh`/`glab` d'`Evaluate` après `forgeMerge`. `go test ./harness/...` vert, puis `bats claude/hooks/tests/never-merge-api.bats` vert.
- [ ] **Step 6: commit** `feat(never-merge-api): refus de la fusion par l'API REST`.

### Task 2: refus GraphQL (NMA-003)

**Files:**
- Modify: `harness/internal/app/nevermerge.go`
- Test: `harness/internal/app/nevermerge_test.go`
- Acceptance: `claude/hooks/tests/never-merge-api.bats`

**Interfaces:**
- Consumes: `FlagValues`, `forgeAPI`, `apiFlags` (tâche 1).

- [ ] **Step 1: acceptance (acceptance-writer)** — NMA-003, rouge ; commit `test(never-merge-api): acceptance NMA-003`.
- [ ] **Step 2: tests unitaires rouges** — `mergePullRequest` via `-f query=…` → Deny ; `enablePullRequestAutoMerge` via `-F query=…` → Deny ; `{ viewer { login } }` → Allow ; `-f query=@file.graphql` → Allow ; `glab api graphql -f query='mutation { mergeRequestAccept … }'` → Deny ; `glab api graphql -f query='mutation { mergePullRequest … }'` → Allow (mutation GitHub, sans effet sur GitLab).
- [ ] **Step 3: implémenter** la branche `graphql` de `forgeAPI`, mutations propres à chaque forge (paramètre ou appel séparé, au choix de l'implémenteur, tant que la signature de la tâche 1 reste utilisable). `go test ./harness/...` et `bats claude/hooks/tests/never-merge-api.bats` verts.
- [ ] **Step 4: commit** `feat(never-merge-api): refus de la fusion par GraphQL`.
