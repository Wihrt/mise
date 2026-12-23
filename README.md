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
| tâche          | [`tasks/bootstrap`](tasks/bootstrap) : clé age et config fnox globale, `GITHUB_TOKEN`, jetons facultatifs de l'agent `AGENT_GITHUB_TOKEN` et `AGENT_GITLAB_TOKEN` (donnés à `claude` seul par la fonction de `shell/claude-agent.bash`) et clé API Anthropic `RTK_ANTHROPIC_API_KEY` (la tâche déplace une clé stockée sous l'ancien nom `ANTHROPIC_API_KEY` vers `RTK_ANTHROPIC_API_KEY`), identité et authentification git GitHub, `rtk init --global`, groupe `docker`, complétions bash |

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
| `AGENT_GITHUB_TOKEN`    | Facultatif : `GH_TOKEN` du seul processus `claude`   |
| `AGENT_GITLAB_TOKEN`    | Facultatif : `GITLAB_ACCESS_TOKEN` du seul `claude`  |

L'agent `claude` a ses propres dossiers mise (`~/.local/share/mise-agent`, `~/.cache/mise-agent`) et lit les installations de l'utilisateur en lecture seule ; les variables viennent du hook de session `harness hook agent-env`, qui les donne aux seules commandes Bash, avec les caches de l'agent sous `~/.cache/agent` (prek, modules et build Go, uv).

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
module. Les sources sont dans [`harness/`](harness/)
(architecture hexagonale : `internal/domain`, `internal/app`,
`internal/adapters`, assemblage dans `cmd/harness/` et `cmd/qg/`).
Ses tests sont en Go : tests unitaires à côté du code, tests d'acceptation en
boîte noire dans [`harness/acceptance/`](harness/acceptance/) (ils compilent le
binaire et le lancent sur des dépôts git jetables).

`mise run quality-gate` rend le verdict d'une merge request : il lance
`qg run --base "$CHECK_BASE"`, sur un arbre committé. La passe fige d'abord les
empreintes de la base, de la tête et de leur ancêtre commun (ligne
`BASE <empreinte> HEAD <empreinte> COMMITS <n>`), puis joue les règles, la complexité,
`TEST CODE IN PRODUCTION`, `lint`, `qg criteria`, les suites de `CHECK_TASKS`, puis les
portes qui lisent leurs rapports ; `stack.toml`, `TESTS.md`, les specs et les sources sont
lus dans la tête figée. Un nom de base que git résout vers plusieurs références est
refusé (code 2) : écrivez `refs/remotes/origin/<branche>`, `refs/heads/<branche>` ou une
empreinte. C'est la commande
à lancer avant d'ouvrir une merge request. `harness check run` la lance et en
écrit la preuve, qui n'est qu'une aide locale : la passe tourne avec
l'environnement de l'appelant, qui peut désigner un autre `qg` (`CHECK_QG`,
`PATH`). Seule la passe de la CI juge une merge request. `mise run check lite` (prek sur l'index) et
`mise run check normal` (les suites que le diff touche) sont des aides locales,
sans valeur de preuve.

`quality-gate` et `check normal` appellent `qg gate tests` après les suites :
la passe échoue quand une suite de `CHECK_TASKS` nommée `test:*` n'a pas tourné
(`NOT RUN`, sous `quality-gate`), n'a écrit aucun JUnit (`NO REPORT`) ou n'y a joué aucun
test (`NO TESTS`), et, sous `quality-gate`, quand un test est sauté (`SKIPPED`) ; la table
`[exceptions.tests]` de `stack.toml` excuse une suite ou un test sauté (`STALE
EXCEPTION` sous `quality-gate` pour une exception devenue inutile). Une porte qui
ne peut pas conclure fait échouer `quality-gate` ; `check normal` avertit
seulement (`check: no gate on the tests`).

Avec une base, la porte juge aussi les commits de `<base>..HEAD` : un commit
d'acceptation (`test(<slug>): acceptance`) porte une ligne `Criteres: <IDs>`
(`Criteres: PRF-001, PRF-002`). Lignes qui refusent la passe : `UNKNOWN CRITERION`
(aucune spec suivie ne l'a), `NO TEST FOR` (aucun test passé dont le nom contient
l'ID), `NO CRITERION` (sans `Criteres:` ni `Sans-critere: <raison>` dans la plage : un
fichier à qui elle ajoute du code de production Go ou Python, ou, à défaut, un commit `feat`),
`ACCEPTANCE TOUCHED` (un commit suivant touche un fichier d'un commit
d'acceptation ; le registre `TESTS.md` est hors de cette règle). Ces lignes
bloquantes vont aussi dans `GITHUB_STEP_SUMMARY`, section « La porte des tests ».

`TEST CODE IN PRODUCTION <fichier> <import>` refuse un fichier Go de production de la
tête (tous les modules, contraintes de construction comprises) qui importe un paquet
rangé dans un dossier `test`, `tests`, `acceptance` ou `testdata` ; `qg gate tests` et
`qg run` la jouent, sans exception possible. Elle ne lit que Go : un code de production
Python qui importe un dossier de tests n'est pas refusé. Toute la tête est jugée : un
import d'un dossier de tests qui existe déjà doit être retiré avant d'adopter la porte.
Un paquet `main` rangé dans un dossier de tests et construit par autre chose (un
`Dockerfile`, une tâche) n'est pas vu. `go`
applique les `replace` et le `vendor/` du module principal à toute la compilation :
la porte lit donc une seule table pour tout le dépôt (chaque `go.mod` et `go.work` hors
des dossiers de tests, et le `vendor/` à côté de chacun), et un seul dossier de tests
parmi ceux d'un chemin d'import suffit à le refuser. Le C que cgo inclut n'est pas lu :
un `#include` d'un fichier d'un dossier de tests n'est pas vu. Ce que le code de
production atteint est dans le commit, et jugé, ou refusé par `FOLDER OUTSIDE THE
REPOSITORY <fichier> <chemin ou import>` : un `replace` ou un `use` absolu ou qui sort
du dépôt (même pour y revenir), un lien absolu, sortant ou en boucle, un
sous-module, un import d'un module du dépôt dont aucun dossier ne contient de fichier
Go commité (un paquet généré et ignoré par git ; une dépendance qu'un `go.mod` requiert
sous un chemin plus long n'en est pas un), un `use` sans `go.mod` commité. Un
fichier `.go` de production qui est un lien doit mener à du Go de production du
commit ; sinon `TEST CODE IN PRODUCTION` ou `UNJUDGED GO FILE <fichier> <cible>`. Un
`go.mod` que `go` ne sait pas lire, avec du Go de production sous lui, arrête la passe :
un gabarit nomme le sien `go.mod.tmpl`.

`qg gate bodies --base <rev>`, aussi joué par `qg run`, remplace le corps de chaque
fonction Go de production changée et rejoue les tests de son paquet. Lignes qui
refusent : `BODY SURVIVED` (aucun test ne voit le remplacement), `BODY NOT JUDGED`
(la porte ne sait pas la juger) et `STALE EXCEPTION`. La table `[exceptions.bodies]`
de `stack.toml` (clé `"<fichier> <fonction>"`, valeur la raison) excuse seulement
`BODY NOT JUDGED`. Un seul remplacement vu suffit : une fonction qui rend une valeur
et une erreur passe quand seule l'erreur est vérifiée. La porte ne liste ni les
fonctions littérales des variables ni le code des dossiers de tests. Le code Go copié sous
`vendor/` ou généré, sans test dans son paquet, est refusé : aucune exception n'existe.

`qg run` (tâche `quality-gate`) joue aussi la porte de complexité, qui se lance
seule par `qg gate complexity --base <rev>` : une fonction Go de production au-dessus de 10 en
complexité cyclomatique ou de 15 en complexité cognitive est refusée si elle est
nouvelle, ou si cette mesure a augmenté depuis la base
(`TOO COMPLEX <fichier>:<ligne> <fonction> cyclomatic=<n> cognitive=<n>`).

Est nouvelle aussi une fonction renommée, ou dont le type récepteur est renommé : son
texte n'est plus celui d'avant. Un dossier de paquet renommé ou une fonction déplacée
telle quelle ne la rendent pas nouvelle (`init` et `_` changés ne se comparent que dans
leur fichier). Les fonctions littérales des variables de paquet sont mesurées sous le
nom de la variable, `Nom.1`, `Nom.2` quand elle en porte plusieurs. La table
`[exceptions.complexity]` de `stack.toml` excuse une fonction refusée (ligne
`EXCEPTION`). Sa clé porte les mesures approuvées :
`"<fichier> <fonction> cyclomatic=<n> cognitive=<n>"`, la ligne `TOO COMPLEX` sans son
préfixe ni son numéro de ligne ; la valeur est la raison, jamais vide. Elle ne vaut que
pour ces mesures : la fonction qui grossit est refusée de nouveau. Elle vaut pour une
seule fonction : deux `init` (ou deux `_`) d'un même fichier aux mêmes mesures ne peuvent
pas partager une approbation, il faut les simplifier ou les séparer. `STALE EXCEPTION` quand la fonction a changé sans en avoir besoin,
n'a plus ces mesures ou n'existe plus. Le code Go des fichiers et des dossiers de tests n'est pas mesuré ; le
code sous `vendor/` ou généré est jugé comme le reste.

La porte montre aussi, sans refuser, ce que la merge request change à sa règle (lignes `RULE CHANGED <sujet> <chemin>`,
et, dans `GITHUB_STEP_SUMMARY`, une section « La règle a changé ») : la valeur de `CHECK_TASKS`, les `#MISE sources=`,
`[exceptions]` de `stack.toml`, `COVERAGE.md`, `mise-tasks/mutation/`, les hooks, la CI et les tests supprimés.

`qg rules` demande aussi un accord pour un fichier de tests qui perd tous ses tests
(`TEST DELETED`) et pour un chemin que `TESTS.md` ne nomme plus sous `Implemented by`
pour son critère (`ACCEPTED TEST CHANGED`), sauf si le critère est remplacé
(`Replaces:`) et que le chemin reste nommé. Un fichier de tests qui garde un seul test
n'est pas signalé comme vidé.

La porte de mutation (`qg gate mutation`, contre l'ancêtre commun avec la base) ne laisse
passer que les mutants `KILLED`, `NOT VIABLE` et `RUN TIMED OUT` (compté dans `timed_out`
et affiché) ; `FLAKY` et tout statut inconnu refusent.

La tâche `bootstrap` le compile dans `~/.local/bin/harness` à chaque passage :
après un changement de hook, relancez `mise bootstrap --update`
**depuis un terminal, avant la prochaine session Claude** : un binaire plus ancien
que `settings.json` répond `unknown hook` (code 2) et bloque tous les appels Bash,
la tentative de l'agent de le recompiler comprise.

Les hooks de `claude/settings.json`, un par ligne, sans compter le hook `rtk hook claude` (qui condense la sortie des commandes, voir `claude/RTK.md`), déclaré sur `PreToolUse` et sur `PostToolUse`. Avant chaque appel d'outil (`PreToolUse`) :
- `require-worktree` : refuse les éditions et les commits du checkout principal ;
- `guard-subagent-model` : refuse un sous-agent sur un modèle plus fort que celui permis ;
- `never-merge` : refuse la fusion à la main ; `harness merge-stack` est lancé par l'utilisateur, jamais par l'agent (le hook demande l'accord) ;
- `cluster-guard` : demande l'accord avant une écriture sur un cluster ou sur de l'infrastructure réelle ;
- `shell-guard` : refuse un shell lancé pour exécuter une chaîne (`bash -c`, `eval`, tube vers `sh`, shell nu donné par un lanceur ou `xargs`, `sudo -s`/`-i`, `su -c`, `runuser -c`, `flock -c`, `env -S`, `npx -c`, `parallel` sans commande) : lancer la commande directement, ou en faire une tâche mise, et le refus dit l'alternative (`runuser -u USER -- CMD`, `sudo -u USER CMD`, `flock FICHIER CMD`, `mise exec -- CMD`) ;
- `tooling-guard` : tant que `qg local tooling` échoue sur le dépôt du commit, ne laisse passer que les commits `chore(tooling)` et `docs` ;
- `search-hint` : rappelle Semble quand une recherche se lit comme une question.

Au début d'une session (`SessionStart`) : `tooling-status` montre le résultat de l'audit d'outillage du dépôt ; `agent-env` donne aux commandes Bash de l'agent leurs variables mise et caches.

`permissions.deny` de `claude/settings.json` interdit à Claude de lire et de modifier `~/.ssh`, `~/.aws`, `~/.config/fnox/age.txt` et `~/.config/fnox/bw_session` avec ses outils `Read` et `Edit`.
La limite : ces règles ne couvrent pas Bash (`grep -r`, un script qui ouvre le fichier), voir https://code.claude.com/docs/en/permissions.md.

Il fusionne aussi une pile de merge requests relue, à la demande :
`harness merge-stack <MR du haut>` fusionne du bas vers le haut, puis prouve que
la branche par défaut porte le code du haut de la pile et que son pipeline est
vert (`--validate '<commande>'` quand le dépôt n'a pas de pipeline, `--dry-run`
pour vérifier sans fusionner). Vous la lancez vous-même, depuis votre terminal ; l'agent
s'arrête au lien de la merge request, et `gh pr merge` et `glab mr merge`
restent refusés. Spec :
[`claude/docs/specs/2026-11-13-fusion-de-pile-design.md`](claude/docs/specs/2026-11-13-fusion-de-pile-design.md).

Sa configuration vient de l'environnement : `HOME`, `KUBECONFIG`,
`CLAUDE_CODE_SUBAGENT_MODEL`, `CLAUDE_AGENTS_DIR`, `CLAUDE_LOCAL_DIR`. Il lit l'appel d'outil sur
l'entrée standard, écrit sa décision sur la sortie standard et ses erreurs sur
la sortie d'erreur.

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
