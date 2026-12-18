# Stacks Compose indépendantes — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** chaque worktree lance sa stack Compose sous un nom de projet qui lui est propre, et l'audit d'outillage refuse ce qui rend deux stacks dépendantes (nom de conteneur fixe, nom de projet fixe, port hôte en dur).

**Architecture:** le nom de projet est un calcul pur du domaine, servi par `harness local compose-project` à partir de deux chemins que git donne (racine du worktree, dossier git commun). L'audit lit les `compose*.yaml` suivis par un nouveau port et les juge par une fonction pure du domaine `tooling`, qui rend une `Line` comme les autres exigences.

**Tech Stack:** Go (module `harness/`), `go.yaml.in/yaml/v4` (déjà dans `go.mod`), git, Docker Compose, mise.

**Spec:** `docs/superpowers/specs/2026-12-18-stacks-compose-independantes-design.md`

## Global Constraints

- Nom de projet : minuscules ; tout caractère hors `a-z`, `0-9`, `-`, `_` devient `-` ; une lettre ou un chiffre en tête.
- Worktree lié : `<dossier du clone principal>-<dossier du worktree>` ; clone principal : `<dossier du clone>` ; hors dépôt git : erreur sur stderr, code 2.
- Les fichiers jugés sont les `compose*.yaml` et `compose*.yml` suivis par git, à la racine du dépôt ou d'un service.
- La partie hôte d'un port publié est absente ou tirée d'une variable ; un nombre écrit en dur est refusé.
- Les tests d'acceptation se trouvent dans `harness/acceptance/` ; écrits par `acceptance-writer`, jamais dans ce plan. Chaque tâche met `TESTS.md` à jour.

## Review Focus

1. Un dossier nommé `_tmp` ou `.config` : après remplacement le nom commence par `-` ou `_`. Les caractères de tête qui ne sont ni lettre ni chiffre sont retirés ; un nom vide devient `stack`. → Task 1, `TestComposeProject`.
2. `--repo` pointe un sous-dossier du worktree : le nom est celui du worktree, pas du sous-dossier. → Task 1.
3. Ports : `"127.0.0.1:8080:80"` (adresse + port hôte en dur → refusé), `"80"` (pas de partie hôte → accepté), `"${APP_PORT:-8080}:80"` (variable → accepté), `"8080-8090:80"` (plage en dur → refusé), entier YAML `8080` seul (port conteneur → accepté). → Task 2, `TestComposeIndependence`.
4. Un `compose.yaml` illisible (YAML invalide) : une ligne `MISSING` qui nomme le fichier, pas une erreur de l'audit. → Task 2.
5. Un `compose.override.yaml` suivi est jugé comme les autres. → Task 2.

---

### Task 1: `harness local compose-project`

**Slug** `compose-project`, préfixe `CMP`, branche `feat/compose-project`, sur `feat/allegement-harness`. **Criteria:** CMP-001, CMP-002, CMP-003. **Frontière** : `harness local compose-project`.

**Files:**
- Create: `harness/internal/domain/composeproject.go` ; Test: `harness/internal/domain/composeproject_test.go`.
- Create: `harness/internal/app/local/compose.go` ; Test: `harness/internal/app/local/compose_test.go`.
- Modify: l'adaptateur git que `local.New` reçoit (`git.NewRunner()`) : deux lectures ; `harness/cmd/harness/` : sous-commande de `runLocal` et ligne `usage` (`<forge|cas-reels|stack|tooling|compose-project>`).

**Interfaces:**
- Produces (domain) : `func ComposeProject(mainClone, worktree string) string` : `mainClone` et `worktree` sont deux chemins de dossier ; égaux → nom du dossier ; différents → les deux noms joints par `-` ; puis la normalisation des Global Constraints.
- Produces (app/local) : `type Worktrees interface { Toplevel(dir string) (string, bool); MainClone(dir string) (string, bool) }` et `func (l *Local) ComposeProject(repo string, wt Worktrees) (int, error)` qui imprime une ligne. `MainClone` est le dossier parent de `git rev-parse --path-format=absolute --git-common-dir`.

- [ ] **Step 1 : test du domaine** `TestComposeProject` : (`/a/Mon.Depot`, `/a/Mon.Depot/.claude/worktrees/lot-a`) → `mon-depot-lot-a` ; (`/a/api`, `/a/api`) → `api` ; (`/a/.config`, `/a/.config`) → `config` ; (`/a/___`, `/a/___`) → `stack` ; deux clones différents avec le même worktree → deux noms différents.
- [ ] **Step 2 :** FAIL, implémenter, PASS.
- [ ] **Step 3 : cas d'usage et commande.** Test avec un fake `Worktrees` : hors dépôt → code 2 et message sur stderr ; `--repo` sur un sous-dossier → nom du worktree. Test de l'adaptateur sur un vrai dépôt dans `t.TempDir()` avec `git worktree add`.
- [ ] **Step 4 :** `go test ./...` → PASS.
- [ ] **Step 5 : commit** `feat(compose-project): harness local compose-project nomme la stack d'un worktree`.

---

### Task 2: l'audit juge l'indépendance des fichiers Compose

**Slug** `compose-audit`, préfixe `CMP`, branche `feat/compose-audit`, sur la branche de Task 1. **Criteria:** CMP-004, CMP-005, CMP-006, CMP-007. **Frontière** : `harness local tooling`.

**Files:**
- Create: `harness/internal/domain/tooling/compose.go` ; Test: `harness/internal/domain/tooling/compose_test.go`.
- Create: `harness/internal/adapters/composefile/composefile.go` (+ test) : lit un fichier Compose avec `go.yaml.in/yaml/v4`.
- Modify: `harness/internal/app/tooling/audit.go` : port `Compose` dans `Audit`, appel dans `folder` pour chaque fichier suivi qui correspond ; `harness/cmd/harness/tooling.go` : branchement.
- Modify: `claude/skills/repo-tooling/templates/compose.go.yaml`, `compose.py.yaml` seulement si l'audit les refuse (CMP-007 attend qu'ils passent tels quels).

**Interfaces:**
- Produces (domain/tooling) : `type ComposeService struct { Name, ContainerName string; HostPorts []string }` (la partie hôte de chaque port publié, telle qu'écrite, vide si absente) ; `type ComposeFile struct { Path, ProjectName string; Services []ComposeService; Unreadable string }` ; `func ComposeIndependence(files []ComposeFile) Line` : exigence `compose stacks independent`, un problème par cas (`<fichier>: service <s> sets container_name`, `<fichier>: sets a top-level name`, `<fichier>: service <s> publishes fixed host port <p>`, `<fichier>: unreadable: <cause>`). Sans fichier Compose : aucune ligne n'est émise.
- Produces (app/tooling) : `type Compose interface { Read(path string) tooling.ComposeFile }`.
- L'adaptateur découpe la forme courte (`[adresse:][hôte:]conteneur[/proto]`) et lit `published` de la forme longue ; le domaine décide si la partie hôte est en dur : elle l'est si elle ne contient pas `$`.

- [ ] **Step 1 : test du domaine** `TestComposeIndependence` : un cas par problème, plus Review Focus 3 à 5 ; un fichier sain → ligne OK.
- [ ] **Step 2 :** FAIL, implémenter, PASS.
- [ ] **Step 3 : adaptateur** : test sur fichiers dans `t.TempDir()` (forme courte, forme longue, YAML invalide).
- [ ] **Step 4 : branchement dans `Audit.folder`** avec un fake `Compose` dans `audit_test.go` ; les deux gabarits passent (`TestTemplatesPassComposeAudit`, qui lit les deux fichiers de `claude/skills/repo-tooling/templates/`).
- [ ] **Step 5 :** `go test ./...` et `mise run lint:harness` → PASS.
- [ ] **Step 6 : commit** `feat(compose-audit): l'audit refuse ce qui lie deux stacks Compose`.

---

### Task 3: gabarit `dev`, aide de test et skills

Sans critère (gabarits et textes ; « Work without a test », `chore(tooling)`). Branche `chore/compose-dev-gabarit`, sur la branche de Task 2.

- [ ] **Step 1 :** créer `claude/skills/repo-tooling/templates/mise-tasks/dev` (bash, séquence seulement) : `project="$(harness local compose-project)"`, puis `APP_PORT=0 docker compose -p "$project" up --build --watch`. L'adresse s'obtient par `docker compose -p "$project" port app <port>` ; la tâche l'écrit dans son en-tête `#MISE description` et son commentaire d'usage, sans calcul dans le script.
- [ ] **Step 2 :** dans les aides de test des gabarits et dans `claude/skills/compose-dev/SKILL.md` (lignes 23, 37-45), le préfixe du projet devient `"$(harness local compose-project)-${CI_JOB_ID:-$$}-$RANDOM"`.
- [ ] **Step 3 :** `claude/skills/repo-tooling/SKILL.md` (lignes 67, 75) et `compose-dev` décrivent la tâche `dev` livrée ; la mention « unverified » ne tombe que pour ce qui a été vu tourner.
- [ ] **Step 4 : vérification manuelle**, citée dans la merge request : `mise run dev` dans deux worktrees d'un dépôt d'essai, `docker compose ls` montre deux projets, deux ports.
- [ ] **Step 5 :** `harness check run -- full` vert ; **commit** `chore(tooling): tâche dev et aide de test sous le nom de projet du worktree`.
