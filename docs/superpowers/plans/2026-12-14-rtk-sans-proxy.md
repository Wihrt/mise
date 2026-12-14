# RTK sans proxy par défaut — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** une session `claude` du poste peut utiliser Remote Control. RTK y garde ses hooks, avec `rtk:posthook` en plus. Le proxy reste disponible à la demande par `rtk claude`.

**Architecture:** `claude/settings.json` ne redirige plus l'API (`ANTHROPIC_BASE_URL` retiré) et déclare le hook `PostToolUse` de rtk. Le pipeline rtk ajoute `rtk:posthook` et garde ses règles du proxy pour `rtk claude`. La clé de délégation à Haiku prend le nom `RTK_ANTHROPIC_API_KEY`, que `claude` ignore, et le bootstrap migre l'ancienne.

**Tech Stack:** mise 2026.12.6 (`[dotfiles]`), rtk 1.3.0 (`rtk hook claude`, `rtk recall`), fnox (secrets globaux), bats 1.14.0.

**Spec:** `docs/superpowers/specs/2026-12-14-rtk-sans-proxy-design.md`

## Global Constraints

- Une seule PR, une seule branche : `feat/rtk-sans-proxy`.
- Aucun code de test d'acceptation dans ce plan : chaque tâche nomme ses critères, l'acceptance-writer écrit les tests.
- Nom de la clé de délégation, exactement : `RTK_ANTHROPIC_API_KEY`. `ANTHROPIC_API_KEY` n'apparaît plus dans `rtk/` ni dans `tasks/bootstrap`, sauf pour lire l'ancien secret pendant la migration.
- L'image agent (`docker/agent/Dockerfile`, `.github/workflows/agent-image.yml`) ne change pas : elle n'a pas rtk et garde `-e ANTHROPIC_API_KEY`, qui est la clé de Claude lui-même.
- `config.toml` garde `rtk` et `rtk-proxy`. `rtk/pipeline.toml` garde `rtk:proxy`, `[override.normalize]` et `ccr`.
- Hook `PostToolUse` : commande `rtk hook claude`, matcher `Bash|Read|Grep|Glob|WebFetch|WebSearch`.
- `claude/settings.harness.json` ne change pas. SEP-003 (mêmes gardes `harness hook …` dans les deux fichiers) doit rester vert.
- `rtk` épinglé `1.3.0` dans `.config/mise.toml`, avec le même backend (`github:rtk-ai/rtk`) et les mêmes `asset_pattern` que `config.toml`.

## Review Focus

- **Poste déjà amorcé, qui a `ANTHROPIC_API_KEY` dans fnox, relance `mise bootstrap`.** Attendu : la valeur passe sous le nouveau nom et l'ancien disparaît, sans question. Couvert par RCT-002 (tâche 3).
- **Bootstrap relancé après la migration.** Attendu : rien ne change et rien n'est demandé. Ajouter le cas « les deux noms absents de fnox, sans terminal : le message `pas de terminal` actuel, rien d'écrit » au test unitaire de la tâche 3.
- **`rtk init --global --auto-patch`, relancé par le bootstrap, réécrit `settings.json`.** C'est un lien vers le dépôt. Attendu : il ne remet ni `ANTHROPIC_BASE_URL` ni le hook `SessionStart` (`src/hooks/init/mod.rs:1127-1133`). À vérifier à la main en tâche 1 : lancer `rtk init --global --auto-patch` dans le `HOME` jetable, puis `git diff --exit-code claude/settings.json`. Le résultat va dans le message de commit.
- **Lecture d'une image par `Read` après l'ajout du posthook.** Attendu : pas de refus. Couvert par RCT-004 (tâche 2).
- **Une commande déjà réécrite en `rtk …`.** Attendu : le posthook la laisse telle quelle (`is_rtk_command = false`, `posthook.toml`). Non testé : c'est le comportement de rtk lui-même. Accepté.

---

### Task 1: Le poste ne redirige plus l'API et déclare le hook PostToolUse

**Critères :** RCT-001 · **Frontière :** `mise dot apply` sur un `HOME` jetable.

**Files:**
- Modify: `claude/settings.json`
  - retirer `env.ANTHROPIC_BASE_URL` ;
  - retirer l'entrée `SessionStart` `rtk hook claude` ;
  - ajouter l'entrée `PostToolUse` décrite dans les contraintes globales.
- Modify: `.config/tests/dotfiles.bats` : SEP-002 perd sa ligne `jq -e '.env | has("ANTHROPIC_BASE_URL")'`. RCT-001 est ajouté par l'acceptance-writer.
- Modify: `README.md`
  - section `## rtk` : `claude` (Remote Control, hooks rtk) ou `rtk claude` (proxy, -56 % mesuré, sans Remote Control) ;
  - ligne 123 : « qui ajoute le proxy rtk » devient « qui ajoute les hooks rtk » ;
  - ligne 166 : le hook rtk est déclaré sur `PreToolUse` et `PostToolUse`.

**Interfaces:**
- Produces: `~/.claude/settings.json` du poste, sans `env.ANTHROPIC_BASE_URL`, avec `rtk hook claude` sur `PreToolUse` (`Bash|Read`) et sur `PostToolUse` (`Bash|Read|Grep|Glob|WebFetch|WebSearch`).

- [ ] **Step 1:** commit d'acceptation RCT-001 par l'acceptance-writer. `mise run test:dotfiles` : RCT-001 échoue, et seulement lui.
- [ ] **Step 2:** modifier `claude/settings.json` et SEP-002.
- [ ] **Step 3:** `mise run test:dotfiles` : tout passe, SEP-003 compris.
- [ ] **Step 4:** vérifier `rtk init` (Review Focus, troisième ligne) et le README.
- [ ] **Step 5:** commit `feat(rtk): le poste ne redirige plus l'API, hook PostToolUse de rtk déclaré`.

### Task 2: Les hooks rtk du poste, lecture et sortie

**Critères :** RCT-004, RCT-005 · **Frontière :** `rtk hook claude` avec une entrée JSON de hook ; `rtk recall`. La configuration rtk du poste est posée dans un `HOME` jetable par `mise dot apply`, comme dans `dotfiles.bats`.

**Files:**
- Modify: `.config/mise.toml` : outil `rtk` épinglé (contraintes globales).
- Modify: `rtk/pipeline.toml` : `extends = ["rtk:proxy", "rtk:posthook", "rtk:delegate-reads"]` ; `[override.shunt-large-read]` s'écrit `when.file_lines_gt = 350` et `when.whole_file = true`, au lieu de `when = { … }`.
- Test: `.config/tests/rtk-hooks.bats` (nouveau, écrit par l'acceptance-writer). `test:dotfiles` lance tout `.config/tests/`, et ses `#MISE sources` couvrent déjà `rtk/**` et `.config/**`.

**Interfaces:**
- Consumes: le hook `PostToolUse` déclaré par la tâche 1 (le test appelle `rtk hook claude` directement, il n'en dépend pas).

- [ ] **Step 1:** épingler `rtk`, puis `mise install` : `rtk --version` affiche `rtk 1.3.0`.
- [ ] **Step 2:** commit d'acceptation RCT-004 et RCT-005 ; les voir échouer (RCT-004 : `.png` refusé ; RCT-005 : sortie rendue telle quelle).
- [ ] **Step 3:** ajouter `rtk:posthook` à `extends`, corriger `[override.shunt-large-read]`.
- [ ] **Step 4:** `mise run test:dotfiles` : tout passe.
- [ ] **Step 5:** commit `feat(rtk): rtk:posthook condense les sorties, les images ne sont plus renvoyées vers bulk-read`.

### Task 3: La clé de délégation change de nom

**Critères :** RCT-002, RCT-003 · **Frontière :** tâche `tasks/bootstrap` avec un fnox global dans un `HOME` jetable ; fichiers du dépôt (`tasks/bootstrap`, `rtk/`).

**Files:**
- Modify: `tasks/bootstrap`
  - `ensure_secret RTK_ANTHROPIC_API_KEY "Clé API Anthropic (délégation rtk)"` ;
  - juste avant, une étape de migration en bash : si `fnox get RTK_ANTHROPIC_API_KEY` est vide et que `fnox get ANTHROPIC_API_KEY` ne l'est pas, elle copie la valeur sous le nouveau nom par `fnox set --global … --provider age`, puis retire l'ancien par `fnox remove --global ANTHROPIC_API_KEY`. Vérifier le nom exact de la sous-commande avec `fnox --help` sur la version épinglée.
- Modify: `rtk/pipeline.toml` et `rtk/pipelines/shadow/retire-tooluse.toml` : `api_key_env = "RTK_ANTHROPIC_API_KEY"`.
- Modify: `README.md` : table des secrets, ligne `ANTHROPIC_API_KEY` renommée.
- Test: `.config/tests/bootstrap-secrets.bats` (nouveau, écrit par l'acceptance-writer).
  - Le bootstrap entier touche git, gh, docker et rtk. Le test met des faux `gh`, `docker`, `rtk` et `age-keygen` sur le `PATH`.
  - S'il ne peut pas isoler l'étape, extraire la migration dans `tasks/lib/migrate-rtk-key` (bash), appelée par le bootstrap, et tester ce script. C'est le choix laissé au constructeur par la spec ; le noter en `Ruling:`.

**Interfaces:**
- Produces: le secret fnox global `RTK_ANTHROPIC_API_KEY`, lu par rtk via `api_key_env`.

- [ ] **Step 1:** commit d'acceptation RCT-002 et RCT-003 ; les voir échouer.
- [ ] **Step 2:** ajouter un test unitaire pour le cas « deux noms absents, sans terminal » (Review Focus).
- [ ] **Step 3:** modifier `tasks/bootstrap` et les deux fichiers de pipeline.
- [ ] **Step 4:** `mise run test:dotfiles` et `mise run lint:shell` : tout passe.
- [ ] **Step 5:** commit `feat(bootstrap): la clé de délégation rtk devient RTK_ANTHROPIC_API_KEY`.
