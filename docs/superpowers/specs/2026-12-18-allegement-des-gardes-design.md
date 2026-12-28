# Allègement des gardes

## Intention

Le harnais bride les agents plus qu'il ne faut (constat d'Arnaud, 2026-12-18, artefact « Harness : contraintes des agents, stacks Docker, tests de mutation »). Les gardes qui protègent une action irréversible ne sont pas en cause. Quatre sources de bridage le sont :

- deux règles de `claude/CLAUDE.md`, appliquées à la lettre par le modèle : la ligne 28 pousse à déléguer toute tâche, la ligne 34 impose brainstorming, spec et plan à une simple question ;
- `shell-guard`, qui refuse `bash -c CHAÎNE` même quand la chaîne est un littéral lisible ;
- `tooling-guard`, qui refuse les commits de tout dépôt non outillé, y compris un fork, le dépôt d'un tiers ou un essai jetable ;
- `config-guard`, qui demande confirmation à chaque écriture de `mise.toml`, `stack.toml` ou `pyproject.toml`, création comprise.

Décision d'architecture : ADR 0015.

## Objectifs

- Une question, une lecture ou un audit se traite sans sous-agent imposé ni cycle spec et plan.
- Une commande sous `bash -c '…'` ou `sh -c '…'` passe quand la commande qu'elle contient passerait seule.
- Une chaîne que les gardes ne peuvent pas lire est soumise à Arnaud au lieu d'être refusée.
- La mise en place d'un dépôt (création des fichiers de configuration) ne déclenche aucune demande.
- La règle d'outillage ne s'impose que dans un dépôt qui s'est déclaré par un `stack.toml`.

## Non-objectifs

- Retirer `tooling-guard` des dépôts qui ont un `stack.toml`. Le hook `commit-msg` ne porte pas la règle d'outillage : `mise-tasks/hook/commit-msg` ne lance que `cog verify`. Ce retrait attend la livraison de la spec `claude/docs/specs/2026-12-10-regles-hors-de-claude-design.md`.
- Lire une variable dont la valeur est calculée (substitution de commande, lecture d'un fichier) ou vient de l'environnement de la session : le hook n'exécute rien, il ne lit que le texte de l'appel.
- Lire une chaîne passée à un shell derrière un lanceur (`uv run bash -c …`, `xargs sh -c …`) : ces formes restent refusées.
- Toucher à RTK (réécriture des commandes, limite de 350 lignes).
- Journaliser les refus des hooks.

## Anti-objectifs

- Qu'une commande refusée par `never-merge`, `cluster-guard` ou `git-bypass-guard` passe parce qu'elle est écrite dans la chaîne d'un `bash -c`.
- Qu'un fichier de configuration de linter, de couverture, de mutation ou de CI déjà présent soit modifié sans demande.

## Approches

`shell-guard` :

1. Le passer en conseil (choix initial d'Arnaud, option C2). Écartée à l'écriture : `bash -c 'gh pr merge 12'` échapperait à `never-merge`.
2. **Lire la chaîne, et demander quand elle est illisible** (retenue, confirmée par Arnaud le 2026-12-18). L'analyseur traite la chaîne comme une commande et tous les gardes la jugent. Une variable est lue quand l'appel lui-même lui donne sa valeur (idée d'Arnaud : savoir ce qui sera lancé). La chaîne qui reste illisible est soumise à Arnaud.
3. Ne rien changer.

`tooling-guard` (choix d'Arnaud, 2026-12-18) :

1. Demander au lieu de refuser. Écartée : la demande revient à chaque commit d'un dépôt non outillé.
2. **Adhésion par dépôt** (retenue) : le garde ne refuse que dans un dépôt qui a un `stack.toml` ; ailleurs il conseille.
3. Les deux. Écartée : le garde ne refuserait plus jamais seul.

`config-guard` :

1. Le retirer.
2. **Restreindre** (retenue) : pas de demande pour une création, ni pour les fichiers que l'audit d'outillage juge à chaque commit.

`CLAUDE.md` : une seule voie, réécrire les deux lignes pour qu'elles portent leur périmètre.

## Conception

- **`claude/CLAUDE.md`, ligne 28.** Devient : « Delegate work that splits into independent pieces large enough to repay a sub-agent's start-up reading (a sweep over many files or repos, separate research questions, a plan task), and run those in parallel. Do a lookup or a handful of tool calls yourself. »
- **`claude/CLAUDE.md`, ligne 34.** Devient : « A change to a repository goes through superpowers: brainstorming, spec, `superpowers:writing-plans`, then execution. A question, a read-only investigation or an audit needs none of it: answer from the facts. »
- Ces deux lignes sont du texte : elles n'ont pas de critère, et `harness lint claude` continue de passer.
- **Chaîne littérale.** Quand une commande simple est un shell (`bash`, `sh`, `dash`, `zsh`) appelé avec `-c` et que l'argument qui suit est un mot sans expansion (ni variable, ni substitution de commande, ni arithmétique), l'analyseur analyse ce mot comme une commande et rend ses invocations avec celles de l'appel. La descente est bornée comme les autres récursions du domaine (`maxDepth`). `shell-guard` ne refuse pas l'appel dont la chaîne a été lue.
- **Variable donnée par l'appel.** Quand l'argument de `-c` est une seule variable (`"$CMD"`), et que l'appel contient avant lui une affectation de cette variable, une seule, dont la valeur est un mot sans expansion (`CMD='go test ./...'; bash -c "$CMD"`), l'analyseur lit cette valeur comme la chaîne. Deux affectations, une valeur calculée ou aucune affectation : la chaîne est illisible.
- **Barre oblique inverse.** Une chaîne, ou la valeur d'une variable, qui contient une barre oblique inverse n'est pas lue : l'analyseur ne rend pas le mot tel que le shell enfant le verra (`bash -c "g\h pr merge 12"` lance `gh`, relevé du 2026-12-18). Elle est illisible.
- **Arguments après la chaîne.** Quand un mot suit la chaîne (`bash -c '$1 pr merge 1' x gh`), la chaîne n'est pas lue : ses paramètres positionnels changent ce qu'elle lance (relevé du 2026-12-18). Elle est illisible.
- **Variable nommée ailleurs.** Une variable n'est lue que si son nom n'apparaît, dans tout l'appel, qu'à son affectation et à son emploi après `-c`. Toute autre apparition du nom (`read CMD`, `declare CMD=…`, `for CMD in …`, `printf -v CMD`, relevés du 2026-12-18) rend la chaîne illisible.
- **Chaîne illisible.** `shell-guard` rend une demande de confirmation qui cite l'appel et dit que les gardes ne peuvent pas lire la chaîne. Les autres formes (`eval`, tube vers `sh`, shell interactif, lanceurs) gardent leur refus et leur message.
- **`tooling-guard`.** Avant d'auditer, le garde regarde si l'index du dépôt contient `stack.toml` à sa racine. Sans lui, le commit passe avec un conseil qui nomme la skill `repo-init` ; l'audit n'est pas lancé. Avec lui, rien ne change (`OUT-008`, `OUT-009`).
- **`config-guard`.** `mise.toml`, `.mise.toml`, `mise.*.toml` et `stack.toml` sortent de `qualityNames`. Pour les fichiers restants, la politique ne demande que si le fichier existe déjà ; elle reçoit pour cela un port de lecture du disque.

## Diagramme

```mermaid
flowchart TD
    main["harness/cmd/harness"]
    app["harness/internal/app"]
    domain["harness/internal/domain"]
    shell["harness/internal/adapters/shell"]
    fsys["harness/internal/adapters/fsys"]
    main --> app
    main --> shell
    main --> fsys
    app --> domain
    shell --> domain
```

```mermaid
classDiagram
    class ShellGuard
    class ConfigGuard
    class ToolingGuard
    class IndexSnapshot
    class CommandParser
    class Invocation
    class Existence
    ShellGuard --> CommandParser
    ShellGuard --> Invocation
    ConfigGuard --> Existence
    ToolingGuard --> IndexSnapshot
```

### Laissé au constructeur

- Où marquer qu'une chaîne a été lue : un champ de `Invocation`, ou le retrait du mot du shell de la liste rendue.
- Le nom du port d'existence et l'adaptateur qui le sert.
- La mise à jour des critères `CFG-001` et `CFG-002` dans `TESTS.md` si leurs exemples citent `mise.toml`.
- La mise à jour de l'état de départ de `OUT-008` et `OUT-009` : leur dépôt doit contenir un `stack.toml`.
- Le texte du conseil de `tooling-guard`.

## Critères d'acceptation

### ALG-001 — Une chaîne littérale passe quand sa commande passerait seule
- **Étant donné** un appel Bash dans un worktree lié
- **Quand** l'appel est `bash -c 'go test ./...'`
- **Alors**
  - l'appel est autorisé
- **Frontière** : `harness hook shell-guard`

### ALG-002 — Une fusion écrite dans une chaîne littérale reste refusée
- **Étant donné** un appel Bash dans un dépôt dont l'origine est sur GitHub
- **Quand** l'appel est `bash -c 'gh pr merge 12'`
- **Alors**
  - l'appel est refusé
- **Frontière** : `harness hook never-merge`

### ALG-003 — Un contournement des hooks git écrit dans une chaîne littérale reste refusé
- **Étant donné** un appel Bash dans un worktree lié
- **Quand** l'appel est `sh -c 'git commit --no-verify -m x'`
- **Alors**
  - l'appel est refusé
- **Frontière** : `harness hook git-bypass-guard`

### ALG-004 — Une chaîne illisible est soumise à confirmation
- **Étant donné** un appel Bash dans un worktree lié
- **Quand** l'appel est `bash -c "$CMD"`, ou `CMD="$(cat plan.txt)"; bash -c "$CMD"`
- **Alors**
  - une confirmation est demandée
  - la demande dit que les gardes ne peuvent pas lire la chaîne
- **Frontière** : `harness hook shell-guard`

### ALG-005 — Créer un fichier de configuration ne demande rien
- **Étant donné** un dépôt sans `pyproject.toml`
- **Quand** l'outil Write écrit `pyproject.toml`
- **Alors**
  - l'écriture est autorisée sans demande
- **Frontière** : `harness hook config-guard`

### ALG-006 — Modifier `mise.toml` ou `stack.toml` ne demande rien
- **Étant donné** un dépôt qui contient `mise.toml` et `stack.toml`
- **Quand** l'outil Edit modifie l'un des deux
- **Alors**
  - l'écriture est autorisée sans demande
- **Frontière** : `harness hook config-guard`

### ALG-007 — Modifier une configuration de linter existante demande toujours
- **Étant donné** un dépôt qui contient `.golangci.yml` et `pyproject.toml`
- **Quand** l'outil Edit modifie l'un des deux
- **Alors**
  - une confirmation est demandée
  - la demande nomme le fichier
- **Frontière** : `harness hook config-guard`

### ALG-008 — Une variable donnée par l'appel est lue
- **Étant donné** un appel Bash dans un worktree lié
- **Quand** l'appel est `CMD='go test ./...'; bash -c "$CMD"`
- **Alors**
  - l'appel est autorisé sans demande
- **Frontière** : `harness hook shell-guard`

### ALG-009 — Une fusion passée par une variable reste refusée
- **Étant donné** un appel Bash dans un dépôt dont l'origine est sur GitHub
- **Quand** l'appel est `CMD='gh pr merge 12'; bash -c "$CMD"`
- **Alors**
  - l'appel est refusé
- **Frontière** : `harness hook never-merge`

### ALG-010 — Une variable affectée deux fois est illisible
- **Étant donné** un appel Bash dans un worktree lié
- **Quand** l'appel est `CMD='go vet ./...'; CMD='go test ./...'; bash -c "$CMD"`
- **Alors**
  - une confirmation est demandée
- **Frontière** : `harness hook shell-guard`

### ALG-011 — Sans `stack.toml`, la règle d'outillage conseille
- **Étant donné** un dépôt git sans `stack.toml` dont l'audit d'outillage est `FAIL`
- **Quand** l'appel est `git commit -m "feat: x"`
- **Alors**
  - l'appel est autorisé
  - un conseil nomme `repo-init`
- **Frontière** : `harness hook tooling-guard`

### ALG-012 — Avec `stack.toml`, la règle d'outillage refuse toujours
- **Étant donné** un dépôt git dont l'index contient `stack.toml` et dont l'audit d'outillage est `FAIL`
- **Quand** l'appel est `git commit -m "feat: x"`
- **Alors**
  - l'appel est refusé
  - le refus cite une exigence manquante
- **Frontière** : `harness hook tooling-guard`
