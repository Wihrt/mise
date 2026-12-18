# Mutation fluide — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** une seule passe de mutation tourne à la fois sur le poste, et l'implementer ne relance que la mutation tant qu'un mutant survit.

**Architecture:** `harness lock <nom> -- <commande>` prend un verrou consultatif du noyau (`flock`) sur un fichier par nom et par utilisateur, lance la commande et rend son code. Les tâches de mutation des gabarits et de ce dépôt lancent leur outil sous ce verrou. La boucle courte est un changement de texte dans l'agent et la skill.

**Tech Stack:** Go (module `harness/`, `syscall.Flock`, Linux et macOS), mise, gremlins.

**Spec:** `docs/superpowers/specs/2026-12-18-mutation-fluide-design.md`

## Global Constraints

- Le verrou est exclusif, par nom et par utilisateur ; il est tenu par le noyau et tombe à la mort du processus (SIGKILL compris).
- Fichier du verrou : `${XDG_RUNTIME_DIR}/harness/<nom>.lock`, à défaut `${TMPDIR:-/tmp}/harness-<uid>/<nom>.lock`, dossier créé en `0700`.
- `<nom>` : `[a-z0-9-]+` ; sinon erreur d'usage, code 2. Sans `--` ou sans commande : code 2.
- En attente, une ligne sur stderr : `harness lock: waiting for <nom>`. Rien sur stdout.
- Le code de sortie est celui de la commande ; commande introuvable : 127 ; commande tuée par un signal : 128 + numéro.
- Le verdict (`harness gate mutation`) reste hors du verrou.
- Les tests d'acceptation se trouvent dans `harness/acceptance/` ; écrits par `acceptance-writer`, jamais dans ce plan. Chaque tâche met `TESTS.md` à jour.

## Review Focus

1. Ctrl-C ou SIGTERM pendant l'attente ou pendant la commande : `harness lock` transmet le signal à la commande et sort ; il ne laisse pas d'enfant orphelin. → Task 1, `TestLockForwardsSignal`.
2. La commande lit stdin et écrit beaucoup : les trois flux sont ceux de l'appelant, sans tampon. → Task 1, `TestLockPassesStreams`.
3. Le dossier du verrou n'est pas inscriptible : erreur claire, code 2, la commande n'est pas lancée. → Task 1.
4. La commande lance un processus qui lui survit : il hérite du descripteur et garderait le verrou. Le fichier est ouvert `O_CLOEXEC` et n'est pas passé à l'enfant. → Task 1, `TestLockNotInheritedByChild`.
5. `harness` absent du `PATH` dans une tâche de gabarit : la tâche échoue avec l'erreur du shell, elle ne lance pas la mutation sans verrou. → Task 2, relecture.

---

### Task 1: `harness lock`

**Slug** `verrou`, préfixe `MFL`, branche `feat/verrou`, sur `feat/allegement-harness`. **Criteria:** MFL-001, MFL-002, MFL-003, MFL-004. **Frontière** : `harness lock`.

**Files:**
- Create: `harness/internal/app/lock.go` ; Test: `harness/internal/app/lock_test.go`.
- Create: `harness/internal/adapters/flock/flock.go` ; Test: `harness/internal/adapters/flock/flock_test.go`.
- Create: `harness/cmd/harness/lock.go` ; Modify: `harness/cmd/harness/main.go` (`run` : `args[0] == "lock"` ; `usage` : `harness lock <name> -- <command> [arguments...]`).

**Interfaces:**
- Produces (app) : `type Locker interface { Acquire(name string, waiting func()) (release func(), err error) }` ; `type Runner interface { Run(argv []string) int }` ; `func NewLock(locker Locker, runner Runner, stderr io.Writer) *Lock` ; `func (l *Lock) Run(args []string) int` (analyse `<nom> -- <commande…>`, valide le nom, prend le verrou, lance, libère, rend le code).
- Produces (adapter) : `flock.New(dir string) *Locker` : `Acquire` essaie `LOCK_EX|LOCK_NB` ; s'il est tenu, appelle `waiting` une fois puis bloque sur `LOCK_EX`. `flock.Dir(getenv func(string) string, uid int) string` applique la règle des Global Constraints.

- [ ] **Step 1 : tests du cas d'usage** avec fakes : nom invalide, `--` absent, commande absente → 2 sans appel au runner ; code du runner rendu (3 → 3) ; `release` appelé même quand le runner rend non zéro ; `waiting` écrit la ligne attendue sur stderr.
- [ ] **Step 2 :** FAIL, implémenter, PASS.
- [ ] **Step 3 : tests de l'adaptateur** dans `t.TempDir()` : deux `Acquire` du même nom, le second ne rend la main qu'après le `release` du premier (canal, délai de garde 5 s) ; deux noms différents ne s'attendent pas ; `flock.Dir` pour les deux cas d'environnement.
- [ ] **Step 4 : commande et tests de Review Focus 1 à 4** au niveau du binaire construit (`go build` dans `t.TempDir()`, comme les tests de `cmd/harness` existants).
- [ ] **Step 5 :** `go test ./...` → PASS.
- [ ] **Step 6 : commit** `feat(verrou): harness lock sérialise une commande par nom`.

---

### Task 2: les tâches de mutation tournent sous le verrou

**Slug** `mutation-verrou`, préfixe `MFL`, branche `feat/mutation-verrou`, sur la branche de Task 1. **Criteria:** MFL-005. **Frontière** : tâche mise `mutation:go` du gabarit.

**Files:**
- Modify: `claude/skills/repo-tooling/templates/go/mise-tasks/mutation/go:13,16`, les gabarits `mutation/py` et `mutation/helm`, et `mise-tasks/mutation/go:17,20` de ce dépôt : la commande de l'outil de mutation est préfixée par `harness lock mutation --` ; le `|| [ $? -eq 19 ]` de gremlins et l'appel à `harness gate mutation` restent tels quels, hors verrou.

- [ ] **Step 1 :** appliquer le préfixe dans les quatre fichiers.
- [ ] **Step 2 :** `mise run lint:shell` et `mise run lint:harness` → PASS ; `harness local tooling --repo .` → PASS.
- [ ] **Step 3 :** `CHECK_BASE=<branche de Task 1> mise run mutation:go` dans ce dépôt → vert ; pendant qu'il tourne, un second lancement dans un autre terminal affiche `harness lock: waiting for mutation` (cité dans la merge request).
- [ ] **Step 4 : commit** `feat(mutation-verrou): la mutation tourne sous harness lock`.

---

### Task 3: boucle courte de l'implementer

Sans critère (textes ; « Work without a test », `docs`). Branche `docs/boucle-mutation`, sur la branche de Task 2.

- [ ] **Step 1 :** dans `claude/agents/implementer.md` (lignes 25-29) et à l'étape 4 de `claude/skills/stacked-tdd-mr/SKILL.md`, écrire : quand `harness check run` échoue sur un mutant survivant, corriger puis relancer `CHECK_BASE=<branche N-1> mise run mutation:<langage>` jusqu'au vert, et seulement alors relancer `harness check run`, une fois.
- [ ] **Step 2 :** `mise run lint:harness` → PASS.
- [ ] **Step 3 :** relever `harness check summary` avant et après sur ce dépôt et citer les durées par suite dans la merge request.
- [ ] **Step 4 : commit** `docs(stacked-tdd-mr): après un mutant, seule la mutation est relancée`.
