# Allègement des gardes — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** les gardes lisent la chaîne d'un `bash -c` quand elle est lisible, `shell-guard` demande pour celle qui ne l'est pas, `config-guard` ne demande plus pour une création ni pour `mise.toml` et `stack.toml`, et `tooling-guard` ne refuse que dans un dépôt qui a un `stack.toml`.

**Architecture:** la lecture de la chaîne se fait dans l'adaptateur `internal/adapters/shell` : `Parse` rend, en plus de l'appel du shell, les invocations de la chaîne, et marque l'appel comme lu. Toutes les politiques passent déjà par `CommandParser.Parse` : elles voient donc la chaîne sans changer. `ConfigGuard` reçoit un port d'existence de fichier. `ToolingGuard` lit `stack.toml` dans l'instantané de l'index qu'il fait déjà.

**Tech Stack:** Go (module `harness/`), `mvdan.cc/sh/v3/syntax`, mise.

**Spec:** `docs/superpowers/specs/2026-12-18-allegement-des-gardes-design.md` ; ADR 0015.

## Global Constraints

- Les messages de hook restent en anglais : `domain.Denied`, `domain.Asked`, `domain.Hinted`, `domain.Allowed()`.
- Le domaine (`internal/domain`) ne fait aucune entrée-sortie. Le hook n'exécute rien : il ne lit que le texte de l'appel.
- Un shell est `bash`, `sh`, `dash` ou `zsh`, appelé directement. Derrière un lanceur (`env`, `sudo`, `xargs`, `uv run`), la chaîne n'est pas lue et le refus actuel reste.
- `eval`, le tube vers `sh`, le shell interactif gardent leur refus et leur message.
- Les tests d'acceptation se trouvent dans `harness/acceptance/` ; ils sont écrits par `acceptance-writer` à partir des critères, jamais dans ce plan.
- Chaque tâche met à jour `TESTS.md` pour ses critères (`harness criteria` doit passer).

## Review Focus

1. `bash -c 'cd /clone && git commit -m x'` : le `cd` de la chaîne ne doit pas valoir pour les commandes qui suivent l'appel du shell. → Task 1, `TestParseReadsShellString`, cas « scope ».
2. `bash -c 'bash -c "gh pr merge 1"'` : la chaîne d'une chaîne est lue aussi, jusqu'à la borne. → Task 1, cas « nested », et « depth » (au-delà de la borne : non lue).
3. `bash -lc 'go test'` et `bash -c -- 'go test'` : les options collées et le `--` sont reconnus comme aujourd'hui par le domaine ; la chaîne lue est le premier opérande après `-c`. → Task 1, cas « glued », « double dash ».
4. `CMD='a'; (CMD='b'); bash -c "$CMD"` : une affectation dans un autre scope ne compte pas comme une seconde affectation, mais ne donne pas non plus la valeur. → Task 1, cas « other scope » (lu, valeur `a`).
5. `export CMD='go test'; bash -c "$CMD"` et `CMD='x' bash -c "$CMD"` (affectation en préfixe de l'appel lui-même : le shell parent développe `$CMD` avant) : non lus, demande. → Task 1, cas « export », « prefix ».

---

### Task 1: la chaîne d'un shell est lue

**Slug** `chaine-lue`, préfixe `ALG`, branche `feat/chaine-lue`, sur `feat/allegement-harness`. **Criteria:** ALG-001, ALG-002, ALG-003, ALG-004, ALG-008, ALG-009, ALG-010. **Frontières** : `harness hook shell-guard`, `never-merge`, `git-bypass-guard`.

**Files:**
- Modify: `harness/internal/domain/invocation.go` : champ `StringRead`.
- Modify: `harness/internal/domain/shellstring.go` : `MaxDepth` exporté (renommage de `maxDepth`), `ShellString`, et `refusal` qui ignore `KindString` d'un appel lu.
- Modify: `harness/internal/adapters/shell/parser.go` : lecture de la chaîne.
- Modify: `harness/internal/app/shellguard.go` : demande pour la chaîne illisible.
- Test: `harness/internal/adapters/shell/parser_test.go`, `harness/internal/domain/shellstring_test.go`, `harness/internal/app/shellguard_test.go` (ou le fichier de test existant de la politique).

**Interfaces:**
- Produces (domain) : `Invocation.StringRead bool` (« the string this shell runs was read: its commands follow as invocations ») ; `const MaxDepth = 6` ; `func ShellString(inv Invocation) (index int, ok bool)` : l'indice, dans `inv.Words`, de l'opérande que `-c` fait exécuter quand `inv.Name()` est un shell appelé directement avec `-c` (options collées et `--` compris), sinon `ok` faux.
- Produces (adapter) : `Parse` inchangé de signature. Pour un `CallExpr` où `domain.ShellString` répond vrai :
  - la chaîne est **lisible** si le mot est fait de littéraux et de guillemets sans expansion, ou s'il est exactement `"$NOM"` ou `$NOM` et que la ligne contient, avant lui et dans le même scope, une seule affectation `NOM=valeur` en instruction seule (un `CallExpr` sans argument), de valeur sans expansion ;
  - lisible : l'invocation du shell porte `StringRead: true`, et les invocations de `Parse(chaîne)` la suivent, leur scope préfixé par un scope neuf (la chaîne tourne dans un shell enfant) ; la descente s'arrête à `domain.MaxDepth` niveaux, l'appel le plus profond restant non lu ;
  - illisible : rien ne change.

- [ ] **Step 1 : tests du domaine.** `TestShellString` (tableau) : `bash -c 'x'` → 2 ; `sh -lc x` → 2 ; `bash -c -- x` → 3 ; `bash script.sh` → faux ; `env bash -c x` → faux ; `git -c a=b status` → faux. `TestShellRefusalSkipsReadString` : `Invocation{Words: bash -c x, StringRead: true}` → pas de refus ; le même sans `StringRead` → `KindString`.
- [ ] **Step 2 :** `go test ./internal/domain/ -run 'TestShellString|TestShellRefusalSkipsReadString'` → FAIL (symboles absents).
- [ ] **Step 3 : implémenter `ShellString`, `MaxDepth`, `StringRead` et le saut dans `refusal`.** `RunsShellString` et les lanceurs ne changent pas.
- [ ] **Step 4 : test de l'adaptateur.** `TestParseReadsShellString` (tableau ; pour chaque cas, la liste des `Name()`+arguments rendus et le `StringRead` de l'appel du shell) : « literal » `bash -c 'go test ./...'` → `bash` lu, puis `go test ./...` ; « two commands » `sh -c 'a && b'` → `sh`, `a`, `b` ; « variable » `CMD='gh pr merge 12'; bash -c "$CMD"` → `bash` lu, puis `gh pr merge 12` ; « two assignments » → non lu ; « computed » `CMD="$(cat f)"; bash -c "$CMD"` → non lu ; « unset » `bash -c "$CMD"` → non lu ; « expansion in literal » `bash -c "echo $HOME"` → non lu ; plus les cas de Review Focus 1 à 5.
- [ ] **Step 5 :** `go test ./internal/adapters/shell/` → FAIL, puis implémenter, puis PASS.
- [ ] **Step 6 : `ShellGuard.Evaluate`.** Pour un refus `KindString` dont `domain.ShellString(inv)` répond vrai (appel direct, chaîne non lue) : `domain.Asked("The guards cannot read the string this shell would run (it is computed or comes from the environment): " + <l'appel> + ". Confirm, or run the command directly.")`. Tout autre refus reste `Denied(first + hints[kind])`. Un `Denied` trouvé plus loin dans la ligne l'emporte sur un `Asked`. Tests : `TestShellGuardAsksForUnreadableString`, `TestShellGuardAllowsReadString`, `TestShellGuardDenyWinsOverAsk` (`bash -c "$X"; eval y` → Deny).
- [ ] **Step 7 :** `go test ./...` dans `harness/` → PASS ; les tests existants qui attendaient un refus pour `bash -c '<littéral>'` sont mis à jour dans cette tâche et cités dans le rapport.
- [ ] **Step 8 : commit** `feat(chaine-lue): les gardes lisent la chaîne d'un bash -c`.

---

### Task 2: `config-guard` ne demande que pour un fichier existant

**Slug** `config-creation`, préfixe `ALG`, branche `feat/config-creation`, sur la branche de Task 1. **Criteria:** ALG-005, ALG-006, ALG-007. **Frontière** : `harness hook config-guard`.

**Files:**
- Modify: `harness/internal/domain/qualityconfig.go` : `mise.toml`, `.mise.toml`, `stack.toml` sortent de `qualityNames` ; la règle `mise.*.toml` est retirée.
- Modify: `harness/internal/app/configguard.go` ; Test: `harness/internal/app/configguard_test.go`, `harness/internal/domain/qualityconfig_test.go`.
- Modify: `harness/cmd/harness/main.go:73` : `app.NewConfigGuard(fsys.New())`.

**Interfaces:**
- Produces (app) : `type Existence interface { Exists(path string) bool }` ; `func NewConfigGuard(files Existence) *ConfigGuard`. `fsys.New()` sert déjà `Exists` (port `Files` de `internal/app/local`).
- `Evaluate` : demande si `req.EditsFile() && domain.QualityConfig(req.Path) && files.Exists(<chemin>)`, le chemin relatif étant résolu contre `req.Cwd`.

- [ ] **Step 1 : tests.** `TestQualityConfig` : `mise.toml`, `mise.local.toml`, `stack.toml` → faux ; `.golangci.yml`, `pyproject.toml`, `mise-tasks/lint/go` → vrai. `TestConfigGuardAsksOnlyForExistingFile` : fake `Existence` ; fichier absent → Allow ; présent → Ask dont la raison contient le nom ; chemin relatif résolu contre `Cwd`.
- [ ] **Step 2 :** FAIL, implémenter, PASS (`go test ./internal/domain/ ./internal/app/ ./cmd/...`).
- [ ] **Step 3 :** mettre à jour `CFG-001` et `CFG-002` dans `TESTS.md` et leurs tests si leurs exemples citent `mise.toml` (changement de critère : le signaler `Criterion change:`).
- [ ] **Step 4 : commit** `feat(config-creation): config-guard ne demande que pour un fichier existant`.

---

### Task 3: `tooling-guard` par adhésion

**Slug** `outillage-adhesion`, préfixe `ALG`, branche `feat/outillage-adhesion`, sur la branche de Task 2. **Criteria:** ALG-011, ALG-012. **Frontière** : `harness hook tooling-guard`.

**Files:**
- Modify: `harness/internal/app/toolingguard.go` ; Test: `harness/internal/app/toolingguard_test.go`.
- Modify: `harness/cmd/harness/main.go:69` : passer `fsys.New()`.
- Modify: `claude/skills/repo-init/SKILL.md`, `claude/skills/stacked-tdd-mr/SKILL.md` (Setup 3) : sans `stack.toml`, le hook conseille au lieu de refuser.

**Interfaces:**
- Consumes : `Existence` (Task 2).
- Produces : `func NewToolingGuard(parser CommandParser, repos Toplevel, index IndexSnapshot, files Existence, auditor Auditor) *ToolingGuard`.
- `audit(root)` : après `Snapshot`, si `<dir>/stack.toml` n'existe pas, le dépôt est « non déclaré » : l'auditeur n'est pas appelé. `Evaluate` rend alors, si aucun commit de l'appel n'est refusé, `domain.Hinted("The repository " + root + " has no stack.toml: the tooling rule does not apply. To adopt it, use the repo-init skill.")`. Un instantané qui échoue reste un audit échoué (refus), comme aujourd'hui.

- [ ] **Step 1 : tests.** `TestToolingGuardHintsWithoutStackToml` : `feat: x`, instantané sans `stack.toml` → Hint, raison contient `repo-init`, auditeur non appelé. `TestToolingGuardStillDeniesWithStackToml` : avec `stack.toml`, audit FAIL → Deny. `TestToolingGuardDenyWinsOverHint` : deux commits dans deux dépôts, l'un non déclaré, l'autre déclaré et FAIL → Deny. Les fakes existants reçoivent un `stack.toml` par défaut.
- [ ] **Step 2 :** FAIL, implémenter, PASS.
- [ ] **Step 3 :** `OUT-008` et `OUT-009` : leur « Étant donné » devient « un dépôt qui a un `stack.toml` et dont l'audit est `FAIL` » dans `TESTS.md` et leur spec (`Criterion change:`).
- [ ] **Step 4 : commit** `feat(outillage-adhesion): tooling-guard ne refuse que dans un dépôt déclaré`.

---

### Task 4: les deux lignes de `claude/CLAUDE.md`

Sans critère ni test (« Work without a test », correctif non comportemental). Branche `docs/claude-md-perimetre`, sur la branche de Task 3.

- [ ] **Step 1 :** remplacer la ligne 28 et la ligne 34 de `claude/CLAUDE.md` par les deux phrases de la section Conception de la spec, mot pour mot.
- [ ] **Step 2 :** `mise run lint:harness` → PASS ; `harness check run` vert.
- [ ] **Step 3 : commit** `docs(claude): la délégation et superpowers portent leur périmètre`.
