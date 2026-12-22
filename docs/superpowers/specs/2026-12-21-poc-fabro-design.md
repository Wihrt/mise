# POC Fabro : l'enchaînement dans un graphe, les validations dans le binaire

## Intention

Aujourd'hui l'enchaînement d'une livraison (plan, tests d'acceptation, implémentation, check, revue, publication) est porté par de la prose : le skill `stacked-tdd-mr`, deux agents, et l'orchestrateur qui les suit. Le binaire `harness` porte à la fois des validations (portes, audits) et un peu d'enchaînement (`merge-stack`, `cleanup`, `check run`/`verify`).

Demande d'Arnaud (2026-12-21) : mettre cet enchaînement dans Fabro, garder au binaire (à renommer plus tard, par exemple `qg`) les validations attendues, et mesurer ce qu'on y gagne en vue d'une software factory « suffisamment carrée pour avancer ». Le plan est généré dans le workflow. Le POC se mesure sur une vraie spec de ce dépôt : la sortie de PSS du binaire (spec à part, écrite après celle-ci).

Un essai jetable du 2026-12-21 (Fabro `0.451.0-nightly.1`, dépôt jouet, trois runs, clé Anthropic, proxy d'entreprise) fonde la conception :

- un graphe plan → contrôle du plan → boucle de tâches → check → revue → publication s'exécute de bout en bout ;
- une commande en échec renvoie à l'agent avec sa sortie, et le run finit `FAILED` après trois échecs identiques ;
- la revue tourne sur un autre modèle et la chronologie du run montre qu'elle n'a touché aucun fichier (`review (0 files, +0 -0)`) ;
- en environnement local, Fabro travaille dans un clone dont `origin` est le dossier cible, puis supprime ce clone : la branche ne sort que si un nœud la pousse ;
- `fabro install --non-interactive` exige un jeton GitHub ; le serveur démarre sans, avec des réglages écrits à la main, `SESSION_SECRET` et `FABRO_DEV_TOKEN` (préfixe `fabro_dev_`) ;
- le binaire contient une télémétrie non documentée, coupée par `FABRO_TELEMETRY=off` ;
- une commande de nœud ne reçoit que `HOME`, `PATH` et l'identité git : ni proxy ni jeton ;
- `fabro validate` fonctionne serveur arrêté ; `fabro run --dry-run` marque tout nœud réussi sans l'exécuter, donc ne prouve aucun routage ;
- un nœud en backend `acp` lance n'importe quelle commande comme agent : avec un faux agent scripté, un workflow à boucle de correction s'exécute en une seconde, sans modèle, pourvu qu'une clé factice soit dans le coffre (sans elle, Fabro refuse de créer le run) ;
- Fabro s'installe par mise (`"github:fabro-sh/fabro" = "0.451.0-nightly.1"`).

## Objectifs

- Un workflow Fabro versionné dans ce dépôt qui prend une spec approuvée et rend une branche prête pour une merge request.
- Chaque validation du workflow est une commande du dépôt (`mise run check`, `qg …`), jamais le jugement d'un agent.
- Les validations sortent dans un binaire `qg` ; `harness` ne garde que les gardes et la fusion (ADR 0019).
- Le routage du graphe est rejoué en CI avec un faux agent, sans modèle.
- Un serveur Fabro local montable par une tâche mise, sans jeton GitHub, télémétrie coupée.
- Un run réel sur la spec « sortie de PSS », et un rapport qui dit, pour chaque sous-commande et chaque garde de `harness`, ce que Fabro rend inutile, ce qui reste, ce qui n'est pas couvert.

## Non-objectifs

- Retirer quoi que ce soit du binaire, des skills ou des agents : le rapport propose, une spec ultérieure retire.
- Empiler des merge requests : un run couvre une spec à une fonctionnalité, donc une branche et une merge request.
- Ouvrir la merge request, suivre la CI ou fusionner depuis Fabro : la branche publiée est reprise à la main (`gh pr create`).
- Un vrai agent en backend `acp` (Claude Code ou OpenCode dans les nœuds), les bacs à sable Docker et Daytona, l'intégration GitHub de Fabro.
- Trancher entre Fabro et l'ADR 0017 (superpowers exécute) : le rapport nourrira cette décision. Le seul ADR d'ici est le 0019, sur la scission du binaire.

## Anti-objectifs

- Un workflow où un agent décide qu'une porte est passée.
- Un chemin du graphe qui publie sans que `mise run check` ait réussi sur l'état publié.
- Un nœud qui fusionne, ou qui pousse ailleurs que vers le dépôt local d'où le run est parti.
- Une clé ou un jeton écrit dans le dépôt.

## Approches

1. **Partage par phase, agents Fabro (retenue).** Brainstorming et spec restent en conversation avec superpowers ; Fabro exécute de la spec approuvée à la branche publiée, avec ses propres agents (backend `api`, clé Anthropic). Limite : les gardes `harness hook` ne se déclenchent pas, puisqu'ils sont câblés sur les appels d'outil de Claude Code ; les règles de livraison reposent sur le graphe, le clone isolé, `prek` et la CI. C'est précisément ce que le POC doit mesurer.
2. **Même graphe, nœuds exécutés par Claude Code via ACP.** Gardes et skills restent actifs, l'abonnement Claude sert. Écartée pour ce POC : l'adaptateur ACP n'est ni documenté par Fabro ni essayé, et l'exécution resterait liée à Claude. À rejouer ensuite, le backend étant un attribut de nœud.
3. **Le workflow d'exemple de Fabro tel quel.** Écartée : on apprendrait l'outil sans rien mesurer sur la chaîne actuelle.

Choix d'Arnaud (2026-12-21) : l'enchaînement va dans Fabro, les validations vont dans `qg`, le routage est prouvé avec un faux agent, le plan est généré dans le workflow, la clé vient d'Anthropic (Fabro ne sait pas consommer un abonnement Claude : demandes #143 et #313 fermées « not planned »), et la charge de mesure est la sortie de PSS.

## Conception

### Le workflow `factory`

Fichiers : `.fabro/project.toml`, `.fabro/workflows/factory/workflow.fabro`, `workflow.toml`, et un fichier de consigne par nœud d'agent sous `prompts/`. L'entrée du run est le chemin d'une spec approuvée, passé par `--goal`.

```
start
 → préparation        [cmd]    mise run setup, puis qg local tooling     échec → fin
 → plan               [agent]  écrit et committe le plan et les entrées de TESTS.md
 → critères           [cmd]    qg criteria                                    échec → plan
 → approbation du plan [humain] Approuver / Renvoyer                          renvoi → plan
 ┌ tâche suivante     [cmd]    qg plan next                                   plus de tâche → diagramme
 │ acceptation        [agent]  tests d'acceptation de la tâche, committés
 │ implémentation     [agent]  code et tests unitaires, committés
 └ check              [cmd]    mise run check                                 échec → implémentation ; succès → tâche suivante
 → plan terminé       [cmd]    qg plan next dit qu'il ne reste rien           sinon → fin en échec
 → diagramme          [cmd]    qg diagram                                     échec → implémentation
 → revue              [agent]  autre modèle, n'écrit rien, rend un verdict écrit
 → revue propre       [cmd]    l'arbre est inchangé depuis avant la revue     échec → fin en échec
 → approbation finale [humain] Approuver / Renvoyer                           renvoi → implémentation
 → publication        [cmd]    pousse la branche vers le dépôt d'origine
exit
```

Règles du graphe :

- **Portes.** `critères`, `check` et `diagramme` sont des portes (`goal_gate`) : le run ne finit pas en succès si la dernière exécution de l'une d'elles a échoué. Il en va de même d'une préparation, d'un marquage d'arbre ou d'une publication qui échoue. La revue ne route rien : ses remarques sont lues à l'approbation finale, qui seule renvoie. Après un retour à `implémentation` depuis `diagramme` ou `approbation finale`, le chemin repasse par `check`.
- **Tâches mise.** Chaque nœud de commande lance une tâche mise `factory:<étape>` du dépôt cible, et rien d'autre : la tâche porte les arguments, le graphe porte l'ordre. Un dépôt d'essai fournit les mêmes noms de tâche avec un verdict contrôlé, ce qui permet de rejouer le graphe sans ce dépôt.
- **Fin de boucle.** `tâche suivante` sort de la boucle sur tout code non nul ; `plan terminé` vérifie ensuite que la raison est bien « plus de tâche » et non une erreur, sinon le run échoue.
- **Arguments.** Aucune de ces commandes ne marche nue dans un clone : `qg local tooling` exige `--repo`, `qg diagram` exige `--base` et ne juge qu'avec `--spec`, `mise run check` exige un arbre propre et une référence `CHECK_BASE` résolue, et le binaire qu'il appelle (sous `.tdd/`) n'existe qu'après `mise run setup`. Les nœuds passent ces arguments ; la base est la branche d'où le run est parti.
- **Bornes.** Fabro arrête un run après trois échecs identiques d'un même nœud : c'est la borne par tâche. Un plafond de visites sur le graphe borne le run entier, assez haut pour un plan de dix tâches. Le nœud `check` porte un délai de trente minutes (`timeout="30m"`) : sans lui, Fabro coupe une commande de nœud à dix minutes, et le check de ce dépôt en prend huit à dix (run mesuré du 2026-12-22, deux coupures).
- **Modèles.** Les agents tournent au niveau Sonnet, la revue au niveau Opus : c'est la règle actuelle des sous-agents, transposée. La revue ne tourne jamais sur le modèle de l'implémentation.
- **Plan.** Il suit les règles du dépôt : chemin sous `docs/superpowers/plans/`, chaque tâche liste ses ID de critères, aucun code de test d'acceptation, critères inscrits dans `TESTS.md` en `Planned by`. Il est committé avant `critères`, qui en est le juge.
- **Commits.** Les agents committent comme la chaîne actuelle : `docs(plan)`, `test(<slug>): acceptance`, puis `feat(<slug>)`. La branche publiée ne porte que ces commits, dans cet ordre, acceptés par le hook `commit-msg` du dépôt. Le run désactive la branche de run de Fabro (`[run.run_branch] enabled = false`) : essai du 2026-12-21, la branche ne porte alors que les commits des agents, et la publication est un simple `git push`. On y perd la reprise d'un run à un point de contrôle.
- **Tests d'acceptation protégés.** Le garde `agent-guard` ne s'applique pas aux agents Fabro. Ce qui empêche l'implémentation de retoucher un test d'acceptation est la porte `qg gate tests` jouée par `check` (`ACCEPTANCE TOUCHED`), d'où l'importance de l'ordre des commits.
- **Consignes.** Celles des nœuds `acceptation` et `implémentation` reprennent le contenu des agents `acceptance-writer` et `implementer`, sans leur en-tête Claude Code.
- **Couverture.** Pas de nœud `qg gate coverage` : ce dépôt ne produit aucun rapport de couverture (`mise-tasks/test/go` n'écrit que `.tdd/go.xml`). Le rapport le notera comme non exercé.

### La scission `qg` / `harness`

Décision de l'ADR 0019. Le module `harness/` construit deux binaires qui partagent ses paquets internes et sa version :

- `qg` : `gate`, `check summary`, `criteria`, `diagram`, `lint`, `local`, `plan next` ;
- `harness` : `hook`, `merge-stack`, `cleanup`, `check run`, `check verify`, et `k8s pss` jusqu'à sa propre spec.

Aucun alias : une sous-commande déplacée n'existe plus dans `harness`. Les appelants de ce dépôt (tâches mise, `CHECK_HARNESS`, skills, gabarits, agents) changent de nom dans la même merge request ; les hooks de `settings.json` ne bougent pas. Les tests d'acceptation existants des sous-commandes déplacées visent `qg` sans changer de critère. La release publie une archive par binaire ; un dépôt déclare chaque binaire qu'il utilise par un alias mise sur `github:Wihrt/mise` et son `asset_pattern`, comme ce dépôt le fait déjà pour `rtk` et `rtk-proxy` (`config.toml`, `[tool_alias]` et `[tools.rtk-proxy.platforms]`).

### `qg plan next`

Nouvelle sous-commande : `qg plan next --plan <fichier> --base <révision> [--repo <dossier>]`. Elle lit les tâches du plan et les commits depuis la base, imprime le slug de la première tâche non livrée et sort 0 ; s'il n'en reste pas, elle sort 1 ; plan illisible ou tâche sans slug, elle sort 2 en nommant la tâche. Une tâche est livrée quand un commit depuis la base porte son slug en portée, hors `test(<slug>): acceptance`. Elle décide un résultat en lisant un fichier, donc elle est en Go avec ses tests. C'est une validation, donc elle naît dans `qg` ; ce n'est pas de l'enchaînement : le graphe boucle, la commande dit seulement où on en est.

### Les verdicts du workflow vivent dans `qg`

Les tâches `factory:*` enchaînent ; dès qu'une d'elles décide un résultat, la décision est une sous-commande `qg factory <verbe> [--repo <dossier>]`, en Go avec ses tests. Chacune lit l'état du run là où `factory:prepare` et `factory:review-mark` le rangent : la configuration git du clone (`factory.spec`, `factory.base`, `factory.tree`). Le plan du run est le seul fichier ajouté sous `docs/superpowers/plans/` depuis la base ; zéro ou plusieurs, c'est une erreur.

| Sous-commande | Sortie et code |
|---|---|
| `qg factory plan-ready` | `READY <plan>` et 0 quand le plan se lit ; `ERROR <message>` et 2 sinon |
| `qg factory next` | `NEXT <slug>` et 0, et le slug est écrit dans `.git/factory-current` ; `DONE` et 1 ; `ERROR <message>` et 2 |
| `qg factory done` | `DONE` et 0 quand toute tâche est livrée ; `REMAINING <slug>` et 1 ; `ERROR <message>` et 2 |
| `qg factory review-clean` | `CLEAN` et 0 quand l'arbre de `HEAD` est celui de `factory.tree` et que rien n'est modifié ni non suivi ; `WRITTEN <raison>` et 1 ; `ERROR <message>` et 2 |
| `qg factory branch` | `factory/<nom>` et 0, `<nom>` étant le fichier de `factory.spec` sans dossier, sans date en tête ni `-design.md` en fin ; `ERROR <message>` et 2 |
| `qg factory delivered` | `DELIVERED` et 0 quand rien n'est modifié ni non suivi et que le dernier commit n'est pas le commit `test(<slug>): acceptance` de la tâche de `.git/factory-current` ; `PENDING <raison>` et 1 sinon ; `ERROR <message>` et 2 |
| `qg factory task-base` | le sha du parent du premier commit `test(<slug>): acceptance` de la tâche de `.git/factory-current` depuis `factory.base`, et 0 ; `ERROR <message>` et 2 |
| `qg factory review-verdict` | lit la réponse de la revue sur l'entrée standard ; `APPROVED` et 0 quand sa dernière ligne non vide finit par `REVUE OK`, et la consigne rangée est effacée ; `REJECTED <n>` et 1 sinon, la réponse devient la consigne et `<n>` est le nombre de refus de la tâche courante ; `ERROR <message>` et 2 (entrée vide, pas de tâche courante) |
| `qg factory review-budget` | `REMAINING <n>` et 0 tant que la tâche courante compte moins de trois refus ; `EXHAUSTED` et 1 à partir de trois ; `ERROR <message>` et 2 |
| `qg factory feedback` | la consigne rangée et 0 ; `NONE` et 0 quand il n'y en a pas ; `ERROR <message>` et 2 |
| `qg factory instruct --for <lettre>` | lit le texte d'une porte sur l'entrée standard ; `INSTRUCTED` et 0 quand il commence par `<lettre>:` suivi d'un texte non vide, et ce texte devient la consigne ; `OTHER` et 1 sinon, sans rien écrire ; `ERROR <message>` et 2 |

La consigne et le compte des refus sont rangés comme `.git/factory-current`, par `git rev-parse --git-path` (`factory-feedback`, `factory-rejections`). Le compte porte le slug : une autre tâche repart de zéro.

Les tâches `factory:criteria`, `factory:next`, `factory:plan-done`, `factory:review-clean` et `factory:publish` n'ont plus qu'à appeler ces commandes.

### L'arbitrage

Constat du run mesuré du 2026-12-22 (`01MAEHAD2AGXG1S1ZPRR445N05`) : l'agent d'implémentation a trouvé un critère nouveau contredit par des tests d'acceptation existants, n'a rien committé et l'a écrit ; le run s'est arrêté en échec après trois refus identiques de `check`, sans rien proposer. La bonne suite était de renvoyer la tâche à l'agent d'acceptation.

- Après `implémentation`, un nœud de commande `livré` joue `qg factory delivered`. Livré : `check`. Sinon : une porte humaine `arbitrer`, qui montre le dernier message de l'agent.
- La porte offre trois choix : renvoyer à l'acceptation (l'agent ajoute un nouveau commit `test(<slug>): acceptance`, qui retouche les tests que le critère rend caducs), renvoyer à l'implémentation, ou arrêter le run.
- Les consignes des deux agents disent qu'ils peuvent être rappelés après un arbitrage, et que l'objection figure dans le contexte.
- Un agent rappelé après un check rouge qui ne change rien alors qu'un commit de code existe déjà reste borné par les trois échecs identiques.

### La revue par tâche

Constat du run mesuré du 2026-12-22 (`01MAF83H2ADMG1FFW53WW7ACZ1`), le premier allé jusqu'à la publication : l'agent d'implémentation a levé son blocage en acceptant deux déclarations là où la spec en remplace une par l'autre, `check` est resté vert, et seule la revue finale l'a vu, sans rien pouvoir arrêter. La méthode manuelle a une revue par tâche qui bloque ; le workflow n'avait qu'une revue finale consultative.

Approches considérées : (1) rendre la revue finale bloquante, écartée parce qu'un écart de la première tâche ne se voit qu'à la fin et que tout repart de l'implémentation ; (2) laisser l'agent de revue router lui-même par un objet JSON que Fabro sait lire, écartée parce que le verdict serait décidé par l'agent ; (3) une revue par tâche dont la réponse est lue par `qg`, retenue.

- Après un `check` vert, quatre nœuds : `marquer` (`factory:review-mark`), l'agent `revue de tâche`, `revue sans écriture` (`factory:review-clean`, dont l'échec fait échouer le run comme pour la revue finale), puis `verdict` (`qg factory review-verdict`, qui reçoit la réponse de l'agent sur son entrée standard par `stdin_source="context.response.<nœud>"`).
- L'agent de revue de tâche lit le diff depuis `qg factory task-base`, les critères de la tâche et la spec ; il n'écrit rien et termine par `REVUE OK` ou `REVUE KO` suivi des écarts. Il tourne sur le modèle par défaut du graphe, dans son propre contexte ; la revue finale garde le sien.
- Approuvé : tâche suivante. Refusé : `qg factory review-budget` ; il reste du budget, retour à l'implémentation ; il n'en reste plus, porte d'arbitrage.
- Fabro ne passe pas la réponse d'un agent au suivant (les clés `response.*` sont exclues du préambule) : l'agent rappelé lit la consigne par `mise run factory:feedback`, que les consignes des agents d'acceptation et d'implémentation demandent de lancer en premier.
- Une réponse sans ligne de verdict est un refus : la porte se ferme par défaut.

### La consigne aux portes

Constat du même run : à l'arbitrage, « renvoyer à l'acceptation » ne dit pas quoi corriger ; l'agent d'acceptation a été rappelé vingt-trois secondes sans rien committer.

Approches considérées : (1) deux portes successives, la lettre puis le texte, écartée parce qu'elle double les interventions ; (2) une seule porte où la lettre peut être suivie d'un texte, retenue, vérifiée par un essai sur Fabro `0.451.0-nightly.1` (un texte qui ne correspond à aucun choix prend l'arête `freeform=true`, et `stdin_source="context.human.gate.text"` le remet tel quel à une commande).

- La porte d'arbitrage garde ses trois choix et gagne une arête de texte libre. `A: <consigne>` renvoie à l'acceptation, `I: <consigne>` à l'implémentation ; la lettre seule marche comme avant. Deux nœuds `qg factory instruct --for A` puis `--for I` lisent le texte ; un texte qui ne commence par aucune des deux lettres ramène à la porte.
- La porte de livraison gagne la même arête : `R: <consigne>` renvoie à l'implémentation avec la consigne ; un autre texte ramène à la porte.
- La consigne passe par le même rangement que les écarts de revue, donc par le même `mise run factory:feedback`.

Fabro passe `FABRO_CONFIG` aux commandes de ses nœuds et aux outils de ses agents. Les aides communes des tests d'acceptation qui montent leur propre serveur retirent cette variable de l'environnement des commandes qu'elles lancent : ces tests donnent le même résultat dans un nœud Fabro et hors de Fabro. FAB-021 reste : il couvre `check` même pour un dépôt dont les tests ne font pas ce ménage.

### Le serveur local

- Fabro est épinglé dans `.config/mise.toml` (`"github:fabro-sh/fabro" = "0.451.0-nightly.1"`).
- Une tâche mise monte le serveur pour l'utilisateur courant : réglages, secret de session et jeton local générés une fois hors du dépôt, environnement `local`, `FABRO_TELEMETRY=off`, vérification de mise à jour coupée. Relancée, elle ne régénère rien. Elle ne demande aucun jeton GitHub.
- La clé Anthropic est déposée par l'utilisateur (`fabro provider login --provider anthropic --api-key-stdin`) ; la tâche ne la lit pas.
- Une tâche `lint:fabro` lance `fabro validate` sur chaque workflow du dépôt. Comme toute tâche `lint:*`, elle a son hook dans `.pre-commit-config.yaml`, donc elle tourne au commit et en CI, sans serveur ni clé.
- Les tests qui ont besoin d'un serveur le montent dans un dossier personnel temporaire, avec une clé factice ; leur tâche est branchée dans `check`.

### Le faux agent

Un petit programme qui parle le protocole ACP sur son entrée et sa sortie standard : à chaque invite, il exécute le script que le test lui a préparé pour ce rôle (écrire un plan, committer un test, committer un code faux puis juste, modifier un fichier pendant la revue) et répond. Les tests d'acceptation exécutent le graphe `factory` lui-même, ses nœuds d'agent servis par ce faux agent, sur un dépôt d'essai dont les commandes de validation sont de vraies commandes à verdict contrôlé. Il ne sert qu'aux tests.

### L'ordre et la mesure

1. Cette spec, son ADR, son plan, la scission puis le workflow passent par la chaîne actuelle (`stacked-tdd-mr`), en une pile de merge requests : scission d'abord, pour que `plan next` naisse dans `qg`.
2. La spec « sortie de PSS » est écrite et approuvée en conversation, avec son ADR.
3. Fabro l'exécute : c'est le run mesuré.
4. Le rapport (artefact Docs) donne : interventions humaines, durée, coût par étape, premier `check` vert ou non, tours de correction, et le tableau sous-commande par sous-commande et garde par garde (gardé, remplaçable, non couvert), preuve à l'appui (`fabro timeline`, `fabro inspect`). Si le run cale, la spec PSS se termine avec la chaîne actuelle et le rapport dit où et pourquoi.

## Diagramme

```mermaid
flowchart TD
    qg["cmd/qg"]
    main["cmd/harness"]
    app["internal/app"]
    check["internal/app/check"]
    tooling["internal/app/tooling"]
    plan["internal/app/plan"]
    factory["internal/app/factory"]
    dfactory["internal/domain/factory"]
    domain["internal/domain/plan"]
    fsys["internal/adapters/fsys"]
    git["internal/adapters/git"]
    main --> app
    main --> check
    main --> tooling
    main --> fsys
    main --> git
    qg --> app
    qg --> check
    qg --> tooling
    qg --> plan
    qg --> fsys
    qg --> git
    plan --> domain
    qg --> factory
    factory --> plan
    factory --> dfactory
    git --> dfactory
```

```mermaid
classDiagram
    class Plan["internal/domain/plan.Plan"]
    class Task["internal/domain/plan.Task"]
    class Commit["internal/domain/factory.Commit"]
    Plan --> Task
```

### Laissé au constructeur

- Comment `qg plan next` reconnaît les tâches et leur slug : le format des plans déjà présents sous `docs/superpowers/plans/` fait foi.
- Le diagramme ne montre que `plan next`, avec des noms relatifs au module (`harness diagram --repo harness`, `harness/internal/adapters/goextract/extract.go:57`) ; les arêtes de `cmd/qg` et de `cmd/harness` vers les paquets existants, nées de la scission, sont à compléter d'après la sortie de la commande.
- L'auteur des commits des agents (`[run.git.author]`).
- Comment `mise run check` tourne dans le clone de Fabro : confiance mise du clone, délai du nœud, variables absentes (le nœud ne reçoit ni proxy ni jeton).
- Comment les tests servent les nœuds d'agent du graphe `factory` par le faux agent sans en faire une copie qui divergerait (réglage du run, variable, ou réécriture des seuls attributs de backend au lancement du test).
- Le nom de la branche publiée, celui de la tâche de montage, l'emplacement des réglages du serveur (`~/.fabro` par défaut).

## Critères d'acceptation

### FAB-001 — Un workflow invalide fait échouer le lint
- **Étant donné** le dépôt, sans serveur Fabro lancé et sans clé de fournisseur
- **Quand** un workflow sous `.fabro/workflows/` est rendu invalide (nœud `exit` retiré) et que `mise run lint:fabro` est lancé
- **Alors**
  - la tâche échoue et nomme ce workflow
  - elle réussit une fois le workflow rétabli
- **Frontière** : tâche mise `lint:fabro`

### FAB-002 — Le serveur monté exécute un workflow sans jeton GitHub
- **Étant donné** un dossier personnel vide, sans `gh` connecté, sans `GITHUB_TOKEN`, sans clé de fournisseur
- **Quand** la tâche de montage est lancée, puis un workflow fait d'une seule commande est exécuté dans l'environnement `local`
- **Alors**
  - le run finit en succès
- **Frontière** : tâche mise de montage du serveur
- **Cas réel** : `fabro install --non-interactive` refuse sans `--github-strategy` (essai du 2026-12-21)

### FAB-003 — Relancer le montage ne coupe pas l'accès
- **Étant donné** un serveur monté par la tâche et un run déjà terminé
- **Quand** la tâche est relancée
- **Alors**
  - `fabro inspect` de ce run répond sans nouvelle connexion
- **Frontière** : tâche mise de montage du serveur

### FAB-004 — `plan next` nomme la première tâche non livrée
- **Étant donné** un plan de trois tâches et une branche qui porte le commit de livraison de la première
- **Quand** `qg plan next` est lancé avec ce plan et la base de la branche
- **Alors**
  - la sortie nomme la deuxième tâche
  - le code de sortie vaut 0
- **Frontière** : `qg plan next`

### FAB-005 — Une tâche qui n'a que son commit d'acceptation n'est pas livrée
- **Étant donné** un plan de deux tâches et une branche qui porte seulement des commits d'acceptation pour la première : `test(<slug>): acceptance` et `test(<slug>): acceptance, <clause>`
- **Quand** `qg plan next` est lancé
- **Alors**
  - la sortie nomme la première tâche
- **Frontière** : `qg plan next`

### FAB-006 — `plan next` dit qu'il ne reste rien
- **Étant donné** un plan dont toutes les tâches ont leur commit de livraison
- **Quand** `qg plan next` est lancé
- **Alors**
  - le code de sortie vaut 1
- **Frontière** : `qg plan next`

### FAB-007 — Un check rouge renvoie à l'implémentation et rien n'est publié
- **Étant donné** un dépôt d'essai et un faux agent d'implémentation qui livre un code faux, puis un code juste à la visite suivante
- **Quand** le workflow `factory` est exécuté avec approbation automatique
- **Alors**
  - l'implémentation est visitée deux fois pour cette tâche
  - la branche publiée dans le dépôt d'origine porte le code juste
- **Frontière** : run Fabro du workflow `factory`, agents factices

### FAB-008 — Un check qui reste rouge arrête le run sans publier
- **Étant donné** un faux agent d'implémentation qui livre toujours un code faux
- **Quand** le workflow `factory` est exécuté avec approbation automatique
- **Alors**
  - le run finit en échec
  - aucune branche n'est publiée dans le dépôt d'origine
- **Frontière** : run Fabro du workflow `factory`, agents factices

### FAB-009 — Un plan qui oublie un critère est renvoyé
- **Étant donné** un faux agent de plan qui omet un critère de la spec, puis l'inscrit à la visite suivante
- **Quand** le workflow `factory` est exécuté avec approbation automatique
- **Alors**
  - le plan est visité deux fois
  - aucune tâche n'est commencée avant le plan complet
- **Frontière** : run Fabro du workflow `factory`, agents factices

### FAB-010 — Chaque tâche du plan est livrée, dans l'ordre
- **Étant donné** un faux agent de plan qui écrit deux tâches
- **Quand** le workflow `factory` est exécuté avec approbation automatique
- **Alors**
  - la branche publiée porte, pour chaque tâche, son commit d'acceptation avant son commit de livraison
  - elle ne porte aucun commit que le hook `commit-msg` du dépôt refuse
- **Frontière** : run Fabro du workflow `factory`, agents factices

### FAB-011 — Une revue qui écrit fait échouer le run
- **Étant donné** un faux agent de revue qui modifie un fichier suivi
- **Quand** le workflow `factory` est exécuté avec approbation automatique
- **Alors**
  - le run finit en échec
  - aucune branche n'est publiée dans le dépôt d'origine
- **Frontière** : run Fabro du workflow `factory`, agents factices

### FAB-012 — Sans approbation, rien n'est publié
- **Étant donné** des faux agents qui livrent un travail juste
- **Quand** le workflow `factory` est exécuté sans approbation automatique et sans réponse aux demandes
- **Alors**
  - aucune tâche n'est commencée
  - aucune branche n'est publiée dans le dépôt d'origine
- **Frontière** : run Fabro du workflow `factory`, agents factices

### FAB-013 — Une validation déplacée n'existe plus dans `harness`
- **Étant donné** les deux binaires construits
- **Quand** on lance `harness criteria`, puis `qg criteria`, dans ce dépôt
- **Alors**
  - `harness` refuse la sous-commande avec son texte d'usage
  - `qg` rend le verdict
- **Frontière** : binaires `harness` et `qg`

### FAB-014 — Chaque binaire de la release s'obtient par sa déclaration mise
- **Étant donné** une release publiée, et un dépôt qui déclare `qg` et `harness` par deux alias sur `github:Wihrt/mise`, chacun avec son `asset_pattern`
- **Quand** il lance `mise exec -- qg version`, puis `mise exec -- harness version`
- **Alors**
  - chacun imprime la version de la release
- **Frontière** : release GitHub consommée par mise

### FAB-015 — Une publication qui échoue fait échouer le run
- **Étant donné** des faux agents qui livrent un travail juste, et une tâche de publication qui échoue
- **Quand** le workflow `factory` est exécuté avec approbation automatique
- **Alors**
  - le run finit en échec
- **Frontière** : run Fabro du workflow `factory`, agents factices
- **Cas réel** : relancer le workflow sur la même spec pousse vers la même branche `factory/<nom>`, et le push non accéléré est refusé

### FAB-016 — Un plan illisible n'est pas prêt
- **Étant donné** un clone dont `factory.base` est rangée, et une branche qui ajoute un plan dont une tâche n'a pas de slug
- **Quand** `qg factory plan-ready` est lancé, puis relancé une fois le slug ajouté
- **Alors**
  - la première fois la commande sort 2 et nomme la tâche
  - la seconde elle sort 0 et nomme le fichier du plan
- **Frontière** : `qg factory plan-ready`

### FAB-017 — La tâche suivante est nommée et rangée pour les agents
- **Étant donné** un clone préparé, un plan de deux tâches dont la première est livrée
- **Quand** `qg factory next` est lancé
- **Alors**
  - la sortie nomme la seconde tâche
  - `.git/factory-current` contient son slug
- **Frontière** : `qg factory next`

### FAB-018 — Une erreur n'est pas prise pour « plan terminé »
- **Étant donné** un clone préparé et un plan de deux tâches
- **Quand** `qg factory done` est lancé avec une tâche restante, puis toutes livrées, puis avec une base qui n'existe pas
- **Alors**
  - il sort 1 et nomme la tâche restante
  - il sort 0
  - il sort 2
- **Frontière** : `qg factory done`
- **Cas réel** : `qg plan next` rend 1 pour « plus de tâche » et 2 pour une erreur ; la porte de fin ne doit pas confondre les deux

### FAB-019 — Une revue qui écrit est vue, committée ou non
- **Étant donné** un clone où l'arbre de `HEAD` est rangé dans `factory.tree`
- **Quand** `qg factory review-clean` est lancé sans changement, puis après un fichier suivi modifié sans commit, puis après un commit
- **Alors**
  - il sort 0
  - il sort 1
  - il sort 1
- **Frontière** : `qg factory review-clean`

### FAB-020 — La branche publiée porte le nom de la spec
- **Étant donné** un clone dont `factory.spec` vaut `docs/superpowers/specs/2026-12-21-poc-fabro-design.md`
- **Quand** `qg factory branch` est lancé
- **Alors**
  - la sortie est `factory/poc-fabro`
- **Frontière** : `qg factory branch`

### FAB-021 — Le check d'un nœud n'hérite pas de la configuration du serveur Fabro
- **Étant donné** un dépôt dont la tâche `check` écrit dans un fichier si elle reçoit `FABRO_CONFIG`, et dont `factory.base` est réglé
- **Quand** `mise run factory:check` est lancé avec `FABRO_CONFIG` dans son environnement
- **Alors**
  - la tâche `check` ne reçoit pas `FABRO_CONFIG`
  - `factory:check` sort 0
- **Frontière** : `mise run factory:check`

Origine : run mesuré `01MADC71EVANRH9BJ3H68GNVAG` du 2026-12-22. Fabro passe `FABRO_CONFIG` aux commandes de ses nœuds ; les tests d'acceptation qui montent leur propre serveur Fabro parlent alors à celui du run et échouent (`Authentication required`), et la boucle `implement` → `check` ne peut pas en sortir.

### FAB-022 — Les tests qui montent leur serveur Fabro ignorent celui de l'appelant
- **Étant donné** `FABRO_CONFIG` qui désigne les réglages d'un autre serveur dans l'environnement
- **Quand** `mise run test:go -- -run 'FAB009' ./acceptance/` est lancé
- **Alors**
  - la tâche sort 0
- **Frontière** : `mise run test:go`

### FAB-023 — Une tâche est livrée quand l'agent a committé autre chose que ses tests
- **Étant donné** un clone dont `.git/factory-current` nomme `alpha`
- **Quand** `qg factory delivered` est lancé quand le dernier commit est `test(alpha): acceptance`, puis après un commit `feat(alpha)`, puis avec un fichier modifié sans commit
- **Alors**
  - il sort 1 et imprime `PENDING` suivi de la raison
  - il sort 0 et imprime `DELIVERED`
  - il sort 1 et imprime `PENDING` suivi de la raison
- **Frontière** : `qg factory delivered`

### FAB-024 — Un agent qui ne livre rien mène à l'arbitrage, et le renvoi à l'acceptation fait repartir la tâche
- **Étant donné** un plan d'une tâche, un agent d'implémentation qui ne committe rien à son premier passage, et une réponse « renvoyer à l'acceptation » à la porte d'arbitrage
- **Quand** le workflow `factory` tourne, les autres portes approuvées
- **Alors**
  - le run passe par la porte d'arbitrage sans avoir joué `check`
  - l'agent d'acceptation est rappelé et ajoute un second commit `test(<slug>): acceptance`
  - le run se termine et la branche est publiée
- **Frontière** : `fabro run factory`

### FAB-025 — Arrêter à l'arbitrage ne publie rien
- **Étant donné** un plan d'une tâche, un agent d'implémentation qui ne committe rien, et une réponse « arrêter » à la porte d'arbitrage
- **Quand** le workflow `factory` tourne
- **Alors**
  - le run se termine sans avoir joué `check`
  - aucune branche n'est publiée
- **Frontière** : `fabro run factory`

### FAB-026 — La réponse de la revue donne le verdict, et un refus devient la consigne
- **Étant donné** un clone dont `.git/factory-current` nomme `alpha`
- **Quand** `qg factory review-verdict` reçoit sur son entrée standard une réponse qui finit par `REVUE KO` et une ligne d'écart, puis `qg factory feedback` est lancé, puis `qg factory review-verdict` reçoit une réponse qui finit par `REVUE OK`, puis `qg factory feedback` est relancé
- **Alors**
  - le premier verdict sort 1 et imprime `REJECTED 1`
  - `feedback` imprime la réponse refusée, écart compris
  - le second verdict sort 0 et imprime `APPROVED`
  - `feedback` imprime `NONE`
- **Frontière** : `qg factory review-verdict`, `qg factory feedback`

### FAB-027 — Une réponse sans verdict est un refus
- **Étant donné** un clone dont `.git/factory-current` nomme `alpha`
- **Quand** `qg factory review-verdict` reçoit une réponse dont la dernière ligne n'est ni `REVUE OK` ni `REVUE KO`
- **Alors** il sort 1 et imprime `REJECTED 1`
- **Frontière** : `qg factory review-verdict`

### FAB-028 — Le troisième refus d'une tâche épuise le budget
- **Étant donné** un clone dont `.git/factory-current` nomme `alpha`
- **Quand** `qg factory review-budget` est lancé après deux refus de `alpha`, puis après un troisième, puis après que `.git/factory-current` nomme `beta`
- **Alors**
  - il sort 0 et imprime `REMAINING` suivi du nombre de refus restants
  - il sort 1 et imprime `EXHAUSTED`
  - il sort 0 et imprime `REMAINING`
- **Frontière** : `qg factory review-budget`

### FAB-029 — La base d'une tâche est le commit d'avant ses tests d'acceptation
- **Étant donné** un clone dont `factory.base` est posé, avec dans l'ordre un commit `feat(alpha)`, un commit `test(beta): acceptance`, un commit `feat(beta)` et un second commit `test(beta): acceptance, retouche`, et dont `.git/factory-current` nomme `beta`
- **Quand** `qg factory task-base` est lancé
- **Alors** il sort 0 et imprime le sha du commit `feat(alpha)`
- **Frontière** : `qg factory task-base`

### FAB-030 — Une revue de tâche qui refuse renvoie à l'implémentation avec ses écarts
- **Étant donné** un plan d'une tâche et un agent de revue de tâche qui répond `REVUE KO` avec un écart à son premier passage, puis `REVUE OK`
- **Quand** le workflow `factory` tourne, les portes approuvées
- **Alors**
  - l'agent d'implémentation est rappelé, et `mise run factory:feedback` lui rend l'écart
  - `check` est rejoué avant la seconde revue
  - le run se termine et la branche est publiée
- **Frontière** : `fabro run factory`

### FAB-031 — Trois refus de la même tâche mènent à l'arbitrage
- **Étant donné** un plan d'une tâche, un agent de revue de tâche qui répond toujours `REVUE KO`, et une réponse « arrêter » à la porte d'arbitrage
- **Quand** le workflow `factory` tourne, la porte du plan approuvée
- **Alors**
  - l'agent d'implémentation est passé trois fois avant la porte d'arbitrage
  - le run se termine et aucune branche n'est publiée
- **Frontière** : `fabro run factory`

### FAB-032 — Une revue de tâche qui écrit fait échouer le run
- **Étant donné** un plan d'une tâche et un agent de revue de tâche qui modifie un fichier puis répond `REVUE OK`
- **Quand** le workflow `factory` tourne, la porte du plan approuvée
- **Alors**
  - le run échoue
  - aucune branche n'est publiée
- **Frontière** : `fabro run factory`

### FAB-033 — Le texte d'une porte devient la consigne quand il commence par la lettre attendue
- **Étant donné** un clone sans consigne rangée
- **Quand** `qg factory instruct --for A` reçoit `I: reprends le gabarit`, puis `A:`, puis `A: corrige PSS-005`, chaque fois suivi de `qg factory feedback`
- **Alors**
  - il sort 1 et imprime `OTHER`, et `feedback` imprime `NONE`
  - il sort 1 et imprime `OTHER`, et `feedback` imprime `NONE`
  - il sort 0 et imprime `INSTRUCTED`, et `feedback` imprime `corrige PSS-005`
- **Frontière** : `qg factory instruct`, `qg factory feedback`

### FAB-034 — Une consigne à l'arbitrage route par sa lettre et arrive à l'agent
- **Étant donné** un plan d'une tâche, un agent d'implémentation qui ne committe rien à son premier passage, et la réponse `A: corrige le test caduc` à la porte d'arbitrage
- **Quand** le workflow `factory` tourne, les autres portes approuvées
- **Alors**
  - l'agent d'acceptation est rappelé, et `mise run factory:feedback` lui rend `corrige le test caduc`
  - le run se termine et la branche est publiée
- **Frontière** : `fabro run factory`

### FAB-035 — Une consigne à la porte de livraison renvoie à l'implémentation
- **Étant donné** un plan d'une tâche et, à la porte de livraison, la réponse `R: mets le gabarit à jour` puis, au second passage, « approuver »
- **Quand** le workflow `factory` tourne, la porte du plan approuvée
- **Alors**
  - l'agent d'implémentation est rappelé, et `mise run factory:feedback` lui rend `mets le gabarit à jour`
  - le run se termine et la branche est publiée
- **Frontière** : `fabro run factory`

### FAB-036 — Un texte sans lettre reconnue repose la question
- **Étant donné** un plan d'une tâche, un agent d'implémentation qui ne committe rien à son premier passage, et à la porte d'arbitrage la réponse `je ne sais pas` puis « arrêter »
- **Quand** le workflow `factory` tourne, la porte du plan approuvée
- **Alors**
  - la porte d'arbitrage est posée deux fois
  - ni l'agent d'acceptation ni l'agent d'implémentation n'est rappelé entre les deux
  - aucune branche n'est publiée
- **Frontière** : `fabro run factory`

## Constats du POC (hors critères)

Ce que seul le run réel sur la spec PSS montre, et que le rapport consigne avec ses preuves :

- le run atteint la publication, ou cale à un nœud nommé ;
- de vrais agents suivent les consignes de commit et de périmètre ;
- la branche publiée passe la CI de sa merge request ;
- le temps, le coût et le nombre d'interventions humaines.
