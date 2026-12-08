# Fusion sans casse et preuve de `check` — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:**
- `merge-stack` retarget les MR basées sur une branche fusionnée avant de la supprimer, et dit `ALREADY MERGED` quand la MR du haut est déjà fusionnée.
- `harness check run` écrit une preuve liée au SHA ; `harness check verify` la juge ; l'orchestrateur la relit au lieu de relancer `check`.

**Architecture:**
- Fusion :
  - une méthode `ByBase` ajoutée au port `app.Forge` (`internal/app/mergestack.go`), implémentée dans `adapters/github` et `adapters/gitlab` ;
  - le retarget se fait dans `internal/app/cleanup.go` ;
  - le cas « déjà fusionnée » est traité dans `resolve`.
- Preuve :
  - le format et le jugement vont dans un domaine `internal/domain/proof` ;
  - le cas d'usage va dans `internal/app/check` ;
  - le câblage va dans `cmd/harness/check.go`, avec les adaptateurs existants `git`, `mise` (tâches) et `fsys`.

**Tech Stack:** Go (module `harness/`), gh, glab, mise.

**Specs:**
- `docs/superpowers/specs/2026-12-08-fusion-sans-casse-design.md` (FSC)
- `docs/superpowers/specs/2026-12-08-preuve-de-check-design.md` (CHK)

## Global Constraints

- Fusion :
  - ordre du nettoyage : retarget de chaque MR basée sur la branche, puis suppression de la branche distante ;
  - si un retarget échoue, la branche est gardée et la sortie contient `KEPT remote <branche>: retarget #n failed: <err>`.
- Preuve :
  - fichier `.tdd/check-proof.json` avec les champs `sha`, `clean_before`, `clean_after`, `exit_code`, `started_at`, `finished_at`, `last_line`, `mutation_base` ;
  - dernière ligne de `check run` : `PROOF <sha court> exit=<n>` ;
  - raisons de refus de `verify` : `STALE proof for <sha>, HEAD is <sha>`, `DIRTY`, `CHECK FAILED exit=<n>`, `BASE <ref>, want <ref>`, `MISSING .tdd/check-proof.json` ;
  - preuve illisible : `ERROR: <msg>`, `FAIL`, exit 2.
- Le domaine n'importe aucun adaptateur.
- Les tests d'acceptation sont écrits par `acceptance-writer` à partir des critères, jamais dans ce plan.

---

### Task 1 : retarget avant suppression (FSC-001, FSC-002)

**Slug** `merge-retarget`, branche `fix/merge-retarget`, base `main`.

**Files:**
- Modify : `harness/internal/app/mergestack.go` (port `Forge`), `harness/internal/app/cleanup.go`, `harness/internal/adapters/github/forge.go`, `harness/internal/adapters/gitlab/forge.go`, et les fakes de `Forge` dans les tests (`grep -rn "func (.*) ByHead" harness/`)
- Test : `harness/internal/app/cleanup_test.go`, `harness/internal/adapters/github/forge_test.go`, `harness/internal/adapters/gitlab/forge_test.go`

- [ ] **Step 1 : tests unitaires qui échouent.**
  - Le nettoyage d'une branche avec une MR basée dessus appelle `Retarget(n, défaut)` avant `DeleteRemote`, ce que vérifie l'ordre des appels enregistré par le fake.
  - Un retarget en erreur entraîne : pas de `DeleteRemote`, et la ligne `KEPT remote`.
  - Sans MR basée dessus, rien ne change.
  - Adaptateurs : `ByBase` appelle `gh pr list --base <b> --state open --json …` / `glab mr list --target-branch <b>`, et décode la liste. Utiliser le runner simulé existant de chaque adaptateur.
- [ ] **Step 2 :** `go test ./internal/...` → FAIL.
- [ ] **Step 3 : implémenter** `ByBase` (port et deux adaptateurs), puis le retarget dans `cleanup.go`, juste avant `DeleteRemote`.
- [ ] **Step 4 :** `go test ./...` dans `harness/` → PASS ; `git fetch origin && MUTATION_BASE=origin/main mise run check` → exit 0.
- [ ] **Step 5 : commit** `fix(merge-retarget): le nettoyage retarget les MR basées sur une branche fusionnée`.

### Task 2 : pile déjà fusionnée (FSC-003)

**Slug** `merge-rerun`, branche `fix/merge-rerun`, base `fix/merge-retarget`.

**Files:**
- Modify : `harness/internal/app/mergestack.go` (`resolve`), `claude/skills/forge-gh/SKILL.md`, `claude/skills/forge-glab/SKILL.md`
- Test : `harness/internal/app/mergestack_test.go`

- [ ] **Step 1 : test unitaire qui échoue.** La MR du haut est `merged` dans le fake. Attendu : la sortie contient `ALREADY MERGED #n` et finit par `PASS nothing to merge`, `Run` renvoie vrai, et aucun appel à `Merge`.
- [ ] **Step 2 :** FAIL.
- [ ] **Step 3 : implémenter.** Dans `resolve`, après `Get` sur la MR du haut : si son état est fusionné, écrire `ALREADY MERGED #n` et terminer en `PASS nothing to merge`.
  - Lire comment `domain.PullRequest` expose l'état. S'il ne l'expose pas, ajouter `Merged bool`, rempli par les deux adaptateurs : `state == MERGED` sur gh, `state == merged` sur glab.
- [ ] **Step 4 : skills.** Dans `forge-gh` et `forge-glab`, à l'endroit qui décrit `merge-stack`, ajouter une ligne : lancer `harness merge-stack` en arrière-plan avec la sortie redirigée vers un fichier, puis lire ce fichier à la fin, parce que l'attente des pipelines (jusqu'à 30 min) dépasse le délai de l'outil Bash.
- [ ] **Step 5 :** `go test ./...` → PASS ; `MUTATION_BASE=origin/fix/merge-retarget mise run check` → exit 0.
- [ ] **Step 6 : commit** `fix(merge-rerun): une pile déjà fusionnée répond ALREADY MERGED`.

### Task 3 : `harness check run` et `verify` (CHK-001 à CHK-005)

**Slug** `check-proof`, branche `feat/check-proof`, base `fix/merge-rerun`.

**Files:**
- Create : `harness/internal/domain/proof/proof.go` (struct `Proof`, `Verdict`, `Judge(proof, head, clean, wantBase) Verdict`), `harness/internal/app/check/check.go` (`Runner`, `Verifier`, ports `Git`, `Tasks`, `Files`), `harness/cmd/harness/check.go`
- Modify : `harness/cmd/harness/main.go` (commande `check`, usage)
- Test : `proof_test.go`, `check_test.go`, `cmd/harness/check_test.go` si le parsing a des branches

- [ ] **Step 1 : tests du domaine qui échouent.** `Judge` couvre les cas suivants :
  - preuve valide → `PASS` ;
  - SHA différent → `STALE` ;
  - `clean_before`, `clean_after` ou l'arbre actuel faux → `DIRTY` ;
  - `exit_code` ≠ 0 → `CHECK FAILED exit=n` ;
  - `wantBase` ≠ `mutation_base` → `BASE` ;
  - `wantBase` vide → la base n'est pas jugée ;
  - plusieurs raisons sont toutes listées.
  - JSON invalide → erreur.
- [ ] **Step 2 :** FAIL ; implémenter le domaine.
- [ ] **Step 3 : tests de l'application qui échouent** (fakes) :
  - arbre sale → aucun appel à `Tasks.Run`, `DIRTY <n> files`, `FAIL`, exit 1, aucune preuve écrite ;
  - arbre propre → `Tasks.Run(repo, "check")`, puis preuve écrite avec le SHA lu avant, `clean_after` relu après et `mutation_base` pris dans l'environnement ;
  - le code de sortie est celui de `check` ;
  - la dernière ligne est `PROOF … exit=n` ;
  - `Verifier` : `MISSING` quand le fichier est absent, `last_line` reproduite.
- [ ] **Step 4 : implémenter** `Runner`, `Verifier`, `cmd/harness/check.go`.
  - La sortie de `check` est recopiée en direct et dans `.tdd/check.log` : réutiliser le port `Tasks` de `gate` s'il renvoie la sortie ; sinon, écrire le log après coup.
  - `--` passe les arguments restants à `mise run check`.
- [ ] **Step 5 :** `go test ./...` → PASS ; `MUTATION_BASE=origin/fix/merge-rerun mise run check` → exit 0.
- [ ] **Step 6 : commit** `feat(check-proof): harness check run écrit une preuve liée au SHA, verify la juge`.

### Task 4 : la preuve est réservée au binaire (CHK-006)

**Slug** `proof-guard`, branche `feat/proof-guard`, base `feat/check-proof`.

**Files:**
- Modify : `harness/internal/app/agentguard.go`
- Test : `harness/internal/app/agentguard_test.go`

- [ ] **Step 1 : tests qui échouent.** Pour les rôles `implementer` et `acceptance-writer`, sont refusés :
  - un Edit ou Write sur `…/.tdd/check-proof.json` ;
  - un Bash `echo x > .tdd/check-proof.json`, `tee .tdd/check-proof.json`, `cp a .tdd/check-proof.json`, `mv a .tdd/check-proof.json`, `rm .tdd/check-proof.json`.

  Le refus cite `harness check run`. Sont permis : `cat .tdd/check-proof.json` et `harness check run`.
- [ ] **Step 2 :** FAIL ; implémenter avec le parseur de commandes existant (redirections et arguments), sans regex sur la ligne brute.
- [ ] **Step 3 :** `go test ./...` → PASS ; `MUTATION_BASE=origin/feat/check-proof mise run check` → exit 0.
- [ ] **Step 4 : commit** `feat(proof-guard): agent-guard refuse qu'un sous-agent écrive la preuve de check`.

### Task 5 : couverture sur rapport prouvé et règles écrites (CHK-007)

**Slug** `reuse-check`, branche `feat/reuse-check`, base `feat/proof-guard`.

**Files:**
- Modify : `harness/internal/app/gate/gate.go` (et `cmd/harness/gate.go` pour le flag `--reuse-check`), `claude/skills/stacked-tdd-mr/SKILL.md` (étape 4), `claude/agents/implementer.md`, `claude/agents/acceptance-writer.md`
- Test : `harness/internal/app/gate/gate_test.go`

- [ ] **Step 1 : tests qui échouent.**
  - Avec `ReuseCheck`, `Tasks.Run` n'est jamais appelé si le vérificateur répond PASS, et le verdict porte sur le rapport lu.
  - Si le vérificateur répond FAIL, la sortie contient `ERROR: no valid check proof: <raisons>`, `FAIL`, exit 2.
  - Sans le flag, rien ne change.
- [ ] **Step 2 :** FAIL. Implémenter : `gate` reçoit un `Verifier` (interface étroite), câblé dans `cmd/harness`.
- [ ] **Step 3 : règles écrites.**
  - `stacked-tdd-mr`, étape 4 :
    - l'implementer lance `MUTATION_BASE=<branche N-1> harness check run` ;
    - l'orchestrateur lance `harness check verify --mutation-base <branche N-1>` et cite sa sortie (il ne relance pas `check`) ;
    - l'étape 4c lance `harness gate coverage --reuse-check …` ;
    - la répétition ×3 se fait une fois par MR `chore(tooling)`.
  - `implementer.md` et `acceptance-writer.md` :
    - remplacer la consigne `timeout: 600000` par la marche à suivre en cas de passage en arrière-plan après 180 s : attendre en lisant le fichier de sortie, puis lire la preuve, et ne jamais finir son tour avec une commande en cours ;
    - la réponse cite la ligne `PROOF …`.
- [ ] **Step 4 :** `go test ./...` → PASS ; `MUTATION_BASE=origin/feat/proof-guard mise run check` → exit 0.
- [ ] **Step 5 : commit** `feat(reuse-check): la couverture lit le rapport d'un check prouvé ; l'orchestrateur relit la preuve`.
