# Le harnais est le socle, le poste s'ajoute par-dessus — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** séparer dans ce dépôt la configuration du harnais (`conf.d/harness.toml`) de celle du poste (`config.toml`), et construire une image agent Alpine qui ne porte que le harnais.

**Architecture:** mise charge `conf.d/*.toml` à côté de `config.toml` dans son dossier de configuration global, et `config.toml` l'emporte sur une même clé. Le harnais se pose donc seul ; le poste le complète et remplace son `settings.json`. L'image ne copie que `conf.d/` et `claude/`, plus le binaire `harness` compilé dans une étape de construction.

**Tech Stack:** mise 2026.12.6 (`[dotfiles]`, `conf.d/`), Go (binaire `harness`), bats (tests de déploiement), Docker (Alpine 3.23), GitHub Actions.

**Spec:** `claude/docs/specs/2026-12-11-harnais-socle-poste-par-dessus-design.md` · ADR `docs/adr/0013-le-harnais-est-le-socle-le-poste-s-ajoute-par-dessus.md`

## Global Constraints

- Une seule PR (`Wihrt/mise#201`), une seule branche : `claude/gracious-darwin-aztmwr`.
- Aucun code de test d'acceptation dans ce plan : chaque tâche nomme ses critères, les tests en découlent.
- Outils du harnais, exactement : `adr-tools`, `claude`, `github-cli`, `glab`, `jq`, en `latest`.
- Depuis `conf.d/`, la `source` d'un dotfile s'écrit `../claude/...`.
- Les hooks du harnais et `permissions.deny` sont identiques dans `claude/settings.json` et `claude/settings.harness.json`.
- L'image : Alpine épinglée par condensat, utilisateur non root (UID 10001 par défaut), point d'entrée `claude`, ni Semble, ni rtk, ni fnox, ni outil de projet.
- Les fichiers de qualité (`_typos.toml`, `#MISE sources`) ne changent que pour suivre un renommage.

## Review Focus

- Un poste déjà amorcé qui fait `git pull` puis `mise bootstrap` : ses liens `~/.claude/*` doivent rester valides (les cibles ne changent pas, seul le fichier qui les déclare change).
- `config.toml` qui redéclare par erreur un lien du harnais avec une autre source : le poste divergerait en silence. Seul `~/.claude/settings.json` est redéclaré, et SEP-002 le vérifie.
- Un skill ajouté sans entrée dans `conf.d/harness.toml` : refusé par SEP-004.
- `semble` présent comme shim mise mais non installé : `search-hint` juge sur la présence du programme sur le `PATH`, pas sur son bon fonctionnement. Accepté, non testé.
- Un `mise.toml` de projet avec un outil `github:` dans le conteneur sans `GITHUB_TOKEN` : limite de débit. Documenté dans le README, non testé.

---

### Task 1: Séparer la configuration, et faire lire le bon fichier au lint

**Critères :** SEP-001, SEP-002, SEP-003, SEP-004 · **Frontières :** `mise` sur un `HOME` jetable ; binaire `harness` sur une copie du dépôt.

**Files:**
- Create: `conf.d/harness.toml`
- Modify: `config.toml` (retirer les outils et les liens du harnais ; garder `~/.claude/RTK.md`, rtk, fnox, Semble ; redéclarer `~/.claude/settings.json` vers `claude/settings.json`)
- Rename: `claude/settings.agent.json` → `claude/settings.harness.json`
- Delete: `config.agent.toml`
- Modify: `harness/internal/app/lint/claude.go` (fonction `dotfiles`), ses tests unitaires, `harness/acceptance/lint_claude_test.go`
- Modify: `.config/tests/dotfiles.bats` (AGT-001 à AGT-004 remplacés par SEP-001 à SEP-003 ; HAR-001 et HAR-004 suivent le déplacement), `mise-tasks/test/dotfiles` (`#MISE sources`), `_typos.toml` (`conf.d/` à la place de `config.agent.toml`)

**Interfaces:**
- Produces: `conf.d/harness.toml` avec `[tools]` et `[dotfiles]` ; une entrée de skill s'y écrit `"~/.claude/skills/<nom>" = { source = "../claude/skills/<nom>", mode = "symlink" }`.
- Produces: `harness lint claude` cherche les entrées des skills dans `conf.d/harness.toml` et vérifie l'existence des sources de `conf.d/harness.toml` et de `config.toml`, chacune résolue depuis le dossier de son fichier. Les messages gardent leur texte (`skill without a [dotfiles] entry: <nom>`, `[dotfiles] source does not exist: <source>`), le champ `File` nomme le fichier fautif.

- [ ] **Step 1:** écrire les tests SEP-004 (acceptation Go) et adapter les tests unitaires de `dotfiles` ; les voir échouer.
- [ ] **Step 2:** modifier `dotfiles(repo fs.FS)` ; voir `go test ./...` passer dans `harness/`.
- [ ] **Step 3:** écrire les tests bats SEP-001, SEP-002, SEP-003 ; les voir échouer. Pour SEP-001, le dossier de configuration jetable ne contient que des copies de `conf.d/` et `claude/`.
- [ ] **Step 4:** créer `conf.d/harness.toml`, alléger `config.toml`, renommer le `settings`, supprimer `config.agent.toml`.
- [ ] **Step 5:** voir passer la suite bats entière et `harness lint claude --root .`.
- [ ] **Step 6:** commit `feat(harness)!: le harnais se pose seul par conf.d/harness.toml`.

### Task 2: La note de recherche se tait sans Semble

**Critères :** SEP-005 · **Frontière :** binaire `harness hook search-hint`, entrée JSON du hook.

**Files:**
- Modify: `harness/internal/app/searchhint.go`, `harness/internal/app/searchhint_test.go`, `harness/cmd/harness/main.go:64-65`
- Create: `harness/acceptance/search_hint_semble_test.go`
- Possibly create: un adaptateur qui cherche un programme sur le `PATH`, si aucun adaptateur existant ne le fait.

**Interfaces:**
- Produces: `app.NewSearchHint(parser CommandParser, programs ProgramFinder) *SearchHint`, avec `type ProgramFinder interface { Has(name string) bool }` dans `internal/app`. Sans `semble`, `Evaluate` rend `domain.Allowed()` là où il rendait `domain.Hinted(searchNote)`.

- [ ] **Step 1:** écrire le test d'acceptation (deux `PATH` : avec et sans un exécutable `semble`) et le test unitaire ; les voir échouer.
- [ ] **Step 2:** implémenter le port, l'adaptateur et le câblage ; voir `go test ./...` passer.
- [ ] **Step 3:** commit `feat(harness): search-hint se tait quand semble n'est pas installé`.

### Task 3: L'image Alpine du harnais

**Critères :** SEP-006, SEP-007 · **Frontière :** image construite, en CI.

**Files:**
- Rewrite: `docker/agent/Dockerfile`, `docker/agent/Dockerfile.dockerignore`, `.github/workflows/agent-image.yml`
- Modify: `README.md` (section « Profil agent et image » → « Harnais seul et image »), `claude/docs/specs/2026-12-10-regles-hors-de-claude-design.md` (paragraphe « Sandbox »)

**Interfaces:**
- Consumes: `conf.d/harness.toml` et `claude/settings.harness.json` de la tâche 1.
- Produces: une image dont `~/.config/mise` ne contient que `conf.d/` et `claude/`, `~/.local/bin/harness` le binaire du commit, et dont le workflow vérifie SEP-006 puis SEP-007 (dossier monté sur `/workspace` avec un `mise.toml` qui déclare `yq`).

- [ ] **Step 1:** réécrire le workflow avec les vérifications de SEP-006 et SEP-007.
- [ ] **Step 2:** réécrire le `Dockerfile` en deux étapes (construction de `harness` avec le Go de `.config/mise.toml` ; image finale).
- [ ] **Step 3:** hadolint, actionlint, zizmor sur les fichiers ; mettre à jour le README et le paragraphe « Sandbox ».
- [ ] **Step 4:** commit `feat(agent)!: image Alpine qui ne porte que le harnais`, pousser, lire le job `build` de la CI jusqu'au vert.
