# OpenCode sous barrière — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** le poste lance OpenCode sous `srt`, avec une politique calculée par le harnais, et OpenCode reçoit les gardes du harnais par un plugin sans règle.

**Architecture:** le harnais gagne deux familles de commandes. `harness barrier` calcule les réglages `srt` depuis une politique déclarée (`barrier/policy.toml`) et les faits du dépôt de travail, puis lance une commande sous `srt`. `harness guard --agent opencode` traduit un appel d'outil d'OpenCode en `domain.Request` et lance les gardes existants. Un plugin OpenCode d'un seul fichier relaie chaque appel d'outil à `harness guard`.

**Tech Stack:** Go (module `harness/`, `github.com/pelletier/go-toml/v2` déjà présent), `srt` (`npm:@anthropic-ai/sandbox-runtime`), bubblewrap, socat, ripgrep, OpenCode (`aqua:anomalyco/opencode`), TypeScript sans construction pour le plugin, bats pour le poste.

**Spec:** `docs/superpowers/specs/2026-12-21-opencode-sous-barriere-design.md` — ADR `docs/adr/0018-opencode-tourne-sous-srt-et-recoit-les-gardes-du-harnais-par-un-plugin.md`.

## Global Constraints

- Politique déclarée : `barrier/policy.toml` dans ce dépôt, liée à `~/.config/harness/barrier.toml` ; toute commande qui la lit accepte `--policy <chemin>`.
- Hôtes de la politique livrée : `github.com`, `api.github.com`, `gitlab.com`, `proxy.golang.org`, `sum.golang.org`, `registry.npmjs.org`, `pypi.org`, `files.pythonhosted.org`, `api.anthropic.com`, `models.opencode.ai`.
- Lecture rouverte dans le dossier personnel : `~/.local/bin`, `~/.local/share/mise`, `~/.config/mise`, `~/.local/state/mise`, `~/.gitconfig`, la configuration d'OpenCode, les règles et skills de `~/.claude` que OpenCode lit, `~/.claude/.credentials.json`, `~/.claude.json`.
- Écriture : racine du dépôt de travail, dossier git commun, dossiers d'état d'OpenCode, caches de construction, dossier de `TMPDIR`. Jamais le dossier personnel entier, jamais les dossiers de mise.
- `docker = true` rend `allowAllUnixSockets: true` ; `/run/user/<uid>` est masqué.
- Environnement de `harness barrier run` : `TMPDIR` sur un dossier existant et ouvert en écriture ; `MISE_IGNORED_CONFIG_PATHS` sur la configuration locale de mise.
- Hors d'un dépôt git, `harness barrier policy` et `harness barrier run` échouent, code 2.
- Gardes servis à OpenCode : `require-worktree`, `config-guard`, `never-merge`, `cluster-guard`, `shell-guard`, `git-bypass-guard`, `tooling-guard`. Pas `search-hint`, `tooling-status`, `guard-subagent-model`, `agent-guard`.
- Sortie de `harness guard` : `{"decision":"allow"}` ou `{"decision":"deny"|"ask","reason":"…"}` ; un refus l'emporte sur une demande ; un garde qui informe vaut `allow` ; une entrée illisible rend `deny`.
- Le plugin est un seul fichier, sans dépendance ni étape de construction, et ne contient aucune règle ; sans réponse lisible de `harness guard`, il refuse l'appel.
- Les réglages, hooks et lanceur de Claude Code ne changent pas ; `harness hook <nom>` garde son comportement.
- Versions épinglées : `srt` 0.0.84, OpenCode 2.6.6, dans `.config/mise.toml` (dépôt et CI) et dans la configuration du poste.
- Les tests d'acceptation se trouvent dans `harness/acceptance/` (Go) et `.config/tests/` (bats) ; écrits par `acceptance-writer`, jamais dans ce plan. Chaque tâche met `TESTS.md` à jour.
- Un test qui lance `srt` utilise un dossier personnel d'essai (`HOME` du test), jamais celui du poste.

## Review Focus

1. Lancement depuis un sous-dossier du dépôt de travail : la racine ouverte en écriture est celle du dépôt, pas le sous-dossier. → Task 2, test unitaire de `Compute`.
2. Dépôt de travail situé dans le dossier personnel (cas de ce dépôt, `~/.config/mise`) : le refus de lecture du dossier personnel ne masque pas le dépôt. → Task 2, test unitaire ; Task 4, la fixture place le dépôt sous le `HOME` d'essai.
3. Commande absente ou qui échoue sous `harness barrier run` : le code de sortie est celui de la commande, 127 si elle est introuvable. → Task 4, test unitaire.
4. Appel d'outil d'OpenCode sans champ `input.command` ou d'un outil inconnu : `allow`, sans erreur. → Task 7, test unitaire du décodeur.
5. `harness guard` lent : `tooling-guard` peut prendre des secondes sur un `git commit` (60 s de délai côté Claude Code) ; le plugin attend la réponse sans refuser à tort. → Task 8, relecture du délai du plugin.

---

### Task 1: outils et bubblewrap dans la CI

**Slug** `barriere-outillage`, branche `chore/barriere-outillage`, sur `main`. **Sans critère** (`chore(tooling)`, « Work without a test »). **Frontière** : CI.

**Files:**
- Modify: `.config/mise.toml` (`"npm:@anthropic-ai/sandbox-runtime" = "0.0.84"`, `"aqua:anomalyco/opencode" = "2.6.6"`, `"conda:socat"`, `ripgrep`, versions épinglées ; `node` y est déjà).
- Modify: `.github/workflows/ci.yml` (paquet `bubblewrap` et, si l'exécuteur le demande, levée de la restriction des espaces de noms utilisateur, avant `mise run check full`).
- Modify: `renovate.json` si un gestionnaire manque pour ces entrées.

- [ ] **Step 1 :** déclarer les quatre outils ; `mise install` ; `mise exec -- srt --version` et `mise exec -- opencode --version` répondent.
- [ ] **Step 2 :** prouver bubblewrap dans la CI : une étape du job `tooling` lance `srt --settings <réglages minimaux> true` et sort en succès. Si l'exécuteur refuse les espaces de noms utilisateur, régler l'exécuteur dans le workflow et citer la ligne du journal dans la merge request.
- [ ] **Step 3 :** `CHECK_BASE=origin/main ~/.local/bin/harness check run -- full` et `prek run --all-files`, puis commit `chore(tooling): outils de la barrière et bubblewrap dans la CI`.

### Task 2: politique calculée

**Slug** `barriere-politique`, préfixe `OCB`, branche `feat/barriere-politique`, sur `chore/barriere-outillage`. **Criteria:** OCB-001. **Frontière** : binaire `harness`.

**Files:**
- Create: `barrier/policy.toml` (politique livrée, valeurs des Global Constraints).
- Create: `harness/internal/domain/barrier.go` ; Test: `harness/internal/domain/barrier_test.go`.
- Create: `harness/internal/adapters/policyfile/policyfile.go` ; Test: `…/policyfile_test.go`.
- Create: `harness/internal/adapters/srt/settings.go` ; Test: `…/settings_test.go`.
- Create: `harness/internal/app/barrier/policy.go` ; Test: `…/policy_test.go`.
- Create: `harness/cmd/harness/barrier.go` ; Modify: `harness/cmd/harness/main.go` (`args[0] == "barrier"`, `usage`).
- Test: `harness/acceptance/barrier_policy_test.go`.

**Interfaces:**
- Produces:
  - `domain.Policy{Hosts []string; Read []string; Write []string; Docker bool}` ;
  - `domain.Facts{Home string; UID int; WorkRoot string; GitCommonDir string; TmpDir string}` ;
  - `domain.Settings{AllowedDomains, DenyRead, AllowRead, AllowWrite []string; AllowAllUnixSockets bool}` ;
  - `func Compute(p Policy, f Facts) Settings` (les chemins `~/…` de la politique sont développés sur `f.Home`) ;
  - `policyfile.Read(path string) (domain.Policy, error)` ; format TOML : `[network] hosts`, `[filesystem] read`, `[filesystem] write`, `[sockets] docker` ;
  - `srt.Encode(w io.Writer, s domain.Settings) error` (JSON de `srt` : `network.allowedDomains`, `network.deniedDomains` vide, `network.allowAllUnixSockets`, `filesystem.denyRead`, `filesystem.allowRead`, `filesystem.allowWrite`, `filesystem.denyWrite` vide) ;
  - `harness barrier policy --agent opencode [--policy <chemin>]`.
- Consumes: `adapters/git` pour la racine du dépôt de travail et le dossier git commun.

- [ ] **Step 1 :** `acceptance-writer` écrit `harness/acceptance/barrier_policy_test.go` depuis OCB-001.
- [ ] **Step 2 :** `domain.Compute` et ses tests unitaires, dont les deux premiers points du Review Focus.
- [ ] **Step 3 :** `policyfile`, `srt.Encode`, le cas d'usage et la commande ; hors d'un dépôt git, code 2 et rien sur la sortie standard.
- [ ] **Step 4 :** `CHECK_BASE=chore/barriere-outillage ~/.local/bin/harness check run`, puis commit `feat(barriere-politique)`.

### Task 3: politique affaiblie refusée

**Slug** `barriere-lint`, préfixe `OCB`, branche `feat/barriere-lint`, sur `feat/barriere-politique`. **Criteria:** OCB-002. **Frontière** : binaire `harness`.

**Files:**
- Modify: `harness/internal/domain/barrier.go` (`func (p Policy) Weaknesses(home string) []string`) ; Test: `barrier_test.go`.
- Create: `harness/internal/app/lint/barrier.go` ; Test: `…/barrier_test.go`.
- Modify: `harness/cmd/harness/main.go` (`harness lint barrier [--policy <chemin>]`).
- Modify: la tâche mise `lint:harness` pour qu'elle lance `harness lint barrier --policy barrier/policy.toml`.
- Test: `harness/acceptance/lint_barrier_test.go`.

**Interfaces:**
- Consumes: `domain.Policy`, `policyfile.Read` (Task 2).
- Produces: `Weaknesses` rend une ligne par règle affaiblie : dossier personnel ouvert en lecture ou en écriture dans son ensemble, dossier de mise ouvert en écriture, liste d'hôtes vide, hôte `*`.

- [ ] **Step 1 :** `acceptance-writer` écrit le test depuis OCB-002.
- [ ] **Step 2 :** `Weaknesses`, le lint, la commande, le branchement dans `lint:harness`.
- [ ] **Step 3 :** check, commit `feat(barriere-lint)`.

### Task 4: lancer une commande sous la barrière

**Slug** `barriere-run`, préfixe `OCB`, branche `feat/barriere-run`, sur `feat/barriere-lint`. **Criteria:** OCB-003, OCB-007, OCB-014, OCB-015. **Frontière** : `harness barrier run`.

**Files:**
- Create: `harness/internal/app/barrier/run.go` ; Test: `…/run_test.go`.
- Create: `harness/internal/adapters/srt/exec.go` ; Test: `…/exec_test.go`.
- Modify: `harness/cmd/harness/barrier.go` (`harness barrier run --agent opencode [--policy <chemin>] -- <commande> [arguments…]`).
- Test: `harness/acceptance/barrier_run_test.go`.

**Interfaces:**
- Consumes: `Compute`, `srt.Encode` (Task 2).
- Produces: `harness barrier run` écrit les réglages dans un fichier temporaire, règle `TMPDIR` et `MISE_IGNORED_CONFIG_PATHS`, puis remplace le processus par `srt --settings <fichier> <commande>` ; le code de sortie est celui de la commande.

- [ ] **Step 1 :** `acceptance-writer` écrit le test depuis OCB-003 et OCB-007, avec un `HOME` d'essai qui contient le dépôt.
- [ ] **Step 2 :** le cas d'usage et l'adaptateur ; tests unitaires, dont le troisième point du Review Focus.
- [ ] **Step 3 :** check, commit `feat(barriere-run)`.

### Task 5: réseau et outils de mise sous la barrière

**Slug** `barriere-reseau`, préfixe `OCB`, branche `feat/barriere-reseau`, sur `feat/barriere-run`. **Criteria:** OCB-004, OCB-005. **Frontière** : `harness barrier run`.

**Files:**
- Modify: `harness/internal/app/barrier/run.go` et `barrier/policy.toml`, selon ce que les critères demandent de plus que la Task 4.
- Test: `harness/acceptance/barrier_network_test.go`.

**Interfaces:**
- Consumes: `harness barrier run` (Task 4).

- [ ] **Step 1 :** `acceptance-writer` écrit le test depuis OCB-004 et OCB-005 ; la fixture d'OCB-005 pose une configuration locale de mise qui règle un proxy injoignable.
- [ ] **Step 2 :** compléter l'environnement et la politique jusqu'au vert.
- [ ] **Step 3 :** check, commit `feat(barriere-reseau)`.

### Task 6: Docker joignable, agent SSH masqué

**Slug** `barriere-sockets`, préfixe `OCB`, branche `feat/barriere-sockets`, sur `feat/barriere-reseau`. **Criteria:** OCB-006. **Frontière** : `harness barrier run`.

**Files:**
- Modify: `harness/internal/domain/barrier.go` (masquage de `/run/user/<uid>` dans `Compute`) ; Test: `barrier_test.go`.
- Test: `harness/acceptance/barrier_sockets_test.go`.

- [ ] **Step 1 :** `acceptance-writer` écrit le test depuis OCB-006 ; il lance son propre agent SSH.
- [ ] **Step 2 :** le masquage. S'il empêche Docker ou la commande de tourner : `CRITERION-ISSUE OCB-006`, la décision revient à Arnaud (spec, Risques).
- [ ] **Step 3 :** check, commit `feat(barriere-sockets)`.

### Task 7: les gardes jugent un appel d'OpenCode

**Slug** `garde-opencode`, préfixe `OCB`, branche `feat/garde-opencode`, sur `feat/barriere-sockets`. **Criteria:** OCB-008, OCB-017. **Frontière** : binaire `harness`.

**Files:**
- Create: `harness/internal/adapters/opencode/call.go` ; Test: `…/call_test.go`.
- Create: `harness/internal/app/guard.go` ; Test: `harness/internal/app/guard_test.go`.
- Create: `harness/cmd/harness/guard.go` ; Modify: `harness/cmd/harness/main.go` (`args[0] == "guard"`, `usage`).
- Test: `harness/acceptance/guard_opencode_test.go`.

**Interfaces:**
- Produces:
  - `opencode.Read(r io.Reader) (domain.Request, error)` : entrée `{"tool": "...", "input": {...}, "cwd": "..."}` ; l'outil de shell devient `Tool: "Bash"` avec `Command`, les outils d'écriture de fichier deviennent `Tool: "Edit"` ou `"Write"` avec `Path` ; les noms d'outils d'OpenCode 2.6.6 sont relevés par `GET /api/tool` ou sa documentation et cités dans le commit ;
  - `opencode.Write(w io.Writer, d domain.Decision) error` ;
  - `app.Guards(policies ...Policy) Policy` : refus avant demande, `Hint` rendu `Allow` ;
  - `harness guard --agent opencode`.
- Consumes: la fonction `policy(name, arg, getenv)` de `harness/cmd/harness/main.go:48-78` pour construire les sept gardes.

- [ ] **Step 1 :** `acceptance-writer` écrit le test depuis OCB-008 ; il distingue « à confirmer » de « autorisé » (l'aide `decision` de `helpers_test.go:643` ne le fait pas).
- [ ] **Step 2 :** l'adaptateur, `Guards`, la commande ; tests unitaires, dont le quatrième point du Review Focus.
- [ ] **Step 3 :** check, commit `feat(garde-opencode)`.

### Task 8: le plugin OpenCode

**Slug** `plugin-opencode`, préfixe `OCB`, branche `feat/plugin-opencode`, sur `feat/garde-opencode`. **Criteria:** OCB-009, OCB-010, OCB-018, OCB-019, OCB-020. **Frontière** : OpenCode et son plugin.

**Files:**
- Create: `opencode/plugins/harness.ts`.
- Create: `harness/acceptance/fakeprovider_test.go` (aide commune : serveur local qui rejoue des réponses écrites d'avance et garde les requêtes reçues) ; le faux fournisseur parle un protocole qu'OpenCode accepte par `settings.baseURL`.
- Test: `harness/acceptance/opencode_plugin_test.go`.

**Interfaces:**
- Consumes: `harness guard --agent opencode` (Task 7).
- Produces: le plugin envoie `{"tool", "input", "cwd"}` à `harness guard` pour chaque appel d'outil ; `deny` empêche l'exécution et donne la raison au modèle ; `ask` passe par la permission d'OpenCode ; code non nul, binaire introuvable ou sortie illisible : refus.

- [ ] **Step 1 :** `acceptance-writer` écrit l'aide et le test depuis OCB-009 et OCB-010 ; OpenCode est lancé avec `--standalone`, ses dossiers d'état dans le dossier du test.
- [ ] **Step 2 :** le plugin ; le délai d'attente couvre `tooling-guard` (cinquième point du Review Focus).
- [ ] **Step 3 :** check, commit `feat(plugin-opencode)`.

### Task 9: OpenCode répond sous la barrière

**Slug** `opencode-barriere`, préfixe `OCB`, branche `feat/opencode-barriere`, sur `feat/plugin-opencode`. **Criteria:** OCB-011, OCB-021. **Frontière** : `harness barrier run`.

**Files:**
- Modify: `barrier/policy.toml` et `harness/internal/domain/barrier.go`, selon ce qu'OpenCode demande de plus (dossiers d'état, caches).
- Test: `harness/acceptance/opencode_barrier_test.go`.

**Interfaces:**
- Consumes: `harness barrier run` (Task 4), le plugin et le faux fournisseur (Task 8).

- [ ] **Step 1 :** `acceptance-writer` écrit le test depuis OCB-011 ; le faux fournisseur est lancé dans la même barrière.
- [ ] **Step 2 :** ouvrir ce qui manque, sans affaiblir la politique (`harness lint barrier` reste vert).
- [ ] **Step 3 :** check, commit `feat(opencode-barriere)`.

### Task 10: le poste

**Slug** `opencode-poste`, préfixe `OCB`, branche `feat/opencode-poste`, sur `feat/opencode-barriere`. **Criteria:** OCB-012, OCB-013. **Frontière** : shell et configuration mise du poste.

**Files:**
- Create: `shell/opencode.bash` (fonction `opencode` : `harness barrier run --agent opencode -- opencode "$@"`, rien d'autre).
- Create: `opencode/opencode.jsonc` (fournisseurs du poste ; aucune clé en clair).
- Modify: `config.toml` (`[tools]` : `opencode`, `srt`, `socat`, `ripgrep`, `node` ; `[dotfiles]` : `shell/opencode.bash`, `~/.config/opencode/opencode.jsonc`, `~/.config/opencode/plugins/harness.ts`, `~/.config/harness/barrier.toml`).
- Modify: `README.md` (section OpenCode : lancement, ajout d'un fournisseur, limites écrites dans l'ADR 0018).
- Test: `.config/tests/opencode.bats`.

**Interfaces:**
- Consumes: tout ce qui précède.

- [ ] **Step 1 :** `acceptance-writer` écrit `.config/tests/opencode.bats` depuis OCB-012 et OCB-013 et le branche dans la tâche `test:dotfiles`.
- [ ] **Step 2 :** la fonction, la configuration, les liens ; si la PR 232 n'est pas fusionnée, `socat` est déclaré ici.
- [ ] **Step 3 :** check, commit `feat(opencode-poste)`.
- [ ] **Step 4 :** validation manuelle de la spec (abonnement Claude, second fournisseur, demande de confirmation), relevée dans la merge request.

### Task 11: corrections de la revue finale

**Slug** `barriere-git-et-caches`, préfixe `OCB`, branche `fix/barriere-git-et-caches`, sur `feat/opencode-poste`. **Criteria:** OCB-022, OCB-023, OCB-024. **Frontière** : `harness barrier run`, `harness barrier policy`, `harness lint barrier`.

**Files:**
- Modify: `harness/internal/domain/barrier.go` (`Settings.DenyWrite` : `<dossier git commun>/hooks` et `<dossier git commun>/config` ; `Policy.Env` ; `Weaknesses` refuse le dossier personnel et ses parents), `harness/internal/adapters/srt/settings.go` (émet `denyWrite`), `harness/internal/adapters/policyfile` (section `[env]`), `harness/internal/app/barrier/run.go` (variables de la politique, `~` développé, ajoutées à l'environnement de la commande).
- Modify: `barrier/policy.toml` (retire `~/.cache/go-build` et `~/go/pkg/mod` ; `[env]` : `GOCACHE = "~/.cache/opencode/go-build"`, `GOMODCACHE = "~/.cache/opencode/go-mod"`).
- Modify: `README.md` (les limites renvoient à la section de la spec), `harness/cmd/harness/main.go` (commentaire d'en-tête : `guard`, `barrier run`).
- Test: `harness/acceptance/barrier_git_common_test.go`, `barrier_env_test.go`, `lint_barrier_parents_test.go`.
