# Cadre autour de superpowers — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** la porte des tests prouve qu'un test d'acceptation échouait au commit qui le pose, la preuve de check est gardée dans toute session, puis les agents et l'orchestration propres au harnais sont retirés.

**Architecture:** le domaine `internal/domain/evidence` juge le rouge à partir des tests réussis à chaque commit d'acceptation ; le cas d'usage `internal/app/gate` sort ce commit dans une copie temporaire sous `.tdd/` et y lance les suites ; un hook `proof-guard` reprend la garde de la preuve.

**Tech Stack:** Go (module `harness/`), bats pour les hooks, Markdown pour les textes.

**Spec:** `docs/superpowers/specs/2026-12-21-cadre-autour-de-superpowers-design.md` ; ADR `docs/adr/0017-le-harnais-encadre-superpowers-et-la-porte-prouve-le-rouge.md`.

## Global Constraints

- La pile part de `origin/main`. Elle ne touche aucun fichier des merge requests 236 à 245 (sandbox du shell) et n'en dépend pas.
- Branche de base de la pile : `docs/cadre-superpowers` (ADR, spec, ce plan, entrées prévues de `TESTS.md`).
- La preuve du rouge ne tourne qu'au niveau `full` avec `--base`. Au niveau `normal`, aucune ligne `RED` ni `NOT RED`.
- Lignes de sortie (anglais, comme les autres) : `RED <ID> <sha7>`, `NOT RED <ID> <sha7>`, `CHARACTERIZATION <ID> <sha7>`, `CHARACTERIZATION REFUSED <ID>`, `NO ACCEPTANCE FOR <ID>`.
- Bloquantes : `NOT RED`, `CHARACTERIZATION REFUSED`, `NO ACCEPTANCE FOR`. Informations : `RED`, `CHARACTERIZATION`.
- Lignes de commit lues : `Criteres: <ID> <ID>` (existante) et `Caracterisation: <ID> <ID>` (nouvelle), séparateurs espace ou virgule.
- Rouge = aucun test réussi dont le nom normalisé contient l'identifiant normalisé (`evidence.Normalize`). Une suite en erreur sans rapport JUnit vaut rouge.
- La copie temporaire vit sous `.tdd/` du dépôt et est retirée à la fin, que la porte passe ou non. `git status --short` et `git worktree list` sont inchangés après la commande.
- Le message de refus de la preuve ne change pas (`harness/internal/app/agentguard.go:77`).
- Les tests d'acceptation sont écrits par `acceptance-writer` dans `harness/acceptance/` et `claude/hooks/tests/`, jamais dans ce plan.
- Les tâches 3 et 4 (étape 2) ne démarrent qu'après le feu vert d'Arnaud, donné après un plan réel exécuté avec SDD seul sous les portes des tâches 1 et 2.

## Review Focus

1. Deux commits d'acceptation dans la plage, le second ajoutant un critère : chacun est jugé à son propre commit, et un critère rouge au premier n'est pas rejugé au second. → `TestRed`, cas « two acceptance commits ».
2. `Base` inconnue de git, ou vide : rien n'est rejoué, aucune ligne, comme `history` aujourd'hui (`harness/internal/app/gate/tests.go:117-125`). → `TestReplaySkippedWithoutBase`.
3. La création de la copie temporaire échoue (dossier `.tdd/` non inscriptible, commit introuvable) : `ERROR: <raison>` puis `FAIL`, code 2, jamais du rouge par défaut. → `TestReplayWorktreeError`.
4. Une copie d'une exécution précédente est restée sous `.tdd/` : elle est retirée avant d'en créer une. → `TestReplayRemovesStaleCopy`.
5. `Caracterisation:` nomme un critère que `Criteres:` ne déclare pas : la ligne est sans effet pour lui, aucune ligne de sortie. → `TestRed`, cas « characterization of an undeclared id ».

---

## Étape 1 : les portes

### Task 1: la preuve du rouge

**Slug** `preuve-du-rouge`, préfixe `RGE`, branche `feat/preuve-du-rouge`, base `docs/cadre-superpowers`. **Criteria:** RGE-001, RGE-002, RGE-003, RGE-004, RGE-005, RGE-006, RGE-007, RGE-008. **Frontière** : `harness gate tests`. Tâche mise : `test:go`.

**Files:**
- Create: `harness/internal/domain/evidence/red.go` ; Test: `red_test.go`.
- Modify: `harness/internal/domain/evidence/evidence.go` (`Blocking`), `criteria.go` (`Commit.Characterization`) ; Test: `evidence_test.go`, `criteria_test.go`.
- Create: `harness/internal/app/gate/replay.go` ; Test: `replay_test.go`.
- Modify: `harness/internal/app/gate/tests.go` (`judgeTests`, `history`, `summarize`), `ports.go` ; Test: `tests_test.go`.
- Modify: l'adaptateur de `Tasks` sous `harness/internal/adapters/mise` (+ test).
- Modify (textes) : `claude/agents/acceptance-writer.md` (ligne 79) et `claude/skills/stacked-tdd-mr/SKILL.md` : un envoi de caractérisation ajoute `Caracterisation: <IDs>` au commit, et n'est permis que dans une branche sans commit `feat`.

**Interfaces:**
- Produces, domaine :
  - `const Red, NotRed, Characterization, CharacterizationRefused, NoAcceptanceFor` (les cinq débuts de ligne des Global Constraints).
  - `Commit.Characterization []string` ; `func ParseCharacterization(message string) []string`.
  - `func RedProof(commits []Commit, passedAt map[string][]string) []Finding` : `passedAt` donne, par SHA de commit d'acceptation, les noms des tests réussis à ce commit. La fonction applique toutes les règles de la spec, « Preuve du rouge ».
  - `Finding.Blocking()` : faux pour `RuleChanged`, `Red` et `Characterization`.
- Produces, cas d'usage :
  - `Tasks.RunWith(dir, task string, env []string, timeoutSeconds int) (TaskResult, error)` : lance la suite avec des variables en plus (`CHECK_REPORT_DIR`).
  - `func (r *run) replay(o TestsOptions, commits []evidence.Commit) (map[string][]string, error)` : pour chaque commit d'acceptation qui déclare un critère, sort le commit sous `.tdd/`, lance chaque suite de `evidence.TestSuites(o.CheckTasks)`, lit les rapports avec `testreport.Load`, retire la copie.
- Consumes: `evidence.IsAcceptance`, `evidence.Normalize`, `testreport.Load`, `Git.Run`.

- [ ] **Step 1 :** tests du domaine (`TestParseCharacterization`, `TestRed` avec les cas 1 et 5 de Review Focus et un cas par ligne de sortie, `TestBlocking`) → FAIL.
- [ ] **Step 2 :** implémenter le domaine → PASS.
- [ ] **Step 3 :** tests du cas d'usage avec des ports factices (`TestReplaySkippedWithoutBase`, `TestReplayWorktreeError`, `TestReplayRemovesStaleCopy`, un test où le niveau `normal` n'appelle ni git ni les tâches) → FAIL.
- [ ] **Step 4 :** implémenter `replay`, l'appeler dans `judgeTests` au niveau `full`, écrire les lignes `CHARACTERIZATION` dans le résumé du job → PASS.
- [ ] **Step 5 :** `RunWith` dans l'adaptateur `mise`, avec son test.
- [ ] **Step 6 :** textes des deux fichiers `claude/`.
- [ ] **Step 7 :** `CHECK_BASE=docs/cadre-superpowers ~/.local/bin/harness check run` → vert.
- [ ] **Step 8 : commit** `feat(preuve-du-rouge): la porte des tests prouve le rouge au commit d'acceptation`.

### Task 2: la garde de la preuve

**Slug** `garde-de-preuve`, préfixe `PRG`, branche `feat/garde-de-preuve`, base `feat/preuve-du-rouge`. **Criteria:** PRG-001, PRG-002 (PRG-001 remplace CHK-006). **Frontière** : `harness hook proof-guard`. Tâche mise : `test:go` (et la tâche bats des hooks, si l'acceptation y est écrite).

**Files:**
- Create: `harness/internal/app/proofguard.go` ; Test: `proofguard_test.go`.
- Modify: `harness/internal/app/agentguard.go` (retrait de `isProof`, `writesProof`, `proofFile`, `proofRefusal` et de leurs deux appels) ; Test: `agentguard_proof_test.go` déplacé vers `proofguard_test.go`.
- Modify: `harness/cmd/harness/main.go` (`policy`, `hookNames`) (+ test).
- Modify: `claude/settings.harness.json` : une entrée `PreToolUse`, matcher `Edit|Write|NotebookEdit|Bash`, commande `~/.local/bin/harness hook proof-guard`.
- Modify: `TESTS.md` : l'entrée PRG-001 reçoit `- Replaces: CHK-006`, l'entrée CHK-006 sort ; `claude/hooks/tests/check-proof-guard.bats` est retiré par le commit de critère (changement de critère : `Criterion change: CHK-006 → PRG-001`).

**Interfaces:**
- Produces: `type ProofGuard struct{…}` ; `func NewProofGuard(parser CommandParser) *ProofGuard` ; `Evaluate(req domain.Request) domain.Decision` : refuse un appel qui écrit `.tdd/check-proof.json` (édition du fichier, redirection, `tee`, `cp` vers lui, `mv`, `rm`), laisse passer le reste.
- Consumes: `CommandParser`, `domain.Request.EditsFile`, `domain.Invocation.Writes`.

- [ ] **Step 1 :** déplacer les tests de la preuve vers `proofguard_test.go`, visant `NewProofGuard` → FAIL.
- [ ] **Step 2 :** écrire `ProofGuard`, retirer le code de la preuve de `agentguard.go` → PASS.
- [ ] **Step 3 :** inscrire le hook dans `main.go` et dans `claude/settings.harness.json`.
- [ ] **Step 4 :** `~/.local/bin/harness lint claude` → vert (toute commande de hook des réglages est connue de `hookNames`).
- [ ] **Step 5 :** `CHECK_BASE=feat/preuve-du-rouge ~/.local/bin/harness check run` → vert.
- [ ] **Step 6 : commit** `feat(garde-de-preuve): la preuve de check est gardée par un hook à elle`.

---

### Task 2b: la skill ne cite plus de version de SDD

**Slug** `sdd-sans-version`, branche `docs/sdd-sans-version`, base `feat/garde-de-preuve`. **Criteria:** aucun (texte). Brief : « no behaviour change », type `docs`. Décision d'Arnaud du 2026-12-21 : la notion de version validée de SDD est supprimée.

**Files:**
- Modify: `claude/skills/stacked-tdd-mr/SKILL.md` : la mention « validated 6.4.2 » (ligne 6) et la surcharge 1 « Version » (ligne 9) sortent ; les autres surcharges gardent leur numéro.

- [ ] **Step 1 :** les deux retraits.
- [ ] **Step 2 :** `~/.local/bin/harness lint claude` et `CHECK_BASE=feat/garde-de-preuve ~/.local/bin/harness check run` → verts.
- [ ] **Step 3 : commit** `docs(claude): stacked-tdd-mr ne cite plus de version de SDD`.

---

## Étape 2 : les retraits (après le feu vert d'Arnaud)

### Task 3: retrait des agents

**Slug** `retrait-des-agents`, préfixe `RTA`, branche `refactor/retrait-des-agents`, base `docs/prf-rouge`. **Criteria:** RTA-001 (MUT-005 perd sa clause sur les deux agents). **Frontière** : `mise dot apply`. Tâches mise : `test:dotfiles`, `test:go`, `test:hooks`. Le commit de code reste `refactor(agents)!`, sans commit `feat`.

**Files:**
- Delete: `claude/agents/acceptance-writer.md`, `claude/agents/implementer.md`, `harness/internal/app/agentguard.go`, `claude/hooks/tests/agent-guard.bats`.
- Modify: `harness/cmd/harness/main.go` (retrait de `agent-guard` dans `policy` et `hookNames`) ; `harness/internal/app/policies_test.go`, `wrappers_test.go` (cas qui citent `agent-guard`).
- Create: `claude/skills/acceptance-tests/SKILL.md` : les lignes 27 à 74 de `acceptance-writer.md` (règles d'assertion, choix de la frontière, catalogue, particularités Helm), sans changement de fond, avec l'en-tête `name: acceptance-tests` et une `description` qui commence par « Use when writing or reviewing an acceptance test ».
- Modify: les skills qui citent `agents/acceptance-writer.md` (`add-harness-tool`, `stack-go-app`, `stack-py-app`, `opentofu-local`, `hexagonal-go`) : le renvoi vise la skill `acceptance-tests`.

- [ ] **Step 1 :** créer la skill, puis supprimer les deux agents.
- [ ] **Step 2 :** retirer `agent-guard` du code et de ses tests ; `grep -rn 'agent-guard\|acceptance-writer' harness claude --include='*.go' --include='*.bats' --include='*.json' --include='SKILL.md'` ne rend plus que `stacked-tdd-mr` et son gabarit (tâche 4).
- [ ] **Step 3 :** `~/.local/bin/harness lint claude` et `CHECK_BASE=feat/garde-de-preuve ~/.local/bin/harness check run` → verts.
- [ ] **Step 4 : commit** `refactor(agents)!: le harnais ne définit plus d'agent d'exécution`.

### Task 4: la skill réduite

**Slug** `skill-reduite`, branche `docs/skill-reduite`, base `refactor/retrait-des-agents`. **Criteria:** aucun (textes). Brief : « no behaviour change », type `docs`.

**Files:**
- Modify: `claude/skills/stacked-tdd-mr/SKILL.md` : réécrit selon la spec, « Étape 2 », point `stacked-tdd-mr`. Les sections « Merging a stack », « Rebase and conflicts » et « Status report » restent mot pour mot. Aucune mention d'un numéro d'étape de SDD ni d'un de ses fichiers.
- Modify: `claude/skills/stacked-tdd-mr/templates/acceptance-criteria.md` (lignes 28, 31, 32) : renvoi vers la skill `acceptance-tests` ; « l'orchestrateur » et « l'acceptance-writer » deviennent « celui qui écrit le plan » et « le commit d'acceptation ».
- Modify: `claude/CLAUDE.md` : la ligne « Acceptance tests, written by `acceptance-writer`… » devient « Acceptance tests, committed as `test(<slug>): acceptance` before the code, are the guarantee: the tests gate proves in CI that they failed at that commit; the proof is the `mutation` task of the repo plus the coverage gate. Unit tests are required: they are what `mise run mutation` measures. » La ligne « Execute plans with `stacked-tdd-mr`… » garde son sens.

- [ ] **Step 1 :** réécrire `SKILL.md` ; il tient en une page (moins de 40 lignes).
- [ ] **Step 2 :** les deux autres fichiers.
- [ ] **Step 3 :** `~/.local/bin/harness lint claude` et `CHECK_BASE=refactor/retrait-des-agents ~/.local/bin/harness check run` → verts.
- [ ] **Step 4 : commit** `docs(claude): stacked-tdd-mr encadre superpowers sans le réécrire`.
