# Outillage imposé : `stack.toml`, audit et garde-fou

Date : 2026-12-01. Statut : proposé. ADR : `docs/adr/0005-un-depot-declare-ce-qu-il-est-et-le-harnais-verifie-son-outillage.md`.

## Intention

Avant de travailler dans un dépôt, il faut savoir qu'il est outillé : prek, `mise.toml` qui porte tout, tâches de lint et de test, tests d'architecture, unitaires, d'acceptation, de mutation, configuration Renovate. Aujourd'hui cette règle est une phrase de `stacked-tdd-mr` (« dépôt non conforme : la première tâche est `chore(tooling)` ») : c'est l'agent qui juge, rien ne vérifie.

On veut que le harnais l'impose. Un agent envoyé sur un dépôt vide ou ancien pose d'abord le socle, et ne peut rien livrer d'autre tant qu'il n'y est pas. L'environnement d'exécution cesse d'être une condition : on part de zéro et ça marche, à l'identique en local et en CI. C'est aussi ce qui permet de laisser un agent travailler en sécurité, avec assez de contraintes pour s'en sortir.

Ce document est le premier de six chantiers. Les cinq autres ajoutent des exigences à l'audit quand l'outil qui les satisfait existe :
2. deux niveaux de vérification et la release par cocogitto, en tâche mise : `check` est la porte d'une fonctionnalité (rapide, sans appel payant, mutation sur le diff) ; une porte de release y ajoute ce qui est long ou coûteux (mutation complète, charge, DAST, appels à un service payant) ;
3. sécurité : SAST, code mort, DAST ;
4. tests d'API (Bruno), d'IHM (Playwright), de charge ;
5. `TESTS.md` en Given/When/Then : un point d'entrée à la racine qui renvoie à un fichier par type de test (unitaires, API, IHM, charge…), pour relire d'un coup ce qui est testé et décider ce qu'on livre ;
6. gabarits GitLab : tâche mise seule, tâche mise avec podman, cache.

## Objectifs

- Un dépôt déclare ce qu'il est dans un fichier lisible, `stack.toml`, écrit par une étape d'initialisation.
- Une commande déterministe dit, exigence par exigence, si le dépôt est outillé.
- Tant qu'il ne l'est pas, seuls les commits d'outillage et de documentation passent.
- Un besoin se nomme par son rôle (`load`, `sast`), jamais par un outil : le projet garde l'outil qu'il a déjà, pourvu qu'une tâche mise le lance.
- Un dépôt est conforme ou non, d'où qu'il vienne : aucune mention de DevKit dans la déclaration.

## Non-objectifs

- Prouver que l'outillage marche : c'est `mise run check`. L'audit vérifie la présence et le branchement.
- Les exigences des chantiers 2 à 6. Leurs clés sont réservées dès maintenant (voir « Besoins »), leurs règles viendront avec eux.
- Poser le socle à la place de l'agent : c'est le rôle de `repo-tooling`.
- Détecter par le code si un service expose une API ou une IHM : c'est déclaré.

## Anti-objectifs

- Un faux vert : un audit qui passe parce qu'une ligne a été retirée de la déclaration.
- Un garde-fou qu'un agent contourne en changeant un mot (un type de commit, un nom de fichier).
- Un audit qui exige ce que rien ne fournit encore : il bloquerait tout dépôt sans remède.

## Contraintes

- Les hooks du harnais sont des politiques sur un appel d'outil (`harness hook <nom>`, `claude/settings.json`, `PreToolUse`) : `require-worktree` refuse déjà les commits du checkout principal en lisant la commande `git commit` (`harness/internal/app/worktree.go`).
- `harness local stack` détecte la pile par les fichiers (`go.mod` et `cmd/` ou `internal/` ; `pyproject.toml` et `src/` ; `Dockerfile`). Un monorepo est déclaré par `monorepo_root` et `config_roots` du `mise.toml` racine (ADR 0004).
- `SessionStart` est un point d'accroche existant de `claude/settings.json`.
- Règle des scripts : ce qui décide un résultat est en Go, avec tests ; l'exploration et le jugement sont un travail d'agent, donc un skill.
- Les gabarits de `repo-tooling` (`claude/skills/repo-tooling/templates/`) fournissent le socle, les tests unitaires, d'architecture, de frontière et la mutation. Ils ne fournissent pas encore Bruno, Playwright, test de charge, SAST, DAST, `TESTS.md`, ni la release par cocogitto.
- Ce dépôt est lui-même un dépôt : il doit passer l'audit, sinon le garde-fou y bloque tout travail.

## Approches

Comment le harnais impose :
1. Une commande d'audit que les skills appellent. Écartée seule : c'est encore le skill qui décide d'obéir.
2. **L'audit, plus un garde-fou sur les commits (retenue par l'utilisateur).** Tant que l'audit échoue, seuls `chore(tooling)` et `docs` passent. Le premier commit d'outillage d'un vieux dépôt peut être gros : accepté, il est nécessaire.
3. L'audit injecté au début de session. Gardée en complément de la 2, pour que l'agent voie l'état sans dépendre d'un skill ; informative seulement.

Où le dépôt déclare ce qu'il est :
1. Dans les réponses Copier de DevKit. Écartée par l'utilisateur : un projet peut ne pas utiliser DevKit.
2. **Dans `stack.toml`, écrit par une étape d'initialisation (retenue par l'utilisateur).**
3. Par détection dans le code. Écartée : peu fiable, contraire à un audit déterministe.

## Conception

### Trois pièces

| Pièce | Nature | Rôle |
|---|---|---|
| `repo-init` | skill (jugement) | explore le dépôt, écrit ou met à jour `stack.toml` |
| `harness local tooling` | commande Go (déterministe) | lit `stack.toml`, calcule les exigences, vérifie leur présence |
| `harness hook tooling-guard` | hook `PreToolUse` sur `Bash` | refuse les commits hors outillage tant que l'audit échoue |

Plus `harness hook tooling-status`, sur `SessionStart` : il imprime le résultat de l'audit du dépôt courant dans le contexte de la session.

### `stack.toml`

À la racine du dépôt. Dans un monorepo, un fichier à la racine (`layout = "monorepo"`, socle commun) et un par dossier de `config_roots` (le service, traité comme un petit dépôt).

```toml
[project]
languages = ["go"]              # go, python ; vide = pas de code d'application
layout    = "single"            # single | monorepo
exposes   = ["api", "worker"]   # api, ui, worker ; vide = bibliothèque, infrastructure
packages  = ["docker", "helm"]  # ce que le projet livre ; vide = rien

[legacy]
tasks = ["Makefile: build, test, lint"]   # lanceurs à reprendre dans mise.toml

# Une entrée par besoin. `task` est la tâche mise qui le remplit ; `tool` est informatif.
[tests.unit]
task = "test:go"
[tests.architecture]
task = "test:go"
[tests.acceptance]
task = "test:container"
[tests.mutation]
task = "mutation"
[tests.load]
tool = "k6"
task = "test:load"

[exceptions]
# architecture = "bibliothèque à paquets racine, décision du 2026-12-01"
```

- Valeurs fermées : `languages` ∈ {`go`, `python`} ; `layout` ∈ {`single`, `monorepo`} ; `exposes` ∈ {`api`, `ui`, `worker`} ; `packages` ∈ {`docker`, `helm`}. Une valeur inconnue est une erreur de l'audit, pas une tolérance : une nouvelle valeur s'ajoute dans le harnais avec ses règles.
- Clés de besoins connues : `unit`, `architecture`, `acceptance`, `mutation`, et, réservées aux chantiers suivants, `api`, `ui`, `load`, `sast`, `dast`, `deadcode`, `vuln` (vulnérabilités connues des dépendances), `secrets` (secrets committés). Une clé inconnue est une erreur. Cas réel des deux dernières : `govulncheck` et `gitleaks` dans `Wihrt/neon-drifters` (`mise.toml:73-79`).
- `[exceptions]` : un besoin exigé dont le dépôt est dispensé, avec la raison. Seul l'utilisateur en décide ; l'audit l'affiche à chaque lancement. Une dispense d'un besoin non exigé est une erreur (dispense périmée).

### Besoins exigés (chantier 1)

| Condition, lue dans `[project]` | Besoins exigés |
|---|---|
| toujours | le socle (ci-dessous) |
| `languages` non vide | `unit`, `architecture`, `acceptance`, `mutation` |
| `languages` vide et `packages` contient `helm` | `unit`, `mutation` |

`exposes` dit ce que le projet fait tourner : une API, une IHM, un worker (un processus qui traite des tâches en arrière-plan, sans rien servir). Un même dépôt peut en avoir plusieurs. Cas réel : `Wihrt/neon-drifters` a `cmd/api`, `cmd/web` et `cmd/worker`, ce dernier prenant les appels IA lents dans une file PostgreSQL. Les règles de `exposes` et des autres clés arrivent avec leurs chantiers : `worker` n'exige rien dans celui-ci, il est déclaré pour que les chantiers suivants sachent qu'il y a des traitements à tester hors requête. D'ici là, une entrée `[tests.<besoin>]` présente pour un besoin non exigé (une clé réservée, ou un des quatre premiers quand la déclaration ne l'exige pas) est vérifiée : elle nomme une `task` non vide, et cette tâche existe dans le `mise.toml` du dossier ; sinon ligne `MISSING`, et `OK <besoin>` si tout va bien. Que `check` ou un hook l'atteigne n'est exigé que d'un besoin exigé : les deux niveaux de vérification (porte d'une fonctionnalité, porte de release) arrivent avec leur chantier. Le besoin lui-même n'est jamais exigé.

Pour chaque besoin exigé et non dispensé, l'audit vérifie :
1. l'entrée `[tests.<besoin>]` existe et nomme une `task` ;
2. cette tâche existe dans le `mise.toml` du dossier ;
3. elle tourne vraiment : la tâche d'entrée `check` l'atteint, ou un hook prek du dépôt la lance (`mise run <tâche>`). « Atteint » se lit dans ce que mise connaît : les `depends` d'une tâche, et les entrées de tâche de son `run` (`{ task = "…" }`, `{ tasks = ["…", "…"] }`), en suivant les tâches ainsi trouvées. Cas réel : dans ce dépôt, `lint` est `prek run --all-files` et `lint:go`, qui porte les règles de couches, n'est lancée que par son hook (`.config/mise.toml`, `.pre-commit-config.yaml`).

**L'enchaînement appartient à mise.** Une tâche d'entrée est une liste de tâches, pas un script qui les relance :

```toml
[tasks.check]
description = "La porte d'une fonctionnalité"
run = [
  { tasks = ["lint", "vuln"] },        # en parallèle
  { task = "test" },
  { task = "mutation" },
  { task = "stack:up" },
  { tasks = ["test:api", "test:ui"] },  # en parallèle, sur la même pile
]
depends_post = ["stack:down"]          # lancé que la porte réussisse ou échoue
```

Une liste `run` s'exécute dans l'ordre et s'arrête à la première erreur ; mise gère le parallélisme des groupes (https://mise.jdx.dev/tasks/task-configuration.html, lue le 2026-12-01). Un script reste permis pour ce que fait une étape, pas pour enchaîner les étapes : une tâche atteinte seulement parce qu'un script appelle `mise run` ou la refait à sa façon n'est pas atteinte pour l'audit. Cas réel : `Wihrt/neon-drifters`, où `gate` lance `tests/gate/gate.sh`, qui enchaîne lint, tests, mutation, Bruno et Playwright par des fonctions bash (`mise.toml:254`, `tests/gate/gate.sh:120-147`) ; l'audit y dirait chaque besoin non atteint.

Un besoin se remplit par n'importe quelle tâche : `[tests.architecture] task = "lint:go"` est recevable quand ce sont des règles de lint qui tiennent les couches.

### Le socle, exigé de tout dépôt

| Exigence | Ce que l'audit regarde |
|---|---|
| `stack.toml` | présent, lisible, valeurs et clés connues |
| Déclaration cohérente | à la racine du dossier jugé : `go.mod` seul ⇒ `go` (`harness local stack` exige en plus `cmd/` ou `internal/`, pas l'audit) dans `languages` ; `pyproject.toml` avec `src/` ⇒ `python` ; `Dockerfile` ⇒ `docker` dans `packages` ; un `Chart.yaml` suivi par git, où qu'il soit sous le dossier ⇒ `helm` ; `monorepo_root = true` ⇔ `layout = "monorepo"`. Le sens est unique : un fichier présent impose la déclaration, l'inverse non (ce dépôt déclare `go` alors que son `go.mod` est sous `harness/`) |
| `mise.toml` | présent (`mise.toml`, `.config/mise.toml` ou `.mise.toml`) ; tâches `setup`, `lint`, `test`, `check`. Outils, tâches et descriptions sont lus dans la configuration **résolue par mise** (includes locaux et `git::` compris), pas dans le seul fichier : un projet DevKit tient ses tâches dans des briques incluses |
| Tout est déclaré | chaque outil de `[tools]` a une version exacte (ni `latest`, ni plage) |
| Tâches documentées | chaque tâche a une `description` ; `MISE.md`, à la racine, est la documentation des tâches générée par mise, et elle est à jour (l'audit la compare à ce que mise génère) |
| Arguments des tâches | une tâche qui prend des arguments les déclare dans sa spécification d'usage (`usage` d'une tâche TOML, lignes `#USAGE` d'une tâche fichier) : `arg` pour un positionnel, `flag` pour une option. Chaque `arg` et chaque `flag` porte `env="<VARIABLE>"`, pour que la valeur puisse venir de l'environnement. Référence : https://mise.jdx.dev/tasks/task-arguments.html, lue le 2026-12-01 (`arg "[environment]" env="DEPLOY_ENV"`, `flag "--region <region>" env="AWS_REGION"`) |
| Tâches en fichiers | une tâche qui lance une commande est un fichier sous `mise-tasks/`, un fichier par tâche avec son script (en-têtes `#MISE description=…`, `#USAGE …`) ; `mise.toml` ne garde que les outils et les tâches qui en composent d'autres (`run` fait seulement d'entrées `{ task = … }` / `{ tasks = [...] }`, ou pas de `run` et des `depends`). Un fichier de tâche est suivi par git. Une tâche en `mise.toml` qui porte une commande donne `MISSING task files: <tâche>: move it to mise-tasks/<chemin>` (ADR 0006) |
| Shell | seulement si une tâche du dossier est un fichier suivi : `shellcheck` et `shfmt` sont chacun lancés par un hook prek non manuel de la configuration du dossier qui sélectionne les fichiers de tâche (`files`, `exclude`, `types`, `always_run`, motifs de la configuration) : un hook local `mise run <tâche>` dont la tâche (ou une tâche qu'elle compose) a un fichier qui nomme la commande sur une ligne hors commentaire, l'outil étant alors dans `[tools]` ; ou le hook amont `shellcheck`/`shfmt`/`shfmt-src`/`shfmt-docker`, sans épinglage. Lecture textuelle : le câblage, pas ce que les outils lisent. Chaque dossier d'un monorepo a sa ligne (`shell`, `<service>/shell`) |
| Décisions d'architecture | `docs/adr/` existe, avec `.adr-dir` et au moins le premier enregistrement |
| Documentation de l'application | `docs/README.md` existe : le point d'entrée de la documentation globale, qui vit sous `docs/` |
| prek | une configuration lisible par prek (`.pre-commit-config.yaml` ou `prek.toml`) ; prek épinglé dans `[tools]` |
| Hooks par mise | tout hook local (`repo: local`) a une entrée qui commence par `mise run ` ; le `rev` de tout dépôt amont est une version fixe (pas `main`, `master`, `HEAD`, `develop`, `trunk`, `latest`, `stable`, `refs/heads/…`, ni absent ; un tag majeur mobile `v1` passe), à la racine et, pour cette seule règle, dans chaque service (`<service>/hooks`) ; les autres viennent d'un dépôt ou des hooks intégrés |
| Renovate | une configuration Renovate ; un hook prek qui la valide : le hook amont `renovate-config-validator` (`renovatebot/pre-commit-hooks`, la forme de `repo-tooling`), ou un hook local `mise run <tâche>` |
| Plus de lanceur parallèle | `[legacy] tasks` vide, et aucun `Makefile`, `Taskfile.yml`, `Taskfile.yaml` ni `justfile` suivi par git à la racine du dossier |

Les fichiers de tâche et leurs bibliothèques passent shellcheck et shfmt, par prek : l'audit le vérifie (ligne `shell`, OUT-017). Les modèles de `repo-tooling` utilisent les hooks amont de shellcheck et de shfmt (roues Python, sans binaire à installer) ; gitleaks reste un hook local `mise run` (tâches `lint:secrets-staged` et `lint:secrets`), parce que ses hooks amont se compilent, demandent Docker ou veulent le binaire dans le `PATH` de git.

### `harness local tooling --repo DIR`

- Une ligne par exigence, dans un ordre stable : `OK <exigence>`, `MISSING <exigence>: <ce qui manque>`, `ACCEPTED <besoin>: <raison>`. Dernière ligne `PASS` ou `FAIL`.
- Codes : 0 `PASS` ; 1 `FAIL` (au moins un `MISSING`) ; 2 erreur d'usage ou de lecture (`ERROR: <message>` puis `FAIL`) : `stack.toml` illisible, valeur ou clé inconnue, dispense périmée, mise introuvable.
- Sans `stack.toml` : une seule ligne `MISSING stack.toml: lancer repo-init`, puis `FAIL`, code 1.
- Monorepo : les lignes de la racine, puis celles de chaque dossier de `config_roots`, préfixées par le dossier. `FAIL` dès qu'un dossier échoue.
- Monorepo, le socle : un service est jugé sur `stack.toml`, la déclaration, `mise.toml`, les outils, les tâches (descriptions), les arguments, les fichiers de tâche, sa ligne `shell` (jugée sur la configuration prek du service lui-même) et ses besoins ; Renovate, prek, les hooks, `docs/adr/`, `docs/README.md`, `MISE.md` et les lanceurs hérités ne sont jugés qu'à la racine (Renovate ne lit que la configuration de la racine ; `mise generate task-docs` ne documente que les tâches du dossier où il tourne, donc `MISE.md` de la racine ne couvre pas les tâches des services, dont seules les descriptions sont jugées).
- Un hook prek dont les `stages` sont seulement `manual` (ou inconnus) ne compte pas : il n'atteint pas sa tâche et ne valide pas Renovate. Une entrée de `config_roots` qui, liens symboliques résolus, sort du dépôt est une erreur, code 2.
- Monorepo, dossier hors `config_roots` : tout autre dossier que la racine, que les dossiers de `config_roots` et que ce qui est sous l'un d'eux, qui porte un `stack.toml` ou une configuration mise (`mise.toml`, `.mise.toml`, `mise.local.toml`, `.mise.local.toml`, `.config/mise.toml`, `.config/mise/config.toml`, `mise/config.toml`) suivi par git, donne une ligne `MISSING <dossier>/config_roots: folder not listed in config_roots of the root mise.toml`, donc `FAIL` : sans elle ce dossier ne serait jamais audité. Seuls les fichiers suivis comptent, pas ceux qu'ignore git ; un dossier sans fichier de configuration n'est pas détecté, l'audit ne devine pas ce qu'est un service.
- Les outils et les tâches viennent de mise, qui lit le disque : un outil ou une tâche dont le fichier de configuration (`source` rapporté par mise) n'est pas suivi par git ne compte pas, et `mise.local.toml` (local par nature) ne compte jamais ; la ligne `mise.toml` le dit.
- La présence d'un fichier se juge sur ce que git suit (`git ls-files`) : `stack.toml`, la configuration mise et prek, `MISE.md`, `.adr-dir`, `docs/README.md`, la configuration Renovate, `go.mod`, `Dockerfile`, `pyproject.toml` et `src/` ; le contenu se lit sur le disque. Un fichier sur le disque seulement donne `MISSING <exigence>: <fichier> is not tracked by git`.
- La commande ne modifie rien et ne lance aucune tâche du dépôt. Pour la configuration résolue elle appelle seulement `mise ls --current --json`, `mise tasks ls --json --hidden`, `mise tasks info` et `mise generate task-docs`. Lire la configuration d'un dépôt fait évaluer ses gabarits et son `[env]` (une commande `exec()` s'exécute) : l'audit ne lève donc jamais le contrôle de confiance de mise. Il ne passe ni `MISE_YES` (retiré de l'environnement transmis à mise, car il ferait enregistrer la confiance) ni `MISE_TRUSTED_CONFIG_PATHS` (celui que l'utilisateur a posé reste). L'audit entier est borné à 20 secondes ; au-delà c'est une erreur, `ERROR: audit timed out`, code 2, et les processus mise en cours sont arrêtés. Si mise ne fait pas confiance au dossier, c'est une erreur, code 2 : `ERROR: mise does not trust <dossier>: read its configuration, then run mise trust`. Si mise ne peut pas résoudre la configuration pour une autre raison (include `git::` jamais récupéré et pas de réseau), c'est aussi une erreur, code 2, qui dit laquelle.

### `harness hook tooling-guard`

Sur chaque `git commit` d'une commande `Bash` (même lecture de commande que `require-worktree`) :
- le dépôt est celui du commit : le `-C` écrit avant `commit` (celui de `git commit -C <rev>` n'en est pas un), sinon le répertoire de l'appel, que suit un `cd <chemin>` littéral (absolu ou relatif) placé avant le commit dans la même commande ; un `cd` dans un sous-shell `( … )` ou une substitution ne vaut que dans celui-ci ; un `cd` vers une variable ou une substitution n'est pas suivi : c'est le répertoire de l'appel qui est jugé ; hors d'un dépôt git, le hook laisse passer ; un dépôt n'est audité qu'une fois par appel ;
- l'audit de ce dépôt est `PASS` : le commit passe ;
- sinon le commit ne passe que si son message, lu dans `-m`, commence par `chore(tooling)` ou par `docs` (avec ou sans portée) ; le refus cite les trois premières lignes `MISSING` et renvoie à `harness local tooling` ;
- message illisible par le hook (pas de `-m`, `-F`, `-C <rev>`, éditeur, `--fixup` ou `--squash` encore en vigueur — git enregistre `fixup! <objet>` —, ou un `-m` que seul un shell calcule : variable, substitution, apostrophes inverses ; les options longues s'abrègent comme git les abrège, `--fix=HEAD`, `--mes`, et un `--no-message` ou `--no-fixup` plus loin annule ce qui précède) pendant que l'audit échoue : refus, avec la demande de passer un texte simple par `-m`. Seule la forme `-m "$(cat <<'EOF' … EOF)"` est lue, sur le corps du document en ligne ;
- un commit `chore(tooling)` ou `docs` à message lisible n'est pas audité : son verdict ne peut pas changer ; l'audit entier est borné à 20 secondes ;
- limites : une configuration suivie mais modifiée sans commit est jugée telle qu'elle est sur le disque ; `shell-guard` ne voit pas : une commande d'un seul mot entre apostrophes donnée à un lanceur quel qu'il soit (`uv run 'bash -c x'`, `xargs 'sh -c x'`, `tmux new '…'`, `git rebase --exec 'sh -c …'`), un interpréteur qui n'est pas un shell (`python -c`, `node -e`), `make SHELL=…`, `bash <(…)`, `entr -s`, `tmux run-shell`/`if-shell`, `env -a`, `time -f`, un lanceur absent de la table `launchers` de `harness/internal/domain/shellstring.go` (la liste est à compléter quand on en trouve un) ; un shell nu est refusé derrière un lanceur mais permis derrière un simple enrobage (`sudo bash`, `env bash`, `nohup bash`, `exec bash`) : incohérence assumée ; la garde est une ceinture contre l'habitude, pas une frontière contre un appelant décidé ; une option à valeur d'un lanceur absente de sa ligne est lue de deux façons (sa valeur, ou la commande), et un shell dans l'une ou l'autre fait refuser, au prix d'un faux refus rare (`uv run --option-inconnue outil bash -c f`) ; la confiance de mise est par chemin : après `mise trust`, un changement de la configuration tiré plus tard est évalué sans nouvelle question ;
- erreur d'audit (code 2 : `stack.toml` illisible, mise introuvable, monorepo invalide) : traitée comme un échec de l'audit, avec la ligne `ERROR: <message>` à la place des lignes `MISSING` : les commits d'outillage et de documentation passent, sans quoi le dépôt ne pourrait plus être réparé ; les autres sont refusés avec le message d'erreur.

Le type de commit est une déclaration de l'agent, pas une preuve : un commit `chore(tooling)` peut contenir autre chose. C'est assumé. La merge request d'outillage est relue, et l'audit reste rouge tant que le socle manque, donc rien d'autre ne peut suivre.

### `harness hook tooling-status`

Au début d'une session ouverte dans un dépôt git : imprime `tooling: PASS`, ou `tooling: FAIL` suivi des seules lignes `MISSING` (ou `ERROR`) de `harness local tooling` et d'une phrase qui dit que, tant que l'audit n'est pas `PASS`, seuls les commits `chore(tooling)` et `docs` passent, et qu'un dépôt sans `stack.toml` commence par le skill `repo-init`. Hors d'un dépôt : rien. Il n'empêche rien.

### Skill `repo-init`

Appelé au début de tout travail dans un dépôt sans `stack.toml`, et quand le dépôt change de nature (nouveau paquet livré, nouvelle exposition).
- Il explore : langages, disposition, ce qui écoute (API, IHM), ce qui est livré, les lanceurs existants et leurs cibles, les tests déjà là et l'outil de chacun.
- Il écrit `stack.toml`. Un besoin déjà servi par un outil du projet garde cet outil (`tool`), la tâche mise restant à écrire.
- Il ne pose pas le socle : il rend la liste de ce que l'audit réclame, que `repo-tooling` traite.
- Le contenu de `docs/README.md` et des ADR reste un travail d'agent relu par l'utilisateur : l'audit ne juge que leur présence. `repo-tooling` dit quoi y mettre (ce que fait l'application, comment elle est construite, comment la lancer ; une décision d'architecture par enregistrement).
- `stack.toml` est relu par l'utilisateur dans la merge request d'outillage ; une dispense ne s'écrit que sur sa décision.

`stacked-tdd-mr` (Setup, étape 3) et `repo-stack` appellent `harness local tooling` au lieu de juger ; `repo-tooling` renvoie à `repo-init` pour un dépôt sans déclaration.

### Ce dépôt

- `Wihrt/mise` reçoit son `stack.toml` et passe l'audit dans la même pile de merge requests, avant que le hook soit branché dans `claude/settings.json`. Ses écarts éventuels au socle sont corrigés là, ou dispensés sur décision de l'utilisateur.

DevKit (`Wihrt/devkit`) est mis de côté (décision du propriétaire du 2026-12-01) : les gabarits de `repo-tooling` sont la source du socle, sous forme d'un arbre de fichiers de tâche à copier.

## Décisions à consigner (ADR 0005)

- Un dépôt déclare ce qu'il est dans `stack.toml` ; le harnais en déduit les exigences et les vérifie.
- Un besoin est nommé par son rôle ; l'outil est le choix du projet.
- Tant que l'audit échoue, seuls les commits d'outillage et de documentation passent.

## Laissé au constructeur

- La forme des paquets Go (domaine des exigences, cas d'usage de l'audit, adaptateurs de lecture TOML, YAML et mise), dans le respect de `hexagonal-go`.
- Comment lire le graphe de `check` : `mise tasks deps` ne montre que `depends`, `depends_post` et `wait_for` ; les entrées de tâche d'un `run` se lisent dans la description des tâches que mise expose en JSON.
- Le texte exact des lignes `MISSING`, pourvu que chacune nomme l'exigence et ce qui manque.
- La lecture de `prek.toml`, si son format diffère de `.pre-commit-config.yaml` autrement que par la syntaxe.
- La commande mise qui génère la documentation des tâches et celle qui expose la spécification d'usage d'une tâche (arguments, options, `env` de chacun), à vérifier sur la version épinglée.

## Critères d'acceptation

Frontière commune : la commande `harness` lancée sur un dépôt jetable construit par le test.

### OUT-001 — Un dépôt sans déclaration est dit non outillé
- **Étant donné** un dépôt git sans `stack.toml`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - la sortie nomme `stack.toml` comme manquant
  - la dernière ligne est `FAIL`
  - le code de sortie est 1

### OUT-002 — Un dépôt outillé passe
- **Étant donné** un dépôt qui porte le socle et, pour sa déclaration, chaque besoin exigé servi par une tâche atteinte par `check`
- **Quand** l'audit est lancé
- **Alors**
  - aucune ligne `MISSING`
  - la dernière ligne est `PASS`, le code de sortie 0
- **Profils** : code Go (`languages = ["go"]`), chart seul (`languages = []`, `packages = ["helm"]`), dépôt sans code ni paquet (socle seul)

### OUT-003 — Chaque exigence manquante est nommée
- **Étant donné** un dépôt outillé auquel on retire une exigence à la fois
- **Quand** l'audit est lancé
- **Alors**
  - une ligne `MISSING` nomme cette exigence
  - la dernière ligne est `FAIL`
- **Profils** : chaque ligne du tableau du socle ; un besoin sans entrée ; une entrée dont la tâche n'existe pas ; une tâche qui existe mais que `check` n'atteint pas ; une tâche que seul un script lancé par `check` appelle (`mise run <tâche>` dans le script)

### OUT-004 — Retirer un besoin de la déclaration ne fait pas passer l'audit
- **Étant donné** un dépôt de code Go dont `stack.toml` n'a pas d'entrée `[tests.mutation]`
- **Quand** l'audit est lancé
- **Alors** une ligne `MISSING` nomme `mutation`, bien que la déclaration n'en parle pas

### OUT-005 — Une déclaration qui contredit le dépôt est refusée
- **Étant donné** un dépôt avec un `go.mod` et `languages = []`
- **Quand** l'audit est lancé
- **Alors**
  - une ligne `MISSING` nomme l'incohérence entre `go.mod` et `languages`
  - la dernière ligne est `FAIL`
- Décision du propriétaire du 2026-12-02 : la règle reste « `go.mod` ⇒ `go` ». Le cas d'un dépôt d'infrastructure avec un `go.mod` de Terratest ne se présentera pas : ces dépôts se testent avec le cadre de test natif d'OpenTofu/Terraform.

### OUT-006 — Une dispense est visible et ne vaut que pour un besoin exigé
- **Étant donné** un dépôt de code Go sans test d'architecture, avec `architecture` dans `[exceptions]` et sa raison
- **Quand** l'audit est lancé
- **Alors**
  - une ligne `ACCEPTED` porte `architecture` et la raison
  - la dernière ligne est `PASS`
- **Et étant donné** la même dispense dans un dépôt sans code
- **Alors** l'audit sort en erreur (code 2) et nomme la dispense périmée

### OUT-007 — Un besoin se remplit par n'importe quel outil
- **Étant donné** deux dépôts identiques dont `[tests.unit]` nomme, l'un `tool = "gotestsum"`, l'autre `tool = "autre-chose"`, avec la même tâche
- **Quand** l'audit est lancé sur chacun
- **Alors** les deux sorties sont identiques

### OUT-008 — Tant que l'audit échoue, seul l'outillage se committe
- **Étant donné** un dépôt dont l'index contient `stack.toml` et dont l'audit est `FAIL`
- **Changement du 2026-12-18** : le dépôt doit avoir un `stack.toml` (critères ALG-011 et ALG-012 de `2026-12-18-allegement-des-gardes-design.md`)
- **Quand** le hook `tooling-guard` reçoit un `git commit -m "<message>"`
- **Alors**
  - `feat: x` est refusé, et le refus cite une exigence manquante
  - `chore(tooling): x` passe
  - `docs: x` passe
- **Et étant donné** le même dépôt devenu `PASS`
- **Alors** `feat: x` passe
- **Frontière** : `harness hook tooling-guard`, entrée JSON de Claude Code

### OUT-009 — Un message que le hook ne lit pas ne passe pas
- **Étant donné** un dépôt dont l'index contient `stack.toml` et dont l'audit est `FAIL`
- **Changement du 2026-12-18** : le dépôt doit avoir un `stack.toml` (critères ALG-011 et ALG-012 de `2026-12-18-allegement-des-gardes-design.md`)
- **Quand** le hook reçoit un `git commit` sans `-m`
- **Alors** le commit est refusé, et le refus demande `-m`
- **Frontière** : `harness hook tooling-guard`

### OUT-010 — Un monorepo est jugé dossier par dossier
- **Étant donné** un monorepo de deux services dont un seul est outillé
- **Quand** l'audit est lancé à la racine
- **Alors**
  - les lignes `MISSING` portent le dossier du service non outillé
  - aucune ligne `MISSING` ne porte le dossier de l'autre
  - la dernière ligne est `FAIL`

### OUT-011 — Le début de session montre l'état
- **Étant donné** un dépôt dont l'audit est `FAIL`
- **Quand** le hook `tooling-status` est lancé dans ce dépôt
- **Alors** sa sortie porte les lignes `MISSING` de l'audit
- **Frontière** : `harness hook tooling-status`

### OUT-012 — Un dossier configuré hors de `config_roots` est signalé
- **Étant donné** un monorepo dont tous les services listés sont outillés, et un dossier de plus qui porte un `stack.toml` suivi par git sans être listé dans `config_roots`
- **Quand** l'audit est lancé à la racine
- **Alors**
  - une ligne `MISSING` porte ce dossier et `config_roots`
  - la dernière ligne est `FAIL`
- **Frontière** : `harness local tooling --repo DIR`

### OUT-013 — Un shell lancé pour exécuter une chaîne est refusé
Décision du 2026-12-01 : une garde ne lit pas la chaîne passée à `bash -c` ; plutôt que de la relire, on refuse la forme. Une commande se lance directement, ou devient une tâche mise.
Changement du 2026-12-18 (ADR 0015, `ALG-001`, `ALG-004`, `ALG-008`) : un shell appelé directement comme commande de l'appel avec `-c` (`bash -c`, `sh -c`, `zsh -c`, `dash -c`, options collées et chemin absolu compris) n'est plus refusé pour sa forme. Sa chaîne lisible est lue par tous les gardes ; sa chaîne illisible est soumise à confirmation. Le refus ci-dessous vaut pour toutes les autres formes : `eval`, script lu sur l'entrée, shell derrière un lanceur.
- **Étant donné** un appel de l'outil Bash
- **Quand** le hook `shell-guard` reçoit un shell qui exécute une chaîne ou un script lu sur son entrée (`-c`, `eval`, `-s`, tube ou redirection vers `bash`/`sh`, document en ligne), lancé comme commande de l'appel ou par un programme local (`timeout`, `nohup`, `mise exec`, `uv run`, `npx`, `xargs`, `find -exec`, chemin absolu, un lanceur dans un autre), ou une option qui passe une chaîne à un shell (`su -c`, `script -c`, `npx -c`/`--call`, `npm exec -c`, `flock -c`, `runuser -c`, `env -S`, `sudo -s`/`-i`)
- **Alors** la décision est un refus, dont le texte dit de lancer la commande directement ou d'en faire une tâche mise, puis dit quoi faire à la place selon le cas : `su -c`/`runuser -c` → `runuser -u USER -- CMD` ou `sudo -u USER CMD` ; `sudo -s`/`-i` → `sudo -u USER CMD` ; `flock -c` → `flock FICHIER CMD ARGS` ; `xargs`/`find -exec sh -c` → donner la commande elle-même à `xargs`/`find`, ou écrire une tâche mise qui boucle ; shell nu derrière un lanceur (`uv run bash`, `xargs bash`) → le shell interactif n'existe pas, lancer la commande elle-même par le lanceur ; `eval` → `mise exec -- CMD` ou `mise run TÂCHE` (pas de `mise activate`) ; tube vers un shell → télécharger dans un fichier, le lire, puis `bash FICHIER`
- **Et** sont aussi refusés : un shell nu (sans commande) donné par un lanceur ou par `xargs`, `sudo -s`/`-i`, `su -c`, `runuser -c`, `flock -c`, `env -S`, `npx -c`, `parallel` sans commande
- **Et** `bash -n`/`sh -n` (contrôle de syntaxe) et le mot `bash`/`sh` comme valeur d'option d'un programme qui ne lance pas de commande (`shfmt -ln bash`) sont permis : un shell n'est lancé que comme commande de l'appel ou derrière un lanceur connu (`find`, `uv`, `npx`, `watch`, `parallel`, `git`, `make`…, liste dans `domain/shellstring.go`)
- **Et** sont permis : le shell d'un autre environnement (`docker`/`podman`/`nerdctl` et leurs `-compose`, `kubectl`/`oc exec`, `ssh`, `lxc`, `limactl`, `minikube`, `colima`, `devcontainer`), `bash script.sh`, `bash --version`, et les mots `bash`/`sh` comme simples arguments
- **Frontière** : `harness hook shell-guard`

### OUT-014 — Un fichier d'outillage non suivi par git ne compte pas
Décision du 2026-12-01 (revue finale) : l'audit juge ce que la branche porte, pas ce qui traîne sur le disque.
- **Étant donné** un dépôt outillé dont `stack.toml` (ou `MISE.md`, ou `docs/README.md`) est présent sur le disque mais pas suivi par git
- **Quand** l'audit est lancé
- **Alors** la ligne de l'exigence correspondante est `MISSING` et la dernière ligne est `FAIL`
- **Frontière** : `harness local tooling --repo DIR`

### OUT-015 — L'audit n'accorde pas la confiance de mise à la place de l'utilisateur
Décision du 2026-12-01 (revue finale) : lire la configuration mise d'un dépôt exécute ses gabarits et son `[env]` ; l'audit ne lève donc pas le contrôle de confiance de mise.
- **Étant donné** un dépôt outillé que mise ne tient pas pour sûr (jamais passé par `mise trust`), dont le `mise.toml` écrirait un fichier témoin s'il était évalué
- **Quand** l'audit, le hook `tooling-guard` ou le hook `tooling-status` est lancé, sans `MISE_TRUSTED_CONFIG_PATHS` ni `MISE_YES` dans l'environnement, hors d'un exécuteur de CI (mise tient tout dépôt pour sûr dès qu'il détecte une CI, par exemple `CI=true` ou `GITHUB_ACTIONS=true` : l'audit suit alors mise)
- **Alors**
  - la sortie porte une ligne `ERROR` qui nomme le dossier et `mise trust`, et l'audit sort en 2
  - le fichier témoin n'existe pas
  - aucune confiance n'est enregistrée dans l'état de mise
- **Frontière** : `harness local tooling --repo DIR`, `harness hook tooling-guard`, `harness hook tooling-status`

### OUT-016 — Une tâche qui lance une commande est un fichier sous `mise-tasks/`
Décision du propriétaire du 2026-12-01 : une tâche mise porte elle-même son script ; `mise.toml` ne garde que les outils et les tâches qui en composent d'autres (aucune chaîne de commande dans `run` : seulement des entrées `{ task = … }` / `{ tasks = [...] }`, `depends`, `depends_post`).
- **Étant donné** un dépôt outillé dont une tâche de `mise.toml` porte une commande dans `run`
- **Quand** l'audit est lancé
- **Alors** une ligne `MISSING` nomme cette tâche et `mise-tasks`, et la dernière ligne est `FAIL`
- **Et** un dépôt dont toutes les tâches à commande sont des fichiers sous `mise-tasks/`, et dont `check` est une liste de tâches dans `mise.toml`, passe
- **Frontière** : `harness local tooling --repo DIR`

### OUT-017 — Les fichiers de tâche passent shellcheck et shfmt
Décision du propriétaire du 2026-12-02 : la règle écrite dans `repo-tooling` devient une ligne du socle. Deux compléments du même jour : un hook amont compte, et chaque dossier d'un monorepo est jugé pour lui-même.
- **Étant donné** un dossier outillé dont au moins une tâche est un fichier suivi par git (sous `mise-tasks/` ou sous un autre dossier de tâches que mise connaît)
- **Quand** l'audit est lancé
- **Alors** la ligne `shell` est `OK` si chacun de `shellcheck` et `shfmt` est lancé par un hook prek de la configuration prek de ce dossier, non manuel, qui sélectionne les fichiers de tâche
- **Et** un hook local `mise run <tâche>` lance un outil quand la tâche, ou une tâche qu'elle compose (`depends`, `run`), a un fichier dont une ligne qui n'est pas un commentaire nomme la commande comme un mot ; l'outil doit alors être dans `[tools]` (sa version exacte est l'affaire de la ligne `tools`)
- **Et** un hook d'un dépôt amont (ni `local`, ni `builtin`, ni `meta`) dont l'`id` est `shellcheck`, `shfmt`, `shfmt-src` ou `shfmt-docker` lance l'outil correspondant, sans épinglage requis : le hook apporte son binaire. Un hook local qui porte seulement ce nom ne compte pas. L'audit ne lit pas les `types` par défaut d'un hook amont : il le tient pour un hook de scripts shell
- **Et** un hook sélectionne les fichiers de tâche selon ce que prek décide : `always_run: true` le fait tourner quoi qu'il arrive ; sinon `files` et `exclude` du hook et ceux du haut de la configuration (une expression régulière, ou la forme `{glob: …}` d'un motif ou d'une liste de motifs, évaluée comme prek l'évalue : `*` et `?` traversent les dossiers, `**` aussi, `{a,b}` est une alternation, `[a-b]`, `[!a]` et `[^a]` sont des classes, `\x` est le caractère x, le chemin entier doit correspondre) doivent laisser passer un fichier de tâche, et `types`, `types_or` et `exclude_types` ne doivent pas l'en détourner (`shell`, `text`, `file`… conviennent, `go` non). Ce que l'audit ne sait pas lire avec certitude est signalé sur le seul hook de l'outil concerné (`the files pattern of hook <id> cannot be read`), jamais deviné : une forme de motif inconnue, un glob avec `[` ou `{` non fermé, une alternative vide ou une classe `[:nom:]`, et dans une expression régulière ce que le moteur de l'audit (le `regexp` de Go) ne lit pas ou lit autrement que prek, dont le moteur est fancy-regex : assertions avant et arrière, références arrière, groupes atomiques, `\Z`, `{,n}`, intersection de classes `&&`
- **Et** deux simplifications assumées : un hook qui sélectionne au moins UN fichier de tâche compte, et le shebang d'un fichier de tâche n'est pas regardé (il est tenu pour un script shell)
- **Et** elle est `MISSING` en nommant ce qui manque : `no prek configuration in this folder`, l'outil qu'aucun hook ne lance (un hook local `mise run` ou le hook amont est attendu), `hook <id> does not select the task files`, `hook <id> runs only on request`, ou l'outil absent de `[tools]`
- **Et** un dossier sans fichier de tâche n'a pas cette exigence ; la racine et chaque service d'un monorepo sont jugés chacun sur leurs tâches, leurs outils et leur propre configuration prek (`<service>/shell`) : le hook de la racine ne sert pas un service, ni l'inverse
- **Et** (ligne `hooks`, jugée à la racine et pour chaque service sur sa propre configuration prek, `<service>/hooks`) le `rev` de chaque dépôt amont est une version fixe : `main`, `master`, `HEAD`, `develop`, `trunk`, `latest`, `stable` ou `refs/heads/<x>` donne `MISSING hooks: <dépôt> is pinned to <rev>, a moving revision: pin a tag or a commit`, et l'absence de `rev` `<dépôt> has no revision: pin a tag or a commit` ; un tag majeur mobile tel que `v1` est accepté
- **Frontière** : `harness local tooling --repo DIR`. L'audit ne lance ni shellcheck ni shfmt : il vérifie qu'ils sont branchés, par le texte (`shellcheck --version` ou une chaîne affichée comptent). L'audit ne valide pas la configuration prek : il dit `OK` pour une configuration que prek refuserait elle-même (`\Q…\E`, …). Les expressions régulières sont celles de prek (fancy-regex), lues avec le moteur de l'audit
