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
- Fabro s'installe par mise (`"github:fabro-sh/fabro" = "0.451.0-nightly.1"`).

## Objectifs

- Un workflow Fabro versionné dans ce dépôt qui prend une spec approuvée et rend une branche prête pour une merge request.
- Chaque validation du workflow est une commande du dépôt (`mise run check`, `harness …`), jamais le jugement d'un agent.
- Un serveur Fabro local montable par une tâche mise, sans jeton GitHub, télémétrie coupée.
- Un run réel sur la spec « sortie de PSS », et un rapport qui dit, pour chaque sous-commande et chaque garde de `harness`, ce que Fabro rend inutile, ce qui reste, ce qui n'est pas couvert.

## Non-objectifs

- Retirer quoi que ce soit du binaire, des skills ou des agents : le rapport propose, une spec ultérieure retire.
- Renommer `harness` en `qg`.
- Empiler des merge requests : un run couvre une spec à une fonctionnalité, donc une branche et une merge request.
- Ouvrir la merge request, suivre la CI ou fusionner depuis Fabro : la branche publiée est reprise à la main (`gh pr create`).
- Le backend `acp` (Claude Code ou OpenCode dans les nœuds), les bacs à sable Docker et Daytona, l'intégration GitHub de Fabro.
- Prouver le routage du graphe en CI avec un faux agent.
- Trancher entre Fabro et l'ADR 0017 (superpowers exécute) : pas d'ADR ici, le rapport nourrira cette décision.

## Anti-objectifs

- Un workflow où un agent décide qu'une porte est passée.
- Un chemin du graphe qui publie sans que `mise run check` ait réussi sur l'état publié.
- Un nœud qui fusionne, ou qui pousse ailleurs que vers le dépôt local d'où le run est parti.
- Une clé ou un jeton écrit dans le dépôt.

## Approches

1. **Partage par phase, agents Fabro (retenue).** Brainstorming et spec restent en conversation avec superpowers ; Fabro exécute de la spec approuvée à la branche publiée, avec ses propres agents (backend `api`, clé Anthropic). Limite : les gardes `harness hook` ne se déclenchent pas, puisqu'ils sont câblés sur les appels d'outil de Claude Code ; les règles de livraison reposent sur le graphe, le clone isolé, `prek` et la CI. C'est précisément ce que le POC doit mesurer.
2. **Même graphe, nœuds exécutés par Claude Code via ACP.** Gardes et skills restent actifs, l'abonnement Claude sert. Écartée pour ce POC : l'adaptateur ACP n'est ni documenté par Fabro ni essayé, et l'exécution resterait liée à Claude. À rejouer ensuite, le backend étant un attribut de nœud.
3. **Le workflow d'exemple de Fabro tel quel.** Écartée : on apprendrait l'outil sans rien mesurer sur la chaîne actuelle.

Choix d'Arnaud (2026-12-21) : l'enchaînement va dans Fabro, les validations restent au binaire, le plan est généré dans le workflow, la clé vient d'Anthropic (Fabro ne sait pas consommer un abonnement Claude : demandes #143 et #313 fermées « not planned »), et la charge de mesure est la sortie de PSS.

## Conception

### Le workflow `factory`

Fichiers : `.fabro/project.toml`, `.fabro/workflows/factory/workflow.fabro`, `workflow.toml`, et un fichier de consigne par nœud d'agent sous `prompts/`. L'entrée du run est le chemin d'une spec approuvée, passé par `--goal`.

```
start
 → préparation        [cmd]    mise run setup, puis harness local tooling     échec → fin
 → plan               [agent]  écrit et committe le plan et les entrées de TESTS.md
 → critères           [cmd]    harness criteria                               échec → plan
 → approbation du plan [humain] Approuver / Renvoyer                          renvoi → plan
 ┌ tâche suivante     [cmd]    harness plan next                              plus de tâche → diagramme
 │ acceptation        [agent]  tests d'acceptation de la tâche, committés
 │ implémentation     [agent]  code et tests unitaires, committés
 └ check              [cmd]    mise run check                                 échec → implémentation ; succès → tâche suivante
 → diagramme          [cmd]    harness diagram                                échec → implémentation
 → revue              [agent]  autre modèle, n'écrit rien                     remarques → implémentation
 → revue propre       [cmd]    l'arbre est inchangé depuis avant la revue     échec → fin en échec
 → approbation finale [humain] Approuver / Renvoyer                           renvoi → implémentation
 → publication        [cmd]    pousse la branche vers le dépôt d'origine
exit
```

Règles du graphe :

- **Portes.** `critères`, `check` et `diagramme` sont des portes (`goal_gate`) : le run ne finit pas en succès si la dernière exécution de l'une d'elles a échoué. Après un retour à `implémentation` depuis `diagramme`, `revue` ou `approbation finale`, le chemin repasse par `check`.
- **Arguments.** Aucune de ces commandes ne marche nue dans un clone : `harness local tooling` exige `--repo`, `harness diagram` exige `--base` et ne juge qu'avec `--spec`, `mise run check` exige un arbre propre et une référence `CHECK_BASE` résolue, et le binaire qu'il appelle (`.tdd/harness`) n'existe qu'après `mise run setup`. Les nœuds passent ces arguments ; la base est la branche d'où le run est parti.
- **Bornes.** Fabro arrête un run après trois échecs identiques d'un même nœud : c'est la borne par tâche. Un plafond de visites sur le graphe borne le run entier, assez haut pour un plan de dix tâches.
- **Modèles.** Les agents tournent au niveau Sonnet, la revue au niveau Opus : c'est la règle actuelle des sous-agents, transposée. La revue ne tourne jamais sur le modèle de l'implémentation.
- **Plan.** Il suit les règles du dépôt : chemin sous `docs/superpowers/plans/`, chaque tâche liste ses ID de critères, aucun code de test d'acceptation, critères inscrits dans `TESTS.md` en `Planned by`. Il est committé avant `critères`, qui en est le juge.
- **Commits.** Les agents committent comme la chaîne actuelle : `docs(plan)`, `test(<slug>): acceptance`, puis `feat(<slug>)`. La branche publiée ne porte que ces commits, dans cet ordre, acceptés par le hook `commit-msg` du dépôt. Les commits que Fabro ajoute par nœud (`fabro(<id>): check (failure)`) n'y figurent pas.
- **Tests d'acceptation protégés.** Le garde `agent-guard` ne s'applique pas aux agents Fabro. Ce qui empêche l'implémentation de retoucher un test d'acceptation est la porte `harness gate tests` jouée par `check` (`ACCEPTANCE TOUCHED`), d'où l'importance de l'ordre des commits.
- **Consignes.** Celles des nœuds `acceptation` et `implémentation` reprennent le contenu des agents `acceptance-writer` et `implementer`, sans leur en-tête Claude Code.
- **Couverture.** Pas de nœud `harness gate coverage` : ce dépôt ne produit aucun rapport de couverture (`mise-tasks/test/go` n'écrit que `.tdd/go.xml`). Le rapport le notera comme non exercé.

### `harness plan next`

Nouvelle sous-commande : `harness plan next --plan <fichier> --base <révision> [--repo <dossier>]`. Elle lit les tâches du plan et les commits depuis la base, imprime le slug de la première tâche non livrée et sort 0 ; s'il n'en reste pas, elle sort 1 ; plan illisible, elle sort 2. Une tâche est livrée quand un commit depuis la base porte son slug en portée, hors `test(<slug>): acceptance`. Elle décide un résultat en lisant un fichier, donc elle est en Go avec ses tests. C'est une validation de plus dans le binaire, pas de l'enchaînement : le graphe boucle, la commande dit seulement où on en est.

### Le serveur local

- Fabro est épinglé dans `.config/mise.toml` (`"github:fabro-sh/fabro" = "0.451.0-nightly.1"`).
- Une tâche mise monte le serveur pour l'utilisateur courant : réglages, secret de session et jeton local générés une fois hors du dépôt, environnement `local`, `FABRO_TELEMETRY=off`, vérification de mise à jour coupée. Relancée, elle ne régénère rien. Elle ne demande aucun jeton GitHub.
- La clé Anthropic est déposée par l'utilisateur (`fabro provider login --provider anthropic --api-key-stdin`) ; la tâche ne la lit pas.
- Une tâche `lint:fabro` lance `fabro validate` sur chaque workflow du dépôt. Comme toute tâche `lint:*`, elle a son hook dans `.pre-commit-config.yaml`, donc elle tourne au commit et en CI, sans serveur ni clé.
- Les tests qui ont besoin d'un serveur le montent dans un dossier personnel temporaire ; leur tâche est branchée dans `check`.

### L'ordre et la mesure

1. Cette spec, son plan et le workflow passent par la chaîne actuelle (`stacked-tdd-mr`), en une pile de merge requests.
2. La spec « sortie de PSS » est écrite et approuvée en conversation, avec son ADR.
3. Fabro l'exécute : c'est le run mesuré.
4. Le rapport (artefact Docs) donne : interventions humaines, durée, coût par étape, premier `check` vert ou non, tours de correction, et le tableau sous-commande par sous-commande et garde par garde (gardé, remplaçable, non couvert), preuve à l'appui (`fabro timeline`, `fabro inspect`). Si le run cale, la spec PSS se termine avec la chaîne actuelle et le rapport dit où et pourquoi.

## Diagramme

```mermaid
flowchart TD
    main["harness/cmd/harness"]
    app["harness/internal/app/plan"]
    domain["harness/internal/domain/plan"]
    fsys["harness/internal/adapters/fsys"]
    git["harness/internal/adapters/git"]
    main --> app
    main --> fsys
    main --> git
    app --> domain
```

```mermaid
classDiagram
    class Plan
    class Task
    Plan --> Task
```

### Laissé au constructeur

- Comment `harness plan next` reconnaît les tâches et leur slug : le format des plans déjà présents sous `docs/superpowers/plans/` fait foi.
- Les noms de nœuds du diagramme : les specs du dépôt écrivent tantôt `cmd/harness`, tantôt `harness/cmd/harness` ; `harness diagram` tranche.
- Comment obtenir la branche publiée sans les commits de Fabro : réécriture à la publication, ou réglages `[run.checkpoint]` et `[run.git.author]`.
- Comment `mise run check` tourne dans le clone de Fabro : confiance mise du clone, délai du nœud, variables absentes (le nœud ne reçoit ni proxy ni jeton).
- L'outil qui lit le graphe pour FAB-007 (sortie de Fabro ou lecteur DOT) : la première tâche du plan le déclare dans le dépôt.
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
- **Quand** `harness plan next` est lancé avec ce plan et la base de la branche
- **Alors**
  - la sortie nomme la deuxième tâche
  - le code de sortie vaut 0
- **Frontière** : `harness plan next`

### FAB-005 — Une tâche qui n'a que son commit d'acceptation n'est pas livrée
- **Étant donné** un plan de deux tâches et une branche qui porte seulement `test(<slug>): acceptance` pour la première
- **Quand** `harness plan next` est lancé
- **Alors**
  - la sortie nomme la première tâche
- **Frontière** : `harness plan next`

### FAB-006 — `plan next` dit qu'il ne reste rien
- **Étant donné** un plan dont toutes les tâches ont leur commit de livraison
- **Quand** `harness plan next` est lancé
- **Alors**
  - le code de sortie vaut 1
- **Frontière** : `harness plan next`

### FAB-007 — Aucun chemin ne publie sans les portes
- **Étant donné** le graphe du workflow `factory`
- **Quand** on parcourt ses chemins de `start` au nœud de publication
- **Alors**
  - sur chaque chemin, la dernière implémentation est suivie d'un `check` réussi
  - chaque chemin passe par la revue, puis par l'approbation finale
  - aucune commande du graphe ne fusionne ni n'ouvre de merge request
- **Frontière** : graphe `.fabro/workflows/factory/workflow.fabro`

## Constats du POC (hors critères)

Ce que seul un run réel montre, et qu'aucun test de CI ne rejoue faute de faux agent ; le rapport les consigne avec leurs preuves :

- le run sur la spec PSS atteint la publication, ou cale à un nœud nommé ;
- un `check` rouge renvoie bien à l'implémentation avec sa sortie ;
- la revue n'a modifié aucun fichier ;
- la branche publiée passe `cog check` et la CI de sa merge request.
