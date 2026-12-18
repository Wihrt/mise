# Stacks Compose indépendantes

## Intention

Deux stacks Docker lancées par deux agents, ou par un agent et Arnaud, ne doivent jamais se gêner (demande d'Arnaud, 2026-12-18) : pas de nom de conteneur fixe, et un nom de projet tiré du dossier.

État au 2026-12-18 :

- Les tests suivent déjà la règle, mais par un texte de skill seulement : un projet `<repo>-<job ou pid>-<aléa>` et `APP_PORT=0` (`claude/skills/compose-dev/SKILL.md:37-45`).
- `mise run dev` est `docker compose up --build --watch` (`compose-dev/SKILL.md:23`), sans `-p` ni `APP_PORT`. Aucun gabarit de cette tâche n'existe sous `claude/skills/repo-tooling/templates/`.
- Le port hôte des gabarits est `"${APP_PORT:-8080}:${PORT:-8080}"` (`templates/compose.go.yaml:16`, `templates/compose.py.yaml:16`) : deux worktrees qui lancent `dev` demandent tous deux 8080.
- Sans `-p`, Compose nomme le projet d'après le dossier courant. Un worktree `<dépôt>/.claude/worktrees/<nom>` donne le projet `<nom>` : deux dépôts avec un worktree du même nom partagent un projet.
- Aucun hook, audit ou lint ne lit `container_name`, `name:` ou les ports.

## Objectifs

- Le nom de projet Compose d'un dossier de travail est calculé, stable et propre à ce dossier : `<dépôt>-<worktree>`.
- `mise run dev` et les tests utilisent ce nom, et un port hôte libre.
- L'audit d'outillage refuse un fichier Compose qui fixe un nom de conteneur, un nom de projet ou un port hôte.

## Non-objectifs

- Refuser un `name:` fixe sur un réseau ou un volume : aucun dépôt réel n'en porte aujourd'hui.
- Juger les `docker run` écrits à la main dans un test.
- Sérialiser les stacks Docker par un verrou.

## Anti-objectifs

- Un nom de projet qui change d'une session à l'autre dans le même dossier : `docker compose down` ne retrouverait plus la stack.
- Deux suites de tests du même worktree qui partagent un projet : `check` peut les lancer en parallèle.

## Approches

1. **Règle outillée** (choisie par Arnaud, option D1). Le harnais calcule le nom, les gabarits l'utilisent, l'audit refuse les noms fixes.
2. Texte seul dans `compose-dev`. Écartée : une convention que rien ne tient.

Pour le calcul du nom, deux voies :

1. Une ligne de bash dans chaque tâche (`basename` de deux chemins, mise en minuscules). Écartée : c'est un script qui calcule un résultat, donc il sort de bash (règle de `CLAUDE.md`).
2. **Une sous-commande du harnais** (retenue), testée, appelée par les tâches et par les aides de test.

## Conception

- **Nom de projet.** `harness local compose-project [--repo <dossier>]` imprime une ligne. Dans un worktree lié : `<nom du dossier du clone principal>-<nom du dossier du worktree>`. Dans le clone principal : `<nom du dossier du clone>`. Le résultat est en minuscules, et tout caractère hors `a-z`, `0-9`, `-` et `_` devient `-` (Compose n'accepte que ces caractères et exige une lettre ou un chiffre en tête). Hors d'un dépôt git : erreur, code 2.
- **Tâche `dev`.** Un gabarit `templates/mise-tasks/dev` lance la stack sous ce nom de projet avec `APP_PORT=0`, et affiche l'adresse de l'application une fois le port connu.
- **Tests.** L'aide de test préfixe son projet par ce nom et garde un suffixe par exécution : `"$(harness local compose-project)-${CI_JOB_ID:-$$}-$RANDOM"`. `compose-dev` est mis à jour dans ce sens.
- **Audit.** Quand un fichier `compose*.yaml` suivi par git est à la racine du dépôt ou d'un service, `harness local tooling` émet une ligne `MISSING` pour chacun des cas suivants :
  - un service déclare `container_name` ;
  - le fichier déclare `name:` au premier niveau ;
  - un service publie un port dont la partie hôte est un nombre écrit en dur (forme courte `"8080:8080"` ou forme longue `published: 8080`). La partie hôte attendue est absente ou tirée d'une variable.
- **Skills.** `repo-tooling` (ligne des tâches Compose) et `compose-dev` décrivent la tâche `dev` et le nom de projet tels que livrés. La mention « unverified » de `compose-dev` ne tombe que pour ce qui aura été vu tourner.

## Diagramme

```mermaid
flowchart TD
    main["harness/cmd/harness"]
    app["harness/internal/app"]
    domain["harness/internal/domain"]
    git["harness/internal/adapters/git"]
    repofiles["harness/internal/adapters/repofiles"]
    main --> app
    main --> git
    main --> repofiles
    app --> domain
    git --> domain
    repofiles --> domain
```

```mermaid
classDiagram
    class ComposeProject
    class ComposeFile
    class Audit
    class Toplevel
    ComposeProject --> Toplevel
    Audit --> ComposeFile
```

### Laissé au constructeur

- La forme exacte de la tâche `dev` : `up --build --watch` au premier plan avec l'adresse lue à côté, ou `up -d --wait` puis `watch`. Contrainte : l'adresse s'affiche, et `Ctrl-C` arrête la stack.
- Le paquet du domaine qui porte la règle d'audit, et l'adaptateur qui lit le YAML.
- La vérification à la main de `mise run dev` dans deux worktrees à la fois (Docker 29.1.3 et Compose 2.40.3 sont sur le poste), à rapporter dans la merge request : la section watch n'a pas de critère (`compose-dev`, « Checks »).

## Critères d'acceptation

### CMP-001 — Le nom de projet d'un worktree lié porte le dépôt et le worktree
- **Étant donné** un clone dans un dossier `Mon.Depot` et un worktree lié sous `Mon.Depot/.claude/worktrees/lot-a`
- **Quand** `harness local compose-project` est lancé dans le worktree
- **Alors**
  - la sortie est `mon-depot-lot-a`
  - le code de sortie est 0
- **Frontière** : `harness local compose-project`

### CMP-002 — Deux dépôts avec un worktree du même nom ont deux noms de projet
- **Étant donné** deux clones `alpha` et `beta`, chacun avec un worktree lié nommé `fix`
- **Quand** `harness local compose-project` est lancé dans chaque worktree
- **Alors**
  - les deux sorties diffèrent
- **Frontière** : `harness local compose-project`

### CMP-003 — Le nom de projet du clone principal est celui de son dossier
- **Étant donné** un clone dans un dossier `alpha`, sans worktree lié
- **Quand** `harness local compose-project --repo <clone>` est lancé depuis un autre dossier
- **Alors**
  - la sortie est `alpha`
- **Frontière** : `harness local compose-project`

### CMP-004 — L'audit refuse un nom de conteneur fixe
- **Étant donné** un dépôt qui passe l'audit, dont le `compose.yaml` reçoit `container_name: app` sur un service
- **Quand** `harness local tooling` est lancé
- **Alors**
  - une ligne `MISSING` nomme `compose.yaml` et `container_name`
  - le code de sortie n'est pas 0
- **Frontière** : `harness local tooling`

### CMP-005 — L'audit refuse un nom de projet fixe
- **Étant donné** un dépôt qui passe l'audit, dont le `compose.yaml` reçoit `name: app` au premier niveau
- **Quand** `harness local tooling` est lancé
- **Alors**
  - une ligne `MISSING` nomme `compose.yaml` et `name`
  - le code de sortie n'est pas 0
- **Frontière** : `harness local tooling`

### CMP-006 — L'audit refuse un port hôte écrit en dur
- **Étant donné** un dépôt qui passe l'audit, dont un service de `compose.yaml` publie `"8080:8080"`
- **Quand** `harness local tooling` est lancé
- **Alors**
  - une ligne `MISSING` nomme `compose.yaml` et le port `8080`
  - le code de sortie n'est pas 0
- **Frontière** : `harness local tooling`

### CMP-007 — Les gabarits Compose passent l'audit
- **Étant donné** un dépôt construit depuis les gabarits, avec `templates/compose.go.yaml` ou `templates/compose.py.yaml` copié en `compose.yaml`
- **Quand** `harness local tooling` est lancé
- **Alors**
  - aucune ligne `MISSING` ne nomme `compose.yaml`
- **Frontière** : `harness local tooling`
- **Profils** : gabarit Go, gabarit Python
