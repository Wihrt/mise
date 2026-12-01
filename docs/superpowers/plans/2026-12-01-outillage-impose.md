# Outillage imposé — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (via `stacked-tdd-mr`) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** le harnais dit si un dépôt est outillé (`harness local tooling`), d'après ce que le dépôt déclare dans `stack.toml`, et ne laisse committer que l'outillage tant qu'il ne l'est pas.

**Architecture:** un domaine `tooling` calcule les exigences à partir de la déclaration et les juge sur des faits que des adaptateurs lui apportent (fichiers suivis par git, configuration résolue par mise, configuration prek). Un cas d'usage imprime une ligne par exigence. Deux politiques de hook s'appuient dessus : `tooling-guard` (commits) et `tooling-status` (début de session). Le skill `repo-init` écrit la déclaration.

**Tech Stack:** Go (harnais, `harness/`), `pelletier/go-toml/v2` (déjà là), une bibliothèque YAML pour la configuration prek, mise (version épinglée du dépôt), tests d'acceptation `harness/acceptance` (binaire sur dépôt jetable), gremlins.

**Spec:** `claude/docs/specs/2026-12-01-outillage-impose-design.md` (ADR 0005).

## Global Constraints

- Sortie de l'audit : une ligne par exigence, ordre stable, `OK <exigence>`, `MISSING <exigence>: <ce qui manque>`, `ACCEPTED <besoin>: <raison>` ; dernière ligne `PASS` ou `FAIL`.
- Codes : 0 `PASS` ; 1 `FAIL` ; 2 erreur d'usage ou de lecture (`ERROR: <message>` puis `FAIL`).
- Valeurs fermées de `[project]` : `languages` ∈ {`go`, `python`}, `layout` ∈ {`single`, `monorepo`}, `exposes` ∈ {`api`, `ui`, `worker`}, `packages` ∈ {`docker`, `helm`}. Clés de besoins : `unit`, `architecture`, `acceptance`, `mutation`, `api`, `ui`, `load`, `sast`, `dast`, `deadcode`, `vuln`, `secrets`. Valeur ou clé inconnue : erreur, code 2.
- Besoins exigés : `languages` non vide → `unit`, `architecture`, `acceptance`, `mutation` ; `languages` vide et `helm` dans `packages` → `unit`, `mutation`. Les autres clés ne sont jamais exigées dans ce chantier.
- « Atteint » : par les `depends` et par les entrées de tâche d'un `run` (`{ task }`, `{ tasks }`), suivis depuis `check` ; ou par un hook prek local `mise run <tâche>`. Jamais par un `mise run` écrit dans un script.
- L'audit ne modifie rien et ne lance aucune tâche du dépôt.
- Outils, tâches et descriptions se lisent dans la configuration résolue par mise, pas dans le seul fichier.
- Le code Go ajouté suit `hexagonal-go` : le domaine n'importe que la bibliothèque standard ; il est tué par des tests unitaires de son paquet (`mise run mutation:go`).
- Ce dépôt est `stack=none` pour `repo-stack` : la porte de couverture est sautée, comme pour les piles précédentes.
- Aucun code de test d'acceptation dans ce plan : l'acceptance-writer l'écrit depuis les critères.

## Review Focus

1. `stack.toml` illisible (TOML invalide, type inattendu) → `ERROR`, code 2, jamais un `PASS` ni un plantage (tâche 1).
2. Une tâche définie dans un fichier inclus (`task_config.includes`, brique locale) compte comme présente et décrite (tâche 2).
3. Une dépendance à joker (`lint:*`, `mutation:**`) est suivie jusqu'aux tâches qu'elle désigne (tâche 2).
4. `git -C <autre dépôt> commit` est jugé sur cet autre dépôt, pas sur le répertoire de l'appel (tâche 4).
5. `git commit -am "feat: x"` : le message est lu malgré les options collées (tâche 4).
6. Un message `documentation: x` ou `chore(tooling-extra): x` ne passe pas pour `docs` ou `chore(tooling)` (tâche 4).
7. Un dépôt dont la configuration mise n'a jamais reçu la confiance de l'utilisateur : l'audit répond sans rester bloqué sur une question (tâche 2).

---

### Task 1: la déclaration `stack.toml` et ce qu'elle exige

**Critères :** OUT-001, OUT-004, OUT-005, OUT-006, OUT-007. **Mode :** atdd. **Tâche de test :** `test:go`. **Slug :** declaration.

**Files:**
- Create: `harness/internal/domain/tooling/declaration.go` (+ test) : `Declaration` (langages, disposition, expositions, paquets, tâches héritées, besoins `map[Need]Entry{Task, Tool}`, exceptions `map[Need]string`) ; `Parse`-free : le domaine reçoit des valeurs, `Validate() error` refuse valeurs et clés inconnues.
- Create: `harness/internal/domain/tooling/requirements.go` (+ test) : `Required(d Declaration) []Need` (règles des Global Constraints) ; `Coherence(d Declaration, facts Facts) []Finding` (fichier présent ⇒ déclaration, sens unique) ; `Facts` = booléens `GoMod`, `PyprojectWithSrc`, `Dockerfile`, `Chart`, `MonorepoRoot`.
- Create: `harness/internal/domain/tooling/report.go` (+ test) : `Line{Kind OK|MISSING|ACCEPTED, Requirement, Detail}`, `String()`, `Verdict(lines) (pass bool)` ; exception d'un besoin non exigé → erreur « exception périmée ».
- Create: `harness/internal/adapters/stacktoml/reader.go` (+ test) : lit `stack.toml`, rend une `Declaration` ou une erreur de lecture.
- Create: `harness/internal/app/tooling/audit.go` (+ test) : `Audit.Run(repo string) (code int)` ; ports `Declarations`, `Tree` (fichiers suivis par git, existence), sortie `io.Writer`. À ce stade : absence de déclaration, validation, cohérence, besoins exigés avec entrée présente ou non, exceptions.
- Modify: `harness/cmd/harness/main.go` : `harness local tooling --repo DIR`, usage mis à jour.
- Test: `harness/acceptance/tooling_declaration_test.go`.

**Interfaces:**
- Produces: `tooling.Declaration`, `tooling.Need`, `tooling.Line`, `tooling.Required`, `Audit.Run` ; la commande `harness local tooling --repo DIR` et son format de sortie (tâches 2 à 5).

- [ ] **Step 1:** acceptance-writer : `tooling_declaration_test.go`, `TestOUT001_*`, `TestOUT004_*`, `TestOUT005_*`, `TestOUT006_*`, `TestOUT007_*`. Les dépôts jetables portent déjà un socle complet là où le critère le demande : l'écrivain construit un helper `tooledRepo(t, declaration)` dans `helpers_test.go`, que la tâche 2 complétera.
- [ ] **Step 2:** rouge vu : `go test ./acceptance -run 'TestOUT00[14567]' -count=1`.
- [ ] **Step 3:** implementer, avec tests unitaires du domaine (chaque valeur fermée, chaque règle d'exigence, Review Focus 1).
- [ ] **Step 4:** `go test ./... -count=1`, `mise run lint`, `MUTATION_BASE=origin/main mise run mutation:go` : code 0.

### Task 2: le socle et le branchement des besoins

**Critères :** OUT-002, OUT-003. **Mode :** atdd. **Tâche de test :** `test:go`. **Slug :** socle.

**Files:**
- Modify: `harness/internal/adapters/mise/` : `Config(dir) (tooling.MiseConfig, error)` — outils avec la version demandée, tâches avec `description`, `depends`, entrées de tâche de `run`, spécification d'usage (arguments, options, `env` de chacun), documentation de tâches générée. Par les sorties JSON de mise et sa génération de documentation, le dossier déclaré de confiance pour l'appel (`MISE_TRUSTED_CONFIG_PATHS`), sans question posée (`MISE_YES`).
- Create: `harness/internal/adapters/prek/reader.go` (+ test) : hooks de `.pre-commit-config.yaml` ou `prek.toml` : dépôt (`builtin`, `local`, URL), `id`, `entry`.
- Create: `harness/internal/domain/tooling/socle.go` (+ test) : une fonction par ligne du tableau « Le socle » de la spec, chacune rend des `Line` ; `Reached(entry string, tasks map[string]Task, hooks []Hook) set` (jokers `*` et `**` compris).
- Modify: `harness/internal/app/tooling/audit.go` : ports `Mise`, `Prek` ; lignes du socle puis des besoins (entrée, tâche existante, tâche atteinte).
- Test: `harness/acceptance/tooling_socle_test.go` ; `helpers_test.go` : `tooledRepo` complet (profils Go, chart seul, sans code).

**Interfaces:**
- Consumes: tout le domaine de la tâche 1.
- Produces: `tooling.MiseConfig`, `tooling.Task`, `tooling.Hook` ; un audit complet pour un dossier.

- [ ] **Step 1:** vérifier sur la version de mise épinglée dans `.config/mise.toml`, et écrire dans le rapport de la tâche : la commande qui liste les tâches en JSON et ses champs (`depends`, `run`, `usage`), celle qui liste les outils avec la version demandée, celle qui génère la documentation des tâches. Une information absente du JSON : arrêter et le dire (`BLOCKED`), ne pas relire le TOML à la main en silence.
- [ ] **Step 2:** acceptance-writer : `tooling_socle_test.go`, `TestOUT002_*` (trois profils), `TestOUT003_*` (une sous-épreuve par ligne du socle et par cas de besoin, dont « tâche appelée seulement par un script »).
- [ ] **Step 3:** rouge vu.
- [ ] **Step 4:** implementer, avec tests unitaires (Review Focus 2, 3, 7).
- [ ] **Step 5:** `go test ./... -count=1`, `mise run lint`, `mise run mutation:go` : code 0.

### Task 3: un monorepo, dossier par dossier

**Critères :** OUT-010. **Mode :** atdd. **Tâche de test :** `test:go`. **Slug :** monorepo-outillage.

**Files:**
- Modify: `harness/internal/app/tooling/audit.go` : `layout = "monorepo"` → lignes de la racine (socle commun), puis de chaque dossier de `config_roots` (via `layout.Roots`, déjà là), préfixées par le dossier ; `FAIL` dès qu'un dossier échoue ; dossier sans `stack.toml` → `MISSING <dossier>/stack.toml`.
- Test: `harness/acceptance/tooling_monorepo_test.go`.

**Interfaces:**
- Consumes: `layout.Roots` (`harness/internal/domain/layout`), l'audit d'un dossier (tâche 2).

- [ ] **Step 1:** acceptance-writer : `TestOUT010_*`.
- [ ] **Step 2:** rouge vu.
- [ ] **Step 3:** implementer.
- [ ] **Step 4:** `go test ./... -count=1`, `mise run lint`, `mise run mutation:go` : code 0.

### Task 4: le garde-fou sur les commits

**Critères :** OUT-008, OUT-009. **Mode :** atdd. **Tâche de test :** `test:go`. **Slug :** tooling-guard.

**Files:**
- Create: `harness/internal/app/toolingguard.go` (+ test) : `ToolingGuard` implémente `Policy` ; port `Auditor{ Audit(repo string) (pass bool, missing []string, err error) }` ; lit les `git commit` par `gitCalls`, le dépôt par `gitDir`, le message par `-m` (formes `-m x`, `-mx`, `-am x`, plusieurs `-m` : le premier).
- Create: `harness/internal/domain/commitmsg.go` (+ test) : `ToolingOrDocs(message string) bool` — type `chore` avec portée exactement `tooling`, ou type `docs` avec ou sans portée, `!` permis.
- Modify: `harness/cmd/harness/main.go` : `hook tooling-guard`.
- Test: `harness/acceptance/tooling_guard_test.go` (entrée JSON de Claude Code, comme les tests de hooks existants ; voir `claude/hooks/tests/` pour le format).

**Interfaces:**
- Consumes: `Audit.Run` (tâches 1 à 3), `gitCalls`, `gitDir` (`harness/internal/app/hooks.go`).
- Produces: `harness hook tooling-guard`.

- [ ] **Step 1:** acceptance-writer : `TestOUT008_*`, `TestOUT009_*`.
- [ ] **Step 2:** rouge vu.
- [ ] **Step 3:** implementer, avec tests unitaires (Review Focus 4, 5, 6 ; hors dépôt git : laisse passer ; erreur d'audit : refus avec le message).
- [ ] **Step 4:** `go test ./... -count=1`, `mise run lint`, `mise run mutation:go` : code 0.

### Task 5: l'état au début de session

**Critères :** OUT-011. **Mode :** atdd. **Tâche de test :** `test:go`. **Slug :** tooling-status.

**Files:**
- Create: `harness/internal/app/toolingstatus.go` (+ test) : imprime l'audit du dépôt du répertoire courant, ou `tooling: PASS` ; hors dépôt git : rien ; ne refuse jamais.
- Modify: `harness/cmd/harness/main.go` : `hook tooling-status` (lecture de l'entrée `SessionStart` : voir `harness/internal/adapters/claudecode`).
- Test: `harness/acceptance/tooling_status_test.go`.

- [ ] **Step 1:** acceptance-writer : `TestOUT011_*`.
- [ ] **Step 2:** rouge vu.
- [ ] **Step 3:** implementer.
- [ ] **Step 4:** `go test ./... -count=1`, `mise run lint`, `mise run mutation:go` : code 0.

### Task 6: le skill `repo-init` et les skills qui l'appellent

**Critères :** aucun. **Mode :** sans test, « no behaviour change ». **Slug :** repo-init.

**Files:**
- Create: `claude/skills/repo-init/SKILL.md` : quand (dépôt sans `stack.toml`, ou qui change de nature) ; quoi explorer ; le format de `stack.toml` (renvoi à la spec, un exemple) ; garder l'outil déjà en place pour un besoin ; ne pas poser le socle ; une exception ne s'écrit que sur décision de l'utilisateur.
- Modify: `claude/skills/repo-tooling/SKILL.md` : l'audit dit ce qui manque ; la tâche d'entrée est une liste de tâches (exemple de la spec), un script n'enchaîne pas les étapes ; `MISE.md` généré ; arguments par `usage` avec `env=` ; `docs/adr/`, `docs/README.md` et ce qu'on y met ; reprise d'un Makefile ou d'un Taskfile.
- Modify: `claude/skills/stacked-tdd-mr/SKILL.md` (Setup, étape 3) et `claude/skills/repo-stack/SKILL.md` : `harness local tooling --repo .` remplace le jugement.
- Modify: `.config/lint-harness` si la liste des skills déployés y est tenue (`lint:harness` doit rester vert).

- [ ] **Step 1:** implementer, commit `docs(repo-init): …`.
- [ ] **Step 2:** `mise run lint` : code 0.

### Task 7: ce dépôt passe l'audit, puis les hooks sont branchés

**Critères :** aucun. **Mode :** sans test, `chore(tooling)`. **Slug :** outillage-mise.

**Files:**
- Create: `stack.toml` (ce dépôt : `languages = ["go"]`, `layout = "single"`, ni exposition ni paquet ; besoins servis par les tâches existantes), `MISE.md`, `docs/README.md`.
- Modify: `.config/mise.toml` et `.pre-commit-config.yaml` : ce que l'audit réclame (arguments déclarés, `check` qui atteint les besoins, etc.).
- Modify: `claude/settings.json` : `harness hook tooling-guard` en `PreToolUse` sur `Bash`, `harness hook tooling-status` en `SessionStart` — **dernier commit de la tâche, après que l'audit de ce dépôt est `PASS`**.

- [ ] **Step 1:** lancer `harness local tooling --repo .` (binaire construit par `mise run build:harness`) et copier sa sortie dans le rapport.
- [ ] **Step 2:** implementer : chaque `MISSING` corrigé. Un besoin que ce dépôt ne peut pas remplir (pas de tests de frontière en conteneur, par exemple) : ne pas écrire d'exception ; arrêter et lister ces besoins pour l'utilisateur.
- [ ] **Step 3:** `harness local tooling --repo .` : `PASS`, sortie citée ; `mise run check` trois fois : code 0.
- [ ] **Step 4:** brancher les deux hooks ; `mise run check` : code 0.

### Task 8: DevKit écrit la déclaration et prouve `PASS`

> **Abandonnée (2026-12-01) : DevKit mis de côté, décision du 2026-12-01.** Les gabarits de `repo-tooling` sont la source du socle ; cette tâche reste écrite pour mémoire.

**Critères :** aucun nouveau ici ; dans DevKit, un critère ajouté à sa spec : « un projet généré avec squelette passe `harness local tooling` ». **Mode :** atdd, dans `Wihrt/devkit`. **Slug :** devkit-stack-toml. **Dépôt :** `Wihrt/devkit`, après la fusion des tâches 1 à 7.

**Files:**
- Modify: `mise.toml` (DevKit) : épingle du harnais au commit fusionné qui porte `local tooling`.
- Create: `template/{% if scaffold %}stack.toml{% endif %}.jinja` : `[project]` et `[tests.*]` tirés des réponses (`stack`, `chart`) et des tâches des briques ; `stack.toml` de DevKit lui-même ; ce que l'audit réclame au gabarit (`MISE.md`, `docs/README.md`, `docs/adr/`, arguments déclarés, `check` en liste de tâches).
- Test: `tests/acceptance/test_outillage.py` : `PASS` sur les profils Go, Python, chart seul, sans pile.

- [ ] **Step 1:** acceptance-writer (DevKit).
- [ ] **Step 2:** rouge vu.
- [ ] **Step 3:** implementer.
- [ ] **Step 4:** `mise run check` (DevKit) : code 0.

---

## Hors plan

- `Wihrt/neon-drifters` : écrire son `stack.toml` avec `repo-init`, refaire `gate` en liste de tâches mise, corriger ce que l'audit réclame. Un plan à part, après la tâche 7, sur accord de l'utilisateur (son `CLAUDE.md` demande de le consulter avant toute poussée).
- Chantiers 2 à 6 de la spec.
