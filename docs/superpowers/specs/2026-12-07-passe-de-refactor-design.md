# Passe de refactor à chaque stack

## Intention

Je veux que le code s'améliore à chaque passage, pas seulement qu'il gagne des fonctionnalités. Aujourd'hui, le seul refactor du workflow est facultatif : l'implementer « peut » committer `refactor(<slug>)` quand la structure le demande (`claude/agents/implementer.md:30`), et `stacked-tdd-mr` accepte `DONE <feat sha>` sans refactor (`claude/skills/stacked-tdd-mr/SKILL.md:27`). Personne ne relit le code avec un œil neuf, personne ne regarde le reste du dépôt, et aucun outil ne signale le code mort : le besoin `deadcode` est réservé mais requis par aucun outil (`harness/internal/domain/tooling/declaration.go:17,28`).

Idée reprise d'Everything Claude Code (`affaan-m/ecc`, agents `refactor-cleaner` et `code-simplifier`, commande `refactor-clean`) : une passe dédiée de nettoyage, par lots, tests relancés après chaque lot. On réécrit l'idée dans notre harnais, sans importer de fichier ECC ; leurs outils (`knip`, `ts-prune`) sont JavaScript et ne servent pas ici.

## Objectifs

- Trois passes d'amélioration, par un agent `refactorer` distinct de l'implementer :
  1. **tâche** : à chaque tâche d'une stack, sur le code que la tâche touche ;
  2. **stack** : en fin de stack, sur tout le dépôt, plafonnée ;
  3. **autonome** : lancée seule, hors de toute fonctionnalité, sur tout le dépôt, plafonnée.
- Les tests unitaires font partie du code amélioré.
- Le code mort est jugé par un outil (`deadcode` pour Go, `vulture` pour Python), avec des exceptions justifiées, comme la couverture.
- Ce qu'une passe n'a pas le droit de toucher est vérifié par le harnais, pas par le modèle.

## Non-objectifs

- Passer le task reviewer de Haiku à Sonnet : demandé aussi, mais c'est une autre fonctionnalité, traitée dans sa propre MR.
- Migrer les autres dépôts (ajout du besoin `deadcode`, `DEADCODE.md` initial) : suite séparée, par `parallel-repo-plan-dispatch`, une fois cette stack fusionnée.
- Détecter les doublons par un outil (`dupl`, `jscpd`) : laissé au jugement de l'agent pour l'instant.
- Tout autre langage que Go et Python.

## Anti-objectifs

- Une passe qui change un comportement. Les tests d'acceptation sont la garantie : une passe qui les modifie elle-même ne prouve plus rien. Les contester est permis (voir « Contester un test d'acceptation ») ; les réécrire en douce, non.
- Une MR de refactor illisible parce que trop grosse.
- Un refactor mêlé au commit `feat` d'une tâche, qui brouille la relecture.
- Une passe qui « améliore » un cas hypothétique (règle existante « Pas de cas aux limites hypothétiques »).

## Approches

1. **Retenue.** Agent `refactorer` dédié, skill `refactor-pass` à trois modes, porte `harness gate deadcode` qui lit la sortie des outils et applique un fichier d'exceptions justifiées, et contrôle `harness gate refactor` du périmètre. Plus de travail, mais un œil neuf et un code mort jugé par un outil.
2. Même chose, mais le code mort est une simple tâche `mise run lint` avec les listes blanches natives des outils. Moins de code ; une exclusion n'a pas de raison obligatoire et rien ne signale une exclusion périmée.
3. Refactor de l'implementer rendu obligatoire, plus un skill pour les passes 2 et 3. Le plus léger ; l'implementer relit son propre code et porte encore une charge de plus.

Choix de l'utilisateur : 1, plafond de la passe 2 fixé à « tout le dépôt, plafonné », et la passe 3 lançable seule.

## Conception

### Agent `refactorer` (`claude/agents/refactorer.md`)

- `model: sonnet` ; outils `Read, Grep, Glob, Edit, Write, Bash`.
- Brief reçu : le mode (`task`, `stack`, `standalone`), le périmètre (liste de fichiers, ou `repo`), le plafond (aucun en mode `task`, 10 sinon), la sortie de `harness gate deadcode`.
- Ce qu'il cherche, dans cet ordre de priorité : code mort signalé par la porte ; doublons (code et tests unitaires) ; simplifications (fonction trop longue, imbrication, nommage, couche franchie — il suit le skill hexagonal du langage) ; tests unitaires (doublons, helpers communs, lisibilité).
- Il ne change aucun comportement, ne modifie aucun test d'acceptation ni aucun fichier `COVERAGE.md`/`DEADCODE.md`, ne crée aucune fonctionnalité.
- Il peut contester un test d'acceptation ou son critère (voir ci-dessous) : test redondant avec un autre, critère trop couplé à l'implémentation, critère qu'un critère plus simple couvre, `Alors` qui vérifie plus que sa promesse.
- Il travaille par lots : un lot = un constat, `mise run check` vert avant et après ; un lot qui ne passe plus est annulé (`git checkout`), noté `SKIPPED`.
- Il committe `refactor(<slug>)` (mode `task`) ou `refactor: <résumé>` (modes `stack`, `standalone`), un commit par lot.
- Réponse : `REFACTORED <sha du dernier commit>` ou `NOTHING`, puis une ligne par constat : `DONE <type> <fichier>: <ce qui a changé>`, `SKIPPED <type> <fichier>: <pourquoi>`, `DEFERRED <type> <fichier>: <constat au-delà du plafond>`, et `CRITERION-ISSUE <ID>: <raison> — proposé : <nouveau critère en Étant donné/Quand/Alors, ou « retrait »>`. Les `DEFERRED` alimentent la passe suivante. Une contestation compte dans le plafond.

### Contester un test d'acceptation

- Le `refactorer` ne touche jamais au fichier : il rend `CRITERION-ISSUE <ID>: <raison> — proposé : <critère>`, avec l'ID du critère que le test vérifie et la spec qui le porte (trouvée par l'ID).
- L'orchestrateur tranche selon l'étape 5 existante de `stacked-tdd-mr` : refus (`Ruling:`), ou changement de critère (`Criterion change: <ID> <ancien> → <nouveau> — <pourquoi>`, commit `docs(spec)` de la spec qui porte le critère, puis l'acceptance-writer ajoute un NOUVEAU commit `test(<slug>): acceptance`). Un retrait de critère suit le même chemin (`<nouveau>` = « retiré »).
- Le changement n'est accepté que s'il simplifie sans perdre de promesse : chaque clause `Alors` retirée doit être couverte par un autre critère cité, sinon refus.
- Ces commits `docs(spec)` et `test(...)` sont hors de la plage vérifiée par `harness gate refactor` (ils suivent la passe), puis `mise run check` et les portes tournent comme pour une tâche.
- En mode `standalone`, la MR porte alors aussi ces commits ; son corps liste les `Critères modifiés` comme une MR de tâche.
- Chaque contestation, acceptée ou refusée, figure dans le rapport d'état final.

### Skill `refactor-pass` (`claude/skills/refactor-pass/SKILL.md`)

- **Mode `task`** : appelé par `stacked-tdd-mr` après le `DONE` de l'implementer (et son éventuel commit `refactor`), avant `mise run check`. Périmètre : `git diff --name-only <branche N-1>..HEAD`, plus les appelants, appelés et tests unitaires directs de ces fichiers. Pas de plafond (le périmètre borne déjà).
- **Mode `stack`** : dernière tâche de toute stack, ajoutée par l'orchestrateur sans passer par le plan (aucun critère d'acceptation, c'est un « Work without a test » non comportemental). Sa propre branche `refactor/<stack>` au sommet, sa propre MR, avant la revue finale Opus, qui la relit avec le reste. Périmètre `repo`, plafond 10.
- **Mode `standalone`** : quand je demande une passe de refactor sur un dépôt. Worktree, branche `refactor/<date>` depuis la branche par défaut, périmètre `repo`, plafond 10, MR, CI verte, puis arrêt avec le lien. Pas de spec ni de plan : la procédure du skill tient lieu de plan, approuvée par cette spec.
- Dans les trois modes, l'orchestrateur, après la réponse :
  1. lance `harness gate refactor --repo <worktree> --base <sha avant la passe> --head HEAD` et cite code de sortie et dernière ligne ;
  2. lance `mise run check` (mutation comprise), puis la porte de couverture (étape 4c) et `harness gate deadcode` quand le dépôt a un stack ;
  3. un rouge revient au `refactorer` (lot à annuler), jamais corrigé par l'orchestrateur.
- Le skill est rédigé en anglais, comme les autres skills du dépôt.

### `harness gate deadcode`

- `harness gate deadcode --task T --report REPORT [--report ...] [--repo DIR] [--baseline] [--timeout SECONDS]`, sur le modèle de `harness gate coverage` (`harness/cmd/harness/gate.go`).
- Il lance `mise run T`, qui écrit les rapports (`deadcode` sans `-test` pour Go : une fonction appelée seulement par des tests est morte ; `vulture` à la confiance par défaut pour Python). Une tâche en échec donne `TASK FAILED T`, `FAIL`, code 1. Un code de sortie de `vulture` signalant des constats (3) n'est pas un échec de la tâche : la tâche doit l'accepter.
- Formats lus, reconnus par leur contenu :
  - Go : `<fichier>:<ligne>:<col>: unreachable func: <nom>` ;
  - Python : `<fichier>:<ligne>: unused <genre> '<nom>' (<n>% confidence)` et `unreachable code after '<mot>'`.
  Un rapport d'aucun de ces formats et non vide : `ERROR: unknown dead code report format`, code 2.
- Constat : `DEAD <fichier>:<ligne> <nom>`. Seuls les fichiers suivis par git et hors chemins de test (même règle que la couverture) sont jugés.
- Exceptions dans `DEADCODE.md`, même grammaire que `COVERAGE.md` : `## <fichier>`, puis ``- `<texte>` : <raison>`` ou `- fichier entier : <raison>`. `<texte>` est la ligne source signalée, sans espaces autour. Raison obligatoire. Un constat accepté s'affiche `ACCEPTED`, une entrée qui n'accepte plus rien `STALE EXCEPTION` (échec).
- `--baseline` : ajoute les constats non acceptés avec la raison `dette initiale`, comme la couverture ; seulement après un `Ruling:`.
- Dernière ligne `PASS` ou `FAIL` ; codes 0, 1, 2 comme la couverture.
- Le parseur d'exceptions de `internal/domain/coverage` (fichier `exceptions.go`) devient un paquet `internal/domain/exceptions` utilisé par les deux portes, sans changement de comportement de la couverture.

### `harness gate refactor`

- `harness gate refactor --base SHA [--head SHA] [--repo DIR]`.
- Échoue (code 1) quand, entre `--base` et `--head` :
  - un commit n'est pas de type `refactor` (`refactor:` ou `refactor(<portée>):`) : `NOT REFACTOR <sha> <sujet>` ;
  - un fichier modifié a été créé ou modifié par un commit `test(<slug>): acceptance` de l'historique de `--base` : `ACCEPTANCE TOUCHED <fichier>` ;
  - `COVERAGE.md` ou `DEADCODE.md` est modifié : `EXCEPTIONS TOUCHED <fichier>`.
- Sinon `PASS`, code 0. Dépôt non git ou sha inconnu : `ERROR: ...`, `FAIL`, code 2.

### Catalogue et outillage

- Stack `go` : `Needs` gagne `deadcode` ; `Requires` gagne l'outil mise `deadcode` (`go:golang.org/x/tools/cmd/deadcode`).
- Stack `python` : `Needs` gagne `deadcode` ; `Requires` gagne la dépendance pyproject `vulture`.
- L'audit exige donc `[tests.<outil>.deadcode]` nommant une tâche atteinte par `check`. Le commentaire de `declaration.go:17` est mis à jour.
- `repo-tooling` gagne les fragments de tâche `deadcode` Go et Python (écriture du rapport sous `.tdd/deadcode/`) ; `stack-go-app` et `stack-py-app` les citent.
- Ce dépôt (stack Go) adopte le besoin dans la même stack : tâche, entrée `stack.toml`, `DEADCODE.md` initial par `--baseline` après `Ruling:`.

### Changements de workflow

- `stacked-tdd-mr` : ordre par tâche = acceptance-writer, implementer, `refactor-pass` mode `task`, `mise run check`, couverture, `harness gate deadcode` ; la dernière tâche de toute stack est `refactor-pass` mode `stack`, avant l'étape 8.
- `implementer.md` : la règle « Refactor (optional) » reste (40 commits `refactor(<slug>)` dans l'historique, son refactor structurel sert). Le `refactorer` passe après, sur le résultat : `<base>` de `harness gate refactor` = le dernier sha rendu par l'implementer (`feat` ou `refactor`).
- ADR : `docs/adr/0009-une-passe-de-refactor-par-un-agent-dedie-a-chaque-stack.md`.

## Diagramme

```mermaid
flowchart TD
    main["harness/cmd/harness"]
    gate["harness/internal/app/gate"]
    coverage["harness/internal/domain/coverage"]
    deadcode["harness/internal/domain/deadcode"]
    exceptions["harness/internal/domain/exceptions"]
    catalog["harness/internal/domain/catalog"]
    main --> gate
    gate --> coverage
    gate --> deadcode
    gate --> exceptions
    coverage --> exceptions
    deadcode --> exceptions
    main --> catalog
```

```mermaid
classDiagram
    class Gate
    class Finding
    class Exceptions
    class Report
    class RefactorRange
    Gate --> Report
    Gate --> Exceptions
    Gate --> RefactorRange
    Report --> Finding
    Exceptions --> Finding
```

### Précisions (choix de l'orchestrateur, issus de la relecture du constructeur)

- **Format Go vérifié** : `deadcode ./...` lancé dans `harness/` le 2026-12-07 sort une ligne par constat, sans en-tête, code 0 : `internal/domain/shellstring.go:184:6: unreachable func: RunsShellString`. Les chemins sont relatifs au module Go : la porte les ramène à la racine du dépôt par les modules (`goModules`, déjà utilisé par la couverture). Toute ligne qui ne suit pas un des formats reconnus dans un rapport par ailleurs reconnu est ignorée ; DEAD-010 ne vaut que pour un rapport dont aucune ligne n'est reconnue.
- **Texte d'une exception** : la ligne source entière au numéro signalé, sans espaces autour (pour une méthode, `func (r *T) Name(...) {`), comme `LineText` pour la couverture.
- **Dette de ce dépôt** : un seul constat aujourd'hui (`RunsShellString`). La tâche d'adoption le supprime s'il est réellement mort, sinon le consigne par `--baseline` après `Ruling:`.
- **Commits d'acceptation** : sujet `^test\([^)]+\): acceptance$`, recherchés dans toute l'ascendance de `--base` (toutes stacks confondues : tout test d'acceptation fusionné reste une garantie). Un fichier compte par son chemin à `--head`. Le port git gagne la lecture du journal et des fichiers d'un commit.
- **Échec d'une passe** : les commits du `refactorer` ne sont pas encore poussés ; il repart de `<base>` (`git reset --hard <base>`) et refait les lots retenus. Un commit `revert` est donc refusé (`NOT REFACTOR`), sans exception.
- **Mutation** : en mode `task`, le `mise run check` de l'étape 4 se lance après la passe ; la mutation tourne une seule fois par tâche, avec le même `MUTATION_BASE`. En mode `stack`, la MR `refactor/<stack>` (`<stack>` = le nom de la stack du plan) a pour base la branche de la dernière tâche, `MUTATION_BASE` = cette branche : la stack compte N+1 MR.
- **Tâches `deadcode`** : des fichiers sous `mise-tasks/` (ADR 0006), gabarits sous `claude/skills/repo-tooling/templates/` ; un rapport par langage, `.tdd/deadcode/go.txt` et `.tdd/deadcode/py.txt`.
- **Autres `refactor`** : un brief « no behaviour change » de l'implementer peut toujours committer `refactor` ; `harness gate refactor` ne s'applique qu'aux passes du `refactorer`.
- **Noms des types** : ceux du diagramme de classes sont imposés (`harness diagram` les compare).

### Laissé au constructeur

- Les noms internes des fonctions (hors types du diagramme) et le découpage des fichiers Go.
- La commande exacte des tâches `deadcode` dans `repo-tooling`, tant qu'elle écrit sous `.tdd/deadcode/` et respecte les critères.
- Le texte du prompt du `refactorer`, dans le cadre de la section « Agent `refactorer` ».

## Critères d'acceptation

### DEAD-001 — Le code mort Go est signalé
- **Étant donné** un dépôt git dont la tâche mise `deadcode` écrit un rapport Go contenant `internal/x/x.go:12:6: unreachable func: Old`, et un `internal/x/x.go` suivi par git
- **Quand** `harness gate deadcode --task deadcode --report <rapport> --repo <dépôt>` est lancé
- **Alors**
  - la sortie contient `DEAD internal/x/x.go:12 Old`
  - la dernière ligne est `FAIL`
  - le code de sortie est 1
- **Frontière** : binaire `harness`

### DEAD-002 — Le code mort Python est signalé
- **Étant donné** un dépôt git dont la tâche `deadcode` écrit un rapport `src/app/x.py:7: unused function 'old' (60% confidence)`, et `src/app/x.py` suivi par git
- **Quand** la porte est lancée sur ce rapport
- **Alors**
  - la sortie contient `DEAD src/app/x.py:7 old`
  - la dernière ligne est `FAIL`
- **Frontière** : binaire `harness`

### DEAD-003 — Un rapport vide passe
- **Étant donné** un dépôt git dont la tâche `deadcode` écrit un rapport vide
- **Quand** la porte est lancée
- **Alors**
  - la dernière ligne est `PASS`
  - le code de sortie est 0
- **Frontière** : binaire `harness`

### DEAD-004 — Une exception justifiée accepte le constat
- **Étant donné** le dépôt de DEAD-001 et un `DEADCODE.md` contenant `## internal/x/x.go` puis ``- `func Old() {` : appelée par réflexion`` , la ligne 12 du fichier étant `func Old() {`
- **Quand** la porte est lancée
- **Alors**
  - la sortie contient `ACCEPTED internal/x/x.go:12`
  - la dernière ligne est `PASS`
- **Frontière** : binaire `harness`

### DEAD-005 — Une exception sans raison est une erreur
- **Étant donné** un `DEADCODE.md` dont une entrée n'a pas de raison
- **Quand** la porte est lancée
- **Alors**
  - la sortie contient `ERROR:`
  - le code de sortie est 2
- **Frontière** : binaire `harness`

### DEAD-006 — Une exception périmée échoue
- **Étant donné** un rapport vide et un `DEADCODE.md` contenant une entrée pour `internal/x/x.go`
- **Quand** la porte est lancée
- **Alors**
  - la sortie contient `STALE EXCEPTION internal/x/x.go`
  - la dernière ligne est `FAIL`
- **Frontière** : binaire `harness`

### DEAD-007 — `--baseline` consigne la dette initiale
- **Étant donné** le dépôt de DEAD-001 sans `DEADCODE.md`
- **Quand** la porte est lancée avec `--baseline`
- **Alors**
  - `DEADCODE.md` contient une entrée pour `internal/x/x.go` avec la raison `dette initiale`
  - la dernière ligne est `PASS`
- **Frontière** : binaire `harness`

### DEAD-008 — Les fichiers de test ne sont pas jugés
- **Étant donné** un rapport ne signalant que `internal/x/x_test.go:5:6: unreachable func: helper`
- **Quand** la porte est lancée
- **Alors**
  - la sortie ne contient pas `DEAD`
  - la dernière ligne est `PASS`
- **Frontière** : binaire `harness`

### DEAD-009 — Une tâche en échec fait échouer la porte
- **Étant donné** une tâche mise `deadcode` qui sort en code 1
- **Quand** la porte est lancée
- **Alors**
  - la sortie contient `TASK FAILED deadcode`
  - la dernière ligne est `FAIL`
- **Frontière** : binaire `harness`

### DEAD-010 — Un format inconnu est une erreur
- **Étant donné** un rapport non vide contenant `hello`
- **Quand** la porte est lancée
- **Alors**
  - la sortie contient `ERROR: unknown dead code report format`
  - le code de sortie est 2
- **Frontière** : binaire `harness`

### RFG-001 — Une passe de refactor propre passe
- **Étant donné** un dépôt git où, après `<base>`, un seul commit `refactor: extrait helper` modifie `internal/x/x.go`
- **Quand** `harness gate refactor --base <base> --repo <dépôt>` est lancé
- **Alors**
  - la dernière ligne est `PASS`
  - le code de sortie est 0
- **Frontière** : binaire `harness`

### RFG-002 — Un commit qui n'est pas un refactor échoue
- **Étant donné** un dépôt git où, après `<base>`, un commit `feat(x): ajoute y` existe
- **Quand** `harness gate refactor --base <base>` est lancé
- **Alors**
  - la sortie contient `NOT REFACTOR` suivi du sha court du commit
  - la dernière ligne est `FAIL`
- **Frontière** : binaire `harness`

### RFG-003 — Un test d'acceptation touché échoue
- **Étant donné** un dépôt git où `acceptance/x_test.go` a été créé par un commit `test(x): acceptance` avant `<base>`, et un commit `refactor: renomme` après `<base>` le modifie
- **Quand** `harness gate refactor --base <base>` est lancé
- **Alors**
  - la sortie contient `ACCEPTANCE TOUCHED acceptance/x_test.go`
  - la dernière ligne est `FAIL`
- **Frontière** : binaire `harness`

### RFG-004 — Un fichier d'exceptions touché échoue
- **Étant donné** un dépôt git où un commit `refactor: nettoie` après `<base>` modifie `COVERAGE.md`
- **Quand** `harness gate refactor --base <base>` est lancé
- **Alors**
  - la sortie contient `EXCEPTIONS TOUCHED COVERAGE.md`
  - la dernière ligne est `FAIL`
- **Frontière** : binaire `harness`

### RFG-005 — Un sha inconnu est une erreur
- **Étant donné** un dépôt git
- **Quand** `harness gate refactor --base 0000000` est lancé
- **Alors**
  - la sortie contient `ERROR:`
  - le code de sortie est 2
- **Frontière** : binaire `harness`

### CAT-001 — L'audit exige le besoin `deadcode` d'un dépôt Go
- **Étant donné** un dépôt de stack Go outillé dont `stack.toml` n'a pas d'entrée `[tests.go.deadcode]`
- **Quand** `harness local tooling --repo <dépôt>` est lancé
- **Alors**
  - la sortie contient une ligne `MISSING` qui nomme `deadcode`
- **Frontière** : binaire `harness`

### CAT-002 — L'audit exige `deadcode` et `vulture`
- **Étant donné** un dépôt Go sans l'outil mise `deadcode`, et un dépôt Python sans `vulture` dans `pyproject.toml`
- **Quand** `harness local tooling` est lancé sur chacun
- **Alors**
  - la sortie du dépôt Go contient une ligne `MISSING` qui nomme `deadcode`
  - la sortie du dépôt Python contient une ligne `MISSING` qui nomme `vulture`
- **Frontière** : binaire `harness`

### COV-REG-001 — La porte de couverture ne change pas
- **Étant donné** les tests d'acceptation existants de `harness gate coverage`
- **Quand** `mise run test:go` est lancé après l'extraction de `internal/domain/exceptions`
- **Alors**
  - ils passent sans modification
- **Frontière** : binaire `harness`
