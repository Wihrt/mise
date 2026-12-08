# Preuve de `check` relue au lieu d'être relancée

## Intention

Lot 3 du rapport « Harnais : leçons d'iam-core » (2026-12-08). Sur iam-core, chaque tâche paie 3 à 4 passes de vérification de 10 à 15 minutes :
- l'implementer lance `mise run check` ;
- l'orchestrateur relance le même `check` ;
- le gate de couverture relance la tâche de test ;
- la répétition ×3 s'ajoute après une MR `chore(tooling)`.

Cas réels : session iam-core `f1669ee1`, l. 2534, 2828 (« environ 25 minutes »), 3621. Les sous-agents voient aussi `mise run` passer en arrière-plan au bout de 180 s : 54 fois dans 12 transcripts, et un implementer a fini son tour sans compte-rendu.

La relance par l'orchestrateur existe parce que le compte-rendu d'un sous-agent n'est qu'une affirmation. Cela s'est vérifié deux fois le 2026-12-08 sur le harnais : l'implementer a annoncé un `check` vert alors que la relance donnait exit 1 (`8d8ebd9`), puis il a amendé un commit déjà poussé. Arnaud a choisi de garder une preuve déterministe, mais relue au lieu d'être relancée.

## Objectifs

- `harness check run` lance `mise run check` et écrit une preuve liée au commit : SHA de HEAD, arbre propre avant et après, code de sortie, durée et dernière ligne.
- `harness check verify` dit si la preuve vaut pour l'état actuel du worktree. Sa décision est déterministe : il lit la preuve et git, et ne lance aucun test.
- Seul le binaire `harness` écrit la preuve. Le hook `agent-guard` refuse qu'un sous-agent l'écrive ou la modifie.
- `harness gate coverage` peut lire les rapports que `check` vient d'écrire au lieu de relancer la tâche de test, si la preuve vaut pour HEAD.
- Les règles écrites suivent : l'orchestrateur vérifie la preuve au lieu de relancer `check` ; la répétition ×3 se fait une fois par MR `chore(tooling)` ; les agents savent comment attendre un run de plus de 180 s.

## Non-objectifs

- Accélérer `mise run check` lui-même.
- Signer cryptographiquement la preuve : le hook suffit contre l'écriture par un agent, et la preuve vit dans le worktree de l'orchestrateur.

## Anti-objectifs

- Accepter une preuve faite sur un autre commit, ou sur un arbre qui avait des modifications non commitées.
- Un `verify` qui passe sur une preuve absente ou illisible.

## Approches

1. Garder la relance par l'orchestrateur : sûr, mais lent (10 à 15 min par tâche).
2. **Relire une preuve liée au SHA, sur un arbre propre** (choisie par Arnaud). Rapide, et toujours fondée sur un fait que le binaire a lui-même constaté.
3. Relancer une seule fois par MR : le plus rapide, mais un défaut se détecte plus tard.

## Conception

**`harness check run [--repo <dir>] [-- <args de mise run check>]`.**
1. Il relève `git rev-parse HEAD` et `git status --porcelain`.
2. Si l'arbre n'est pas propre, il s'arrête avant de lancer quoi que ce soit : `DIRTY <n> files`, `FAIL`, exit 1, et il n'écrit aucune preuve.
3. Sinon, il lance `mise run check` en passant les variables d'environnement reçues (`MUTATION_BASE` et les autres). La sortie est recopiée en direct et écrite aussi dans `.tdd/check.log`.
4. Il relève de nouveau HEAD et l'état de l'arbre, puis écrit `.tdd/check-proof.json` : `sha`, `clean_before`, `clean_after`, `exit_code`, `started_at`, `finished_at`, `last_line`, `mutation_base` (valeur de `MUTATION_BASE`, vide si absente).
5. Il se termine avec le code de sortie de `check`, et sa dernière ligne est `PROOF <sha court> exit=<n>`.

**`harness check verify [--repo <dir>] [--mutation-base <ref>]`.**
- Il imprime `PASS` (exit 0) quand la preuve existe, que `sha` est le HEAD actuel, que `clean_before` et `clean_after` sont vrais, que l'arbre est propre maintenant, que `exit_code` vaut 0 et, avec `--mutation-base`, que `mutation_base` vaut la même référence.
- Sinon il imprime une ligne par raison, puis `FAIL` (exit 1). Les raisons sont `STALE proof for <sha>, HEAD is <sha>`, `DIRTY`, `CHECK FAILED exit=<n>`, `BASE <ref>, want <ref>` et `MISSING .tdd/check-proof.json`.
- Une preuve illisible donne `ERROR: <msg>`, `FAIL`, exit 2.
- Il reproduit `last_line` sur une ligne d'information.

**Hook `agent-guard`.** Pour les rôles `implementer` et `acceptance-writer`, il refuse :
- un Edit ou un Write visant `.tdd/check-proof.json` ;
- un appel Bash qui écrit ce chemin par redirection, `tee`, `cp`, `mv` ou `rm`, lu par le parseur de commandes existant.

Le message de refus renvoie à `harness check run`.

**`harness gate coverage --reuse-check`.**
- Avec ce flag, le gate ne lance pas `--task`. Il exige un `harness check verify` à PASS sur le même dépôt, puis lit les rapports `--coverage` déjà écrits.
- Si la preuve ne vaut pas pour HEAD, il répond `ERROR: no valid check proof: <raison>`, `FAIL`, exit 2.
- Sans le flag, rien ne change.

**Règles écrites.**
- `stacked-tdd-mr`, étape 4 :
  - l'implementer lance `harness check run`, avec `MUTATION_BASE` passé en variable d'environnement ;
  - l'orchestrateur lance `harness check verify --mutation-base <branche N-1>` et cite sa sortie au lieu de relancer `check` ;
  - l'étape 4c lance `harness gate coverage --reuse-check` ;
  - la répétition ×3 se fait une fois par MR `chore(tooling)`, par l'orchestrateur.
- `implementer.md` et `acceptance-writer.md` :
  - remplacer « `timeout: 600000` pour chaque `mise run` » par la marche à suivre : Claude Code peut passer une commande en arrière-plan au bout de 180 s ; l'agent attend alors sa fin en lisant le fichier de sortie, puis lit la preuve ; il ne finit jamais son tour avec une commande en cours ;
  - la réponse de l'implementer cite la dernière ligne `PROOF …`.

Pas d'ADR : c'est une sous-commande de `harness`, sur le modèle de `gate`, sans nouveau composant ni nouvelle dépendance.

## Diagramme

```mermaid
flowchart LR
  n1["cmd/harness"]
  n2["internal/adapters/fsys"]
  n3["internal/adapters/git"]
  n4["internal/adapters/mise"]
  n5["internal/adapters/shell"]
  n6["internal/app"]
  n7["internal/app/check"]
  n8["internal/app/gate"]
  n9["internal/domain"]
  n10["internal/domain/proof"]
  n1 --> n2
  n1 --> n3
  n1 --> n4
  n1 --> n5
  n1 --> n6
  n1 --> n7
  n1 --> n8
  n1 --> n9
  n3 --> n9
  n4 --> n8
  n5 --> n9
  n6 --> n9
  n7 --> n10
```

```mermaid
classDiagram
  class n1["internal/domain.Invocation"]
  class n2["internal/domain/proof.Proof"]
  class n3["internal/domain/proof.Verdict"]
```

### Laissé au constructeur

- La copie en direct de la sortie (tee vers le log).
- Le rangement du flag `--reuse-check` dans `internal/app/gate`, qui appelle `Verifier`.

## Critères d'acceptation

### CHK-001 — Une preuve valide passe la vérification
- **Étant donné** un dépôt propre dont `mise run check` réussit
- **Quand** `harness check run` puis `harness check verify` sont lancés
- **Alors**
  - `check run` se termine avec le code 0 et sa dernière ligne commence par `PROOF`
  - `check verify` imprime `PASS` en dernière ligne et sort avec le code 0
- **Frontière** : binaire `harness`

### CHK-002 — Une preuve faite sur un autre commit est refusée
- **Étant donné** une preuve valide, puis un nouveau commit
- **Quand** `harness check verify` est lancé
- **Alors**
  - la sortie contient `STALE`
  - la dernière ligne est `FAIL`, code 1
- **Frontière** : binaire `harness`
- **Cas réel** : implementer `8d8ebd9` du 2026-12-08, un `check` annoncé vert qui ne l'était pas

### CHK-003 — Un `check` qui échoue ne prouve rien
- **Étant donné** un dépôt propre dont `mise run check` échoue
- **Quand** `harness check run` puis `harness check verify` sont lancés
- **Alors**
  - `check run` sort avec le code du `check`
  - `check verify` imprime `CHECK FAILED` et `FAIL`, code 1
- **Frontière** : binaire `harness`

### CHK-004 — Un arbre modifié ne produit pas de preuve et en invalide une
- **Étant donné** un dépôt avec un fichier suivi modifié et non commité
- **Quand** `harness check run` est lancé
- **Alors**
  - `mise run check` n'est pas lancé
  - la sortie contient `DIRTY` et finit par `FAIL`, code 1
- **Et étant donné** une preuve valide, puis un fichier suivi modifié
- **Quand** `harness check verify` est lancé
- **Alors**
  - la sortie contient `DIRTY` et finit par `FAIL`, code 1
- **Frontière** : binaire `harness`

### CHK-005 — Une preuve faite contre une autre base de mutation est refusée
- **Étant donné** une preuve valide écrite avec `MUTATION_BASE=a`
- **Quand** `harness check verify --mutation-base b` est lancé
- **Alors**
  - la sortie contient `BASE`
  - la dernière ligne est `FAIL`, code 1
- **Frontière** : binaire `harness`

### CHK-006 — Un sous-agent ne peut pas écrire la preuve
- **Étant donné** le hook `harness hook agent-guard implementer`
- **Quand** il reçoit un Write sur `<repo>/.tdd/check-proof.json`, ou un Bash `echo '{}' > .tdd/check-proof.json`
- **Alors**
  - les deux appels sont refusés
  - le refus cite `harness check run`
- **Frontière** : `harness hook agent-guard`

### CHK-007 — Le gate de couverture réutilise les rapports d'un `check` prouvé
- **Étant donné** un dépôt dont la preuve vaut pour HEAD et dont le rapport de couverture est déjà écrit, et une tâche `--task` qui écrirait un fichier témoin si elle était lancée
- **Quand** `harness gate coverage --reuse-check --task test --coverage <rapport>` est lancé
- **Alors**
  - le fichier témoin n'existe pas
  - le verdict porte sur le rapport existant
- **Et étant donné** une preuve qui ne vaut pas pour HEAD
- **Quand** la même commande est lancée
- **Alors**
  - la sortie contient `ERROR: no valid check proof`
  - le code de sortie est 2
- **Frontière** : binaire `harness`
- **Cas réel** : session iam-core l. 3621 (« couverture calculée sur le rapport déjà produit »)

### CHK-008 — Un dossier hors git donne une erreur, pas une panique
- **Étant donné** un dossier qui n'est pas un dépôt git
- **Quand** `harness check run --repo <dossier>` est lancé
- **Alors**
  - la sortie contient `ERROR:` et finit par `FAIL`
  - le code de sortie est 2
  - la sortie ne contient pas `panic`
- **Frontière** : binaire `harness`
- **Cas réel** : revue de la tâche 3 du 2026-12-08, `harness check run --repo <dossier hors git>` sortait sur une trace de panique (`proof.Short`, SHA vide)

### CHK-009 — Le gate d'un service de monorepo trouve la preuve de la racine
- **Étant donné**
  - un dépôt dont un service vit dans le dossier `services/a`
  - une preuve valide écrite par `harness check run` à la racine du dépôt
  - le rapport de couverture du service déjà écrit
- **Quand** `harness gate coverage --reuse-check --repo <racine>/services/a --task test --coverage <rapport>` est lancé
- **Alors**
  - la sortie ne contient pas `no valid check proof`
  - le verdict porte sur le rapport existant
- **Frontière** : binaire `harness`
- **Cas réel** : `stacked-tdd-mr`, étape 4c, lance le gate d'un monorepo dossier par dossier (`--repo <worktree>/<folder>`), alors que `check run` écrit la preuve à la racine du worktree

### CHK-010 — Une preuve sans SHA donne une erreur, pas une panique
- **Étant donné** un dépôt dont `.tdd/check-proof.json` vaut `{}`
- **Quand** `harness check verify` est lancé
- **Alors**
  - la sortie finit par `FAIL`
  - le code de sortie est 1 ou 2
  - la sortie ne contient pas `panic`
- **Frontière** : binaire `harness`
- **Cas réel** : revue finale du 2026-12-08, `echo '{}' > .tdd/check-proof.json; harness check verify` sortait sur `panic: runtime error: slice bounds out of range [:7]`
