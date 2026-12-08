# Faux positifs des hooks de commit

## Intention

Lot 1 du rapport « Harnais : leçons d'iam-core » (artefact du 2026-12-08). Deux hooks refusent des commits légitimes. Chaque refus coûte au moins un tour, et parfois un contournement improvisé.

- `require-worktree` refuse `cd <worktree> && … git commit` lancé depuis le clone principal : il ne lit que `git -C`. Cas réels : session iam-core `f1669ee1`, l. 1353 et 1368 ; neon-drifters, 12 refus dans 3 sessions, tous de la forme `cd …/.claude/worktrees/runs-on-t2 && … git commit`.
- `tooling-guard` audite le worktree. Une tâche mise non suivie, laissée par un autre agent dans le même worktree, ainsi que le `MISE.md` qu'elle rend périmé, bloquent un commit qui n'y touche pas. Cas réel : session iam-core, l. 3433 (« MISSING mise.toml: mise-tasks/test/api is not tracked by git »), plus 5 refus du même ordre dans les sous-agents. L'orchestrateur a dû contourner par un `git stash`.

## Objectifs

- `require-worktree` juge un commit dans le dossier où il s'exécute vraiment : `cd` et `pushd` qui le précèdent, sous-shells compris, puis `-C`.
- `tooling-guard` juge ce que le commit contiendra, c'est-à-dire l'index, et non les fichiers du worktree.

## Non-objectifs

- Voir l'effet d'un `git add` écrit dans la même commande que le `git commit` : le hook juge avant qu'il ne s'exécute.
- Changer les règles de l'audit (`harness local tooling`) ou sa sortie quand on le lance à la main.

## Anti-objectifs

- Laisser passer un commit qui part du clone principal, quelle que soit la forme de la commande.
- Laisser passer un commit `feat` dans un dépôt dont l'index n'est pas outillé.

## Approches

Pour `require-worktree`, une seule voie raisonnable : le calcul du dossier effectif existe déjà dans `tooling-guard` (`commits`, `currentDir`, `cdTarget`, `internal/app/toolingguard.go:74-118`). On le partage entre les deux hooks.

Pour `tooling-guard`, trois approches ont été comparées :

1. **Auditer une copie de l'index** (choisie par Arnaud). On exporte l'index dans un dossier temporaire et on l'audite. C'est exactement le contenu du commit, au `git add` de la même commande près. Coût mesuré : 0,16 s pour les 976 fichiers d'iam-core.
2. Auditer HEAD. Le coût est le même, mais un commit qui casse l'outillage passe, et la faute n'apparaît qu'au commit suivant.
3. Ignorer les tâches non suivies. Le `MISE.md` rendu périmé par ce même fichier bloque encore, donc c'est une correction partielle.

## Conception

- **Dossier effectif d'un commit.** La fonction qui liste les `git commit` d'un appel Bash, chacun avec son dossier (`cd`/`pushd` par scope, puis `-C`), passe dans `internal/app/hooks.go`. `ToolingGuard` et `RequireWorktree` l'utilisent tous les deux. `gitCalls` reste en place pour `agentguard` (`push`, où le dossier ne compte pas).
- **Audit de l'index.** `tooling-guard` audite un instantané de l'index du dépôt et non son worktree. Un port `Snapshot` (adaptateur git) exporte l'index (`git checkout-index -a --prefix=<tmp>/`) dans un dossier temporaire que l'audit sait lire. Les fichiers exportés y sont tous suivis par git. Le dossier est supprimé après l'appel. Si l'export échoue, l'audit compte comme échoué, avec l'erreur comme seule ligne MISSING (comportement actuel d'un audit qui ne peut pas tourner).
- Le refus continue de citer les lignes MISSING et la commande `harness local tooling --repo <racine>` du vrai dépôt, pas du dossier temporaire.

## Diagramme

```mermaid
flowchart TD
    main["harness/cmd/harness"]
    app["harness/internal/app"]
    domain["harness/internal/domain"]
    git["harness/internal/adapters/git"]
    main --> app
    main --> git
    app --> domain
    git --> domain
```

```mermaid
classDiagram
    class ToolingGuard
    class RequireWorktree
    class Snapshot
    class Auditor
    class Invocation
    ToolingGuard --> Snapshot
    ToolingGuard --> Auditor
    ToolingGuard --> Invocation
    RequireWorktree --> Invocation
```

### Laissé au constructeur

- Comment l'instantané est rendu lisible par l'audit : `git init` plus `git add -A` dans le dossier temporaire, ou lecture des fichiers suivis depuis le vrai dépôt. Contrainte : `mise` doit faire confiance à la configuration du dossier temporaire sans toucher la liste de confiance du poste. Voir `harness/acceptance/tooling_trust_test.go`.
- Le nom et la place du helper partagé dans `internal/app`.

## Critères d'acceptation

### HFP-001 — Un commit précédé d'un `cd` vers un worktree passe
- **Étant donné** un dépôt et un worktree lié sous `<clone>/.claude/worktrees/<nom>`, et un appel Bash dont le dossier courant est le clone principal
- **Quand** l'appel est `cd <worktree> && git commit -m "fix: x"`
- **Alors**
  - le commit est autorisé
- **Frontière** : `harness hook require-worktree`
- **Cas réel** : session iam-core `f1669ee1`, l. 1353 ; neon-drifters, `cd …/.claude/worktrees/runs-on-t2 && … git commit`

### HFP-002 — Un commit précédé d'un `cd` vers le clone principal reste refusé
- **Étant donné** le même dépôt, et un appel Bash dont le dossier courant est le worktree lié
- **Quand** l'appel est `cd <clone> && git commit -m "fix: x"`
- **Alors**
  - le commit est refusé
  - le refus nomme le clone principal
- **Frontière** : `harness hook require-worktree`

### HFP-003 — Les fichiers non suivis du worktree ne bloquent pas un commit
- **Étant donné** un dépôt outillé (`harness local tooling` PASS sur HEAD), auquel le worktree ajoute un fichier de tâche non suivi `mise-tasks/test/api`
- **Quand** l'appel est `git commit -m "test(x): acceptance"`
- **Alors**
  - le commit est autorisé
- **Frontière** : `harness hook tooling-guard`
- **Cas réel** : session iam-core `f1669ee1`, l. 3433

### HFP-004 — Un index non outillé reste refusé
- **Étant donné** un dépôt outillé sur HEAD, dont l'index contient en plus (indexée, pas encore commitée) une modification de `mise.toml` qui y définit une tâche lançant une commande, donc hors `mise-tasks/`
- **Quand** l'appel est `git commit -m "feat(x): y"`
- **Alors**
  - le commit est refusé
  - le refus cite la ligne MISSING de cette tâche
  - le refus cite `harness local tooling --repo <racine du dépôt>`
- **Frontière** : `harness hook tooling-guard`
