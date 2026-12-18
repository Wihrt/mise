# Garde-fous repris d'ECC

## Intention

Everything Claude Code (ECC, `affaan-m/ecc` v2.2.3, MIT) a été comparé au harnais le 2026-12-07 (analyse : https://claude.ai/artifact/1CjGRC4JJWJfAKyzjzCUMb). Il en ressort cinq trous vérifiés, qu'on comble en réécrivant les idées d'ECC dans notre harnais, sans importer de fichier ECC :

- l'agent peut contourner les hooks git (prek) par un flag ;
- l'agent peut lire des secrets du poste par ses outils de lecture ;
- l'agent peut affaiblir un contrôle de qualité en modifiant sa configuration sans que je le voie ;
- rien ne vérifie que les skills, agents et hooks livrés par ce dépôt sont bien formés ;
- rien ne détecte un caractère invisible (largeur nulle, bidi, tag Unicode) caché dans une instruction lue par l'agent.

## Objectifs

- A1 : refuser, dans une commande Bash, toute forme qui désactive ou détourne les hooks git.
- A2 : refuser par les règles natives de Claude Code la lecture et l'écriture des clés du poste (SSH, AWS, clé et session fnox).
- A3 : soumettre à ma confirmation (`ask`) toute écriture d'un fichier de configuration de qualité.
- B4 : un contrôle `harness lint claude` qui valide skills, agents et commandes de hook, et remplace `.config/lint-harness`.
- B5 : un contrôle `harness lint unicode` qui refuse les caractères invisibles dans `claude/` et `docs/`.

## Non-objectifs

- Le lot C de l'analyse (skill `db-migrations`, revue parallèle façon `orch-review`, hook PreCompact) : écarté pour l'instant.
- Couvrir les lectures de secrets que Claude Code ne sait pas lire dans Bash (`grep -r`, un script Python), ni les écritures de config faites par Bash (`sed -i .golangci.yml`) : limites acceptées.
- Un contournement construit à l'exécution (`git $(echo --no-verify)`) : non lisible, déjà refusé quand il passe par un shell à chaîne (`shell-guard`).

## Anti-objectifs

- Un mécanisme pour désactiver un garde-fou (variable d'environnement, liste d'exceptions par branche) : contraire à la règle « ne jamais lever un hook ».
- Un refus sur une demande légitime de modifier une config : A3 demande, il ne refuse pas.
- Une décision prise en bash : toute logique est en Go, avec ses tests.

## Approches

| Point | Retenu | Écarté | Pourquoi |
|---|---|---|---|
| A1 | Politique Go `git-bypass-guard` sur Bash, branchée comme hook à part | L'ajouter à `never-merge` ou `shell-guard` | Chaque politique a un rôle ; le parseur `domain.Invocation` est partagé |
| A2 | `permissions.deny` natif de `claude/settings.json` | Une politique Go analysant les chemins lus par Bash | Trop de commandes lisent un fichier (cat, less, cp, tar…) pour un gain incertain |
| A3 | Politique Go `config-guard` sur Edit/Write/NotebookEdit répondant `ask` | `deny` strict ; exception par branche | Choix de l'utilisateur : `ask` ne bloque jamais une demande légitime ; l'exception par branche est contournable |
| B4 | Sous-commande `harness lint claude` | Garder et étendre `.config/lint-harness` (bash) | Le script décide : la règle le fait passer en Go |
| B5 | Sous-commande `harness lint unicode` | Un outil externe | Aucun outil packagé pour mise trouvé ; le contrôle tient en un parcours de runes |

## Conception

### A1 — `git-bypass-guard`

Hook `harness hook git-bypass-guard`, PreToolUse `Bash`. Pour chaque invocation `git` lue par le parseur (y compris derrière `env`, `sudo`, `time`, `command`, et dans une chaîne `&&`, `;`, `|`), refus (`deny`) si :

- sous-commande `commit` ou `push` avec `--no-verify` ; `commit` avec `-n` (seul ou groupé : `-nm`, `-anm`) ; `push` n'a pas de `-n` de contournement (`-n` y est `--dry-run`) ;
- une option globale `-c` dont la clé, sans casse, est `core.hooksPath`, `include.path` ou `includeIf.<condition>.path`, quelle que soit la sous-commande ;
- `git config` (y compris `--global`, `--local`, `--add`) qui écrit l'une de ces clés ;
- la variable d'environnement `GIT_CONFIG_COUNT` posée devant `git` (préfixe `VAR=…` ou `env VAR=…`), ou `GIT_CONFIG_PARAMETERS`.

Lecture permise : `git config --get core.hooksPath`, `git config -l`. Le message de refus nomme la forme refusée et la sortie : corriger ce que le hook signale, ou me laisser lancer la commande.

### A2 — `permissions.deny`

`claude/settings.json` reçoit `permissions.deny` :

Les `.env` ne sont pas visés (décision de l'utilisateur, 2026-12-07) : l'environnement est déclaré par mise, les secrets par fnox (chiffrés par `age.txt`, ici refusé) ; un `.env` est rare, et un motif `.env*` bloquerait les modèles `.env.example`.

```json
"Read(~/.ssh/**)", "Edit(~/.ssh/**)",
"Read(~/.aws/**)", "Edit(~/.aws/**)",
"Read(~/.config/fnox/age.txt)", "Edit(~/.config/fnox/age.txt)",
"Read(~/.config/fnox/bw_session)", "Edit(~/.config/fnox/bw_session)"
```

Faits de la documentation (https://code.claude.com/docs/en/permissions.md, lue le 2026-12-07) :
- `~/chemin` part du dossier personnel.
- deny est évalué avant ask et allow, et l'emporte sur un hook PreToolUse qui répond allow.
- une règle `Edit` couvre Write et NotebookEdit ; une règle `Read` ne couvre pas NotebookEdit, d'où les deux.
- dans Bash, les règles s'appliquent aux commandes que Claude Code sait lire (`cat`, `head`, `tail`, `sed`, `tee`, redirections), pas à `grep -r` ni à un script qui ouvre le fichier lui-même : limite acceptée.

### A3 — `config-guard`

Hook `harness hook config-guard`, PreToolUse `Edit|Write|NotebookEdit`. Répond `ask` quand le nom du fichier visé (base, chemin relatif au dépôt) correspond à :

- `.golangci.yml`, `.golangci.yaml`, `.golangci.toml`, `ruff.toml`, `.ruff.toml`, `pyproject.toml`
- `.pre-commit-config.yaml`, `mise.toml`, `mise.*.toml`, `.mise.toml`, tout fichier sous `mise-tasks/lint/`, `mise-tasks/test/`, `mise-tasks/mutation*`
- tout fichier sous `.github/workflows/`, `.gitlab-ci.yml`, tout fichier sous `.gitlab/ci/`
- `renovate.json`, `renovate.json5`, `.renovaterc*`
- `.coveragerc`, `.gremlins.yaml`, `stack.toml`

Sinon : `allow` (laisser passer, les autres hooks décident). Le message nomme le fichier et la raison : « fichier de configuration de qualité : confirmez que la modification est demandée ». La liste est une table Go unique, testée.

### B4 — `harness lint claude [--root <dir>]`

Sortie : une ligne `lint:claude: <fichier>: <problème>` par défaut, code 1 s'il y en a, 0 sinon. Contrôles :

1. reprise de `.config/lint-harness`, messages gardés mot pour mot après le préfixe : chaque `claude/skills/<s>/` a son entrée `[dotfiles]` dans `config.toml` (`skill without a [dotfiles] entry: <s>`), chaque source `[dotfiles]` existe (`[dotfiles] source does not exist: <source>`), chaque fichier de `mise-tasks/test/` et `mise-tasks/mutation/` contient la ligne exacte `unset $(git rev-parse --local-env-vars)` (`test task without the git env unset: <chemin relatif>`) ;
2. chaque `claude/skills/*/SKILL.md` a un frontmatter YAML avec `name` égal au nom du dossier et `description` non vide ;
3. chaque `claude/agents/*.md` a un frontmatter avec `name` égal au nom du fichier, `description` non vide, et `model` s'il est présent parmi `sonnet`, `haiku` ;
4. chaque lien Markdown relatif (`[x](chemin)`) d'un `SKILL.md` ou d'un agent pointe vers un fichier existant ;
5. chaque commande de hook de `claude/settings.json` de la forme `~/.local/bin/harness hook <nom>` nomme un hook que `harness hook` connaît.

`mise-tasks/lint/harness` appelle `harness lint claude` ; `.config/lint-harness` et ses tests bats sont supprimés.

Le contrôle « description commençant par Use when » proposé à l'analyse n'est pas retenu comme erreur : des skills livrées (`find-skills`, `kubernetes-skill`) ont une autre forme ; une règle de forme se discute à part.

### B5 — `harness lint unicode [--root <dir>] [chemins…]`

Parcourt les fichiers texte sous `claude/` et `docs/` (ou les chemins donnés, comme prek les passe). Refuse : U+200B–U+200F, U+202A–U+202E, U+2060–U+2064, U+2066–U+2069, U+FEFF hors début de fichier, U+E0000–U+E007F (tags). Sortie : `lint:unicode: <fichier>:<ligne>:<colonne>: U+XXXX <nom court>`, code 1 si trouvé. Branché par une tâche `mise-tasks/lint/unicode`, un hook prek `lint-unicode`, et donc `mise run check` en CI.

### Intégration

Les deux hooks s'ajoutent à `claude/settings.json` à côté des autres, et à la table de dispatch de `harness hook`. Les deux sous-commandes s'ajoutent à l'usage de `harness`.

## Diagramme

```mermaid
flowchart TD
    main["harness/cmd/harness"]
    app["harness/internal/app"]
    domain["harness/internal/domain"]
    lint["harness/internal/app/lint"]
    main --> app
    main --> lint
    app --> domain
    lint --> domain
```

```mermaid
classDiagram
    class GitBypassGuard
    class ConfigGuard
    class Request
    class Decision
    class Invocation
    GitBypassGuard --> Invocation
    GitBypassGuard --> Decision
    ConfigGuard --> Request
    ConfigGuard --> Decision
```

### Précisions (choix de l'orchestrateur, issus de la relecture du constructeur)

- **A1, périmètre élargi** : sont aussi refusés `--no-verify` sur `merge`, `am` et `rebase` ; les variables `SKIP`, `PRE_COMMIT_ALLOW_NO_CONFIG` et `HUSKY` posées devant `git` ; la définition d'un alias (`git config alias.<x>` ou `-c alias.<x>=`) dont la valeur contient `--no-verify` ou, pour un alias de `commit`, `-n` ; `prek uninstall`. Hors périmètre : `rm .git/hooks/*` (une suppression de fichier, pas une commande git).
- **A1, parseur** : `domain.Invocation` gagne un accès aux affectations `NAME=valeur` que `Unwrap` retire (préfixe direct et après `env`). Les gardes existants n'en dépendent pas et ne changent pas de comportement.
- **A3, correspondance** : les entrées « nom de fichier » valent à toute profondeur ; les entrées « dossier » (`mise-tasks/lint/`, `.github/workflows/`, `.gitlab/ci/`) correspondent quand le chemin absolu contient ce segment de dossier. Les hooks ne voient que des chemins absolus, et les worktrees vivent sous `<dépôt>/.claude/worktrees/`.
- **A3, effet sur le travail en pile** : une tâche qui modifie `mise.toml`, une tâche lint ou prek déclenche une confirmation à chaque écriture. C'est le comportement voulu (choix `ask`). Le hook n'est actif qu'une fois le binaire et `settings.json` déployés, donc pas pendant la construction de cette pile.
- **B4, contrôle 1** : `config.toml` est lu par go-toml (déjà dépendance) ; chaque skill a une entrée de clé `~/.claude/skills/<s>` dont `source` vaut `claude/skills/<s>`. Les agents sont déployés comme un dossier, sans entrée par agent. `.config/lint-harness`, ses deux tests dans `.config/tests/dotfiles.bats` (l. 46 et 52) et sa mention dans `mise-tasks/lint/shell` sont retirés ; `check-order.bats` et le reste de `dotfiles.bats` restent.
- **B4, critères existants** : HAR-004 (`.config/tests/dotfiles.bats:45`) et HOOK-002 (`claude/hooks/tests/hook-env.bats:37`) appellent `.config/lint-harness <racine>`. Leur texte ne change pas ; leur test appelle désormais `harness lint claude --root <racine>`. La MR B4 les liste en `Critères modifiés` (frontière seule).
- **B4/B5, lecture des fichiers** : `app/lint` reçoit un `fs.FS` (le binaire passe `os.DirFS(root)`), testable en mémoire ; il n'importe aucun adaptateur. Le type `Problem` vit dans `domain`.
- **B5, emojis** : U+200D (ZWJ) est permis quand il suit un pictogramme (U+2600–U+27BF, U+1F000–U+1FAFF) ; ailleurs, refusé. U+200C est refusé (le dépôt n'a pas de texte persan ou indien). U+FE0F n'est pas dans la liste.
- **B5, fichiers lus** : sans chemins, parcours du système de fichiers sous `<root>/claude` et `<root>/docs`, en sautant `.git` ; avec des chemins (prek), seuls ceux-là sont lus, sans filtre. Les dossiers de test sont de simples dossiers. Le hook prek limite lui-même les fichiers par `files: ^(claude|docs)/`.

### Laissé au constructeur

- Les noms internes des fonctions et le découpage des fichiers Go dans `app/lint`.
- La détection « fichier texte » de B5 (octet nul dans les premiers 8 Ko : binaire).

## Critères d'acceptation

### BYP-001 — Les formes de contournement des hooks git sont refusées
- **Étant donné** le binaire `harness`
- **Quand** `harness hook git-bypass-guard` reçoit un appel Bash dont la commande est l'une de : `git commit --no-verify -m x`, `git commit -nm x`, `git push --no-verify`, `git -c core.hooksPath=/dev/null commit -m x`, `git -c CORE.HOOKSPATH=x push`, `git -c include.path=x commit`, `git -c includeIf.gitdir:x.path=y commit`, `git config core.hooksPath /tmp`, `git config --global core.hooksPath x`, `GIT_CONFIG_COUNT=1 git commit -m x`, `env GIT_CONFIG_PARAMETERS=x git push`, `cd x && git commit --no-verify`, `sudo git push --no-verify`, `git merge --no-verify x`, `git rebase --no-verify main`, `SKIP=lint-go git commit -m x`, `HUSKY=0 git push`, `git config alias.ci "commit --no-verify"`, `git -c alias.ci="commit -n" ci -m x`, `prek uninstall`
- **Alors**
  - la sortie porte `"permissionDecision":"deny"`
  - la raison nomme la forme refusée
- **Frontière** : binaire `harness`, entrée JSON de hook

### BYP-002 — Les usages légitimes de git passent
- **Étant donné** le binaire `harness`
- **Quand** `harness hook git-bypass-guard` reçoit : `git commit -m x`, `git push`, `git push -n`, `git config --get core.hooksPath`, `git config -l`, `git -c user.name=x commit -m x`, `git log --no-verify-signatures`, `grep -- --no-verify file`, `git commit -m "doc: --no-verify est refusé"`, `git config alias.st status`, `prek run --all-files`, `SKIP=x mise run lint`
- **Alors**
  - la sortie est vide et le code de sortie 0
- **Frontière** : binaire `harness`

### BYP-003 — Le hook est branché
- **Étant donné** `claude/settings.json` du dépôt
- **Quand** on lit ses hooks PreToolUse
- **Alors**
  - une entrée de matcher `Bash` lance `~/.local/bin/harness hook git-bypass-guard`
- **Frontière** : fichier `claude/settings.json`

### PRM-001 — Les fichiers de secrets du poste sont refusés en lecture et en écriture
- **Étant donné** `claude/settings.json` du dépôt
- **Quand** on lit `permissions.deny`
- **Alors**
  - il contient une règle `Read` et une règle `Edit` couvrant chacun de : `~/.ssh/`, `~/.aws/`, `~/.config/fnox/age.txt`, `~/.config/fnox/bw_session`
  - aucune règle de `permissions.allow` ne recouvre ces chemins
- **Frontière** : fichier `claude/settings.json`

### CFG-001 — Écrire une configuration de qualité demande confirmation
- **Étant donné** le binaire `harness`
- **Quand** `harness hook config-guard` reçoit un appel `Edit`, `Write` ou `NotebookEdit` dont le chemin est l'un des fichiers de la liste de la conception (au moins un par famille : linter Go, linter Python, prek, tâche lint/test/mutation, CI GitHub, CI GitLab, Renovate, coverage/mutation), que ce fichier existe déjà, en chemin absolu ou relatif, à la racine ou dans un sous-dossier
- **Changement du 2026-12-18** : le fichier doit exister, et `mise.toml`, `.mise.toml`, `mise.*.toml` et `stack.toml` sortent de la liste (critères ALG-005 et ALG-006 de `2026-12-18-allegement-des-gardes-design.md`)
- **Alors**
  - la sortie porte `"permissionDecision":"ask"`
  - la raison nomme le fichier
- **Frontière** : binaire `harness`

### CFG-002 — Les autres fichiers et outils passent
- **Étant donné** le binaire `harness`
- **Quand** `harness hook config-guard` reçoit un `Edit` de `main.go`, de `docs/mise.md`, de `harness/go.mod`, ou un appel `Bash` quelconque
- **Alors**
  - la sortie est vide et le code de sortie 0
- **Frontière** : binaire `harness`

### CFG-003 — Le hook est branché
- **Étant donné** `claude/settings.json` du dépôt
- **Quand** on lit ses hooks PreToolUse
- **Alors**
  - une entrée dont le matcher couvre `Edit`, `Write` et `NotebookEdit` lance `~/.local/bin/harness hook config-guard`
- **Frontière** : fichier `claude/settings.json`

### LNT-001 — Un dépôt conforme passe
- **Étant donné** un dépôt de test avec une skill, un agent, un `config.toml` et un `claude/settings.json` conformes
- **Quand** `harness lint claude --root <dépôt>` est lancé
- **Alors**
  - le code de sortie est 0 et la sortie est vide
- **Frontière** : binaire `harness`

### LNT-002 — Chaque défaut est nommé
- **Étant donné** un dépôt de test portant, chacun dans un cas séparé : une skill sans entrée `[dotfiles]`, une source `[dotfiles]` absente, un `SKILL.md` sans frontmatter, un `name` différent du dossier, une `description` vide, un agent au `model` `opus`, un lien relatif cassé, une commande de hook nommant un hook inconnu
- **Quand** `harness lint claude --root <dépôt>` est lancé
- **Alors**
  - le code de sortie est 1
  - la sortie contient une ligne `lint:claude:` nommant le fichier fautif et le défaut
- **Frontière** : binaire `harness`

### LNT-003 — Le dépôt lui-même passe, par la tâche de lint
- **Étant donné** ce dépôt
- **Quand** `mise run lint:harness` est lancé
- **Alors**
  - il lance `harness lint claude` et sort en 0
  - `.config/lint-harness` n'existe plus
- **Frontière** : tâche mise

### UNI-001 — Les caractères invisibles sont refusés et situés
- **Étant donné** un dossier de test dont un fichier `claude/skills/x/SKILL.md` contient, chacun dans un cas séparé : U+200B, U+202E, U+2066, U+FEFF en milieu de fichier, U+E0041, U+200D entre deux lettres
- **Quand** `harness lint unicode --root <dossier>` est lancé
- **Alors**
  - le code de sortie est 1
  - la sortie contient `lint:unicode: claude/skills/x/SKILL.md:<ligne>:<colonne>: U+<code>`
- **Frontière** : binaire `harness`

### UNI-002 — Le texte ordinaire passe
- **Étant donné** un dossier de test avec du français accentué, des emojis (dont une séquence avec U+200D entre deux pictogrammes), des espaces insécables (U+00A0), un BOM en tout début de fichier, et un fichier binaire
- **Quand** `harness lint unicode --root <dossier>` est lancé
- **Alors**
  - le code de sortie est 0 et la sortie est vide
- **Frontière** : binaire `harness`

### UNI-003 — Le contrôle est branché
- **Étant donné** ce dépôt
- **Quand** on lit `mise-tasks/lint/unicode` et `.pre-commit-config.yaml`
- **Alors**
  - la tâche `lint:unicode` lance `harness lint unicode`
  - un hook prek `lint-unicode` lance `mise run lint:unicode`
  - `mise run lint:unicode` sort en 0 sur ce dépôt
- **Frontière** : tâche mise, configuration prek
