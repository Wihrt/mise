# Diagrammes de changement : voulu dans la spec, réel tiré du code

## Intention

L'utilisateur relit et approuve les domaines métier qu'un changement met en place avant qu'une ligne de code soit écrite, puis compare, en fin de stack, ce qui était voulu avec ce qui a été construit. Le diagramme est lu par un humain ; l'écart entre voulu et réel est établi par un outil, pas par une relecture. Le contrôle ne règle pas tout (une règle métier exprimée seulement en texte n'apparaît pas dans un diagramme de structure) mais il documente, de façon reproductible, la forme du domaine.

Aujourd'hui une spec n'a aucun diagramme ; la revue finale Opus (`claude/skills/stacked-tdd-mr/SKILL.md:28`) juge le code sans référence de structure approuvée.

## Objectifs

- Toute spec d'un dépôt dont la pile est Go ou Python (`repo-stack`) contient une section `## Diagramme` : des blocs Mermaid qui décrivent l'état visé de la zone touchée. L'utilisateur l'approuve avec la spec.
- Une commande `harness diagram` produit le diagramme réel depuis le code, au même format, et le compare au diagramme de la spec : verdict déterministe (identique ou liste d'écarts).
- En fin de stack, le rapport d'état présente côte à côte le voulu, le réel et les écarts ; la revue finale Opus reçoit les écarts, et chaque écart non expliqué bloque comme un `CRITERION-ISSUE` (tranché par l'orchestrateur, ledgeré `Ruling:`).

## Non-objectifs

- Un contrôle en CI à chaque MR : les MR intermédiaires d'un stack sont partielles par construction, seul le sommet doit coïncider avec la spec.
- LikeC4 ou un modèle d'architecture vivant multi-vues (option 2 écartée, voir Approches).
- Les dépôts `stack=none` (chart, OpenTofu, Ansible) : aucune section `## Diagramme` exigée.
- Les règles métier non structurelles (invariants, validations) : elles restent dans les critères d'acceptation.
- La syntaxe Mermaid complète : seul le sous-ensemble défini ci-dessous est lu ; le reste est une erreur, pas un silence.

## Anti-objectifs

- Un verdict qui dépend d'un modèle de langage : la comparaison est faite par du code Go testé (règle « un script qui décide passe en Go ou Python »).
- Un écart avalé : un bloc ou une ligne Mermaid non comprise fait échouer la commande (exit 2), jamais un `identique`.

## Approches

1. **Mermaid dans la spec, réel généré par `harness`** — retenue par l'utilisateur. Rendu natif dans les MR GitHub et GitLab, aucun outil ajouté, comparaison déterministe testée par mutation. Limite : ne voit que packages, types et dépendances.
2. **Modèle LikeC4 versionné** — plus riche (vues contexte/conteneurs/composants, `likec4 validate`), mais outil Node en plus, pas de rendu dans les MR, et la génération depuis le code reste à écrire.
3. **Mermaid comparé par Opus seul** — le plus simple, mais aucun fait mesuré : c'est la faiblesse que l'utilisateur veut éviter.

## Conception

### Deux vues

- **Vue packages** (`flowchart`) : un nœud par package Go interne au module (chemin relatif au module, ex. `internal/domain/order`) ou module Python du dépôt (chemin pointé, ex. `app.domain.order`) ; une arête `A --> B` quand A importe B. Les imports hors dépôt (stdlib, tiers) ne sont pas des nœuds.
- **Vue domaine** (`classDiagram`) : un nœud par type exporté des packages du domaine (Go : `struct` et `interface` exportés ; Python : classes publiques) ; une arête `A --> B` quand un champ de A a le type B (y compris pointeur, slice, map, `Optional`, `list[B]`) ; une arête `B <|-- A` quand la classe Python A hérite de B. Les packages du domaine sont ceux que la pile désigne comme tels (`domain` dans `hexagonal-go` / `hexagonal-py`).

### Sous-ensemble Mermaid lu

- Un bloc ` ```mermaid ` commençant par `flowchart <dir>` ou `graph <dir>` : lignes `X` (nœud seul), `X --> Y` ; un identifiant peut porter un libellé `X["libellé"]`, ignoré à la comparaison.
- Un bloc commençant par `classDiagram` : lignes `class X`, `class X { … }` (membres ignorés), `X --> Y`, `Y <|-- X`.
- Commentaires `%%` et lignes vides ignorés. Toute autre ligne : erreur nommant la ligne.
- Les identifiants Mermaid ne tolérant pas `/` ni `.`, la spec écrit le chemin dans le libellé (`order["internal/domain/order"]`) : c'est le libellé qui identifie un nœud de la vue packages. Dans la vue domaine, l'identifiant est le nom du type.

### Périmètre de la comparaison

La spec décrit la zone touchée, pas tout le dépôt. Le périmètre est : les nœuds nommés par la spec, plus les nœuds créés ou modifiés entre la base du stack et le sommet (`git diff --name-only <base>...HEAD`, ramené aux packages). Dans ce périmètre :
- **manquant** : nœud ou arête de la spec absent du code ;
- **en trop** : nœud ou arête du code (entre nœuds du périmètre) absent de la spec.

### Commande

`harness diagram --repo <dir> [--spec <spec.md>] [--base <ref>]`
- Sans `--spec` : imprime le diagramme réel (les deux vues) en Mermaid, sur le périmètre des fichiers modifiés depuis `--base`.
- Avec `--spec` : imprime le réel puis le verdict ; exit 0 `IDENTICAL`, 1 `DIFF` suivi d'une ligne par écart (`MISSING node …`, `EXTRA edge A --> B`), 2 `ERROR` (spec sans section `## Diagramme`, Mermaid hors sous-ensemble, pile non Go/Python).
- Go : extraction par `go list -json` et `go/ast`. Python : extraction des imports, classes, annotations de champs et héritages par le module `ast` de Python, lancé par le Python du dépôt (déclaré dans son `mise.toml`), qui rend du JSON ; la comparaison reste en Go.

### Intégration au flux

- `claude/CLAUDE.md`, section Development : une spec d'un dépôt Go ou Python porte une section `## Diagramme` approuvée avec elle.
- `stacked-tdd-mr`, étape 8 (End) : sur le sommet du stack, `harness diagram --spec <spec> --base <base du stack>` ; sa sortie entière va dans le rapport d'état (voulu, réel, écarts) et dans le brief de la revue finale Opus. Un écart est soit expliqué par Opus en citant le code et la ligne de spec (et l'utilisateur tranche dans le rapport), soit traité comme `CRITERION-ISSUE`.
- ADR : « Les diagrammes de changement sont du Mermaid comparé au code par le harnais ».

### Précisions (choix de l'orchestrateur, issus de la relecture du constructeur)

- **Clé d'un type** : `<package>.<Type>` (Go : `internal/domain/order.Order` ; Python : `app.domain.order.Order`). La spec l'écrit dans le libellé (`class Order["internal/domain/order.Order"]`) ; un identifiant sans libellé s'identifie lui-même ; un même identifiant avec deux libellés différents est une erreur (exit 2).
- **Périmètre de la vue domaine** : les types nommés par la spec, plus les types déclarés dans un fichier modifié depuis `--base`. Une arête de champ vers un type hors périmètre est ignorée (ni manquante ni en trop).
- **Packages du domaine** : tout package dont le chemin contient un segment `domain`, sous-packages compris. Python : chemin pointé à partir de `src/` (la pile `stack-py-app` exige `src/`, `layout.go:73`).
- **Détection de la pile** : celle de `harness local stack` (`layout.Detect`). `--repo` désigne un dossier de pile (dans un monorepo, une invocation par dossier listé). Un dossier Go et Python : les deux extractions sont fusionnées. `stack=none` : exit 2.
- **Plusieurs blocs** : seuls les blocs Mermaid de la section `## Diagramme` sont lus ; plusieurs blocs d'une même vue sont réunis (union des nœuds et des arêtes).
- **Règles d'arête de champ** :
  - Go : champs nommés et embarqués de `struct`, à travers pointeur, slice, array, map (clé et valeur) et paramètres de type générique ; les alias suivis ; les signatures de méthodes d'interface ne comptent pas.
  - Python : annotations de classe (dont dataclasses), à travers `Optional[B]`, `B | None`, `list[B]`, `dict[K, B]`, `"B"` (référence en chaîne). Les imports relatifs et sous `TYPE_CHECKING` comptent comme arêtes de la vue packages.
- **Python** : script d'extraction embarqué dans le binaire (`go:embed`), passé sur l'entrée standard à `mise exec -- python -I -` lancé dans `--repo`. Python ou mise absent : exit 2. Le dépôt de test de DIA-003 déclare lui-même `python = "3.14"` dans son `mise.toml` : le harnais n'a besoin de Python que dans le dépôt jugé, jamais dans `~/.config/mise`.
- **`--base`** : obligatoire (l'étape End connaît la base du stack). Absente, inconnue ou non ancêtre de `HEAD` : exit 2. Le périmètre lit `git diff --name-only <base>...HEAD` : changements commités seulement ; un package supprimé y figure (s'il est nommé par la spec, il ressort `MISSING`).
- **DIA-007** : test d'acceptation dans `harness/acceptance`, assertion sur le contenu des deux fichiers ; le chemin `CRITERION-ISSUE` / `Ruling:` reste de la prose suivie par l'orchestrateur, non vérifiée par le harnais.

### Laissé au constructeur

- Découpage interne (`internal/domain/diagram` pour le modèle et la comparaison, adaptateurs Go/Python pour l'extraction), dans le style des packages existants du harnais.
- Format exact des lignes d'écart, tant qu'elles nomment vue, nature et éléments.

## Critères d'acceptation

### DIA-001 — Diagramme identique : verdict `IDENTICAL`
- **Étant donné** un dépôt Go de test dont les packages et types du domaine correspondent exactement aux deux blocs Mermaid de la section `## Diagramme` d'une spec
- **Quand** `harness diagram --repo <dépôt> --spec <spec> --base <base>` est lancé
- **Alors**
  - le code de sortie est 0
  - la sortie contient `IDENTICAL`
  - la sortie contient le diagramme réel en Mermaid, avec un bloc `flowchart` et un bloc `classDiagram`
- **Frontière** : binaire `harness`

### DIA-002 — Écarts nommés : verdict `DIFF`
- **Étant donné** le même dépôt où la spec nomme un package absent du code, et où le code a une arête d'import et un champ typé par un autre type du domaine que la spec n'a pas
- **Quand** `harness diagram --repo <dépôt> --spec <spec> --base <base>` est lancé
- **Alors**
  - le code de sortie est 1
  - la sortie contient `DIFF`
  - une ligne nomme le package manquant
  - une ligne nomme l'arête d'import en trop
  - une ligne nomme l'arête de domaine en trop
- **Frontière** : binaire `harness`

### DIA-003 — Dépôt Python
- **Étant donné** un dépôt Python de test (Python déclaré dans son `mise.toml`) avec un module `app.domain` contenant une classe héritant d'une autre et un champ annoté par une troisième, et une spec qui décrit exactement ces relations
- **Quand** `harness diagram --repo <dépôt> --spec <spec> --base <base>` est lancé
- **Alors**
  - le code de sortie est 0 et la sortie contient `IDENTICAL`
  - le diagramme réel contient l'héritage `<|--` et l'arête de champ `-->`
- **Frontière** : binaire `harness`

### DIA-004 — Mermaid hors sous-ensemble : erreur, jamais `IDENTICAL`
- **Étant donné** une spec dont un bloc Mermaid contient une ligne hors du sous-ensemble lu (ex. `A -.-> B`)
- **Quand** `harness diagram --spec` est lancé
- **Alors**
  - le code de sortie est 2
  - la sortie contient `ERROR` et cite la ligne refusée
- **Frontière** : binaire `harness`

### DIA-005 — Spec sans section `## Diagramme`
- **Étant donné** une spec sans section `## Diagramme`
- **Quand** `harness diagram --spec` est lancé
- **Alors** le code de sortie est 2 et la sortie nomme la section manquante
- **Frontière** : binaire `harness`

### DIA-006 — Périmètre : le reste du dépôt n'est pas un écart
- **Étant donné** un dépôt avec un package non nommé par la spec et non modifié depuis `--base`
- **Quand** `harness diagram --spec --base` est lancé
- **Alors** ce package n'apparaît dans aucune ligne d'écart
- **Frontière** : binaire `harness`

### DIA-007 — Le flux impose et consomme le diagramme
- **Étant donné** les fichiers `claude/CLAUDE.md` et `claude/skills/stacked-tdd-mr/SKILL.md` du dépôt
- **Quand** on les lit
- **Alors**
  - `claude/CLAUDE.md`, section Development, exige une section `## Diagramme` dans la spec d'un dépôt Go ou Python
  - l'étape End de `stacked-tdd-mr` lance `harness diagram --spec` sur le sommet du stack et verse sa sortie au rapport d'état et au brief de la revue finale
- **Frontière** : contenu des fichiers versionnés
