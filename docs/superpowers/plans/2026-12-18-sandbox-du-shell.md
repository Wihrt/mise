# Sandbox du shell de l'agent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Le shell de l'agent tourne sous la sandbox de Claude Code, sans les identifiants du poste, avec un jeton à lui pour GitHub et GitLab.

**Architecture:** Trois changements indépendants, puis la mise en service. Les jetons de l'agent arrivent par une fonction bash `claude` posée par les dotfiles de `config.toml`. Les réglages de sandbox vivent dans `claude/settings.json`, et `harness lint claude` (domaine pur, lecture par `fs.FS`) les contrôle.

**Tech Stack:** Go (binaire `harness`), bash, bats, mise (`[dotfiles]`, tâches), fnox.

**Spec:** `docs/superpowers/specs/2026-12-18-sandbox-du-shell-design.md` ; ADR `docs/adr/0016-la-barriere-est-ce-que-le-shell-de-l-agent-peut-atteindre.md`.

## Global Constraints

- Exécution par `stacked-tdd-mr` : une tâche, une branche, une merge request, empilées sur `main` dans l'ordre des tâches.
- Aucun test d'acceptation dans ce plan : l'`acceptance-writer` les écrit depuis les critères de la spec.
- Aucun secret dans un fichier suivi. Les noms sont fixés par la spec : secrets `AGENT_GITHUB_TOKEN`, `AGENT_GITLAB_TOKEN` ; variables `GH_TOKEN`, `GITLAB_ACCESS_TOKEN`.
- Variables retirées du shell : `GITHUB_TOKEN`, `GITLAB_TOKEN`, `OAUTH_TOKEN`, `VAULT_TOKEN`. Chemins retirés : `~/.config/gh`, `~/.config/glab-cli`, `~/.kube`.
- `claude/settings.harness.json` ne reçoit pas de bloc `sandbox`. Le test SEP-003 ne compare que les hooks et `permissions.deny` : il reste vrai.
- La Task 3 active la sandbox pour toutes les sessions du poste : sa merge request n'est fusionnée par Arnaud qu'une fois le compte robot et les secrets en place.
- Les gardes `shell-guard`, `never-merge`, `cluster-guard`, `git-bypass-guard` ne sont pas modifiés.

## Review Focus

1. `sandbox.credentials.envVars` absent ou d'un autre type qu'une liste : le contrôle rend un problème, pas une panique. → Task 3, `TestSandboxProblems`, cas « credentials absent ».
2. Un chemin écrit autrement (`~/.kube/`, `$HOME/.kube`) : seul le texte exact de la spec est reconnu, l'autre forme est un manque nommé. → Task 3, `TestSandboxProblems`, cas « autre écriture ».
3. `fnox` absent du `PATH` : la fonction `claude` lance quand même `claude`, avec les deux avertissements. → Task 1, test bats ajouté au fichier de la fonction.
4. Des arguments avec espaces passés à `claude` (`claude -p "a b"`) arrivent intacts. → Task 1, test bats.
5. Un dépôt qui suit déjà `.vscode/settings.json` : le fichier suivi reste visible de git malgré l'ignore global. → Task 2, test bats.

---

### Task 1: les jetons de l'agent arrivent à `claude`

**Slug** `jetons-agent`, préfixe `SBX`, branche `feat/jetons-agent`, sur `origin/main`. **Criteria:** SBX-006. **Frontière** : dotfiles de `config.toml`, tâche `test:dotfiles`.

**Files:**
- Create: `shell/claude-agent.bash` : la fonction.
- Modify: `config.toml` (`[dotfiles]`) : `"~/.bashrc/claude-agent" = { block = 'source "<dépôt>/shell/claude-agent.bash"' }`, sur le modèle de `"~/.bashrc/fnox"` ; le chemin du dépôt s'écrit comme les autres entrées de ce fichier l'écrivent.
- Modify: `tasks/bootstrap` : deux appels après `ensure_secret GITHUB_TOKEN`.
- Modify: `README.md` : la ligne du tableau des étapes du bootstrap qui décrit les secrets.
- Test: `.config/tests/claude-agent.bats` (tests unitaires de la fonction ; le fichier d'acceptation est celui de l'`acceptance-writer`).

**Interfaces:**
- Produces : fonction bash `claude()`. Pour chaque couple (`AGENT_GITHUB_TOKEN`, `GH_TOKEN`), (`AGENT_GITLAB_TOKEN`, `GITLAB_ACCESS_TOKEN`) : `fnox get <secret> 2>/dev/null` non vide → la variable est posée pour le seul processus lancé ; sinon `echo "claude: <secret> absent" >&2`. Puis `command claude "$@"`. Rien n'est exporté dans le shell appelant.
- `ensure_secret` demande aujourd'hui en boucle jusqu'à une valeur non vide (`tasks/bootstrap:38-41`). Les deux nouveaux secrets sont facultatifs : ajouter `ensure_optional_secret <nom> <description>`, qui pose la question une fois et ne stocke rien sur une réponse vide.

- [ ] **Step 1 : tests bats de la fonction**, avec des doublures de `fnox` et `claude` sur le `PATH` : les trois cas de SBX-006 vus de l'intérieur, plus Review Focus 3 et 4. FAIL.
- [ ] **Step 2 :** écrire `shell/claude-agent.bash`, l'entrée `[dotfiles]`, `ensure_optional_secret` et ses deux appels (« Jeton GitHub de l'agent (compte robot) », « Jeton GitLab de l'agent »). PASS.
- [ ] **Step 3 :** `mise run test:dotfiles` et `mise run lint` verts.
- [ ] **Step 4 : commit** `feat(jetons-agent): claude reçoit les jetons de l'agent`.

### Task 2: les leurres sans risque sont ignorés

**Slug** `leurres-ignores`, préfixe `SBX`, branche `feat/leurres-ignores`, sur la branche de Task 1. **Criteria:** SBX-005. **Frontière** : dotfiles de `config.toml`, tâche `test:dotfiles`.

**Files:**
- Modify: `config.toml` (`[dotfiles]`) : neuf entrées `"~/.config/git/ignore/sandbox-<nom>" = { line = "<motif>" }`, sur le modèle de `conf.d/harness.toml:18`. Motifs : `.bash_profile`, `.bashrc`, `.profile`, `.zprofile`, `.zshrc`, `.gitconfig`, `.ripgreprc`, `.idea`, `.vscode`.
- `.claude/`, `.mcp.json` et `.gitmodules` n'y entrent pas.

- [ ] **Step 1 :** test bats de Review Focus 5 (fichier suivi sous `.vscode` toujours listé par `git ls-files`).
- [ ] **Step 2 :** ajouter les neuf entrées. `mise run test:dotfiles` vert.
- [ ] **Step 3 : commit** `feat(leurres-ignores): git ignore les leurres de la sandbox`.

### Task 3: réglages de sandbox, contrôlés

**Slug** `sandbox-reglages`, préfixe `SBX`, branche `feat/sandbox-reglages`, sur la branche de Task 2. **Criteria:** SBX-001, SBX-002, SBX-003, SBX-004. **Frontière** : `harness lint claude`.

**Files:**
- Create: `harness/internal/domain/sandbox.go` ; Test: `harness/internal/domain/sandbox_test.go`.
- Modify: `harness/internal/app/lint/claude.go` : `Claude` ajoute les problèmes de sandbox ; Test: `harness/internal/app/lint/claude_test.go`.
- Modify: `claude/settings.json` : le bloc `sandbox` de la spec (« Réglages du poste »).
- Modify: `harness/acceptance/helpers_test.go` seulement si un dépôt de test partagé doit recevoir le bloc pour que les tests `lint claude` existants restent verts (c'est l'`acceptance-writer` qui le fait).

**Interfaces:**
- Produces : `func SandboxProblems(settings []byte) []string` dans `domain` : les textes des problèmes, triés, vides quand tout est conforme. Textes : `sandbox: missing` ; `sandbox.enabled: want true` ; `sandbox.failIfUnavailable: want true` ; `sandbox.allowUnsandboxedCommands: want false` ; `sandbox.credentials.envVars: <NOM> not denied` ; `sandbox.credentials.files: <chemin> not denied` ; `sandbox.credentials.envVars: <NOM> must stay` pour `GH_TOKEN` et `GITLAB_ACCESS_TOKEN`. Une entrée en mode autre que `deny` compte comme manquante. Un JSON illisible rend `sandbox: <erreur>`.
- `lint.Claude` : lit `claude/settings.json` comme `hookCommands` (fichier absent : rien) et rend un `domain.Problem{File: "claude/settings.json", Text: <texte>}` par texte.

- [ ] **Step 1 :** `TestSandboxProblems` (table) : conforme → vide ; chaque clé de SBX-002 ; chaque retrait de SBX-003 et le mode `mask` ; les deux variables de SBX-004 ; Review Focus 1 et 2. FAIL.
- [ ] **Step 2 :** implémenter `SandboxProblems`, le brancher dans `lint.Claude`. PASS.
- [ ] **Step 3 :** ajouter le bloc `sandbox` à `claude/settings.json`. `mise run lint:harness` vert.
- [ ] **Step 4 : commit** `feat(sandbox-reglages): la sandbox du shell est réglée et contrôlée`.

### Task 4: `setup` ne réécrit pas des hooks déjà installés

Ajoutée le 2026-12-18 après l'essai de mise en service. **Slug** `setup-sans-reecriture`, préfixe `SBX`, branche `feat/setup-sans-reecriture`, sur la branche de Task 3. **Criteria:** SBX-007. **Frontière** : tâche `setup`, tâche mise `test:dotfiles`.

**Files:**
- Modify: `mise-tasks/setup` et `claude/skills/repo-tooling/templates/mise-tasks/setup` : même garde dans les deux.
- Modify: `claude/skills/repo-tooling/SKILL.md` ligne 27 : `setup` n'installe les hooks que s'ils manquent.
- Test: `.config/tests/setup-unit.bats` : le gabarit se comporte comme la tâche du dépôt (mêmes trois cas).

**Interfaces:**
- Dossier de hooks : `$(git rev-parse --git-common-dir)/hooks`. Garde : sans argument, si les trois fichiers existent et contiennent `generated by prek`, ne pas appeler `prek install`. Le reste de la tâche (dans le gabarit : l'installation des dépendances) tourne toujours.

- [ ] **Step 1 :** tests bats du gabarit. FAIL. **Step 2 :** la garde dans les deux fichiers. PASS. **Step 3 :** `mise run check` vert.
- [ ] **Step 4 : commit** `feat(setup-sans-reecriture): setup ne réécrit pas des hooks déjà installés`.

### Task 5: les leurres ne rendent pas un dossier modifié

Ajoutée le 2026-12-18 (décision : option 1). **Slug** `leurres-non-comptes`, préfixe `SBX`, branche `feat/leurres-non-comptes`, sur la branche de Task 4. **Criteria:** SBX-008, SBX-009. **Frontière** : binaire `harness`, tâche mise `test:harness`.

**Files:**
- Create: `harness/internal/domain/dirty.go` (+ `dirty_test.go`).
- Modify: `harness/internal/app/check/check.go` (`state`), `harness/internal/adapters/git/workspace.go` (`Dirty`), le câblage de `local` dans `harness/cmd/harness`, `mise-tasks/check` (`refuse_unseen` appelle `harness local dirty`).

**Interfaces:**
- Produces: `func DirtyPaths(porcelain string, isCharDevice func(path string) bool) []string` dans `domain` : les chemins des lignes de `git status --porcelain -uall` qui comptent ; une ligne `??` dont le chemin est un périphérique caractère ne compte pas. Pure ; le type du fichier vient d'un port (adaptateur `fsys`, `os.Lstat`, `ModeDevice|ModeCharDevice`).
- `harness local dirty --repo <dir>` : une ligne par chemin, code 1 ; rien, code 0 ; code 2 hors dépôt git.
- Les trois appelants passent `-uall` à `git status --porcelain` et utilisent `DirtyPaths`.

- [ ] **Step 1 :** tests unitaires de `DirtyPaths` (ligne `??` périphérique ; `??` fichier ordinaire ; ` M` ; renommage `R  a -> b` ; chemin entre guillemets) et des trois appelants avec un port factice. FAIL. **Step 2 :** implémentation. PASS. **Step 3 :** `mise run check` vert.
- [ ] **Step 4 : commit** `feat(leurres-non-comptes): les leurres ne rendent pas un dossier modifié`.

### Task 6: l'agent a son dossier mise, les outils de l'utilisateur restent en lecture seule

Ajoutée le 2026-12-18 (décision : option 3). **Slug** `mise-agent`, préfixe `SBX`, branche `feat/mise-agent`, sur la branche de Task 5. **Criteria:** SBX-010, SBX-011. **Frontière** : bloc shell (`test:dotfiles`), binaire `harness` (`test:harness`).

**Files:**
- Modify: `shell/claude-agent.bash` (trois exports dans le sous-shell, avant `exec claude`), `.config/tests/claude-agent.bats` (unitaires).
- Modify: `harness/internal/domain/sandbox.go` (+ test) : `SandboxProblems` rend `sandbox.filesystem.allowWrite: <chemin> must not be writable` pour `~/.local/share/mise` et `~/.local/state/mise` (comparaison après normalisation de `~` et `$HOME`, comme pour `credentials.files`).
- Modify: `claude/settings.json` : `allowWrite` devient `~/.cache/prek`, `~/.cache/go-build`, `~/go/pkg/mod`, `~/.cache/uv`, `~/.local/share/mise-agent`, `~/.cache/mise-agent`.
- Modify: `README.md` (ligne sur le dossier mise de l'agent, à côté des jetons).

- [ ] **Step 1 :** tests unitaires. FAIL. **Step 2 :** implémentation. PASS. **Step 3 :** `mise run check` vert.
- [ ] **Step 4 : commit** `feat(mise-agent): l'agent a son dossier mise, les outils de l'utilisateur restent en lecture seule`.

### Task 7: mise en service et textes

Sans critère (« Work without a test », non comportemental pour le binaire). Branche `docs/sandbox-mise-en-service`, sur la branche de Task 6.

- [ ] **Step 1 : essai**, dans une session lancée avec `--settings` portant le bloc de la Task 3 : `mise run check` complet, un `git push` et un `gh pr create` avec le jeton de l'agent s'il existe, `docker ps` et une tâche mise qui appelle Docker. Relever chaque hôte refusé et chaque écriture refusée.
- [ ] **Step 2 :** compléter `sandbox.network.allowedDomains` et `sandbox.filesystem.allowWrite` de `claude/settings.json` d'après l'essai, et le réglage qui rend Docker joignable (spec, « Docker »). Le relevé va dans le corps de la merge request.
- [ ] **Step 3 :** `claude/CLAUDE.md` (section « Merge requests ») et `claude/skills/stacked-tdd-mr/SKILL.md` (« Merging a stack », et la règle du statut vide) : les phrases de la spec, section « Skills et CLAUDE.md ».
- [ ] **Step 4 :** ADR 0016 passe à « Accepté ». `harness check run` vert.
- [ ] **Step 5 : commit** `docs(sandbox): mise en service de la sandbox du shell`.

### Task 8: corrections de la relecture finale

Ajoutée le 2026-12-19. **Slug** `relecture-finale`, préfixe `SBX`, branche `fix/relecture-finale-sandbox`, sur la branche de Task 7. **Criteria:** SBX-012, SBX-013, SBX-014. **Frontière** : binaire `harness`, tâche mise `test:harness`.

**Files:**
- Modify: `harness/internal/app/local/dirty.go` et `harness/internal/app/check/check.go` (`state`) : le code de sortie de `git status` est lu ; un échec rend le code 2 / une erreur.
- Modify: `harness/internal/domain/sandbox.go` (+ test) : chemins interdits par recouvrement, liste des dossiers d'identifiants étendue.
- Modify: `claude/settings.json` : les six entrées ajoutées à `credentials.files`.
- Modify: `harness/internal/app/check` : `IsCharDevice` dans sa propre interface (une à trois méthodes par port).
- Modify: `claude/skills/forge-gh/SKILL.md`, `claude/skills/forge-glab/SKILL.md`, `README.md` : `harness merge-stack` est lancé par l'utilisateur.

- [ ] **Step 1 :** tests unitaires. FAIL. **Step 2 :** implémentation. PASS. **Step 3 :** `mise run check` vert.
- [ ] **Step 4 : commit** `feat(relecture-finale): corrections de la relecture finale de la sandbox`.

### Task 9: variables du shell de l'agent

Ajoutée le 2026-12-19 (décisions A1, B2). **Slug** `agent-env`, préfixe `SBX`, branche `feat/agent-env`, sur la branche de Task 8. **Criteria:** SBX-010 (modifié), SBX-015, SBX-016, SBX-017. **Frontières** : binaire `harness` (`hook agent-env`, `lint claude`), bloc shell (`.config/tests`).

**Files:**
- Create: sous-commande `harness hook agent-env` (+ tests unitaires), sur le modèle de `harness hook tooling-status`.
- Modify: `shell/claude-agent.bash` et `.config/tests/claude-agent.bats` : plus aucune variable mise exportée.
- Modify: `harness/internal/domain/sandbox.go` (+ test) : caches de l'utilisateur refusés dans `allowWrite`, `RTK_ANTHROPIC_API_KEY` exigée ; contrôle du hook `agent-env` dans `hooks.SessionStart`.
- Modify: `claude/settings.json` : hook `SessionStart`, `allowWrite`, `credentials.envVars`, `network.allowedDomains`.
- Modify: `README.md` : la ligne sur le dossier mise de l'agent.

- [ ] **Step 1 :** tests unitaires. FAIL. **Step 2 :** implémentation. PASS. **Step 3 :** `mise run check` vert.
- [ ] **Step 4 : commit** `feat(agent-env): variables du shell de l'agent données par un hook de session`.
