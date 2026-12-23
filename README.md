# Configuration mise globale

Ce dépôt est la configuration mise globale d'un poste (`~/.config/mise`).
Il installe les outils, active mise et fnox dans bash et amorce fnox.

## Déployer un poste

```sh
curl -fsSL https://mise.run | sh
export PATH="$HOME/.local/bin:$PATH"
mise bootstrap --adopt Wihrt/mise
```

Si `git` manque, mise propose de l'installer avec le gestionnaire de paquets
avant de cloner.

Au premier passage, mise installe les outils avant que la tâche `bootstrap`
ne demande le `GITHUB_TOKEN`. Beaucoup d'outils viennent de GitHub, dont l'API
limite les appels anonymes à 60 par heure : passez le token dès l'adoption.

```sh
read -rsp "Token GitHub : " GITHUB_TOKEN && export GITHUB_TOKEN
mise bootstrap --adopt Wihrt/mise
```

Si l'installation des outils échoue malgré tout, relancez `mise bootstrap` :
il reprend là où il s'est arrêté.

`--adopt` clone ce dépôt dans `~/.config/mise`, qui doit être absent ou vide,
puis lance `mise bootstrap`. Sur un poste existant, déplacez d'abord l'ancien
`~/.config/mise`. Ouvrez ensuite un nouveau shell.

Pour mettre un poste à jour après un changement du dépôt :

```sh
mise bootstrap --update
```

> **Attention : à lancer depuis un terminal, avant la prochaine session Claude.**
> Après avoir tiré un changement qui ajoute un hook à `claude/settings.json`,
> lancez `mise bootstrap --update` avant d'ouvrir Claude Code.
> `~/.claude/settings.json` est un lien vers ce dépôt : un `harness` plus ancien
> répond `unknown hook` avec le code 2, et le code 2 d'un hook `PreToolUse` bloque
> tous les appels Bash, y compris la tentative de l'agent de lancer `bootstrap`.

## Ce que fait `mise bootstrap`

| Étape          | Effet                                                                                                                            |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| dotfiles       | Ajoute `~/.local/bin` au `PATH` de `~/.bashrc` et `~/.bash_profile`, et le bloc `fnox activate` dans `~/.bashrc`                 |
| shell          | Ajoute l'activation de mise : complète dans `~/.bashrc`, par shims dans `~/.bash_profile`                                        |
| packages       | Installe Docker (`docker.io`, Compose, Buildx) et `skopeo` avec apt (sudo)                                                                         |
| tools          | Installe les outils de `[tools]`                                                                                                 |
| tâche          | [`tasks/bootstrap`](tasks/bootstrap) : clé age et config fnox globale, `GITHUB_TOKEN` et clé API Anthropic `RTK_ANTHROPIC_API_KEY` (la tâche déplace une clé stockée sous l'ancien nom `ANTHROPIC_API_KEY` vers `RTK_ANTHROPIC_API_KEY`), identité et authentification git GitHub, `rtk init --global`, groupe `docker`, complétions bash |

Chaque étape ne modifie que ce qui diffère de la configuration, et la tâche
peut être relancée sans effet de bord.

## fnox

Au premier passage, la tâche génère `~/.config/fnox/age.txt` (la clé privée du
poste, à ne jamais partager) et `~/.config/fnox/config.toml`, qui chiffre les
secrets pour cette clé. Les secrets d'un poste ne se déchiffrent pas sur un
autre.

La tâche demande ensuite, une seule fois par poste, les secrets globaux que
`fnox activate` exporte dans chaque shell :

| Secret                  | Usage                                                |
| ----------------------- | ---------------------------------------------------- |
| `GITHUB_TOKEN`          | `gh`, et mise pour éviter la limite de l'API GitHub  |
| `RTK_ANTHROPIC_API_KEY` | Clé API Anthropic des tâches que rtk délègue à Haiku |

Pour changer une valeur : `fnox set --global <SECRET>`.

## rtk

Le `postinstall` de `rtk` lance `rtk init --global --auto-patch` à chaque
nouvelle version : hook Claude Code dans `~/.claude/settings.json` et
`~/.claude/RTK.md`, sans question. La tâche `bootstrap` le relance aussi pour
une version déjà installée ; la commande est idempotente.

Lancer `claude` : Remote Control et hooks rtk. Lancer `rtk claude` : proxy rtk
(-56 % mesuré), sans Remote Control.

## Déployer le harnais

`claude/` et `rtk/` sont posés dans `~/.claude` et `~/.config/rtk` par des
liens, déclarés dans les `[dotfiles]` de `conf.d/harness.toml` (le harnais) et
de `config.toml` (rtk, `RTK.md`, le `settings.json` du poste) : un par fichier (`CLAUDE.md`, `RTK.md`,
`settings.json`, les trois fichiers rtk), un par dossier (`agents`,
`pipelines`), un par skill. L'étape dotfiles de `mise bootstrap` les pose ;
`mise dot apply` le fait seul. Ce qui n'est pas listé (skills synchronisés,
mémoire, plugins, état de rtk) n'est pas touché.

Sur un poste qui a déjà un `~/.claude` fait de vrais fichiers, mise refuse de
les écraser. La bascule se fait une fois, à la main :

```sh
tar czf ~/claude-avant-liens.tgz -C ~ .claude/CLAUDE.md .claude/RTK.md .claude/settings.json .claude/agents .claude/skills .config/rtk
mise dot apply --dry-run          # ce qui va changer
mise dot apply --force            # remplace les fichiers par les liens
mise bootstrap --update           # compile ~/.local/bin/harness, appelé par settings.json
```

Ensuite une modification du harnais est une merge request sur ce dépôt, puis
`git pull` dans `~/.config/mise` : les liens pointent déjà vers la copie de
travail. Un nouveau skill demande sa ligne dans `conf.d/harness.toml` ;
`mise run lint:harness` refuse un skill qui n'en a pas.

## Harnais seul et image

Le dépôt sert deux usages, tenus par deux fichiers (ADR 0013) :

| Fichier               | Usage   | Contenu                                                                                  |
| --------------------- | ------- | ---------------------------------------------------------------------------------------- |
| `conf.d/harness.toml` | harnais | `claude`, `gh`, `glab`, `jq`, `adr-tools` ; les liens vers `~/.claude`                   |
| `config.toml`         | poste   | le reste : outils humains et de projet, paquets, rtk, fnox, Semble, `settings.json` du poste |

mise charge `conf.d/harness.toml` à côté de `config.toml`. Un poste a les deux ;
une machine d'agent ne reçoit que le premier, avec `claude/` et le binaire
`harness`. Les outils d'un projet viennent du `mise.toml` du projet.

Le harnais lie `~/.claude/settings.json` à `claude/settings.harness.json` (les
hooks du harnais et `permissions.deny`). `config.toml` redéclare ce lien vers
`claude/settings.json`, qui ajoute les hooks rtk et les préférences : sur une
même clé, `config.toml` l'emporte. Les deux fichiers portent les mêmes hooks
`harness hook …` et le même `permissions.deny` ; `mise run test:dotfiles`
(SEP-003) échoue s'ils divergent.

[`docker/agent/Dockerfile`](docker/agent/Dockerfile) construit une image Alpine
qui lance Claude Code avec le harnais seul, compilé depuis le commit de
l'image :

```sh
docker build -f docker/agent/Dockerfile -t mise-agent --build-arg AGENT_UID="$(id -u)" .
docker run --rm -it -e ANTHROPIC_API_KEY -e GITHUB_TOKEN -v "$PWD:/workspace" mise-agent
```

- Le contexte de build est la racine du dépôt. `--secret id=github_token,env=GITHUB_TOKEN`
  évite la limite de l'API GitHub pendant l'installation des outils.
- L'image n'a aucun outil de projet : dans le conteneur, `mise install` pose
  ceux du `mise.toml` du dépôt monté. Il faut du réseau, et `GITHUB_TOKEN` pour
  les outils `github:`.
- Semble n'y est pas (pas de paquet musl) : l'agent cherche au grep, et le hook
  `search-hint` se tait.
- `/workspace` est une configuration mise de confiance (`MISE_TRUSTED_CONFIG_PATHS`) :
  n'y monter que des dépôts dont on accepte le `mise.toml`.
- Le workflow `agent-image` construit l'image sur les merge requests qui la
  touchent ; il ne la publie pas.

## Harnais

Les hooks Claude Code et la fusion des piles sont un binaire Go, `harness` ;
la porte de couverture (`qg gate coverage`) et la lecture des fichiers locaux
(`qg local forge|cas-reels`) sont un second binaire, `qg`, construit du même
module, qui porte aussi les verdicts du workflow factory
(`qg factory plan-ready|next|done|review-clean|delivered|task-base|review-verdict|review-budget|feedback|instruct|branch`). Les sources sont dans [`harness/`](harness/)
(architecture hexagonale : `internal/domain`, `internal/app`,
`internal/adapters`, assemblage dans `cmd/harness/` et `cmd/qg/`).
Ses tests sont en Go : tests unitaires à côté du code, tests d'acceptation en
boîte noire dans [`harness/acceptance/`](harness/acceptance/) (ils compilent le
binaire et le lancent sur des dépôts git jetables).

`mise run check normal|full` appelle aussi `qg gate tests` après les suites :
la passe échoue quand une suite de `CHECK_TASKS` nommée `test:*` n'a pas tourné
(`NOT RUN`, en `full`), n'a écrit aucun JUnit (`NO REPORT`) ou n'y a joué aucun
test (`NO TESTS`), et, en `full`, quand un test est sauté (`SKIPPED`) ; la table
`[exceptions.tests]` de `stack.toml` excuse une suite ou un test sauté (`STALE
EXCEPTION` en `full` pour une exception devenue inutile). Sans `harness` (ou avec un `harness` qui ne connaît pas la
porte), `check full` échoue avec `check: no gate on the tests`, `check normal`
avertit seulement.

Avec une base, la porte juge aussi les commits de `<base>..HEAD` : un commit
d'acceptation (`test(<slug>): acceptance`) porte une ligne `Criteres: <IDs>`
(`Criteres: PRF-001, PRF-002`). Lignes qui refusent la passe : `UNKNOWN CRITERION`
(aucune spec suivie ne l'a), `NO TEST FOR` (aucun test passé dont le nom contient
l'ID), `NO CRITERION` (un commit `feat` sans `Criteres:` dans la plage),
`ACCEPTANCE TOUCHED` (un commit suivant touche un fichier d'un commit
d'acceptation ; le registre `TESTS.md` est hors de cette règle). Ces lignes
bloquantes vont aussi dans `GITHUB_STEP_SUMMARY`, section « La porte des tests ».

La porte montre aussi, sans refuser, ce que la merge request change à sa règle (lignes `RULE CHANGED <sujet> <chemin>`,
et, dans `GITHUB_STEP_SUMMARY`, une section « La règle a changé ») : la valeur de `CHECK_TASKS`, les `#MISE sources=`,
`[exceptions]` de `stack.toml`, `COVERAGE.md`, `mise-tasks/mutation/`, les hooks, la CI et les tests supprimés.

La tâche `bootstrap` le compile dans `~/.local/bin/harness` à chaque passage :
après un changement de hook, relancez `mise bootstrap --update`
**depuis un terminal, avant la prochaine session Claude** : un binaire plus ancien
que `settings.json` répond `unknown hook` (code 2) et bloque tous les appels Bash,
la tentative de l'agent de le recompiler comprise.

Les hooks de `claude/settings.json`, un par ligne, sans compter le hook `rtk hook claude` (qui condense la sortie des commandes, voir `claude/RTK.md`), déclaré sur `PreToolUse` et sur `PostToolUse`. Avant chaque appel d'outil (`PreToolUse`) :
- `require-worktree` : refuse les éditions et les commits du checkout principal ;
- `guard-subagent-model` : refuse un sous-agent sur un modèle plus fort que celui permis ;
- `never-merge` : refuse la fusion à la main, demande l'accord pour `harness merge-stack` ;
- `cluster-guard` : demande l'accord avant une écriture sur un cluster ou sur de l'infrastructure réelle ;
- `shell-guard` : refuse un shell lancé pour exécuter une chaîne (`bash -c`, `eval`, tube vers `sh`, shell nu donné par un lanceur ou `xargs`, `sudo -s`/`-i`, `su -c`, `runuser -c`, `flock -c`, `env -S`, `npx -c`, `parallel` sans commande) : lancer la commande directement, ou en faire une tâche mise, et le refus dit l'alternative (`runuser -u USER -- CMD`, `sudo -u USER CMD`, `flock FICHIER CMD`, `mise exec -- CMD`) ;
- `tooling-guard` : tant que `qg local tooling` échoue sur le dépôt du commit, ne laisse passer que les commits `chore(tooling)` et `docs` ;
- `search-hint` : rappelle Semble quand une recherche se lit comme une question.

Au début d'une session (`SessionStart`) : `tooling-status` montre le résultat de l'audit d'outillage du dépôt.

`permissions.deny` de `claude/settings.json` interdit à Claude de lire et de modifier `~/.ssh`, `~/.aws`, `~/.config/fnox/age.txt` et `~/.config/fnox/bw_session` avec ses outils `Read` et `Edit`.
La limite : ces règles ne couvrent pas Bash (`grep -r`, un script qui ouvre le fichier), voir https://code.claude.com/docs/en/permissions.md.

Il fusionne aussi une pile de merge requests relue, à la demande :
`harness merge-stack <MR du haut>` fusionne du bas vers le haut, puis prouve que
la branche par défaut porte le code du haut de la pile et que son pipeline est
vert (`--validate '<commande>'` quand le dépôt n'a pas de pipeline, `--dry-run`
pour vérifier sans fusionner). Le hook `never-merge` demande votre accord à
chaque appel ; `gh pr merge` et `glab mr merge` restent refusés. Spec :
[`claude/docs/specs/2026-11-13-fusion-de-pile-design.md`](claude/docs/specs/2026-11-13-fusion-de-pile-design.md).

Sa configuration vient de l'environnement : `HOME`, `KUBECONFIG`,
`CLAUDE_CODE_SUBAGENT_MODEL`, `CLAUDE_AGENTS_DIR`, `CLAUDE_LOCAL_DIR`. Il lit l'appel d'outil sur
l'entrée standard, écrit sa décision sur la sortie standard et ses erreurs sur
la sortie d'erreur.

## Fabro

Fabro (moteur de workflows, épinglé dans `.config/mise.toml`) se monte en local sans jeton GitHub : `mise run fabro:server` écrit sous `$HOME/.fabro` les réglages (authentification par jeton de développement), l'environnement `local`, `session.secret` et `dev.token` (mode 0600), démarre le serveur s'il ne tourne pas et connecte la CLI. Relancée, la tâche ne change ni secret ni jeton. Le serveur écoute sur une socket Unix de `$HOME/.fabro` : aucun port à choisir.

Déposer ensuite la clé du fournisseur, puis lancer un workflow avec l'environnement `local` :

Les commandes `fabro` passent par mise (`mise exec -- fabro …`) : l'environnement de `.config/mise.toml` coupe la télémétrie et la vérification de mise à jour (`FABRO_TELEMETRY=off`, `FABRO_NO_UPGRADE_CHECK=1`). La clé se lit au terminal, sans jamais s'écrire :

```bash
read -rs K && printf %s "$K" | mise exec -- fabro provider login --provider anthropic --api-key-stdin
mise exec -- fabro run hello --environment local
```

Le workflow `factory` (`.fabro/workflows/factory`) enchaîne une livraison : plan, porte des critères, approbation humaine, puis pour chaque tâche du plan l'agent d'acceptation, l'agent d'implémentation, le check et une revue de tâche dont `qg factory review-verdict` lit le verdict (trois refus mènent à la porte d'arbitrage ; `mise run factory:feedback` rend l'écart à l'agent rappelé), enfin diagramme, revue, approbation finale et publication vers `origin` (`factory/<nom de la spec>`). Aux portes d'arbitrage et de livraison, une ligne `A: …`, `I: …` ou `R: …` est une consigne écrite : `mise run factory:instruct <lettre>` (`qg factory instruct --for <lettre>`) la range comme l'écart que `factory:feedback` rend, et le run repart vers l'acceptation ou l'implémentation ; un texte sans la lettre attendue repose la question. Ses nœuds de commande lancent les tâches `factory:*` ; la spec arrive par `--goal` et doit être commitée sur la branche d'où le run part (Fabro travaille dans un clone de l'état commité ; la base du run est la pointe de cette branche) :

```bash
mise exec -- fabro run factory --environment local --goal docs/superpowers/specs/<spec>.md
```

## Archon

Le workflow `factory` existe aussi pour Archon (`.archon/workflows/factory.yaml`, moteur épinglé dans `.config/mise.toml`), pour comparer les deux moteurs. Mêmes portes que le graphe Fabro, mêmes tâches `factory:*` ; deux différences :

- la livraison est une pile : une branche `factory/<spec>-<slug>` et une merge request par tâche du plan, chacune sur celle du dessous (`mise run factory:publish-stack`, par `gh` ou `glab` selon l'origine) ;
- les agents sont des Claude Code, avec leur connexion habituelle (abonnement ou clé), dans un worktree de `.claude/worktrees/` : les gardes `harness hook` du poste s'appliquent.

Une fois par poste, installer le fournisseur et déclarer le dépôt :

```bash
mise exec -- archon provider add claude
mise exec -- archon project add --path . --name mise
```

Lancer un run sur une spec commitée et poussée sur la branche de base, puis répondre à ses questions (plan, arbitrage, livraison) :

```bash
mise exec -- archon workflow run --workflow factory --project mise --input spec=docs/superpowers/specs/<spec>.md --message "Livre la spec"
mise exec -- archon workflow attention
mise exec -- archon workflow answer --ref <ref> --choose approve
mise exec -- archon workflow resume --run <id>
```

`--text "…"` joint une consigne à une réponse : l'agent rappelé la lit. `--base <branche>` part d'une autre branche, qui devient la base de la première merge request. `archon serve` ou `archon workflow wake` reprennent seuls les runs répondus. Un run interrompu se reprend par `archon workflow resume --run <id>`.

## Recherche de code

[Semble](https://github.com/MinishLab/semble) cherche du code par intention.
Il est installé par mise (`pipx:semble`) et son serveur MCP est déclaré à
Claude Code par la tâche `bootstrap` ; rien ne tourne en permanence, l'index se
construit à la première recherche d'un dépôt. Le hook `search-hint` rappelle
Semble quand une recherche au grep se lit comme une question ; il ne bloque
jamais. Spec :
[`claude/docs/specs/2026-11-13-recherche-semble-design.md`](claude/docs/specs/2026-11-13-recherche-semble-design.md).

## Caches partagés

`[env]` fixe `TF_PLUGIN_CACHE_DIR` sur `~/.cache/opentofu/providers`, créé par
la tâche `bootstrap` : chaque `tofu init`, dans un dépôt ou dans une copie de
travail jetable, relie le provider déjà téléchargé. OpenTofu verrouille ce
dossier, plusieurs `init` peuvent tourner en même temps.

Les autres outils partagent déjà leur cache par utilisateur, sans réglage : uv
(`~/.cache/uv`), npm (`~/.npm`), Go (`~/go/pkg/mod`), Helm (`~/.cache/helm`),
navigateurs Playwright (`~/.cache/ms-playwright`).

## Docker

Docker Engine vient d'apt : `docker.io`, `docker-compose-v2` pour
`docker compose`, et `docker-buildx`. Le paquet active `dockerd` à
l'installation. La tâche `bootstrap` ajoute l'utilisateur au groupe `docker`
(sudo) : c'est effectif à la prochaine connexion, ou tout de suite avec
`newgrp docker`. kind et tilt utilisent Docker sans réglage supplémentaire.

`skopeo` (apt) copie et inspecte des images d'un registre à l'autre sans démon.

## Git

La tâche `bootstrap` configure git globalement :

- l'identité (`user.name`, `user.email`), reprise du compte GitHub du
  `GITHUB_TOKEN` si elle n'est pas déjà définie. Un e-mail GitHub privé est
  remplacé par l'adresse `noreply` du compte ;
- l'authentification HTTPS sur GitHub par `gh`, via son shim mise.
  `gh auth setup-git` écrirait le chemin versionné de `gh`, qui casse à chaque
  mise à jour.

L'authentification sur les instances GitLab reste à configurer à la main.

## Complétions bash

La tâche génère les complétions des outils qui en fournissent dans
`~/.local/share/bash-completion/completions`. bash-completion les charge à la
première touche Tab, sans ralentir le démarrage du shell. Elles sont
régénérées à chaque `mise bootstrap`.
