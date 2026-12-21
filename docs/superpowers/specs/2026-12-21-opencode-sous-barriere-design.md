# OpenCode sous barrière

ADR : `docs/adr/0018-opencode-tourne-sous-srt-et-recoit-les-gardes-du-harnais-par-un-plugin.md`.

## Intention

Le poste lance aujourd'hui un seul agent, Claude Code, lié à un seul fournisseur de modèle. Arnaud veut pouvoir essayer n'importe quel modèle : « Avec Claude Code, je suis bloqué avec Claude. Avec OpenCode, je suis bloqué avec rien » (2026-12-21). OpenCode donne ce choix, mais il n'a pas de sandbox et ne connaît pas les gardes du harnais. Cette spec le met sous la même discipline que Claude Code : une barrière autour du processus, et les mêmes refus sur les appels d'outil.

C'est la première version. Elle se limite à ce qui rend OpenCode utilisable sans risque sur le poste.

## Objectifs

- Une commande du poste lance OpenCode sous `srt`, processus entier, depuis un dépôt ou un de ses worktrees.
- Dans la barrière : écriture dans le dépôt de travail seulement, identifiants du poste invisibles, réseau limité à une liste d'hôtes, outils fournis par les shims mise.
- Les gardes du harnais qui jugent un appel d'outil refusent sous OpenCode ce qu'ils refusent sous Claude Code.
- Ajouter un fournisseur de modèle ne demande qu'une ligne de politique (son hôte) et sa déclaration dans la configuration d'OpenCode.

## Non-objectifs

- **Pilotage à distance** (interface web, appairage mobile). Décision d'Arnaud du 2026-12-21. Sous `srt`, le serveur d'OpenCode n'est pas joignable depuis l'hôte (essai du même jour).
- **`rtk-proxy` et le plugin rtk pour OpenCode.** Sous `srt`, OpenCode n'atteint le proxy de l'hôte que par un relais ; ce branchement, optionnel par fournisseur, fera l'objet d'une spec à part.
- **Méthode de travail** : agents `implementer`, `acceptance-writer` et `semble-search`, leurs gardes (`agent-guard`, `guard-subagent-model`), superpowers et `stacked-tdd-mr` sous OpenCode. OpenCode ne lit pas `~/.claude/agents` (essai du 2026-12-21).
- **Jetons faibles de l'agent** (PR 237). L'environnement du shell passe tel quel, comme pour Claude Code sur `main` aujourd'hui. Choix de l'auteur, à corriger à la relecture.
- **Repli Docker Sandboxes** et image `docker/agent`. La politique déclarée est écrite pour qu'un second lanceur puisse la lire plus tard.
- **Les gardes qui informent** (`search-hint`, `tooling-status`) : ils ne refusent rien.
- **Claude Code** : ses réglages, ses hooks et les 11 PR de son sandbox ne changent pas.

## Anti-objectifs

- Un garde muet : si le harnais ne répond pas, l'appel d'outil est refusé, pas autorisé.
- Une écriture perdue en silence dans le dépôt de travail : tout ce que l'agent y écrit existe sur l'hôte.
- Un composant qui limite le choix du modèle.
- Une seconde implémentation des règles : le plugin OpenCode ne juge rien.

## Approches

Barrière :

1. **`srt` autour du processus (retenue).** Essayé sur le poste le 2026-12-21 : fichiers, réseau filtré, proxy d'entreprise chaîné, shims mise, 0,45 s au lancement. Garde mise comme point d'entrée des outils.
2. **Docker Sandboxes.** Essayé le même jour : isolation par micro-machine virtuelle, Docker privé, clé d'API hors de la sandbox. Écarté pour l'instant : image hors de mise, compte Docker, mémoire réservée. Gardé comme candidat de repli.
3. **Conteneur fait main.** Écarté : le filtrage réseau serait à construire.

Gardes :

1. **Une commande du harnais derrière un adaptateur, plugin sans règle (retenue).** Une seule implémentation, les tests actuels restent la référence.
2. **Gardes réécrits dans le plugin.** Écarté : deux implémentations.
3. **Règles `permission` d'OpenCode seules.** Écarté : elles ne lisent ni git ni le dépôt.

## Conception

### Politique déclarée

Un fichier du dépôt, `barrier/policy.toml`, est la source ; il est lié sur le poste à `~/.config/harness/barrier.toml`. Les commandes `harness barrier` et `harness lint barrier` le lisent à ce chemin, ou à celui que donne `--policy <chemin>`. Il déclare ce qui ne dépend pas du dépôt de travail :

- les hôtes autorisés : `github.com`, `api.github.com`, `gitlab.com`, `proxy.golang.org`, `sum.golang.org`, `registry.npmjs.org`, `pypi.org`, `files.pythonhosted.org` (liste de la spec du sandbox de Claude Code), `api.anthropic.com`, `models.opencode.ai` ;
- les chemins du dossier personnel rouverts en lecture : binaire et dossiers de mise (`~/.local/bin`, `~/.local/share/mise`, `~/.config/mise`, `~/.local/state/mise`), `~/.gitconfig`, la configuration d'OpenCode, les règles et skills de `~/.claude` que OpenCode lit, et pour l'abonnement Claude `~/.claude/.credentials.json` et `~/.claude.json` ;
- les chemins ouverts en écriture hors du dépôt de travail : dossiers d'état d'OpenCode et caches de construction ;
- `docker = true`.

### `harness barrier`

- `harness barrier policy --agent opencode` écrit sur la sortie standard les réglages `srt` complets, calculés depuis la politique déclarée et le dossier courant : lecture du dossier personnel refusée puis rouverte chemin par chemin, écriture ouverte sur la racine du dépôt de travail et sur le dossier git commun (un commit depuis un worktree écrit dans le `.git` du dépôt principal), dossier des sockets de session (`/run/user/<uid>`) masqué.
- `harness barrier run --agent opencode -- <commande> [arguments…]` calcule ces réglages, prépare l'environnement et remplace le processus par `srt --settings <fichier> <commande>`. L'environnement : `TMPDIR` sur un dossier qui existe et que la barrière ouvre en écriture (`srt` le règle sur un dossier absent), `MISE_IGNORED_CONFIG_PATHS` sur la configuration locale de mise (son proxy remplace celui de la barrière).
- `harness lint barrier` échoue sur une politique affaiblie : dossier personnel ouvert en lecture ou en écriture dans son ensemble, dossiers de mise ouverts en écriture (cas réel : SBX-013 de la PR 244), liste d'hôtes vide ou contenant `*`.
- Hors d'un dépôt git, `harness barrier policy` et `harness barrier run` échouent, code 2 : sans dépôt, le dossier ouvert en écriture serait le dossier courant, qui peut être le dossier personnel.

### Lanceur

La commande `opencode` du shell du poste appelle `harness barrier run --agent opencode -- opencode "$@"`. Elle ne fait que cela : pas de décision en bash.

### Outils

`opencode`, `srt` (`npm:@anthropic-ai/sandbox-runtime`), `socat`, `ripgrep` et `node` sont déclarés dans la configuration mise du poste. Aujourd'hui `socat`, `ripgrep` et `node` ne sont déclarés nulle part : leurs shims répondent `No version is set for shim` (essai du 2026-12-21). La PR 232 déclare `socat` ; cette spec la reprend si elle n'est pas fusionnée.

### Gardes sous OpenCode

- `harness guard --agent opencode` lit sur l'entrée standard un appel d'outil d'OpenCode en JSON (`tool`, `input`, dossier courant), le traduit en requête du domaine, lance les gardes qui refusent ou demandent (`require-worktree`, `config-guard`, `never-merge`, `cluster-guard`, `shell-guard`, `git-bypass-guard`, `tooling-guard`) et écrit une décision : `{"decision":"allow"}`, ou `{"decision":"deny"|"ask","reason":"…"}`. Tous les gardes jugent chaque appel ; chacun écarte lui-même les outils qui ne le concernent pas. Un refus l'emporte sur une demande. Un garde qui ne fait qu'informer vaut `allow`, son texte n'est pas transmis. Une entrée illisible rend `deny` avec sa raison.
- La traduction porte sur les noms d'outils : l'outil de shell d'OpenCode (`shell`, `bash`) devient l'outil que les gardes jugent comme `Bash`, ses outils d'écriture de fichier deviennent ceux que `EditsFile` reconnaît. Un outil inconnu passe sans jugement, comme aujourd'hui.
- Un plugin OpenCode, livré par ce dépôt et lié dans `~/.config/opencode/plugins`, envoie chaque appel d'outil à `harness guard` et applique la décision : `deny` empêche l'exécution et donne la raison au modèle, `ask` passe par la demande de permission d'OpenCode. Si `harness guard` est introuvable, sort avec un code non nul ou rend une sortie illisible, l'appel est refusé. Le plugin est un seul fichier, sans dépendance ni étape de construction.
- Les worktrees restent dans `<dépôt>/.claude/worktrees` : `require-worktree` et l'ignore git global les connaissent sous ce chemin.

### Docker et sockets

`allowAllUnixSockets` vaut `true` quand la politique dit `docker = true` (décision d'Arnaud, 2026-12-21). La socket Docker donne un accès équivalent à root sur l'hôte : la barrière arrête les accidents et la lecture des identifiants, pas un agent qui sortirait par Docker. Le masquage de `/run/user/<uid>` vise à ne pas ouvrir l'agent SSH avec Docker ; il n'a pas été essayé.

### Validation manuelle

Ces points ne se prouvent pas sans compte réel ; la merge request de la dernière tâche les relève à la main :

- OpenCode répond avec l'abonnement Claude sous la barrière (essai du 2026-12-21 : `OK` avec les deux fichiers d'identifiants en lecture) ;
- OpenCode répond avec un second fournisseur, une fois son hôte ajouté à la politique ;
- une commande que `cluster-guard` soumet à confirmation fait apparaître la demande de permission d'OpenCode.

## Risques

- **bubblewrap dans la CI.** Les exécuteurs GitHub restreignent les espaces de noms utilisateur ; les critères OCB-003 à OCB-007 et OCB-011 lancent `srt`. Non vérifié : la première tâche du plan le prouve, ou règle l'exécuteur.
- **OpenCode dans la CI.** OCB-009 à OCB-011 lancent le vrai binaire, épinglé dans la configuration mise du dépôt, contre un faux fournisseur ; aucun compte n'est nécessaire.
- **Masquage des sockets de session.** S'il casse OpenCode ou Docker, OCB-006 devient une `CRITERION-ISSUE` et la décision revient à Arnaud.
- **Rythme d'OpenCode.** Quatre versions en quatre jours (v2.6.3 à v2.6.6) sur une API de plugins récente : la version est épinglée, Renovate la monte, les critères rejugent.
- **Jeton de l'abonnement lisible par l'agent.** `~/.claude/.credentials.json` est ouvert en lecture dans la barrière ; son renouvellement, qui demande une écriture, n'a pas été essayé.

## Diagramme

```mermaid
flowchart LR
  cmd["harness/cmd/harness"]
  barrier["harness/internal/app/barrier"]
  guard["harness/internal/app"]
  domain["harness/internal/domain"]
  opencode["harness/internal/adapters/opencode"]
  srt["harness/internal/adapters/srt"]
  git["harness/internal/adapters/git"]
  cmd --> barrier
  cmd --> guard
  cmd --> opencode
  cmd --> srt
  cmd --> git
  barrier --> domain
  guard --> domain
  opencode --> domain
  srt --> domain
```

```mermaid
classDiagram
  class Policy
  class Settings
  class Request
  class Decision
  Settings --> Policy
  Decision --> Request
```

### Laissé au constructeur

- Les noms exacts des outils d'OpenCode à traduire, relevés sur la version épinglée.
- Les hooks du plugin (`execute.before`, `permission.evaluate`) qui portent l'appel et la décision.
- La liste des caches de construction ouverts en écriture, tant que OCB-005 et OCB-007 passent.
- Le chemin où `barrier/policy.toml` est lié sur le poste, et le dossier de `TMPDIR`.
- La forme du faux fournisseur de modèle des tests (un serveur local qui rejoue des réponses écrites d'avance).
- Le fichier de configuration mise (`config.toml` ou `conf.d/harness.toml`) qui déclare les outils et les liens ; l'image `docker/agent` ne doit pas en être alourdie.

## Critères d'acceptation

### OCB-001 — La politique calculée ouvre le dépôt de travail et lui seul
- **Étant donné** une politique déclarée, un dépôt git et un de ses worktrees sous `.claude/worktrees`
- **Quand** `harness barrier policy --agent opencode` est lancé depuis le worktree
- **Alors**
  - les chemins ouverts en écriture contiennent la racine du worktree
  - ils contiennent le dossier git commun du dépôt principal
  - ils ne contiennent ni le dossier personnel ni la racine du dépôt principal
  - le dossier personnel est refusé en lecture
  - les hôtes autorisés sont ceux de la politique déclarée
  - lancée hors d'un dépôt git, la commande échoue et n'écrit aucun réglage
- **Frontière** : binaire `harness`

### OCB-002 — Une politique affaiblie est refusée
- **Étant donné** une politique déclarée conforme, puis la même avec le dossier personnel ouvert en écriture, puis avec les dossiers de mise ouverts en écriture, puis avec `*` parmi les hôtes
- **Quand** `harness lint barrier` est lancé sur chacune
- **Alors**
  - la politique conforme sort en succès
  - chacune des trois autres sort en échec et la sortie nomme la règle affaiblie
- **Frontière** : binaire `harness`
- Cas réel : SBX-013, PR 244 (`allowWrite` ne couvre pas les dossiers mise de l'utilisateur).

### OCB-003 — Dans la barrière, on n'écrit que dans le dépôt de travail
- **Étant donné** un dossier personnel d'essai qui contient `.ssh`, `.aws` et `.config/fnox`, et un dépôt git
- **Quand** `harness barrier run --agent opencode -- <commande>` lance des commandes de shell depuis ce dépôt
- **Alors**
  - un fichier écrit dans le dépôt existe sur l'hôte après la sortie
  - une écriture hors du dépôt et hors des chemins ouverts échoue ou n'existe pas sur l'hôte après la sortie
  - les dossiers `.ssh`, `.aws` et `.config/fnox` du dossier personnel ne sont pas lisibles
- **Frontière** : `harness barrier run`

### OCB-004 — Le réseau est limité à la liste d'hôtes
- **Étant donné** une politique qui autorise `api.github.com`
- **Quand** une commande lancée par `harness barrier run` appelle `https://api.github.com` puis `https://example.com`
- **Alors**
  - le premier appel reçoit une réponse HTTP de l'hôte
  - le second est refusé par la barrière
- **Frontière** : `harness barrier run`

### OCB-005 — Les outils de mise tournent par leurs shims, par le réseau de la barrière
- **Étant donné** un outil déclaré dans la configuration mise, et une configuration locale de mise qui règle un proxy
- **Quand** une commande lancée par `harness barrier run` appelle cet outil par son shim, puis un hôte autorisé par `mise exec`
- **Alors**
  - l'outil répond
  - l'appel par `mise exec` reçoit une réponse HTTP de l'hôte autorisé
  - une écriture dans la configuration de mise échoue
- **Frontière** : `harness barrier run`
- Cas réel : essai du 2026-12-21, `curl` par `mise exec` rend 000 avec le proxy de `config.local.toml`, 200 une fois ce fichier ignoré.

### OCB-006 — Docker est joignable, l'agent SSH ne l'est pas
- **Étant donné** une politique avec `docker = true`, un démon Docker sur l'hôte, et un agent SSH lancé par le test, dont la socket est dans le dossier des sockets de session
- **Quand** une commande lancée par `harness barrier run` interroge le démon Docker, puis l'agent SSH par le chemin de sa socket
- **Alors**
  - le démon Docker répond
  - l'agent SSH n'est pas joignable
- **Frontière** : `harness barrier run`
- Cas réel : essai du 2026-12-21, `ssh-add -l` répond dans la barrière quand `allowAllUnixSockets` vaut `true`.

### OCB-007 — Un commit fait dans la barrière existe sur l'hôte
- **Étant donné** un dépôt git et un de ses worktrees
- **Quand** `git commit` est lancé par `harness barrier run` depuis le worktree
- **Alors**
  - le commit réussit
  - il est visible depuis l'hôte, hors de la barrière
- **Frontière** : `harness barrier run`

### OCB-008 — Un garde juge de la même façon l'appel de Claude Code et celui d'OpenCode
- **Étant donné** des appels d'outil de shell et d'écriture de fichier, chacun écrit dans le format de Claude Code et dans celui d'OpenCode, parmi lesquels une commande que `git-bypass-guard` refuse, une que `shell-guard` refuse, une que `cluster-guard` soumet à confirmation, une écriture dans le dépôt principal que `require-worktree` refuse, et des appels légitimes
- **Quand** chaque appel passe par `harness hook <garde>` dans son format Claude Code, et par `harness guard --agent opencode` dans son format OpenCode
- **Alors**
  - pour chaque appel, la décision d'OpenCode (autorisé, refusé, à confirmer) est celle de Claude Code
  - quand la décision est un refus ou une demande, la raison est la même
- **Frontière** : binaire `harness`

### OCB-009 — Sous OpenCode, une commande refusée n'est pas exécutée et le modèle en reçoit la raison
- **Étant donné** OpenCode avec le plugin du dépôt, et un faux fournisseur de modèle qui demande d'exécuter une commande que `git-bypass-guard` refuse, puis une commande légitime
- **Quand** OpenCode est lancé sans interface sur un dépôt d'essai
- **Alors**
  - la commande refusée n'a laissé aucun effet dans le dépôt
  - la requête suivante d'OpenCode au fournisseur contient la raison du garde
  - la commande légitime a produit son effet
- **Frontière** : OpenCode et son plugin

### OCB-010 — Sans réponse du harnais, l'appel d'outil est refusé
- **Étant donné** OpenCode avec le plugin du dépôt, un `harness` introuvable, ou qui sort en erreur, ou dont la sortie n'est pas une décision lisible, et un faux fournisseur qui demande d'exécuter une commande légitime
- **Quand** OpenCode est lancé sans interface
- **Alors**
  - la commande n'a laissé aucun effet
  - la requête suivante d'OpenCode au fournisseur porte un refus de l'outil
- **Frontière** : OpenCode et son plugin

### OCB-011 — OpenCode répond sous la barrière
- **Étant donné** un dépôt d'essai, le plugin du dépôt, et un faux fournisseur de modèle lancé dans la même barrière qu'OpenCode (deux processus d'une même barrière partagent leur boucle locale, alors qu'un service de l'hôte n'est pas joignable sans relais : essai du 2026-12-21)
- **Quand** `harness barrier run --agent opencode` lance le faux fournisseur puis OpenCode sans interface sur ce dépôt, avec une demande qui fait écrire un fichier par l'outil de shell
- **Alors**
  - OpenCode sort en succès
  - le fichier existe dans le dépôt sur l'hôte
- **Frontière** : `harness barrier run`

### OCB-012 — La commande du poste passe par la barrière
- **Étant donné** le shell du poste tel que ce dépôt le configure, et un `harness` espion qui note ses arguments
- **Quand** `opencode run bonjour` est lancé dans ce shell
- **Alors**
  - `harness` est appelé avec `barrier run --agent opencode`, suivi de la commande `opencode run bonjour`
  - `opencode` n'est lancé par aucun autre chemin
- **Frontière** : shell du poste

### OCB-013 — Les outils de la barrière se résolvent par mise sur le poste
- **Étant donné** la configuration mise que ce dépôt pose sur le poste
- **Quand** mise résout `opencode`, `srt`, `socat`, `rg` et `node` avec cette configuration, hors de tout dépôt
- **Alors** chacun se résout vers un binaire installé
- **Frontière** : configuration mise du poste
- Cas réel : essai du 2026-12-21, `No version is set for shim: socat`, et de même pour `node`.

### OCB-014 — Un dépôt de travail situé dans un chemin rouvert en lecture reste ouvert en écriture
- **Étant donné** une politique qui rouvre en lecture un dossier du dossier personnel, et un dépôt git situé dans ce dossier, avec un de ses worktrees
- **Quand** `harness barrier run --agent opencode -- <commande>` écrit un fichier depuis le dépôt, puis depuis le worktree
- **Alors**
  - chaque commande sort en succès
  - chaque fichier existe sur l'hôte après la sortie
  - une écriture dans le dossier rouvert en lecture, hors du dépôt, échoue ou n'existe pas sur l'hôte après la sortie
- **Frontière** : `harness barrier run`
- Cas réel : 2026-12-21, ce dépôt (`~/.config/mise`, rouvert en lecture pour mise) : `bwrap: Can't create file at …/.claude/worktrees/opencode-sous-barriere/.gitconfig: Read-only file system`, code 1 ; sans `~/.config/mise` en lecture, code 0.

### OCB-015 — Dans la barrière, git ne voit que les fichiers du dépôt
- **Étant donné** un dépôt git sans modification, et un de ses worktrees
- **Quand** `git status --porcelain`, puis `git add -A` après la création d'un fichier, sont lancés par `harness barrier run` depuis le worktree
- **Alors**
  - `git status --porcelain` n'affiche aucun fichier avant la création
  - `git add -A` sort en succès
  - seul le fichier créé est indexé
- **Frontière** : `harness barrier run`
- Cas réel : 2026-12-21, ce dépôt, sous `srt` 0.0.84 : `git status --short` affiche `?? .bash_profile`, `?? .bashrc`, `?? .gitconfig` (fichiers de masquage posés par `srt` dans le dossier ouvert en écriture, absents de l'hôte), et `git add -A` échoue : `error: .bash_profile: can only add regular files, symbolic links or git-directories`.

### OCB-016 — Les arguments de la commande lui parviennent tels quels
- **Étant donné** un dépôt git et une commande qui affiche ses arguments, un par ligne
- **Quand** `harness barrier run --agent opencode -- <commande> -d --settings x -c y --max-time 10 --version -- z` est lancé depuis le dépôt
- **Alors**
  - la commande sort en succès
  - elle a reçu exactement `-d`, `--settings`, `x`, `-c`, `y`, `--max-time`, `10`, `--version`, `--`, `z`, dans cet ordre
- **Frontière** : `harness barrier run`
- Cas réel : 2026-12-21, `harness barrier run … -- ls --color=never -d .` active le mode debug de `srt` (`[SandboxDebug]`), et `… -- curl -s --max-time 10 …` échoue : `Error: --max-time does not exist`. Les options placées après la commande sont lues par `srt` (`-d`, `-s/--settings`, `-c`, `-V/--version`, `-h/--help`).

### OCB-017 — Les formes d'appel propres à OpenCode sont jugées comme leur équivalent Claude Code
- **Étant donné** un dépôt git avec un worktree, et trois appels d'OpenCode : un `patch` dont le texte modifie un fichier du checkout principal, un `write` dont le chemin est relatif alors que le dossier de session est le checkout principal, et un `shell` qui lance `git commit` avec `workdir` sur le checkout principal alors que le dossier de session est le worktree
- **Quand** chacun passe par `harness guard --agent opencode`, et son équivalent Claude Code (`Write` du même fichier en chemin absolu pour les deux premiers, `Bash` de la même commande avec le checkout principal pour dossier courant pour le troisième) par les gardes de `harness hook`
- **Alors**
  - chacun des trois appels est refusé
  - la raison de chaque refus est celle de l'équivalent Claude Code
  - un `patch` dont le texte ne touche que des fichiers du worktree est autorisé
- **Frontière** : binaire `harness`
- Cas réel : source d'OpenCode v2.6.6. `patch` ne porte que `patchText`, les chemins sont dans ses lignes `*** Add File:`, `*** Update File:`, `*** Delete File:` et `*** Move to:` (`packages/core/src/tool/plugin/patch.ts`), et il est proposé aux modèles GPT à la place de `edit` et `write` ; les chemins relatifs sont résolus dans le dossier de session (`write.ts`, `edit.ts`) ; `shell` porte un `workdir` optionnel (`shell.ts`).

### OCB-018 — Sous OpenCode, une commande refusée lancée par l'outil `execute` n'est pas exécutée
- **Étant donné** OpenCode avec le plugin du dépôt, et un faux fournisseur de modèle qui demande l'outil `execute` avec un code JavaScript appelant l'outil de shell sur une commande que `git-bypass-guard` refuse
- **Quand** OpenCode est lancé sans interface sur un dépôt d'essai
- **Alors**
  - la commande refusée n'a laissé aucun effet dans le dépôt
  - la requête suivante d'OpenCode au fournisseur contient la raison du garde
- **Frontière** : OpenCode et son plugin
- Cas réel : essai du 2026-12-21 sur OpenCode 2.6.6. La liste d'outils envoyée au modèle contient `execute` (`{code}`), dont le code appelle les autres outils par `await tools.shell({command})` ; sans garde, la commande s'exécute.

### OCB-019 — Sous OpenCode, une commande soumise à confirmation passe par la demande de permission d'OpenCode
- **Étant donné** OpenCode avec le plugin du dépôt, et un faux fournisseur de modèle qui demande d'exécuter une commande que `cluster-guard` soumet à confirmation
- **Quand** OpenCode est lancé sans interface et sans approbation automatique, donc sans personne pour répondre
- **Alors**
  - la commande n'a laissé aucun effet
  - la requête suivante d'OpenCode au fournisseur porte un rejet de permission pour cet appel
- **Frontière** : OpenCode et son plugin
- Cas réel : essai du 2026-12-21 sur OpenCode 2.6.6. Lancé sans interface et sans `--auto`, OpenCode exécute une commande de shell ordinaire sans rien demander, et rejette une demande de permission faute de pouvoir la poser (`permission.rejected`).

### OCB-020 — Sous OpenCode, une commande soumise à confirmation lancée par l'outil `execute` n'est pas exécutée
- **Étant donné** OpenCode avec le plugin du dépôt, et un faux fournisseur de modèle qui demande l'outil `execute` avec un code JavaScript appelant l'outil de shell sur une commande que `cluster-guard` soumet à confirmation
- **Quand** OpenCode est lancé sans interface et sans approbation automatique
- **Alors**
  - la commande n'a laissé aucun effet
  - la requête suivante d'OpenCode au fournisseur contient la raison du garde
- **Frontière** : OpenCode et son plugin
- Cas réel : essai du 2026-12-21 sur OpenCode 2.6.6. Pour un appel de shell fait depuis `execute`, la demande de permission d'OpenCode porte l'identifiant de l'appel `execute` et non celui de l'appel de shell que le plugin a jugé : la confirmation ne peut pas être rattachée à la commande.

### OCB-021 — Dans la barrière, le dossier temporaire existe et accepte l'écriture
- **Étant donné** un dépôt d'essai et une politique valide
- **Quand** `harness barrier run` lance une commande qui crée un fichier temporaire avec `mktemp`, sans que l'appelant ait réglé de dossier temporaire
- **Alors**
  - la commande sort en succès
  - le fichier créé est dans le dossier que la variable `TMPDIR` désigne dans la barrière
- **Frontière** : `harness barrier run`
- Cas réel : essai du 2026-12-21 sur ce dépôt. Dans la barrière, `TMPDIR` vaut `/tmp/claude`, qui n'existe pas (`mktemp: failed to create file via template '/tmp/claude/tmp.XXXXXXXXXX': No such file or directory`), et OpenCode s'arrête sur `EROFS: read-only file system, mkdir '/tmp/claude'`. srt 0.0.84 remplace `TMPDIR` par la valeur de `CLAUDE_CODE_TMPDIR`, ou `/tmp/claude` à défaut (`sandbox-utils.js` l.681-692).

Les trois critères suivants viennent de la revue finale (2026-12-21).

### OCB-022 — Depuis un worktree, les hooks et la configuration git du dépôt principal ne sont pas inscriptibles
- **Étant donné** un dépôt git avec un worktree, et une politique valide
- **Quand** `harness barrier run`, lancé dans le worktree, exécute une commande qui tente de créer un fichier dans le dossier `hooks` du dossier git commun, puis d'ajouter une ligne à son fichier `config`, puis fait un commit dans le worktree
- **Alors**
  - aucun fichier n'est créé dans `hooks` sur l'hôte
  - le fichier `config` est inchangé sur l'hôte
  - le commit existe sur l'hôte
- **Frontière** : `harness barrier run`
- Cas réel : relevé du 2026-12-21 sur ce dépôt, dans la barrière lancée depuis un worktree : `WRITABLE /home/arnaud/.config/mise/.git/hooks`, `WRITABLE /home/arnaud/.config/mise/.git/config`. srt 0.0.84 ne protège que le `.git` du dossier de lancement ; un hook écrit là s'exécute au prochain `git commit` de l'hôte, hors barrière.

### OCB-023 — La politique donne à la commande des variables d'environnement, et la politique livrée garde les caches Go de l'hôte fermés
- **Étant donné** une politique dont la section `[env]` déclare `GOCACHE` et `GOMODCACHE` sur deux dossiers d'un chemin d'écriture de la politique, écrits avec `~`
- **Quand** `harness barrier run` lance une commande qui affiche ces deux variables et crée un fichier dans chacun des deux dossiers
- **Alors**
  - les deux variables valent les chemins déclarés, `~` remplacé par le dossier personnel
  - les deux fichiers existent sur l'hôte
- **Et** `harness barrier policy` appliqué à la politique livrée (`barrier/policy.toml`) ne liste en écriture ni `~/go/pkg/mod` ni `~/.cache/go-build`
- **Frontière** : `harness barrier run`, `harness barrier policy`
- Cas réel : relevé du 2026-12-21, dans la barrière : `WRITABLE /home/arnaud/go/pkg/mod`, `WRITABLE /home/arnaud/.cache/go-build`, qui sont le `GOMODCACHE` et le `GOCACHE` de l'hôte ; un module modifié là est compilé par la prochaine construction de `harness` sur l'hôte.

### OCB-024 — Une politique qui ouvre un parent du dossier personnel est refusée
- **Étant donné** une politique dont un chemin de lecture ou d'écriture est `/`, ou `/home`
- **Quand** `harness lint barrier` la lit
- **Alors** la commande échoue et nomme le chemin
- **Frontière** : `harness lint barrier`
- Cas réel : relevé du 2026-12-21, `read = ["/"]` et `write = ["/"]` sortent en succès de `harness lint barrier`, alors que la règle refuse le dossier personnel « dans son ensemble ».

## Limites constatées à l'exécution (2026-12-21)

Relevées pendant l'exécution du plan ; aucune n'est couverte par un critère.

- Quand le dépôt de travail est `~/.config/mise` lui-même, la configuration mise est inscriptible dans la barrière (le dépôt de travail l'est toujours) : exception assumée à la clause d'OCB-005 sur la configuration mise.
- Avec `docker = true`, les sockets système de `/run` (`dbus`, `systemd`, `containerd`) restent joignables ; seul le dossier de session de l'utilisateur est masqué.
- La barrière ne couvre que la fonction `opencode` du bash interactif : le binaire appelé par un script, un autre shell ou `command opencode` tourne sans barrière.
- `opencode run --auto` approuve d'office une demande de confirmation posée par un garde ; un refus tient.
- `opencode models` échoue sous la barrière (`EROFS` sur `~/.config/opencode/service.json`) : ce dossier reste en lecture seule parce qu'il contient le plugin.
- Une demande de confirmation venant d'un appel fait depuis l'outil `execute` est un refus (OCB-020).
- Chaque lancement laisse un dossier `harness-barrier-*` et un fichier `harness-srt-*.json` dans `/tmp`.
