# Étape Refactor de la boucle TDD

## Intention

La boucle TDD est Red, Green, Refactor. Nos stacks font le Red (l'acceptance-writer écrit le test qui échoue) et le Green (l'implementer écrit le code et ses tests unitaires), mais le Refactor n'est qu'une option du Green : l'implementer « peut » committer `refactor(<slug>)` quand la structure le demande (`claude/agents/implementer.md:30`), et `stacked-tdd-mr` accepte `DONE <feat sha>` sans refactor (`claude/skills/stacked-tdd-mr/SKILL.md:27`). Je veux que le code et les tests se simplifient à chaque tâche.

Un agent à qui l'on dit seulement « améliore le code » produit du bruit ou rien. Le Refactor est donc piloté par des mesures : des outils listent les constats (code mort, doublons, complexité), l'agent les traite. Essai sur `harness/` le 2026-12-07 : `deadcode ./...` signale `internal/domain/shellstring.go:184:6: unreachable func: RunsShellString` ; `golangci-lint run --enable-only gocognit,dupl` signale cinq fonctions au-delà de 30, dont ``internal/app/gate/coverage.go:13:1: cognitive complexity 57 of func `(*run).coverage` is high (> 30) (gocognit)``, et aucun doublon.

Le découpage des domaines (paquets, frontières, ports) n'est pas mesurable : il reste à mon appréciation, par le `## Diagramme` approuvé avec la spec et la revue finale. L'agent n'y touche pas.

Idée reprise d'Everything Claude Code (`affaan-m/ecc`, agents `refactor-cleaner` et `code-simplifier`) : nettoyage par lots, tests relancés après chaque lot. Réécrite pour Go et Python, sans importer de fichier ECC.

## Objectifs

- Une étape Refactor obligatoire à chaque tâche, par un agent `refactorer` (Sonnet) distinct de l'implementer.
- Ce que l'agent refactore est une liste de constats produite par des outils, sur les fichiers que la tâche touche, tests unitaires compris.
- L'agent peut contester un test d'acceptation et proposer un meilleur critère.
- Ce qu'une passe n'a pas le droit de toucher est vérifié par le harnais.

## Non-objectifs

- La passe sur tout le dépôt (fin de stack, ou lancée seule) : seconde spec, qui réutilisera la liste de constats.
- Revoir le découpage des domaines : appréciation de l'utilisateur, pas de l'agent.
- Des lints bloquants de complexité ou de doublons : les constats guident le Refactor, ils ne bloquent pas `mise run check`.
- Passer le task reviewer de Haiku à Sonnet : autre fonctionnalité, sa propre MR.
- Migrer les autres dépôts vers le nouveau besoin : suite séparée (`parallel-repo-plan-dispatch`).
- Tout autre langage que Go et Python.

## Anti-objectifs

- Un Refactor qui change un comportement.
- Un Refactor qui réécrit lui-même un test d'acceptation : il le conteste, il ne le modifie pas.
- Un Refactor qui invente ses cibles au lieu de traiter la liste.
- Un Refactor qui déplace une frontière de domaine.
- Une passe qui « améliore » un cas hypothétique (règle « Pas de cas aux limites hypothétiques »).

## Approches

1. **Retenue.** Refactor piloté par les mesures : `harness refactor findings` lit les rapports des outils et sort une liste classée ; le `refactorer` (Sonnet) ne traite qu'elle, plus ses contestations de tests d'acceptation. Le « quoi » est mesuré et vérifiable ; ce qu'aucun outil ne mesure (nommage, découpage) lui échappe, et c'est voulu pour le découpage.
2. Jugement libre de l'agent : couvre tout, mais rien ne vérifie ce qu'il a fait.
3. Pas d'agent, seuils bloquants (complexité, doublons, code mort) que le Green doit respecter : le moins cher, mais le code ne s'améliore qu'au franchissement d'un seuil.

Choix de l'utilisateur : 1, le découpage des domaines restant à son appréciation.

## Conception

### Les outils et leurs rapports

Une tâche mise par dépôt, déclarée comme besoin `refactor` (nouveau besoin, ajouté à `knownNeeds` dans `harness/internal/domain/tooling/declaration.go`), écrit un rapport par outil sous `.tdd/refactor/`. Les outils sortent en code non nul quand ils trouvent quelque chose : la tâche l'accepte et n'échoue que sur une vraie erreur.

| Langage | Constat | Outil | Rapport | Format (vérifié le 2026-12-07) |
|---|---|---|---|---|
| Go | code mort | `deadcode ./...` (sans `-test`) | `go-deadcode.txt` | `internal/domain/shellstring.go:184:6: unreachable func: RunsShellString` |
| Go | complexité, doublons | `golangci-lint run --enable-only gocognit,dupl` | `go-lint.txt` | ``internal/app/gate/coverage.go:13:1: cognitive complexity 57 of func `(*run).coverage` is high (> 30) (gocognit)`` |
| Python | code mort | `vulture` | `py-vulture.txt` | `a.py:2: unused function 'old' (60% confidence)` |
| Python | complexité | `ruff check --select C901,PLR0911,PLR0912,PLR0915 --output-format concise` | `py-ruff.txt` | ``a.py:4:5: C901 `big` is too complex (11 > 10)`` |
| Python | doublons | `pylint --disable=all --enable=duplicate-code --output-format=parseable` | `py-dup.txt` | `b.py:1: [R0801(duplicate-code), ] Similar lines in 2 files`, suivi de lignes `==a:[2:25]` |

Le format de `dupl` n'a pas été vu (aucun doublon dans `harness/`) : le constructeur le relève sur un cas réel avant d'écrire son parseur. Seuils de départ (choix de l'orchestrateur, ajustables dans la tâche) : `gocognit` 15, `dupl` 100 jetons, `C901` 10, défauts de ruff pour `PLR09xx`, `--min-similarity-lines` 6 pour pylint.

### `harness refactor findings`

- `harness refactor findings --task T [--repo DIR] [--files F ...] [--limit N] [--timeout SECONDS]`.
- Il vide `.tdd/refactor/`, lance `mise run T`, puis lit chaque fichier de `.tdd/refactor/`, reconnu par son contenu (formats du tableau). Les chemins sont ramenés à la racine du dépôt (les modules Go par `go.mod`, comme la porte de couverture). Seuls les fichiers suivis par git sont gardés.
- Une ligne par constat, classée : code mort, puis doublons, puis complexité (score décroissant), puis chemin et ligne :
  - `DEAD <fichier>:<ligne> <nom>`
  - `DUPLICATE <fichier>:<ligne> <autre fichier>:<ligne>`
  - `COMPLEX <fichier>:<ligne> <nom> <score>>(<seuil>)`
- Un constat dans un fichier créé ou modifié par un commit `test(<slug>): acceptance` porte le suffixe ` ACCEPTANCE` : il se conteste, il ne se corrige pas.
- `--files` ne garde que les constats de ces fichiers (pour un doublon, l'un des deux suffit). `--limit` coupe la liste après N constats.
- Dernière ligne `FINDINGS <n>`, code 0 même avec des constats : la liste guide, elle ne bloque pas.
- Tâche en échec : `TASK FAILED <T>`, code 1. Rapport de format inconnu : `ERROR: ...`, code 2. Un rapport vide est valide.

### `harness gate refactor`

- `harness gate refactor --base SHA [--head SHA] [--repo DIR]`.
- Échoue (code 1, dernière ligne `FAIL`) quand, entre `--base` et `--head` :
  - un commit n'est pas de type `refactor` (`refactor:` ou `refactor(<portée>):`) : `NOT REFACTOR <sha court> <sujet>` ;
  - un fichier modifié a été créé ou modifié par un commit `test(<slug>): acceptance` de l'ascendance de `--base` (sujet `^test\([^)]+\): acceptance$`, toutes stacks confondues ; un fichier compte par son chemin à `--head`) : `ACCEPTANCE TOUCHED <fichier>` ;
  - `COVERAGE.md` est modifié : `EXCEPTIONS TOUCHED COVERAGE.md`.
- Sinon `PASS`, code 0. Dépôt non git ou sha inconnu : `ERROR: ...`, `FAIL`, code 2.

### Agent `refactorer` (`claude/agents/refactorer.md`)

- `model: sonnet` ; outils `Read, Grep, Glob, Edit, Write, Bash`.
- Brief : le slug, le sha de départ (dernier commit de l'implementer), la sortie de `harness refactor findings --files <fichiers de la tâche>`.
- Il traite chaque constat de la liste, et seulement eux : supprimer le code mort, factoriser le doublon, découper la fonction complexe. Tests unitaires compris.
- Il ne change aucun comportement, ne modifie aucun test d'acceptation ni `COVERAGE.md`, ne déplace aucune frontière de domaine (paquet, port, couche) ; il suit le skill hexagonal du langage pour placer ce qu'il extrait.
- Par lots : un lot = un constat, un commit `refactor(<slug>): <résumé>`, `mise run check` vert avant et après. Un lot qui casse est annulé ; si la passe échoue à la porte, il repart du sha de départ (`git reset --hard`, commits non poussés) et refait les lots retenus.
- Réponse : `REFACTORED <sha>` ou `NOTHING`, puis une ligne par constat : `DONE <constat>`, `SKIPPED <constat> : <pourquoi>`, et pour un constat ` ACCEPTANCE` ou un test d'acceptation qu'il juge mal posé : `CRITERION-ISSUE <ID>: <raison> — proposé : <critère en Étant donné/Quand/Alors, ou « retrait »>`. Une observation sur le découpage des domaines : `NOTE <fichier>: <observation>`, sans rien changer.

### Contester un test d'acceptation

- L'orchestrateur tranche selon l'étape 5 existante de `stacked-tdd-mr` : refus (`Ruling:`), ou changement de critère (`Criterion change:`, commit `docs(spec)` de la spec qui porte l'ID, puis un NOUVEAU commit `test(<slug>): acceptance` de l'acceptance-writer). Un retrait suit le même chemin.
- Accepté seulement si chaque clause `Alors` retirée reste couverte par un autre critère cité.
- Ces commits suivent la passe, hors de la plage de `harness gate refactor`.
- Contestations, `SKIPPED` et `NOTE` figurent dans le rapport d'état final ; les `NOTE` attendent mon appréciation.

### Changements de workflow

- `stacked-tdd-mr`, par tâche : Red (acceptance-writer), Green (implementer), Refactor (`refactorer`), puis :
  1. `harness gate refactor --base <dernier sha de l'implementer>` ;
  2. `harness refactor findings --files <mêmes fichiers>` relancé, sortie citée : chaque constat restant doit avoir un `SKIPPED` ; un constat restant sans `SKIPPED` revient au `refactorer` ; chaque `SKIPPED` est tranché (`Ruling:`) ;
  3. `mise run check` (mutation, une seule fois par tâche), couverture, revue de tâche.
- Fichiers de la tâche : `git diff --name-only <branche N-1>..HEAD` au départ du Refactor.
- `implementer.md` : le Green seul. La règle « Refactor (optional) » est retirée et la réponse redevient `DONE <feat sha>` ; le refactor n'est pas perdu, il passe au `refactorer`. Les briefs « no behaviour change » peuvent toujours committer `refactor`.
- Catalogue : `Needs` des stacks `go` et `python` gagne `refactor` ; `Requires` gagne l'outil mise `deadcode` (`go:golang.org/x/tools/cmd/deadcode`) pour Go, `vulture` et `pylint` en dépendances pyproject pour Python (`golangci-lint` et `ruff` y sont déjà). Le besoin réservé `deadcode` devient inutile et est retiré.
- `repo-tooling` gagne les gabarits de tâche (fichiers sous `mise-tasks/`, ADR 0006) Go et Python ; `stack-go-app` et `stack-py-app` les citent.
- Ce dépôt (stack Go) adopte le besoin dans la même stack.
- ADR : `docs/adr/0009-l-etape-refactor-du-tdd-est-faite-par-un-agent-dedie-pilote-par-des-mesures.md`.

## Diagramme

```mermaid
flowchart TD
    main["harness/cmd/harness"]
    gate["harness/internal/app/gate"]
    refactorapp["harness/internal/app/refactor"]
    refactor["harness/internal/domain/refactor"]
    catalog["harness/internal/domain/catalog"]
    main --> gate
    main --> refactorapp
    refactorapp --> refactor
    gate --> refactor
    main --> catalog
```

```mermaid
classDiagram
    class Finding
    class Report
    class RefactorRange
    Report --> Finding
```

### Laissé au constructeur

- Les noms internes des fonctions (hors types du diagramme, imposés) et le découpage des fichiers Go.
- La commande exacte des gabarits de tâche, tant qu'elle écrit les rapports du tableau.
- Le texte du prompt du `refactorer`, dans le cadre de sa section.

## Critères d'acceptation

### FND-001 — Le code mort Go est listé
- **Étant donné** un dépôt git dont la tâche `refactor` écrit `.tdd/refactor/go-deadcode.txt` contenant `internal/x/x.go:12:6: unreachable func: Old`, `internal/x/x.go` suivi par git
- **Quand** `harness refactor findings --task refactor --repo <dépôt>` est lancé
- **Alors**
  - la sortie contient `DEAD internal/x/x.go:12 Old`
  - la dernière ligne est `FINDINGS 1`
  - le code de sortie est 0
- **Frontière** : binaire `harness`

### FND-002 — La complexité Go est listée
- **Étant donné** un rapport `go-lint.txt` contenant ``internal/x/x.go:13:1: cognitive complexity 57 of func `(*run).coverage` is high (> 15) (gocognit)``, `internal/x/x.go` suivi
- **Quand** la liste est demandée
- **Alors**
  - la sortie contient `COMPLEX internal/x/x.go:13 (*run).coverage 57>(15)`
- **Frontière** : binaire `harness`

### FND-003 — Les constats Python sont listés
- **Étant donné** des rapports `py-vulture.txt` (`src/a.py:2: unused function 'old' (60% confidence)`), `py-ruff.txt` (``src/a.py:4:5: C901 `big` is too complex (11 > 10)``) et `py-dup.txt` (`src/b.py:1: [R0801(duplicate-code), ] Similar lines in 2 files`, `==a:[2:25]`, `==b:[2:25]`), `src/a.py` et `src/b.py` suivis
- **Quand** la liste est demandée
- **Alors**
  - la sortie contient `DEAD src/a.py:2 old`
  - la sortie contient `COMPLEX src/a.py:4 big 11>(10)`
  - la sortie contient une ligne `DUPLICATE` qui nomme `src/a.py` et `src/b.py`
- **Frontière** : binaire `harness`

### FND-004 — La liste est classée
- **Étant donné** des rapports contenant un constat de complexité, un doublon et un code mort
- **Quand** la liste est demandée
- **Alors**
  - la ligne `DEAD` précède la ligne `DUPLICATE`
  - la ligne `DUPLICATE` précède la ligne `COMPLEX`
- **Frontière** : binaire `harness`

### FND-005 — `--files` filtre et `--limit` coupe
- **Étant donné** des constats dans `internal/x/x.go` et `internal/y/y.go`
- **Quand** la liste est demandée avec `--files internal/x/x.go`, puis sans filtre avec `--limit 1`
- **Alors**
  - la première sortie ne nomme pas `internal/y/y.go`
  - la seconde sortie contient une seule ligne de constat
  - la seconde sortie se termine par `FINDINGS 1`
- **Frontière** : binaire `harness`

### FND-006 — Un constat dans un test d'acceptation est marqué
- **Étant donné** `acceptance/x_test.go` créé par un commit `test(x): acceptance`, et un rapport `go-deadcode.txt` signalant une fonction de ce fichier
- **Quand** la liste est demandée
- **Alors**
  - la ligne du constat se termine par ` ACCEPTANCE`
- **Frontière** : binaire `harness`

### FND-007 — Les chemins d'un module Go en sous-dossier sont ramenés à la racine
- **Étant donné** un dépôt dont le module Go est sous `svc/`, et un rapport `go-deadcode.txt` contenant `internal/x/x.go:3:6: unreachable func: Old`, `svc/internal/x/x.go` suivi
- **Quand** la liste est demandée
- **Alors**
  - la sortie contient `DEAD svc/internal/x/x.go:3 Old`
- **Frontière** : binaire `harness`

### FND-008 — Aucun constat
- **Étant donné** des rapports vides
- **Quand** la liste est demandée
- **Alors**
  - la dernière ligne est `FINDINGS 0`
  - le code de sortie est 0
- **Frontière** : binaire `harness`

### FND-009 — Tâche en échec
- **Étant donné** une tâche `refactor` qui sort en code 1
- **Quand** la liste est demandée
- **Alors**
  - la sortie contient `TASK FAILED refactor`
  - le code de sortie est 1
- **Frontière** : binaire `harness`

### FND-010 — Rapport inconnu
- **Étant donné** un fichier `.tdd/refactor/autre.txt` contenant `hello`
- **Quand** la liste est demandée
- **Alors**
  - la sortie contient `ERROR:`
  - le code de sortie est 2
- **Frontière** : binaire `harness`

### RFG-001 — Une passe de refactor propre passe
- **Étant donné** un dépôt git où, après `<base>`, un seul commit `refactor(x): extrait helper` modifie `internal/x/x.go`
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
- **Étant donné** un dépôt git où `acceptance/x_test.go` a été créé par un commit `test(x): acceptance` avant `<base>`, et un commit `refactor(x): renomme` après `<base>` le modifie
- **Quand** `harness gate refactor --base <base>` est lancé
- **Alors**
  - la sortie contient `ACCEPTANCE TOUCHED acceptance/x_test.go`
  - la dernière ligne est `FAIL`
- **Frontière** : binaire `harness`

### RFG-004 — `COVERAGE.md` touché échoue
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

### CAT-001 — L'audit exige le besoin `refactor`
- **Étant donné** un dépôt de stack Go outillé dont `stack.toml` n'a pas d'entrée `[tests.go.refactor]`
- **Quand** `harness local tooling --repo <dépôt>` est lancé
- **Alors**
  - la sortie contient une ligne `MISSING` qui nomme `refactor`
- **Frontière** : binaire `harness`

### CAT-002 — L'audit exige les outils du Refactor
- **Étant donné** un dépôt Go sans l'outil mise `deadcode`, et un dépôt Python sans `vulture` ni `pylint` dans `pyproject.toml`
- **Quand** `harness local tooling` est lancé sur chacun
- **Alors**
  - la sortie du dépôt Go contient une ligne `MISSING` qui nomme `deadcode`
  - la sortie du dépôt Python contient une ligne `MISSING` qui nomme `vulture`
  - la sortie du dépôt Python contient une ligne `MISSING` qui nomme `pylint`
- **Frontière** : binaire `harness`
