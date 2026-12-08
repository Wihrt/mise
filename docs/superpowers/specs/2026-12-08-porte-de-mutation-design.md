# Porte de mutation fiable

## Intention

Lot 2 du rapport « Harnais : leçons d'iam-core » (2026-12-08). La porte de mutation Go peut être verte sans avoir rien mesuré. Sur iam-core, le diff `feat/logs..feat/jetons` touche `internal/adapters/jwt/verifier.go`, `api/middlewares/authentication.go` et `config/auth.go`, soit une trentaine de lignes de conditions. gremlins n'a pourtant évalué aucun mutant : `Killed: 0, Lived: 0, Not covered: 0 … Skipped: 22992`. Le verdict `jq -e '.mutants_lived == 0 and .mutants_not_covered == 0'` a répondu `true`. Cas réel : le rapport `iam-core/.claude/worktrees/audit/.tdd/mutation-go.json` et le transcript du sous-agent `afb3b8302ea6453f4`, l. 258.

Deux autres défauts ont été vus sur le même dépôt :
- gremlins retrouve le paquet de test d'un fichier en comparant le nom de son dossier au nom du paquet Go. `internal/adapters/http` déclarait `package httpadapter`, donc gremlins testait la racine du module, qui n'a pas de tests. Les mutants passaient alors de LIVED à TIMED OUT selon l'état du cache (debug `a115c698862d5895e`, l. 134 ; corrigé dans iam-core par `c127058`).
- Le délai par défaut de gremlins était trop court pour les tests d'iam-core. Le commit `c127058` a ajouté `--timeout-coefficient 10` ; neon-drifters utilise 20 et 60.

## Objectifs

- La porte échoue quand un mutant situé sur une ligne Go changée n'a pas été évalué, en plus des cas actuels (survivant, non couvert). Elle nomme chaque ligne en cause.
- Le délai de gremlins se règle par une variable dans le modèle, avec une valeur par défaut.
- Un paquet Go dont le nom diffère de son dossier est refusé par le test d'architecture du modèle, avant que la mutation ne s'égare.

## Non-objectifs

- La mutation Python (pytest-gremlins) et Helm (helm-mutation-test) : leurs verdicts ne changent pas.
- Des seuils d'efficacité à la manière de neon-drifters : le contrat reste « zéro survivant, zéro non couvert ».
- Migrer les dépôts existants : chacun reprend le modèle à sa prochaine MR d'outillage.

## Anti-objectifs

- Un faux rouge sur un diff sans aucune ligne mutable : déclarations, struct, constantes, tests seuls.
- Un verdict qui dépend d'heuristiques sur le texte de sortie de gremlins : la porte lit le rapport JSON.

## Approches

1. Refuser quand aucun mutant n'est évalué alors que des fichiers Go non-test ont changé (jq). C'est simple, mais un diff sans ligne mutable donne un faux rouge.
2. Imposer des seuils d'efficacité (95 % / 85 %, comme neon-drifters). Même faux rouge, et le contrat de tous les dépôts change.
3. **`harness gate mutation` en Go, qui croise le rapport gremlins avec les lignes changées du diff** (choisie par Arnaud). Pas de faux rouge, la ligne fautive est nommée, et la décision est prise par du code testé, conformément à la règle « un script qui parse et décide passe en Go ».

## Conception

**`harness gate mutation --report <json> [--base <ref>] [--repo <dir>]`**, un deuxième mode de `harness gate`, à côté de `coverage`.
- Il lit le rapport gremlins : `files[].file_name` est relatif au module, et `mutations[]` porte `type`, `status`, `line` et `column`.
- Une ligne `LIVED <file>:<line> <type>` est écrite pour chaque mutant `LIVED`, et une ligne `NOT COVERED <file>:<line> <type>` pour chaque `NOT COVERED`.
- Avec `--base` : il lit les lignes ajoutées ou modifiées des fichiers `.go` non `_test.go` du diff, relatives au module (`git -C <repo> diff --relative -U0 --diff-filter=AMR <base> -- '*.go'`). Il écrit `SKIPPED ON CHANGED LINE <file>:<line> <type>` pour chaque mutant `SKIPPED` situé sur l'une de ces lignes.
- Sans `--base` (mode `MUTATION_FULL=1`), seuls `LIVED` et `NOT COVERED` comptent.
- Les compteurs de gremlins sont repris sur une ligne d'information : `MUTANTS killed=<n> lived=<n> not_covered=<n> timed_out=<n> not_viable=<n> skipped=<n>`.
- Dernière ligne : `PASS` (exit 0) ou `FAIL` (exit 1). `ERROR: <msg>` suivi de `FAIL` (exit 2) signale une erreur d'usage ou d'environnement : rapport illisible ou absent, base inconnue de git.
- Les mutants exclus par la configuration (`-E`) n'apparaissent pas dans le rapport : rien ne change pour eux.

**Modèle `repo-tooling/templates/go/mise-tasks/mutation/go`.**
- Le verdict `jq` est remplacé par `harness gate mutation --report .tdd/mutation-go.json`, avec `--base "$MUTATION_BASE"` hors du mode `MUTATION_FULL`.
- Les deux appels de gremlins reçoivent `--timeout-coefficient "${MUTATION_TIMEOUT_COEFFICIENT:-10}"`. La valeur 10 vient d'iam-core (`c127058`).
- Le modèle `templates/go/mise.toml` déclare `github:Wihrt/mise`, épinglé sur la release qui contient `gate mutation`, comme le fait déjà le modèle Helm.

**Tâche `mise-tasks/mutation/go` du dépôt du harnais.** Même verdict, avec le binaire construit depuis les sources (`.tdd/harness`, comme les autres tâches du dépôt).

**Test d'architecture du modèle (`hexagonal-go/templates/arch_test.go`).** Un nouveau test refuse tout paquet du module dont le nom diffère du nom de son dossier, sauf `main` et les paquets `_test` externes. Le refus nomme le dossier et le paquet. `hexagonal-go/SKILL.md` énonce la règle et sa raison (gremlins).

**Ordre de livraison.** La release est automatique quand `harness/**` change sur `main` (`.github/workflows/release.yml`, bump par cocogitto). Le modèle doit épingler une version publiée. La MR du modèle passe donc après celle de la porte et épingle la version que le bump de cocogitto donne au commit `feat` de la porte (patch ou minor selon `cog.toml`). Si cette version ne correspond pas à la release réellement publiée, la MR du modèle est corrigée avant le merge.

Pas d'ADR : un deuxième mode de `harness gate` suit le modèle de `gate coverage`, sans nouveau composant ni nouvelle dépendance.

### Laissé au constructeur

- Le découpage interne de `internal/app/gate` (un fichier `mutation.go` à côté de `coverage.go`) et du domaine (lecture du rapport, ensemble des lignes changées).
- La lecture du diff `-U0` : en-têtes `@@ -a,b +c,d @@`, avec `d` à 0 pour une pure suppression, qui n'ajoute aucune ligne.

## Critères d'acceptation

### PMU-001 — Un mutant ignoré sur une ligne changée fait échouer la porte
- **Étant donné** un module Go dont le diff contre `<base>` modifie la ligne 12 de `pkg/a.go`, et un rapport gremlins où le mutant `CONDITIONALS_NEGATION` de `pkg/a.go:12` a le statut `SKIPPED`, aucun mutant n'étant `LIVED` ni `NOT COVERED`
- **Quand** `harness gate mutation --report <rapport> --base <base> --repo <module>` est lancé
- **Alors**
  - la sortie contient `SKIPPED ON CHANGED LINE pkg/a.go:12`
  - la dernière ligne est `FAIL`
  - le code de sortie est 1
- **Frontière** : binaire `harness`
- **Cas réel** : `iam-core/.claude/worktrees/audit/.tdd/mutation-go.json` (0 tué, 22 992 ignorés, verdict `true`)

### PMU-002 — Un diff sans ligne mutable passe
- **Étant donné** un module Go dont le diff contre `<base>` modifie seulement des lignes sur lesquelles le rapport ne place aucun mutant, et un rapport dont tous les mutants sont `SKIPPED` sur d'autres lignes
- **Quand** la porte est lancée avec `--base <base>`
- **Alors**
  - la dernière ligne est `PASS`
  - le code de sortie est 0
- **Frontière** : binaire `harness`

### PMU-003 — Survivants et non couverts restent refusés et sont nommés
- **Étant donné** un rapport avec un mutant `LIVED` en `pkg/a.go:7` et un mutant `NOT COVERED` en `pkg/b.go:3`
- **Quand** la porte est lancée, avec ou sans `--base`
- **Alors**
  - la sortie contient `LIVED pkg/a.go:7`
  - la sortie contient `NOT COVERED pkg/b.go:3`
  - la dernière ligne est `FAIL`
  - le code de sortie est 1
- **Frontière** : binaire `harness`

### PMU-004 — Un rapport illisible est une erreur, pas un verdict
- **Étant donné** un chemin de rapport qui n'existe pas
- **Quand** la porte est lancée
- **Alors**
  - la sortie contient une ligne commençant par `ERROR:`
  - la dernière ligne est `FAIL`
  - le code de sortie est 2
- **Frontière** : binaire `harness`

### PMU-005 — Le modèle Go passe par la porte et règle le délai
- **Étant donné** le modèle `claude/skills/repo-tooling/templates/go/mise-tasks/mutation/go` copié dans un module Go dont le diff contre `MUTATION_BASE` modifie une ligne conditionnelle couverte par un test qui la tue
- **Quand** `mise run mutation:go` est lancé avec `MUTATION_BASE` et `MUTATION_TIMEOUT_COEFFICIENT=7`
- **Alors**
  - gremlins reçoit `--timeout-coefficient 7`
  - la tâche se termine par la sortie de `harness gate mutation`, dernière ligne `PASS`
- **Frontière** : tâche mise du modèle
- **Cas réel** : iam-core `c127058` (`--timeout-coefficient 10` ajouté à la main)

### PMU-006 — Le test d'architecture refuse un paquet nommé autrement que son dossier
- **Étant donné** le modèle `hexagonal-go/templates/arch_test.go` dans un module dont le dossier `internal/adapters/http` déclare `package httpadapter`
- **Quand** `go test` lance le test d'architecture
- **Alors**
  - le test échoue
  - le message nomme `internal/adapters/http` et `httpadapter`
- **Frontière** : test d'architecture du modèle (`go test`)
- **Cas réel** : iam-core, avant `c127058`
