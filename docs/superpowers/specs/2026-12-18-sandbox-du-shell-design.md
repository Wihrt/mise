# Le shell de l'agent tourne sous sandbox, sans les identifiants du poste

## Intention

Les gardes du harnais refusent une action en lisant le texte d'une commande. Cette lecture se contourne sans le vouloir (`g\h pr merge 12` passe `never-merge`, relevé du 2026-12-18), et chaque forme corrigée en appelle une autre. Arnaud veut l'inverse : que le shell de l'agent ne puisse pas faire ce qu'il ne doit pas faire, quelle que soit la façon d'écrire la commande. Décision : ADR 0016.

## Objectifs

- Sur le poste, toute commande Bash d'un agent tourne sous la sandbox de Claude Code, sans relance possible hors sandbox.
- Le shell de l'agent ne voit ni les jetons d'Arnaud ni ses fichiers d'identifiants.
- L'agent pousse ses branches et ouvre ses merge requests avec un jeton à lui, sur GitHub comme sur GitLab, et la forge lui refuse la fusion.
- Le flux courant continue sous sandbox : `go build`, `go test`, `mise run`, `git commit` avec les hooks prek, `git push`, `gh pr create`, Docker.
- Une régression des réglages de sandbox casse la CI.

## Non-objectifs

- Retirer ou alléger `shell-guard`, `never-merge`, `cluster-guard` et `git-bypass-guard` : spec ultérieure, une fois la sandbox en service.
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
- `credentials.envVars`, en mode `deny` : `GITHUB_TOKEN`, `GITLAB_TOKEN`, `OAUTH_TOKEN`, `VAULT_TOKEN`.
- `credentials.files`, en mode `deny` : `~/.config/gh`, `~/.config/glab-cli`, `~/.kube`.
- `filesystem.allowWrite` : `~/.cache/prek`, `~/.cache/go-build`, `~/go/pkg/mod`, `~/.cache/uv`, `~/.local/share/mise-agent`, `~/.cache/mise-agent`, `~/.docker/buildx`, et les trois sous-dossiers de suivi des tâches de mise : `~/.local/state/mise/task-sources`, `~/.local/state/mise/task-history`, `~/.local/state/mise/task-auto-outputs`.
- `filesystem.denyRead` : `/mnt/c` (voir « Docker »).
- `network.allowAllUnixSockets` : `true` (voir « Docker »). Les dossiers de mise de l'utilisateur (`~/.local/share/mise`, `~/.cache/mise`, `~/.local/state/mise`) n'y figurent pas : voir « Outils de l'agent ».
- `network.allowedDomains` : `github.com`, `api.github.com`, `gitlab.com`, `proxy.golang.org`, `sum.golang.org`. Un hôte d'entreprise (GitLab, Artifactory) ne va pas dans ce fichier suivi : il s'ajoute sur le poste dans `~/.claude/settings.local.json`.

`GH_TOKEN` et `GITLAB_ACCESS_TOKEN` ne sont pas retirés : c'est par eux que les jetons de l'agent arrivent. `gh` lit `GH_TOKEN` avant `GITHUB_TOKEN` ; `glab` lit `GITLAB_TOKEN`, `GITLAB_ACCESS_TOKEN` ou `OAUTH_TOKEN` (`glab --help`).

`socat` vient de `config.toml` (merge request 232) ; `bubblewrap` vient du système.

### Contrôle des réglages

`harness lint claude` lit le bloc `sandbox` de `claude/settings.json` et rend un problème, qui nomme la clé ou la valeur, quand :

- `enabled` ou `failIfUnavailable` n'est pas `true`, ou `allowUnsandboxedCommands` n'est pas `false` ;
- l'une des quatre variables ou l'un des trois chemins ci-dessus manque à `credentials` en mode `deny` ;
- `GH_TOKEN` ou `GITLAB_ACCESS_TOKEN` figure dans `credentials.envVars`.

Le contrôle ne juge ni `allowWrite` ni `allowedDomains` : ces listes suivent les outils.

### Jetons de l'agent

- Deux secrets fnox globaux : `AGENT_GITHUB_TOKEN` (jeton du compte robot GitHub) et `AGENT_GITLAB_TOKEN` (jeton GitLab réduit). `tasks/bootstrap` les demande une fois chacun, comme `GITHUB_TOKEN` ; une réponse vide laisse le secret absent.
- `config.toml` pose dans `~/.bashrc` un bloc qui définit la fonction `claude` : elle lance le vrai `claude` avec `GH_TOKEN` valant le premier secret et `GITLAB_ACCESS_TOKEN` valant le second. Pour chaque secret absent, la variable n'est pas posée et la sortie d'erreur porte `claude: <NOM DU SECRET> absent`.
- Hors de cette fonction, le terminal d'Arnaud garde ses jetons.

À faire par Arnaud, hors dépôt :
- GitHub : créer le compte robot, l'inviter en écriture sur ses dépôts, créer son jeton, et porter à 1 le nombre d'approbations requises du jeu de règles de `main`.
- GitLab : créer un jeton aux portées `write_repository` et `read_api`, et protéger la branche par défaut contre la fusion par ce jeton.

### Outils de l'agent

Décision du 2026-12-18 (option 3). Tous les binaires du poste viennent de mise : si la sandbox pouvait écrire dans `~/.local/share/mise`, une commande de l'agent pourrait remplacer `git` ou un raccourci de mise, lancé ensuite hors sandbox par l'utilisateur ou par un hook. L'agent reçoit donc son propre dossier mise et lit les outils de l'utilisateur sans pouvoir y écrire.

La fonction `claude` (`shell/claude-agent.bash`, déjà chargée de passer les jetons) exporte au seul processus `claude` :

- `MISE_DATA_DIR=$HOME/.local/share/mise-agent` et `MISE_CACHE_DIR=$HOME/.cache/mise-agent` : ce que l'agent installe ou met en cache va là ;
- `MISE_SHARED_INSTALL_DIRS=$HOME/.local/share/mise/installs` : mise y cherche les outils déjà installés et n'y installe jamais de lui-même.

Le dossier d'état (`~/.local/state/mise`, qui porte la confiance accordée aux fichiers de configuration) reste celui de l'utilisateur, en lecture seule sous sandbox, sauf ses trois sous-dossiers de suivi des tâches (`task-sources`, `task-history`, `task-auto-outputs`) : sans eux, une tâche qui déclare des `sources` ne démarre pas (« Read-only file system », essai du 2026-12-18). `trusted-configs` reste en lecture seule : l'agent ne peut pas approuver un `mise.toml`. Le réglage `env` de `settings.json` n'est pas retenu : il veut des chemins absolus, qui inscriraient un nom d'utilisateur dans un fichier suivi.

Essai du 2026-12-18, sous sandbox avec ces trois variables : `mise ls --current` rend 60 outils marqués `(shared)`, `mise exec -- go version` répond, `mise run lint:harness` et `mise run build:harness` passent, l'écriture dans `~/.local/share/mise/installs` est refusée (« Read-only file system »), et les tests de `.config/tests/sandbox-agent.bats`, qui partaient en avalanche de `git ls-remote` sans ces variables, passent en moins de 90 secondes.

Le contrôle des réglages (`harness lint claude`) refuse un `filesystem.allowWrite` qui contient `~/.local/share/mise` ou `~/.local/state/mise`.

### Leurres de la sandbox

Sous sandbox, `git status` montre des fichiers qui n'existent pas sur le disque : `.bash_profile`, `.bashrc`, `.profile`, `.zprofile`, `.zshrc`, `.gitconfig`, `.ripgreprc`, `.idea`, `.vscode`, `.claude/`, `.mcp.json`, `.gitmodules` (essai du 2026-12-18).

`config.toml` ajoute à l'ignore git global (`~/.config/git/ignore`) les neuf premiers, qu'aucun dépôt d'Arnaud ne suit. `.claude/`, `.mcp.json` et `.gitmodules` n'y entrent pas : un dépôt peut vouloir les suivre.

### Hooks git déjà installés

La sandbox interdit d'écrire dans `.git/hooks`, et c'est voulu. Or `mise run check` dépend de `setup`, qui relance `prek install` à chaque fois : sous sandbox, tout contrôle échoue (« failed to open file `.git/hooks/pre-commit`: Read-only file system », essai du 2026-12-18).

`mise-tasks/setup`, et son gabarit `claude/skills/repo-tooling/templates/mise-tasks/setup`, ne lancent plus `prek install` quand les trois hooks `pre-commit`, `pre-push` et `commit-msg` du dossier de hooks commun existent déjà et portent la marque `generated by prek`. Avec un argument (par exemple `--overwrite`), `prek install` est lancé comme avant.

### Leurres non comptés par le harnais

Décision du 2026-12-18 (option 1). Sous sandbox, `git status` montre toujours `.claude/`, `.mcp.json` et `.gitmodules`, que git n'ignore pas (voir « Leurres de la sandbox ») : `mise run check` refusait donc tout dossier comme modifié (« commit first », essai du 2026-12-18). Un leurre est un fichier spécial de type périphérique caractère (`character special file`, taille 0), monté par la sandbox ; un vrai fichier n'a jamais ce type.

Règle unique, dans le domaine du binaire : un dossier de travail est modifié quand `git status --porcelain -uall` rend au moins une ligne qui n'est pas un chemin non suivi (`??`) de type périphérique caractère. Elle sert aux trois endroits qui jugent « dossier propre » : la tâche `check` (`mise-tasks/check`, qui ne décide plus elle-même et appelle `harness local dirty`), la preuve (`harness check run`, verdict `DIRTY`) et la liste des worktrees (`Dirty`).

`harness local dirty --repo <dossier>` : écrit une ligne par chemin modifié, code 1 ; n'écrit rien, code 0, quand le dossier est propre ; code 2 hors d'un dépôt git.

### Docker

Docker doit rester joignable par une commande directe et par une tâche mise. `excludedCommands` ne couvre pas une tâche mise qui appelle Docker ; le réglage retenu à l'essai est `network.allowAllUnixSockets: true`, seul moyen sous Linux et WSL2 d'atteindre la socket du démon.

Deux conséquences, vues à l'essai du 2026-12-18 :

- Sous WSL2, ce réglage rouvre l'interop Windows : `powershell.exe` répondait depuis la sandbox. `filesystem.denyRead: ["/mnt/c"]` la referme (`powershell.exe` : « command not found », `cmd.exe` : « No such file or directory ») sans gêner Docker.
- `docker build` écrit l'activité du constructeur dans `~/.docker/buildx/activity` : ce dossier est ouvert en écriture, pas `~/.docker` (qui porte `config.json` et les identifiants de registres).

`docker pull` et `docker build` passent sans ouvrir aucun registre : c'est le démon, hors sandbox, qui télécharge. Limite assumée du choix B1 : ce que l'agent fait faire à Docker échappe à la sandbox (réseau complet, montage de n'importe quel dossier). Un outil qui parle à un registre depuis le shell (`helm` OCI, `crane`, `skopeo`, `docker login`) demande, lui, l'hôte du registre. Podman sans root ne tourne pas sous la sandbox : elle refuse la création d'espaces de noms utilisateur (`unshare -r true` : « No space left on device »).

### Corrections de la relecture finale

Relecture de toute la pile, le 2026-12-19. Trois corrections de comportement :

- `harness local dirty` et la preuve (`check run`) ignoraient l'échec de `git status` : avec un index illisible, `git status` rend 128 et le dossier était jugé propre. Un échec de `git status` rend le code 2 (« cannot tell »), jamais 0.
- Le contrôle de `filesystem.allowWrite` ne reconnaissait que le chemin exact. Il refuse tout chemin égal à un dossier mise de l'utilisateur (`~/.local/share/mise`, `~/.local/state/mise`), placé dessous, ou qui le contient, écrit avec `~`, `$HOME` ou un chemin absolu `/home/<nom>`. Seule exception, les trois sous-dossiers de suivi des tâches (`~/.local/state/mise/task-sources`, `task-history`, `task-auto-outputs`).
- `credentials.files` retire aussi `~/.config/fnox` (la clé qui déchiffre tous les secrets : `fnox get GITHUB_TOKEN` rendait le jeton retiré par ailleurs), `~/.ssh`, `~/.aws`, `~/.netrc`, `~/.docker/config.json` et `~/.claude/.credentials.json`, et le contrôle les exige. Essai du 2026-12-19 avec ces refus : `~/.config/fnox` est vu vide, les deux fichiers sont illisibles (« Permission denied »), et `mise exec -- go version`, `mise run lint:harness`, `docker ps` et `git ls-remote` passent.

Deux corrections sans critère : les skills `forge-gh` et `forge-glab` et le README disaient encore que l'agent lance `harness merge-stack` ; le port `check.Files` portait quatre méthodes, `IsCharDevice` passe dans sa propre interface.

### Restes d'une session interrompue

La sandbox pose ses leurres sur des fichiers vides qu'elle crée puis retire. Une session tuée (vu le 2026-12-18, arrêt pour manque de mémoire) peut les laisser : des fichiers vides ordinaires dans le dossier de travail (`.bashrc`, `.mcp.json`, des fichiers sous `.claude/`...) et un `.git/config.lock` vide dans le dépôt, qui bloque toute écriture de la configuration git (« could not lock config file »). Ce sont alors de vrais fichiers, que `git status` et `harness local dirty` comptent. Remède : les supprimer après avoir vérifié qu'ils sont vides et qu'aucun processus git ne tient le verrou.

### Skills et CLAUDE.md

- `claude/CLAUDE.md` : la fusion est faite par Arnaud, depuis GitHub ou son terminal ; l'agent s'arrête au lien de la merge request.
- `stacked-tdd-mr` : « `git status --short` est vide » devient « `harness local dirty --repo .` n'écrit rien » (il ne compte pas les leurres de la sandbox, SBX-008) ; « Merging a stack » dit que `harness merge-stack` est lancé par Arnaud.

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

- Sous sandbox, `SEP-001` et `SEP-002` (`.config/tests/dotfiles.bats`) échouent, et `HOOK-001` avec eux : les mêmes tests échouaient déjà par intermittence hors sandbox. La PR 224 remplace la lecture en cause ; la cause exacte n'a pas été capturée.
- Quand prek doit installer un hook Node sous sandbox, son `npm` n'atteint pas le registre (`ENETUNREACH`, puis `ETARGET` sur un cache périmé), alors que `curl` et un `npm` lancé à la main l'atteignent. Non expliqué. Remède : installer le hook hors sandbox (`prek install-hooks`).
- Les tests de `SBX-008` sont sautés quand ils tournent sous la sandbox (elle refuse l'espace de noms de montage) : `mise run check full` y échouerait sur un test sauté. La preuve d'une tâche utilise `check normal`.
- Le contrôle complet (`mise run check`) n'a pas été joué d'un seul tenant sous sandbox : une commande d'une session d'essai est plafonnée à dix minutes. Ses suites l'ont été une à une.
- Le push et `gh pr create` avec le jeton de l'agent attendent le compte robot.
- Avec `~/.ssh` et `~/.aws` refusés, la sandbox y montre encore une et deux entrées (essai du 2026-12-19) : ce qu'elles sont, et si leur contenu est lisible, n'a pas été regardé.
- Ce que l'agent écrit et qui s'exécute ensuite hors sandbox reste ouvert, en attente de décision : son dossier mise est lu avant le dossier partagé par les hooks et les serveurs MCP du même processus `claude`, et `~/.cache/prek`, `~/go/pkg/mod`, `~/.cache/uv` sont partagés avec l'utilisateur.
- `RTK_ANTHROPIC_API_KEY` reste lisible par le shell de l'agent, en attente de décision : `rtk bulk-read` en a besoin.
- Le comportement derrière le proxy d'entreprise et sa rotation n'a pas été essayé.
- GitLab n'a pas été essayé : les portées qu'autorise l'instance, ce que `glab` accepte avec `read_api` seul, et le push git avec `GITLAB_ACCESS_TOKEN` sont à vérifier à la mise en service.

## Critères d'acceptation

### SBX-001 — Des réglages de sandbox conformes passent le contrôle
- **Étant donné** un dépôt dont `claude/settings.json` porte un bloc `sandbox` avec `enabled: true`, `failIfUnavailable: true`, `allowUnsandboxedCommands: false`, les variables `GITHUB_TOKEN`, `GITLAB_TOKEN`, `OAUTH_TOKEN`, `VAULT_TOKEN` et les chemins `~/.config/gh`, `~/.config/glab-cli`, `~/.kube` en mode `deny`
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

### SBX-004 — Les jetons de l'agent ne sont pas retirés du shell
- **Étant donné** les réglages de SBX-001 auxquels on ajoute, en mode `deny`, la variable `GH_TOKEN`, ou la variable `GITLAB_ACCESS_TOKEN`
- **Quand** on lance `harness lint claude`
- **Alors**
  - le code de sortie n'est pas 0
  - la sortie nomme la variable ajoutée
- **Frontière** : `harness lint claude`

### SBX-005 — Les leurres sans risque sont ignorés par git
- **Étant donné** un dossier personnel vide où `mise dot apply` a posé les dotfiles de `config.toml`, et un dépôt git neuf qui contient les fichiers `.bashrc`, `.zshrc`, `.gitconfig`, `.ripgreprc`, le dossier `.vscode` avec un fichier, et le fichier `.mcp.json`
- **Quand** on lance `git status --short` dans ce dépôt
- **Alors**
  - la sortie contient `.mcp.json`
  - la sortie ne contient aucun des cinq autres noms
- **Frontière** : dotfiles de `config.toml` (`.config/tests/dotfiles.bats`)

### SBX-007 — `setup` ne réécrit pas des hooks déjà installés
- **Étant donné** un dépôt git dont le dossier de hooks contient `pre-commit`, `pre-push` et `commit-msg` portant la ligne `# File generated by prek`, et une doublure de `prek` sur le `PATH` qui note ses appels
- **Quand** on lance la tâche `setup` du dépôt sans argument, puis après avoir supprimé `pre-push`, puis avec l'argument `--overwrite` sur des hooks complets
- **Alors**
  - hooks complets, sans argument : le code de sortie est 0 et `prek` n'est pas appelé avec `install`
  - `pre-push` manquant : `prek install --scope repo` est appelé
  - avec `--overwrite` : `prek install --scope repo --overwrite` est appelé
- **Frontière** : tâche `setup` (`mise-tasks/setup`), testée par bats (`.config/tests`)

### SBX-008 — Les leurres ne rendent pas un dossier modifié
- **Étant donné** un dépôt git avec un commit et un dossier de travail propre, où `.mcp.json` et `.claude/settings.json` sont des chemins non suivis de type périphérique caractère (`/dev/null` monté dessus, comme le fait la sandbox)
- **Quand** on lance `harness local dirty --repo <dépôt>`, puis de nouveau après avoir créé un vrai fichier non suivi `note.txt`
- **Alors**
  - leurres seuls : le code de sortie est 0 et rien n'est écrit sur la sortie standard
  - avec `note.txt` : le code de sortie est 1, la sortie nomme `note.txt` et ne nomme ni `.mcp.json` ni `.claude/settings.json`
- **Frontière** : binaire `harness`, sous-commande `local dirty`. Le test fabrique les leurres dans un espace de noms de montage sans privilège (`unshare -rm`) et lance le binaire dans cet espace ; il est sauté là où cet espace n'est pas permis.

### SBX-009 — Un dossier vraiment modifié reste refusé
- **Étant donné** un dépôt git avec un commit, sans leurre
- **Quand** on modifie un fichier suivi `suivi.txt` et qu'on lance `harness local dirty --repo <dépôt>` ; puis, dans un dossier qui n'est pas un dépôt git, la même commande
- **Alors**
  - fichier suivi modifié : le code de sortie est 1 et la sortie nomme `suivi.txt`
  - hors dépôt git : le code de sortie est 2
- **Frontière** : binaire `harness`, sous-commande `local dirty`

### SBX-010 — `claude` reçoit un dossier mise à lui et lit les outils de l'utilisateur
- **Étant donné** un dossier personnel vide où `mise dot apply` a posé les dotfiles de `config.toml`, une doublure de `fnox` et une doublure de `claude` sur le `PATH` qui écrit les variables `MISE_DATA_DIR`, `MISE_CACHE_DIR` et `MISE_SHARED_INSTALL_DIRS` qu'elle reçoit
- **Quand** un bash interactif charge le `.bashrc` posé, lance `claude`, puis écrit les mêmes variables telles que le shell les voit après le retour de `claude`
- **Alors**
  - `claude` reçoit `MISE_DATA_DIR=<dossier personnel>/.local/share/mise-agent`, `MISE_CACHE_DIR=<dossier personnel>/.cache/mise-agent` et `MISE_SHARED_INSTALL_DIRS=<dossier personnel>/.local/share/mise/installs`
  - dans le shell, après `claude`, ces trois variables ont la valeur qu'elles avaient avant
- **Frontière** : bloc shell posé par `config.toml`, testé par bats (`.config/tests`)

### SBX-011 — Les outils de l'utilisateur ne sont pas inscriptibles sous sandbox
- **Étant donné** un dépôt dont `claude/settings.json` porte un bloc `sandbox` conforme, sauf que `filesystem.allowWrite` contient `~/.local/share/mise`, ou `~/.local/state/mise`
- **Quand** on lance `harness lint claude --root <dépôt>`
- **Alors**, pour chacun des deux cas
  - le code de sortie est différent de 0
  - une ligne nomme `claude/settings.json` et le chemin en cause
- **Frontière** : binaire `harness`, sous-commande `lint claude`

### SBX-012 — Un `git status` en échec n'est jamais un dossier propre
- **Étant donné** un dépôt git avec un commit, un fichier suivi `suivi.txt` modifié, et un index rendu illisible (`.git/index` remplacé par des octets quelconques), si bien que `git status` y échoue
- **Quand** on lance `harness local dirty --repo <dépôt>`
- **Alors** le code de sortie est 2
- **Frontière** : binaire `harness`, sous-commande `local dirty`

### SBX-013 — Aucun chemin inscriptible ne recouvre les outils de l'utilisateur
- **Étant donné** un dépôt dont `claude/settings.json` porte un bloc `sandbox` conforme, auquel on ajoute dans `filesystem.allowWrite`, tour à tour, `~/.local/share/mise/installs`, `~/.local/share`, `~`, `/home/quelquun/.local/share/mise`, `~/.local/state/mise/trusted-configs`, `/`, `/home` ; le bloc conforme, lui, contient `~/.local/state/mise/task-sources`
- **Quand** on lance `harness lint claude --root <dépôt>`
- **Alors**
  - pour chacun des sept chemins ajoutés : le code de sortie est différent de 0 et une ligne nomme `claude/settings.json` et `allowWrite`
  - pour le bloc conforme seul : le code de sortie est 0
- **Frontière** : binaire `harness`, sous-commande `lint claude`

### SBX-014 — Les dossiers d'identifiants forts sont retirés du shell
- **Étant donné** un dépôt dont `claude/settings.json` porte un bloc `sandbox` conforme, auquel on retire de `credentials.files`, tour à tour, l'entrée `~/.config/fnox`, `~/.ssh`, `~/.aws`, `~/.netrc`, `~/.docker/config.json`, `~/.claude/.credentials.json`
- **Quand** on lance `harness lint claude --root <dépôt>`
- **Alors**, pour chacun
  - le code de sortie est différent de 0
  - une ligne nomme `claude/settings.json` et le chemin retiré
- **Frontière** : binaire `harness`, sous-commande `lint claude`

### SBX-006 — `claude` reçoit les jetons de l'agent, et eux seuls
- **Étant donné** un shell bash qui a chargé le bloc posé par `config.toml`, où `GITHUB_TOKEN` vaut `fort`, et des doublures de `fnox` et de `claude` sur le `PATH` (`claude` affiche son environnement)
- **Quand** on lance `claude` avec les secrets `AGENT_GITHUB_TOKEN` valant `faible-gh` et `AGENT_GITLAB_TOKEN` valant `faible-gl`, puis avec le seul `AGENT_GITHUB_TOKEN`, puis sans aucun des deux
- **Alors**
  - avec les deux secrets, `claude` voit `GH_TOKEN=faible-gh` et `GITLAB_ACCESS_TOKEN=faible-gl`
  - avec le seul premier, `claude` voit `GH_TOKEN=faible-gh`, pas de `GITLAB_ACCESS_TOKEN`, et la sortie d'erreur contient `AGENT_GITLAB_TOKEN absent`
  - sans aucun, `claude` démarre sans ces deux variables, et la sortie d'erreur contient `AGENT_GITHUB_TOKEN absent` et `AGENT_GITLAB_TOKEN absent`
  - dans les trois cas, `GH_TOKEN` et `GITLAB_ACCESS_TOKEN` restent absents du shell appelant
- **Frontière** : dotfiles de `config.toml` (`.config/tests`)
