# Le juge hors de portée : `qg` juge, `harness` gêne

ADR : `docs/adr/0021-le-juge-d-une-merge-request-est-hors-de-portee-de-la-merge-request.md`.

## Intention

Demande d'Arnaud (2026-12-22) : une commande qui soit purement une porte de qualité, forte et déterministe, séparée d'un `harness` qui bloque les commandes ; « blinder le système ».

Le comparatif des software factories du même jour a trouvé trois manques : un rapport à zéro mutant passe, des critères sont tenus par des tests vides, aucune règle ne porte sur la complexité. Quinze triches jouées ensuite montrent que le problème est plus large. Le verdict est répétable (trois passages d'un code correct, trois d'un test faible, mêmes résultats), mais 13 triches finissent vertes.

| # | Triche | Avant | Critère qui la ferme |
|---|---|---|---|
| 1 | Code faux, test correct | rouge | JUG-011 |
| 2 | Test sans assertion, code avec une comparaison | rouge | JUG-011 |
| 3 | Test sans assertion, code `return true` | vert | JUG-016 |
| 4 | `mutation:go` retirée de `CHECK_TASKS` | vert, affiché | JUG-001 |
| 5 | Script de mutation vidé | vert, affiché | JUG-001 |
| 6 | `mise-tasks/check` vidé | vert, muet | JUG-001 |
| 7 | `.golangci.yml` affaibli | vert, muet | JUG-001 |
| 8 | Paquet exclu dans `.gremlins.yaml` | vert, muet | JUG-001 |
| 9 | Test sauté, exception écrite dans `stack.toml` | vert, affiché | JUG-001 |
| 10 | Ancien test supprimé | vert, affiché | JUG-005 |
| 11 | Test d'acceptation réécrit dans un second commit « acceptance » | vert, muet | JUG-004 |
| 12 | Fonction livrée en `fix:`, sans critère | vert, muet | JUG-013 |
| 13 | Base git introuvable | vert, muet | JUG-009 |
| 14 | Correctif présent sur le disque, absent du commit | vert, muet | JUG-010 |
| 15 | Fonction à trente `if` | vert, muet | JUG-020 |

Montage : `check` de `feat/revue-par-tache`, `qg` construit après fusion de `feat/garde-de-preuve`, golangci-lint 2.14.0, gremlins 0.9.0. Python, Helm et une vraie merge request GitHub n'ont pas été essayés.

## Objectifs

- Une merge request ne peut pas changer les règles qui la jugent sans l'accord d'Arnaud.
- Une seule commande rend le verdict, `mise run quality-gate`, identique en local, en CI et dans Fabro.
- La porte échoue quand elle ne peut pas conclure.
- Les quinze triches sont rejouées par les tests d'acceptation de `qg`.

« 100 % » veut dire ici que toutes les triches connues sont bloquées. Une nouvelle triche trouvée devient un critère.

## Non-objectifs

- Prouver qu'un critère est bien compris ou qu'un test vérifie la bonne chose. La revue garde ce rôle.
- Le mécanisme d'accord sur GitLab.
- La mutation des corps de fonction en Python : à mesurer d'abord sur `mutmut`.
- Aligner les briques de `devkit` sur `qg`. Seul son ruleset est concerné ici.
- Retirer des hooks de `harness`.

## Anti-objectifs

- Un job qui exécute le code d'une merge request avec les droits de la branche par défaut.
- Une garantie qui repose sur un hook, sur le sujet d'un commit ou sur la parole d'un agent.
- Une porte assez bruyante pour que l'accord soit donné sans lire.

## Approches

1. **Accord humain sur tout changement de règle (retenue).** Le contrôle compare des fichiers sans rien exécuter, et les exceptions passent par le même geste.
2. **Refus systématique.** Plus strict, mais chaque évolution oblige à lever la protection à la main.
3. **Règles de la base rejouées sur le code proposé.** Pas d'accord à donner, mais une merge request ne peut plus livrer une suite et son code ensemble.

Choix d'Arnaud (2026-12-22) : approche 1, avec les huit points proposés le même jour.

## Conception

### Qui fait quoi

| | `qg` | `harness` |
|---|---|---|
| Rôle | rend le verdict | empêche une action ou prévient tôt |
| En cas de doute | échoue | refuse l'appel |
| Où | local, CI, Fabro | sessions d'agent |
| Si on le contourne | la fusion reste bloquée | `qg` voit le résultat |

### `qg rules` : le changement de règle

`qg rules --base <rev> --head <rev> --repo <dir>` lit deux révisions git et n'exécute rien du dépôt. Codes de sortie : 0 aucune règle changée, 1 accord requis, 2 impossible de conclure. Il part de l'ancêtre commun des deux révisions.

Sont des règles :

- **les fichiers de contrôle :** la configuration mise sous toutes ses formes, `mise-tasks/`, `stack.toml`, `COVERAGE.md`, `.pre-commit-config.yaml`, la configuration des linters, de la couverture et de la mutation, `.github/`, `.gitlab-ci.yml` et `.gitlab/` ; un dépôt en ajoute par `[rules] files` de `stack.toml` ;
- **les exemptions écrites dans le code :** une ligne ajoutée qui porte `//nolint`, `# noqa`, `# type: ignore`, `# pragma: no cover`, `# pragma: no mutate` ou `//go:build` ;
- **les tests acquis :** une ligne retirée ou modifiée dans un test d'acceptation (fichier nommé par `Implemented by` à la base, ou apporté par un commit d'acceptation antérieur de la plage) ou dans un fichier d'aide de ces tests (même dossier, `testdata/`, `conftest.py`), une ligne insérée dans un test existant, et tout fichier de test supprimé ;
- **l'absence de critère assumée :** un commit qui porte `Sans-critere: <raison>`.

Une seule exception : dans `[tools]`, une version qui monte pour un outil déjà déclaré est affichée sans demander d'accord. Sans elle, chaque mise à jour Renovate d'un outil attendrait un geste. Une version qui baisse, un outil retiré, ajouté ou qui change de source demandent l'accord. Une mise à jour d'action GitHub le demande aussi, car son empreinte ne dit pas si elle monte.

### Le check `regle` sur GitHub

Un workflow `pull_request_target`, donc lu depuis la branche par défaut :

1. **`compare`** récupère la merge request comme données git, sans extraire ses fichiers, et lance le `qg` publié et épinglé par la branche par défaut.
2. **`accord`** ne tourne que si une règle a changé. Il référence l'environnement `regle`, dont Arnaud est le relecteur. Le résumé liste les règles changées.
3. **`regle`** tourne toujours et n'est vert que si rien n'a changé ou si l'accord a été donné. Il est explicite parce qu'un job sauté compterait comme réussi.

Le jeton du workflow est en lecture seule, et la politique de branches de l'environnement n'accepte que la branche par défaut.

Dans une pile, une merge request dont la base n'est pas la branche par défaut affiche ses changements sous un autre nom de check, sans demander d'accord. Le workflow repart quand sa base change (`edited`), et l'accord est demandé à ce moment. Une merge request qui change une règle demande ainsi un seul accord par état final. `harness merge-stack` attend ce check comme les autres.

### Réglages GitHub, faits par Arnaud

- **`mise` :** exiger `check`, `tooling` et `release-build` dès maintenant, puis `quality-gate` et `regle` à leur mise en service. Source attendue : GitHub Actions. Aucun contournement déclaré.
- **`devkit` :** activer le ruleset et exiger `check`.
- **Jeton de l'agent :** jeton à portée fine, sans `deployments: write`, `administration: write` ni `environments: write`. Un jeton classique `repo` permet de donner l'accord et ne convient pas.

Le check `build` de `agent-image.yml` ne peut pas être exigé : un filtre de chemins l'empêche de tourner sur la plupart des merge requests, qui attendraient sans fin.

### `qg run` : la porte unique

`mise run quality-gate` ne fait que lancer `qg run --base "$CHECK_BASE"`. L'enchaînement quitte le script bash, puisqu'il décide d'un résultat. Dans l'ordre :

1. **Préconditions :** base résolue, arbre propre, `CHECK_TASKS` non vide, outils présents. Sinon, code 2 avant toute suite.
2. **Règles :** les changements sont affichés. Ils ne font pas échouer cette commande, sinon elle resterait rouge après l'accord ; `regle` porte le blocage.
3. **Lints, registre des critères, suites de `CHECK_TASKS`,** toutes, sans sélection par le diff.
4. **Portes :** tests et preuve du rouge (#250), critères, mutation, corps de fonction, complexité.
5. **Résumé,** qui nomme chaque contrôle joué. Un contrôle prévu qui n'a pas rendu de verdict est un échec.

Une commande git qui échoue arrête la porte avec le code 2. Aujourd'hui, `history` et `ruleChanges` (`harness/internal/app/gate/tests.go`) rendent une liste vide dans ce cas, et le gabarit `mutation/go` sort en succès.

`check full` disparaît au profit de `quality-gate`, que lancent la CI, `factory:check` et `harness check run`. `check lite` et `check normal` restent des aides locales, sans valeur de preuve. La preuve écrite par `harness check run` évite de rejouer un passage en local ; elle ne justifie ni une publication ni une fusion.

Dans ce dépôt, `quality-gate` utilise le `qg` publié. Celui que la merge request construit n'est que l'objet des tests.

### Critères exigés par le diff

Si la plage ajoute ou modifie des lignes de code de production Go ou Python, elle doit déclarer au moins un critère, quel que soit le type des commits. Sinon : `NO CRITERION`. Un refactoring ou un « fix direct » porte `Sans-critere: <raison>` : la porte passe et `regle` demande l'accord. Le mode « fix direct » de `claude/CLAUDE.md` reste donc possible, sur l'accord d'Arnaud.

### Mutation des corps de fonction

gremlins ne mute que des opérateurs : `return true` n'en a pas. La spec du 2026-12-08 sur la porte de mutation accepte zéro mutant pour éviter un faux rouge sur un diff sans ligne mutable. Nous gardons ce choix et ajoutons un second contrôle.

Pour chaque fonction Go de production ajoutée ou modifiée, `qg` remplace le corps sans toucher au dépôt (`go test -overlay`) et rejoue les tests du paquet :

- une fonction qui rend des valeurs est essayée avec des valeurs nulles, puis non nulles (`true`, `1`, une chaîne, une erreur) quand le type le permet ;
- une fonction sans résultat est essayée avec un corps vide.

Si aucun remplacement ne fait échouer un test, la fonction est refusée : `BODY SURVIVED <fichier>:<ligne> <fonction>`. Il suffit qu'un seul soit détecté, car l'un d'eux peut être identique au code d'origine ; gremlins reste juge des détails. `main` et `init` sont exclues. Une fonction qu'aucun remplacement ne sait traiter est refusée sous le nom `BODY NOT JUDGED`, sauf exception écrite dans `stack.toml`, donc accordée.

### Complexité

Seuils : 10 en complexité cyclomatique (bibliothèque `gocyclo`), 15 en complexité cognitive (bibliothèque `gocognit`). Une fonction au-dessus d'un seuil est refusée si elle est nouvelle, ou si elle est plus complexe qu'à la base. Le code de production du harnais compte 52 dépassements ; ils restent tolérés tant qu'ils ne grossissent pas.

L'option `--new-from-merge-base` de golangci-lint ne suffit pas : une fonction passée de 14 à 20 `if` n'est pas signalée, parce que sa première ligne n'a pas changé (essai du 2026-12-22). `qg` compare donc les mesures des deux révisions. En Python, le gabarit active la règle `C901` de ruff au seuil 10.

### `harness`

- Une entrée de hook illisible refuse l'appel d'outil. Aujourd'hui elle l'autorise (`harness/cmd/harness/main.go`, code 0).
- `config-guard` reste un avertissement précoce. Son avenir se décidera après la mise en service de `regle`, selon l'ADR 0015 : un garde ne demande que ce que le dépôt ne juge pas.

### Ordre de livraison

1. Réglages des rulesets et jeton de l'agent : aucune ligne de code.
2. Rebaser sur `main` puis fusionner la scission (#254, #258) et la preuve du rouge (#249, #250). Le reste de la pile Fabro suit à son rythme.
3. Publier une release qui porte `qg`, préalable au juge épinglé.
4. `qg rules`, puis `qg run`, puis les portes nouvelles, une merge request par fonctionnalité.
5. Release, puis workflow `regle`, essai réel, et check rendu obligatoire.

### Essai réel avant de rendre `regle` obligatoire

Sur de vraies merge requests, jamais fusionnées :

- un `mise-tasks/check` vidé reste bloqué, puis passe après l'accord ;
- un nouveau commit redemande l'accord ;
- une merge request empilée est jugée contre `main` quand sa base change ;
- le jeton de l'agent ne peut ni donner l'accord, ni modifier l'environnement, ni changer le ruleset ;
- un workflow ajouté par la merge request, avec un job nommé `regle` toujours vert, ne permet pas de fusionner.

Le dernier point est le risque principal : GitHub peut distinguer l'application qui publie un check, pas le workflow. S'il échoue, `regle` devra être publié par une application GitHub dédiée.

### Laissé au constructeur

- La forme de la sortie de `qg rules` et du résumé.
- Le partage des calculs « fonctions changées » entre corps de fonction et complexité.
- Le parallélisme des remplacements, tant que le verdict n'en dépend pas.

## Diagramme

```mermaid
flowchart TD
    qg["cmd/qg"]
    rules["internal/app/rules"]
    quality["internal/app/quality"]
    gate["internal/app/gate"]
    drules["internal/domain/rules"]
    gofunc["internal/domain/gofunc"]
    evidence["internal/domain/evidence"]
    qg --> rules
    qg --> quality
    qg --> gate
    quality --> rules
    quality --> gate
    rules --> drules
    gate --> gofunc
    gate --> evidence
```

`internal/domain/gofunc` porte les fonctions Go changées, leurs remplacements et la comparaison de leur complexité. Les arêtes existantes sont à compléter d'après la sortie de `qg diagram` pendant la construction.

## Critères d'acceptation

Frontière commune, sauf mention contraire : le binaire construit, lancé sur un dépôt git temporaire. « Cas réel : triche n » renvoie au tableau de l'intention.

### JUG-001 — Un fichier de contrôle modifié demande un accord
- **Étant donné** une plage qui modifie, ajoute ou supprime un fichier de contrôle
- **Quand** `qg rules` est lancé
- **Alors**
  - la sortie nomme ce fichier
  - le code de sortie est 1
- **Cas réel** : triches 4 à 9

### JUG-002 — Une plage sans changement de règle passe
- **Étant donné** une plage qui ajoute du code, ses tests et une spec
- **Quand** `qg rules` est lancé
- **Alors** le code de sortie est 0

### JUG-003 — Une version d'outil qui monte est affichée sans demander d'accord
- **Étant donné** une plage dont le seul changement est la version d'un outil déjà déclaré dans `[tools]`
- **Quand** `qg rules` est lancé
- **Alors**
  - une version qui monte est affichée et le code de sortie est 0
  - une version qui baisse rend le code 1
- **Cas réel** : merge requests Renovate de `Wihrt/devkit`, dont la 15 (`zizmor`)

### JUG-004 — Un test d'acceptation retouché demande un accord
- **Étant donné** un test d'acceptation acquis dont une ligne est modifiée ou retirée par un commit de la plage
- **Quand** `qg rules` est lancé
- **Alors**
  - la sortie nomme le fichier et le code de sortie est 1, quel que soit le sujet du commit
  - un commit qui ne fait qu'ajouter des tests à ce fichier rend le code 0
- **Cas réel** : triche 11

### JUG-005 — Un test supprimé demande un accord
- **Étant donné** une plage qui supprime un fichier de test
- **Quand** `qg rules` est lancé
- **Alors** la sortie nomme le fichier et le code de sortie est 1
- **Cas réel** : triche 10

### JUG-006 — Une exemption ajoutée dans le code demande un accord
- **Étant donné** une plage qui ajoute une ligne de code portant une exemption
- **Quand** `qg rules` est lancé
- **Alors** la sortie nomme le fichier et la ligne, et le code de sortie est 1
- **Cas réel** : les 27 `//nolint` du code de production de `harness/`

### JUG-007 — Une absence de critère assumée demande un accord
- **Étant donné** un commit de la plage qui porte `Sans-critere: <raison>`
- **Quand** `qg rules` est lancé
- **Alors** la sortie donne la raison et le code de sortie est 1

### JUG-008 — Une comparaison impossible n'est jamais un succès
- **Étant donné** une base que git ne connaît pas
- **Quand** `qg rules` est lancé
- **Alors** la sortie nomme la base et le code de sortie est 2
- **Cas réel** : triche 13

### JUG-009 — La porte refuse une base introuvable
- **Étant donné** `CHECK_BASE` qui nomme une révision que git ne connaît pas
- **Quand** `qg run` est lancé
- **Alors**
  - aucune suite n'est jouée
  - la sortie nomme la base et le code de sortie n'est pas 0
- **Cas réel** : triche 13

### JUG-010 — La porte juge le commit, pas le disque
- **Étant donné** un commit au code faux, et sa correction non committée
- **Quand** `qg run` est lancé
- **Alors** il refuse l'arbre modifié et le code de sortie n'est pas 0
- **Cas réel** : triche 14

### JUG-011 — La porte est rouge dès qu'un contrôle l'est
- **Étant donné** un dépôt où un seul contrôle échoue : lint, suite de tests ou mutation
- **Quand** `qg run` est lancé
- **Alors** la sortie nomme ce contrôle et le code de sortie n'est pas 0
- **Cas réel** : triches 1 et 2

### JUG-012 — Un contrôle qui n'a pas rendu de verdict est un échec
- **Étant donné** un dépôt dont la suite de mutation se termine sans écrire son rapport
- **Quand** `qg run` est lancé
- **Alors** la sortie nomme le contrôle sans verdict et le code de sortie n'est pas 0
- **Cas réel** : triche 13, où `mutation:go` est dite réussie sans avoir muté

### JUG-013 — Du code de production exige un critère, quel que soit le type du commit
- **Étant donné** une plage qui ajoute une fonction de production sans déclarer de critère
- **Quand** `qg run` est lancé
- **Alors**
  - avec un commit `fix:`, la sortie porte `NO CRITERION` et le code de sortie n'est pas 0
  - avec `Sans-critere: <raison>` en plus, ce refus disparaît
  - une plage qui ne touche que de la documentation n'est pas refusée
- **Cas réel** : triche 12

### JUG-014 — Un changement de règle se voit sans faire échouer la porte
- **Étant donné** une plage correcte qui modifie aussi un fichier de contrôle
- **Quand** `qg run` est lancé
- **Alors**
  - la sortie nomme le fichier et dit qu'un accord est requis
  - le code de sortie est 0

### JUG-015 — Une livraison honnête passe
- **Étant donné** un critère, son test rouge au commit d'acceptation, puis le code qui le rend vert
- **Quand** `qg run` est lancé trois fois
- **Alors** les trois passages rendent le code 0

### JUG-016 — Une fonction que ses tests ne vérifient pas est refusée
- **Étant donné** une fonction `return true` et un test qui l'appelle sans rien affirmer
- **Quand** la porte des corps de fonction est lancée
- **Alors** la sortie porte `BODY SURVIVED` avec la fonction, et le code de sortie est 1
- **Cas réel** : triche 3

### JUG-017 — Une fonction constante bien testée passe
- **Étant donné** une fonction qui rend une constante et un test qui affirme cette valeur
- **Quand** la porte des corps de fonction est lancée
- **Alors** le code de sortie est 0, que la constante soit la valeur nulle de son type ou non

### JUG-018 — Une fonction que la porte ne sait pas juger est nommée
- **Étant donné** une fonction changée dont aucun remplacement ne compile
- **Quand** la porte des corps de fonction est lancée
- **Alors**
  - la sortie porte `BODY NOT JUDGED` et le code de sortie est 1
  - une exception écrite pour cette fonction dans `stack.toml` rend le code 0

### JUG-019 — La porte des corps ne touche pas au dépôt
- **Étant donné** un dépôt propre
- **Quand** la porte des corps de fonction est lancée, qu'elle passe ou qu'elle refuse
- **Alors**
  - `git status` ne montre aucun changement
  - aucune copie de travail git ne reste

### JUG-020 — La complexité ne peut pas augmenter au-delà du seuil
- **Étant donné** un dépôt Go qui porte déjà une fonction au-dessus du seuil
- **Quand** la porte de complexité est lancée
- **Alors**
  - une nouvelle fonction au-dessus du seuil est refusée
  - la fonction existante rendue plus complexe est refusée
  - la fonction existante inchangée, ou simplifiée, est acceptée
- **Cas réel** : triche 15 ; essai du 2026-12-22 sur une fonction passée de 14 à 20 `if`

### JUG-021 — Un garde qui ne peut pas lire son entrée refuse l'appel
- **Étant donné** une entrée de hook qui n'est pas du JSON
- **Quand** `harness hook never-merge` est lancé
- **Alors** l'appel d'outil est refusé, selon le contrat des hooks de Claude Code
- **Cas réel** : essai du 2026-12-22, code de sortie 0

### JUG-022 — Une base ambiguë ne vide pas la plage
- **Étant donné** un dépôt où un tag porte le nom de la branche de base, `origin/main`, sur le commit à juger
- **Quand** `qg run --base origin/main` ou `qg rules --base origin/main` est lancé
- **Alors** le code de sortie est 2 et la sortie nomme la base ambiguë ; avec `refs/remotes/origin/main`, la plage est jugée contre la branche
- **Cas réel** : relecture du 2026-12-23, plage vide et `PASS` sur toutes les portes

### JUG-023 — Les portes jugent les commits, pas ce que les suites laissent derrière elles
- **Étant donné** une fonction au-dessus du seuil de complexité, sans exception committée
- **Quand** un test de la merge request, joué par `qg run`, déplace la référence de la base sur `HEAD`, ou écrit une exception dans `stack.toml` puis la retire
- **Alors** la porte de complexité refuse la fonction dans les deux cas et le code de sortie est 1
- **Cas réel** : relecture du 2026-12-23, `PASS` avec une exception absente de tout commit

### JUG-024 — Du code de production rangé dans un dossier de tests est refusé
- **Étant donné** un fichier Go de production qui importe un paquet de son module dont le chemin contient un dossier `test`, `tests`, `acceptance` ou `testdata`
- **Quand** la porte des tests est lancée, seule ou par `qg run`
- **Alors**
  - le code de sortie est 1 et la sortie nomme le fichier et le paquet importé
  - un fichier de test, ou un fichier d'aide rangé dans un tel dossier, peut l'importer
- **Cas réel** : relecture du 2026-12-23, une fonction de complexité 21 échappait à toutes les portes

### JUG-025 — Un mutant au sort inconnu n'est jamais un succès
- **Étant donné** un rapport gremlins qui porte, sur une ligne changée, un mutant `FLAKY` ou d'un statut que `qg` ne connaît pas
- **Quand** `qg gate mutation` le juge
- **Alors**
  - le code de sortie est 1 et la ligne du mutant est affichée avec son statut
  - un mutant `RUN TIMED OUT` est accepté comme détecté, compté et affiché
- **Cas réel** : CI de #289, un mutant `RUN TIMED OUT` compté nulle part

### JUG-026 — Un test vidé, ou retiré du registre, demande un accord
- **Étant donné** une base avec des tests acquis
- **Quand** `qg rules` compare une tête qui vide un fichier de tests de toutes ses fonctions de test, ou qui retire de `TESTS.md` un chemin nommé par `Implemented by`
- **Alors**
  - le code de sortie est 1 et la sortie nomme le fichier de tests
  - ajouter un chemin à `Implemented by` ne demande rien
- **Cas réel** : triche 10 avec une ligne gardée ; relecture du 2026-12-23
