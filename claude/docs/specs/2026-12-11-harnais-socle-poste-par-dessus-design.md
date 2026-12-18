# Le harnais est le socle, le poste s'ajoute par-dessus

Date : 2026-12-11 · ADR : `docs/adr/0013-le-harnais-est-le-socle-le-poste-s-ajoute-par-dessus.md`

## Intention

Ce dépôt sert deux usages distincts : amorcer le poste d'un humain, et poser le harnais d'un agent (binaire `harness`, hooks, skills, règles). Aujourd'hui ils sont mêlés dans `config.toml`, et l'image agent part du poste pour en retirer des morceaux. Ce chantier les sépare, dans le même dépôt :

- le harnais devient une configuration à part, qui se pose seule ;
- le poste est cette configuration plus le reste ;
- l'image agent ne contient que le harnais et `mise`. Les outils d'un projet sont à la charge du dépôt du projet, par son `mise.toml`.

## Objectifs

- Une machine qui ne reçoit que la partie harnais a les hooks, les skills, les agents, `CLAUDE.md`, le binaire `harness` et les outils que les règles appellent.
- Le poste garde exactement ce qu'il a aujourd'hui.
- Un outil ajouté au poste n'entre pas dans l'image agent sans qu'on le décide.
- L'image agent tourne sur Alpine.

## Non-objectifs

- Scinder le dépôt en deux.
- Publier l'image sur un registre.
- Changer la façon dont ce dépôt se développe lui-même (ses tâches, sa CI).

## Anti-objectifs

- Une liste d'exclusions à tenir à jour (`disable_tools`).
- Un outil de projet préinstallé dans l'image « au cas où » : un dépôt qui s'appuie sur l'image pour un outil qu'il ne déclare pas doit échouer.

## Ce que les essais ont établi

Essais du 2026-12-11, mise 2026.12.6.

- **`conf.d/`.** Un `conf.d/harness.toml` dans le dossier de configuration global est chargé à côté de `config.toml` : `[tools]`, `[env]` et `[dotfiles]` sont pris en compte. Sans `config.toml`, il s'applique seul.
- **Priorité.** Sur une même clé (`[dotfiles]`, `[env]`), `config.toml` l'emporte sur `conf.d/harness.toml`.
- **Chemins.** La `source` d'un dotfile se résout depuis le dossier du fichier qui la déclare : `../claude/...` depuis `conf.d/`.
- **Alpine 3.23.** `mise` et Claude Code ont un binaire musl. Sur les 45 outils du profil agent d'alors, 40 s'installent et démarrent tels quels. `python` demande `all_compile = false`. `tilt` demande `gcompat`. `sofka` ne démarre pas.
- **Semble.** `semble` 0.9.0 dépend de `semble-grammars`, publié seulement en wheels glibc, macOS et Windows, sans archive source : il ne s'installe pas sur Alpine.
- **Image de la PR 201.** L'image Debian complète se construit en CI et pèse 1,6 Go.

Non établi : Claude Code lancé dans l'image avec une vraie clé ; l'effet des imports `@RTK.md` et `@local/CLAUDE.md` de `CLAUDE.md` quand ces fichiers manquent.

## Conception

### Deux fichiers, un sens de dépendance

| Fichier | Usage | Contenu |
|---|---|---|
| `conf.d/harness.toml` | harnais | outils que les règles appellent ; liens vers `~/.claude` (`CLAUDE.md`, `agents`, un lien par skill, `settings.json`) ; ligne `.claude/worktrees/` de l'ignore git global |
| `config.toml` | poste | tout le reste : outils humains et outils de projet, `[env]`, `[bootstrap.packages]`, rtk, fnox, Semble, et le `settings.json` du poste |

Le poste charge les deux. Une machine d'agent ne reçoit que le premier.

Le profil `config.agent.toml` disparaît : plus de `MISE_ENV`, plus de liste d'exclusions.

### Les outils du harnais

`claude`, `github-cli`, `glab`, `jq`, `adr-tools`. Ce sont ceux que `CLAUDE.md`, les skills et les hooks appellent quel que soit le projet. Le binaire `harness` s'y ajoute.

Semble est un outil du poste (décision d'Arnaud, 2026-12-11) : il reste dans `config.toml`, avec son serveur MCP déclaré par `tasks/bootstrap`. Sans Semble, `python` et `uv` n'ont plus de raison d'être dans le harnais.

`prek`, les linters, `go`, `helm` et les autres sont des outils de projet : chaque dépôt les déclare.

`kubernetes-mcp-server` reste un outil du poste, lancé en local par Claude Code (STDIO). Un agent en image ne l'embarque pas : il joint un serveur hors de l'image, en HTTP, par une URL que son environnement déclare (décision d'Arnaud, 2026-12-11). Les identifiants du cluster restent ainsi hors de la sandbox. Le binaire a les deux modes (`kubernetes-mcp-server --help`, v0.2.0).

### Deux `settings.json`

- `claude/settings.harness.json` (l'actuel `settings.agent.json`, renommé) : hooks du harnais et `permissions.deny`. `conf.d/harness.toml` le lie à `~/.claude/settings.json`.
- `claude/settings.json` : celui du poste, avec le proxy rtk et les préférences. `config.toml` déclare la même clé et l'emporte.

Les hooks du harnais et `permissions.deny` doivent rester identiques dans les deux fichiers : un test le tient.

### La note de recherche se tait sans Semble

Le hook `search-hint` conseille `semble search`. Sur une machine sans Semble, cette note envoie l'agent vers une commande absente. Le hook ne l'émet plus quand `semble` n'est pas sur le `PATH`. La règle de `CLAUDE.md` prévoit déjà le repli sur grep.

### `harness lint claude` lit le bon fichier

Ce lint exige une entrée `[dotfiles]` par skill et l'existence de chaque source ; il lit `config.toml` (`harness/internal/app/lint/claude.go:40`). Les entrées des skills passent dans `conf.d/harness.toml` : le lint y cherche les skills, et vérifie les sources des deux fichiers, chacune depuis le dossier de son fichier.

### L'image

`docker/agent/Dockerfile`, en deux étapes :

1. **Construction** : compile `harness` depuis le commit (Go statique).
2. **Image** : Alpine épinglée par condensat ; `bash`, `git`, `curl`, `ca-certificates`, `openssh-client` ; utilisateur non root ; `mise` ; `conf.d/harness.toml` et `claude/` copiés dans `~/.config/mise` ; `mise bootstrap --yes --skip packages` ; le binaire `harness` dans `~/.local/bin` ; `git` authentifié par `gh` ; point d'entrée `claude`.

`config.toml`, `tasks/`, `rtk/` ne sont pas copiés.

Un dépôt monté dans `/workspace` installe ses propres outils par `mise install`. Cela demande du réseau, et un `GITHUB_TOKEN` pour les outils `github:`.

### Ce qui change dans ce dépôt

- `config.toml` perd les outils et les liens du harnais ; `conf.d/harness.toml` les reçoit.
- `config.agent.toml` est supprimé ; `claude/settings.agent.json` devient `claude/settings.harness.json`.
- `docker/agent/Dockerfile`, `.github/workflows/agent-image.yml` et la section du `README.md` sont réécrits.
- Les tests `AGT-001` à `AGT-004` de `.config/tests/dotfiles.bats` sont remplacés par ceux des critères ci-dessous.
- Le paragraphe « Sandbox » de `2026-12-10-regles-hors-de-claude-design.md` est mis à jour.

## Migration

Sur un poste déjà amorcé : `git pull`, puis `mise bootstrap`. Les liens pointent vers les mêmes cibles, sauf `~/.claude/settings.json` qui garde celle du poste. Rien à supprimer à la main.

## Risques

- **Dérive des deux `settings.json`.** Tenue par le test de parité (SEP-003).
- **Premier démarrage lent.** Un conteneur neuf installe les outils du projet. Un volume sur le cache de mise l'évite ; hors périmètre.
- **Versions `latest` du harnais.** L'image fige les versions du jour du build ; Renovate ne les suit pas.
- **Skill qui appelle un outil du poste.** Un skill peut citer un outil absent de l'image (Semble, `kubectl`). L'outil de projet vient du dépôt ; pour Semble, le repli sur grep est écrit.

## Hors périmètre

- Publication de l'image et son déclencheur.
- Volume de cache pour mise dans le conteneur.
- Les hooks `rtk hook claude` sans proxy.
- D'autres agents que Claude Code.
- L'hébergement et la protection du serveur MCP Kubernetes joint en HTTP, et sa déclaration à Claude Code (non essayée).

## Questions ouvertes

1. Le catalogue du harnais ne voit un `Dockerfile` qu'à la racine : l'image agent échappe aux besoins `docker` (trivy, `test:container`). La déplacer à la racine les lui applique, mais fait de ce dépôt une « application conteneurisée » pour l'audit. Recommandation : la laisser sous `docker/agent/` et garder la vérification du workflow.
2. `herdr` : laissé au poste, usage non établi.

## Diagramme

```mermaid
flowchart LR
  n1["cmd/harness"]
  n2["internal/app"]
  n3["internal/app/lint"]
  n4["internal/domain"]
  n1 --> n2
  n1 --> n3
  n1 --> n4
  n2 --> n4
  n3 --> n4
```

### Laissé au constructeur

- Par où `search-hint` apprend que `semble` est installé (port et adaptateur, nom du paquet d'adaptateur).
- Le découpage des étapes du `Dockerfile`, tant que la frontière des critères tient.

## Critères d'acceptation

### SEP-001 — La partie harnais se pose seule
- **Étant donné** un `HOME` jetable dont le dossier de configuration de mise ne contient que `conf.d/harness.toml` et `claude/`
- **Quand** on lance `mise dot apply`
- **Alors**
  - `~/.claude/settings.json` porte les hooks du harnais
  - `~/.claude/settings.json` ne porte pas `ANTHROPIC_BASE_URL`
  - chaque dossier de `claude/skills` a son lien sous `~/.claude/skills`
  - `~/.claude/CLAUDE.md` et `~/.claude/agents` existent
  - ni `~/.claude/RTK.md` ni `~/.config/rtk` n'existent
  - les fichiers que charge mise (`mise config ls`) ne déclarent aucun outil absent de `conf.d/harness.toml`
- **Frontière** : `mise` sur un `HOME` jetable
- **Remplace** : AGT-001, AGT-004

### SEP-002 — Le poste garde ce qu'il avait
- **Étant donné** un `HOME` jetable dont le dossier de configuration de mise est ce dépôt entier
- **Quand** on lance `mise dot apply`
- **Alors**
  - `~/.claude/settings.json` est celui du poste (il porte `ANTHROPIC_BASE_URL`)
  - `~/.claude/RTK.md` et `~/.config/rtk/config.toml` existent
  - chaque dossier de `claude/skills` a son lien sous `~/.claude/skills`
  - les fichiers que charge mise (`mise config ls`) déclarent chaque outil des deux fichiers
- **Frontière** : `mise` sur un `HOME` jetable
- **Remplace** : AGT-002

### SEP-003 — Les deux `settings.json` portent les mêmes gardes
- **Étant donné** `claude/settings.json` et `claude/settings.harness.json`
- **Quand** on compare leurs hooks `harness hook …` et leur `permissions.deny`
- **Alors**
  - les hooks du harnais sont les mêmes, événement par événement
  - `permissions.deny` est le même
  - `claude/settings.harness.json` ne nomme ni rtk ni `ANTHROPIC_BASE_URL`
- **Frontière** : fichiers du dépôt ; relation entre deux endroits
- **Remplace** : AGT-003

### SEP-004 — Un skill sans lien dans la partie harnais est refusé
- **Étant donné** une copie du dépôt où un dossier de `claude/skills` n'a pas d'entrée `[dotfiles]` dans `conf.d/harness.toml`
- **Quand** on lance `harness lint claude`
- **Alors**
  - la commande échoue et nomme le skill
  - la même copie avec l'entrée rétablie passe
  - une entrée de `config.toml` dont la source n'existe pas fait échouer la commande
- **Frontière** : binaire `harness` sur une copie du dépôt
- **Cas réel** : `config.toml:127`, « `mise run lint:harness` refuse un skill sans entrée »

### SEP-005 — La note de recherche se tait sans Semble
- **Étant donné** un appel `Grep` dont le motif se lit comme une question sur le code
- **Quand** le hook `search-hint` le juge
- **Alors**
  - avec `semble` sur le `PATH`, la réponse porte la note qui conseille `semble search`
  - sans `semble` sur le `PATH`, la réponse ne porte aucune note
  - dans les deux cas l'appel est autorisé
- **Frontière** : binaire `harness hook search-hint`, entrée JSON du hook
- **Cas réel** : image agent sans Semble (décision du 2026-12-11)

### SEP-006 — L'image porte le harnais et rien du poste
- **Étant donné** l'image construite depuis `docker/agent/Dockerfile`
- **Quand** on y lance des commandes
- **Alors**
  - le processus tourne sous un utilisateur non root
  - `claude`, `harness`, `mise`, `gh`, `glab` et `git` démarrent
  - `~/.claude/settings.json` porte les hooks du harnais
  - `semble`, `rtk` et `fnox` sont absents
  - `mise ls --missing` est vide
  - la libc de l'image est musl
- **Frontière** : image construite, en CI

### SEP-007 — Un dépôt monté apporte ses outils
- **Étant donné** l'image, et un dossier monté sur `/workspace` dont le `mise.toml` déclare un outil absent de l'image
- **Quand** on y lance `mise install`, puis l'outil
- **Alors**
  - l'outil démarre
  - avant `mise install`, l'outil est introuvable
- **Frontière** : image construite, en CI, avec réseau
