# Le shell de l'agent tourne sous sandbox, sans les identifiants du poste

## Intention

Les gardes du harnais refusent une action en lisant le texte d'une commande. Cette lecture se contourne sans le vouloir (`g\h pr merge 12` passe `never-merge`, relevé du 2026-12-18), et chaque forme corrigée en appelle une autre. Arnaud veut l'inverse : que le shell de l'agent ne puisse pas faire ce qu'il ne doit pas faire, quelle que soit la façon d'écrire la commande. Décision : ADR 0016.

## Objectifs

- Sur le poste, toute commande Bash d'un agent tourne sous la sandbox de Claude Code, sans relance possible hors sandbox.
- Le shell de l'agent ne voit ni les jetons d'Arnaud ni ses fichiers d'identifiants.
- L'agent pousse ses branches et ouvre ses merge requests sous l'identité d'un compte robot, à qui GitHub refuse la fusion.
- Le flux courant continue sous sandbox : `go build`, `go test`, `mise run`, `git commit` avec les hooks prek, `git push`, `gh pr create`, Docker.
- Une régression des réglages de sandbox casse la CI.

## Non-objectifs

- Retirer ou alléger `shell-guard`, `never-merge`, `cluster-guard` et `git-bypass-guard` : spec ultérieure, une fois la sandbox en service.
- GitLab d'entreprise : les portées de jeton sont à vérifier sur l'instance.
- L'image d'agent `docker/agent` et `claude/settings.harness.json` : c'est déjà un conteneur.
- Un kubeconfig en lecture seule pour l'agent : `~/.kube` est seulement retiré du shell.

## Anti-objectifs

- Que la sandbox soit désactivée, ou qu'un jeton fort revienne dans le shell, sans que personne le voie.
- Qu'une session démarre sans sandbox en silence quand bubblewrap ou socat manque.
- Qu'un secret soit écrit dans un fichier suivi par git.

## Approches

1. **Sandbox, jeton faible, règle de la forge** (retenue par Arnaud, « A1, B1 ») : la sandbox retire les identifiants du shell, un compte robot porte l'identité de l'agent, la branche par défaut exige une approbation. Docker reste joignable.
2. Durcir encore la lecture des commandes. Écartée : « tu trouveras toujours une façon de faire ».
3. Un serveur MCP qui filtre les actions. Écartée : « je n'ai pas envie de recoder des MCP existants », et le shell garderait le jeton.

## Conception

### Réglages du poste

`claude/settings.json` reçoit un bloc `sandbox` :

- `enabled: true`, `failIfUnavailable: true`, `allowUnsandboxedCommands: false`.
- `credentials.envVars`, en mode `deny` : `GITHUB_TOKEN`, `GITLAB_TOKEN`, `VAULT_TOKEN`.
- `credentials.files`, en mode `deny` : `~/.config/gh`, `~/.config/glab-cli`, `~/.kube`.
- `filesystem.allowWrite` : `~/.cache/prek`, `~/.cache/go-build`, `~/go/pkg/mod`, `~/.cache/mise`, `~/.local/share/mise`, `~/.local/state/mise`.
- `network.allowedDomains` : `github.com`, `api.github.com`, `proxy.golang.org`, `sum.golang.org`, et les hôtes que l'essai de mise en service montre nécessaires.

`GH_TOKEN` n'est pas retiré : c'est par lui que le jeton du robot arrive.

`socat` vient de `config.toml` (merge request 232) ; `bubblewrap` vient du système.

### Contrôle des réglages

`harness lint claude` lit le bloc `sandbox` de `claude/settings.json` et rend un problème, qui nomme la clé ou la valeur, quand :

- `enabled` ou `failIfUnavailable` n'est pas `true`, ou `allowUnsandboxedCommands` n'est pas `false` ;
- l'une des trois variables ou l'un des trois chemins ci-dessus manque à `credentials` en mode `deny` ;
- `GH_TOKEN` figure dans `credentials.envVars`.

Le contrôle ne juge ni `allowWrite` ni `allowedDomains` : ces listes suivent les outils.

### Jeton du robot

- Le secret fnox global `AGENT_GITHUB_TOKEN` porte le jeton du compte robot. `tasks/bootstrap` le demande une fois, comme `GITHUB_TOKEN`.
- `config.toml` pose dans `~/.bashrc` un bloc qui définit la fonction `claude` : elle lance le vrai `claude` avec `GH_TOKEN` valant ce secret. Sans secret, elle lance `claude` sans `GH_TOKEN` et écrit sur la sortie d'erreur `claude: AGENT_GITHUB_TOKEN absent, gh sans identité dans cette session`.
- Hors de cette fonction, le terminal d'Arnaud garde son `GITHUB_TOKEN`.

À faire par Arnaud, hors dépôt : créer le compte robot, l'inviter en écriture sur ses dépôts, créer son jeton, et porter à 1 le nombre d'approbations requises du jeu de règles de `main`.

### Leurres de la sandbox

Sous sandbox, `git status` montre des fichiers qui n'existent pas sur le disque : `.bash_profile`, `.bashrc`, `.profile`, `.zprofile`, `.zshrc`, `.gitconfig`, `.ripgreprc`, `.idea`, `.vscode`, `.claude/`, `.mcp.json`, `.gitmodules` (essai du 2026-12-18).

`config.toml` ajoute à l'ignore git global (`~/.config/git/ignore`) les neuf premiers, qu'aucun dépôt d'Arnaud ne suit. `.claude/`, `.mcp.json` et `.gitmodules` n'y entrent pas : un dépôt peut vouloir les suivre.

### Docker

Docker doit rester joignable par une commande directe et par une tâche mise. Le réglage est choisi à l'essai : `excludedCommands` ne couvre pas une tâche mise qui appelle Docker.

### Skills et CLAUDE.md

- `claude/CLAUDE.md` : la fusion est faite par Arnaud, depuis GitHub ou son terminal ; l'agent s'arrête au lien de la merge request.
- `stacked-tdd-mr` : « `git status --short` est vide » devient « vide, hors `.claude/`, `.mcp.json` et `.gitmodules` que la sandbox affiche » ; « Merging a stack » dit que `harness merge-stack` est lancé par Arnaud.

## Diagramme

```mermaid
flowchart LR
  cmd["harness/cmd/harness"]
  app["harness/internal/app/lint"]
  domain["harness/internal/domain"]
  cmd --> app
  app --> domain
```

```mermaid
classDiagram
  class Problem
```

### Laissé au constructeur

- Le texte exact des problèmes au-delà de la clé ou de la valeur nommée.
- Le réglage qui rend Docker joignable, et la liste finale des hôtes autorisés, d'après l'essai de mise en service.
- La forme du bloc bash qui définit la fonction `claude`.

### Points ouverts

- `.claude/`, `.mcp.json` et `.gitmodules` restent visibles dans `git status` sous sandbox : la règle « statut vide » porte une exception écrite.
- Le comportement derrière le proxy d'entreprise et sa rotation n'a pas été essayé.

## Critères d'acceptation

### SBX-001 — Des réglages de sandbox conformes passent le contrôle
- **Étant donné** un dépôt dont `claude/settings.json` porte un bloc `sandbox` avec `enabled: true`, `failIfUnavailable: true`, `allowUnsandboxedCommands: false`, les variables `GITHUB_TOKEN`, `GITLAB_TOKEN`, `VAULT_TOKEN` et les chemins `~/.config/gh`, `~/.config/glab-cli`, `~/.kube` en mode `deny`
- **Quand** on lance `harness lint claude`
- **Alors**
  - aucun problème ne nomme `sandbox`
- **Frontière** : `harness lint claude`

### SBX-002 — Une sandbox désactivée ou contournable échoue
- **Étant donné** les réglages de SBX-001 où l'on change une seule clé : `enabled: false`, ou `failIfUnavailable: false`, ou `allowUnsandboxedCommands: true`, ou le bloc `sandbox` retiré
- **Quand** on lance `harness lint claude`
- **Alors**
  - le code de sortie n'est pas 0
  - la sortie nomme `claude/settings.json` et la clé en cause (`sandbox` quand le bloc manque)
- **Frontière** : `harness lint claude`

### SBX-003 — Un identifiant fort laissé au shell échoue
- **Étant donné** les réglages de SBX-001 où l'on retire une seule entrée : la variable `GITHUB_TOKEN`, ou le chemin `~/.kube`, ou dont une entrée passe du mode `deny` au mode `mask`
- **Quand** on lance `harness lint claude`
- **Alors**
  - le code de sortie n'est pas 0
  - la sortie nomme l'entrée en cause
- **Frontière** : `harness lint claude`

### SBX-004 — Le jeton du robot n'est pas retiré du shell
- **Étant donné** les réglages de SBX-001 auxquels on ajoute la variable `GH_TOKEN` en mode `deny`
- **Quand** on lance `harness lint claude`
- **Alors**
  - le code de sortie n'est pas 0
  - la sortie nomme `GH_TOKEN`
- **Frontière** : `harness lint claude`

### SBX-005 — Les leurres sans risque sont ignorés par git
- **Étant donné** un dossier personnel vide où `mise dot apply` a posé les dotfiles de `config.toml`, et un dépôt git neuf qui contient les fichiers `.bashrc`, `.zshrc`, `.gitconfig`, `.ripgreprc`, le dossier `.vscode` avec un fichier, et le fichier `.mcp.json`
- **Quand** on lance `git status --short` dans ce dépôt
- **Alors**
  - la sortie contient `.mcp.json`
  - la sortie ne contient aucun des cinq autres noms
- **Frontière** : dotfiles de `config.toml` (`.config/tests/dotfiles.bats`)

### SBX-006 — `claude` reçoit le jeton du robot, et lui seul
- **Étant donné** un shell bash qui a chargé le bloc posé par `config.toml`, où `GITHUB_TOKEN` vaut `fort`, et des doublures de `fnox` et de `claude` sur le `PATH` (`claude` affiche son environnement)
- **Quand** on lance `claude` avec le secret `AGENT_GITHUB_TOKEN` valant `faible`, puis sans ce secret
- **Alors**
  - avec le secret, `claude` voit `GH_TOKEN=faible`
  - sans le secret, `claude` démarre sans `GH_TOKEN`, et la sortie d'erreur contient `AGENT_GITHUB_TOKEN absent`
  - dans les deux cas, `GH_TOKEN` reste absent du shell appelant
- **Frontière** : dotfiles de `config.toml` (`.config/tests`)
