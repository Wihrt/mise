# gremlins 0.8.0 et prek 0.6.1 sans casse

## Intention

La MR Renovate #180 (« outillage ») monte notamment gremlins de 0.6.0 à 0.8.0 et prek de 0.5.12 à 0.6.1. Elle est rouge. Arnaud a choisi le 2026-12-08 de monter ces deux outils dans un lot du harnais, porte comprise (option 1), plutôt que de merger #180 telle quelle.

**gremlins 0.8.0.** Faits vérifiés dans le source v0.8.0 et par une exécution locale :
- les mutants passent par `go test -overlay` ;
- `--test-selection` ne lance que les tests qui exécutent la ligne mutée ;
- `--cross-package` lance aussi les tests des paquets qui importent le paquet muté ;
- un test qui ne démarre pas, ou qui est tué par un signal, donne le statut JSON `ERRORED` (`internal/mutator/mutator.go:66`), au lieu de `LIVED` ou `KILLED` ;
- un diff qui ne change que des `_test.go` sort avec le code 0.

Le gain visé est la durée de la mutation sur iam-core, et le fait qu'un mutant du domaine tué par les tests de l'application ne soit plus compté vivant.

Mais `harness gate mutation` ne connaît pas `ERRORED` (`harness/internal/domain/mutation/report.go:53-58`) : un mutant `ERRORED` sur une ligne changée passerait sans bruit. Les mutants `TIMED OUT` sur une ligne changée passent eux aussi aujourd'hui ; la revue finale du lot 2 l'a relevé.

**prek 0.6.1.** Dans le modèle monorepo, chaque service a une tâche `setup` qui lance `prek install`, et le `check` racine fait tourner les `check` des services en parallèle. Deux `prek install` simultanés dans le même dépôt font échouer le second, alors qu'en séquence rien n'échoue :

```
error: Failed to lock hook installation at `…/.git/prek-install.lock`
  caused by: File exists (os error 17)
```

C'est la cause prouvée du rouge de #180 (`TestMNR004_CheckedResultsSucceed`) : avec le seul modèle remis en 0.5.12, le test passe 3 fois sur 3. Reproduit à la main le 2026-12-08 avec deux sous-dossiers d'un même dépôt. Depuis un sous-dossier, prek 0.6.1 conseille d'ailleurs de lancer l'installation à la racine.

## Objectifs

- `harness gate mutation` refuse un mutant `ERRORED` ou `TIMED OUT` sur une ligne changée, ou n'importe où sans `--base`.
- La ligne `MUTANTS …` compte `errored=`.
- Les tâches `mutation:go` (modèle Go et harnais) n'utilisent jamais `--test-selection`. Elles n'ajoutent `--cross-package` qu'en exécution complète (`MUTATION_FULL=1`) : par tâche, la mutation reste au strict minimum, le code changé et ses propres tests, pour que le `check` d'une tâche tienne en 5 minutes environ (règle d'Arnaud, 2026-12-08).
- gremlins est épinglé en 0.8.0 et prek en 0.6.1 dans le dépôt et dans les modèles.
- En monorepo, seule la racine installe les hooks : les `setup` des services ne lancent plus `prek install`.
- `stacked-tdd-mr`, ligne 28 : « `mise run check` vert » devient « `harness check run` vert » (point laissé ouvert par le lot précédent).

## Non-objectifs

- Les autres montées de #180 (Python, mise-action, shfmt, typos, hooks Renovate) : elles restent à Renovate, qui rebasera #180.
- `--fail-on` de gremlins : la porte reste le seul juge, sur un rapport analysé.

## Anti-objectifs

- Une porte qui passe quand un mutant d'une ligne changée n'a pas été jugé (`ERRORED`, `TIMED OUT`).

## Approches

1. Merger #180 puis adapter : une fenêtre où `ERRORED` passe sans bruit.
2. **Monter dans un lot du harnais, porte comprise** (choisie).
3. Rester en 0.6.0 : pas de gain.

## Conception

- **Domaine `mutation`.**
  - `ParseReport` compte `ERRORED`.
  - Le verdict ajoute un constat `ERRORED <file>:<line> <type>` et un constat `TIMED OUT <file>:<line> <type>` :
    - sur les lignes changées avec `--base` ;
    - partout sans `--base`.
  - Ligne d'information : `MUTANTS killed=… lived=… not_covered=… timed_out=… errored=… not_viable=… skipped=…`.
- **Tâches `mutation:go`.**
  - L'appel complet (`MUTATION_FULL=1`) ajoute `--cross-package` ; l'appel sur diff ne l'ajoute pas.
  - Elles n'utilisent pas `--test-selection`. Mesure du 2026-12-08 sur le harnais (gremlins 0.8.0, même diff, rien en parallèle) : sans flag 83 s, `--cross-package` 92 s, `--test-selection` 365 s, dont 4 min 38 pour cartographier 572 tests, cache vide. Un diff de MR mute trop peu de code pour amortir cette carte, et aucun gain à chaud n'est mesuré.
  - `--timeout-coefficient` est inchangé.
- **Épinglages.** Le `github:go-gremlins/gremlins` du dépôt (`.config/mise.toml`) et du modèle Go passent en 0.8.0 ; le `prek` des modèles (`templates/mise.toml`, et celui que les services épinglent) passe en 0.6.1.
- **Monorepo.**
  - Le `setup` d'un service ne lance pas `prek install`.
  - Le `setup` racine lance `prek install` une fois, depuis la racine.
  - `monorepo.toml` et le `SKILL.md` de `repo-tooling` le disent.
- Pas d'ADR : ce sont des montées de version et un statut de plus dans une porte existante.

## Diagramme

```mermaid
flowchart LR
  n1["internal/app/gate"]
  n2["internal/domain/mutation"]
  n1 --> n2
```
```mermaid
classDiagram
  class n1["internal/domain/mutation.Mutant"]
  class n2["internal/domain/mutation.Report"]
  n2 --> n1
```

## Critères d'acceptation

### GRM-001 — Un mutant ERRORED sur une ligne changée fait échouer la porte
- **Étant donné**
  - un rapport gremlins avec un mutant `ERRORED` sur une ligne changée depuis la base
  - aucun mutant `LIVED` ni `NOT COVERED`
- **Quand** `harness gate mutation --report <rapport> --base <base>` est lancé
- **Alors**
  - la sortie contient `ERRORED <file>:<line> <type>`
  - la ligne `MUTANTS` contient `errored=1`
  - la dernière ligne est `FAIL`, code 1
- **Frontière** : binaire `harness`

### GRM-002 — Un mutant TIMED OUT sur une ligne changée fait échouer la porte
- **Étant donné** un rapport avec un mutant `TIMED OUT` sur une ligne changée, et aucun autre constat
- **Quand** `harness gate mutation --report <rapport> --base <base>` est lancé
- **Alors**
  - la sortie contient `TIMED OUT <file>:<line> <type>`
  - la dernière ligne est `FAIL`, code 1
- **Frontière** : binaire `harness`
- **Cas réel** : revue finale du lot 2 (2026-12-08), « Changed lines whose mutants all end TIMED OUT still pass »

### GRM-003 — Hors des lignes changées, ERRORED et TIMED OUT ne comptent qu'en exécution complète
- **Étant donné** un rapport avec un mutant `ERRORED` et un `TIMED OUT` sur des lignes non changées
- **Quand** la porte est lancée avec `--base`, puis sans `--base`
- **Alors**
  - avec `--base`, la dernière ligne est `PASS`
  - sans `--base`, la sortie contient `ERRORED` et `TIMED OUT`, et la dernière ligne est `FAIL`
- **Frontière** : binaire `harness`

### GRM-004 — Le modèle Go n'élargit les tests qu'en exécution complète
- **Étant donné** un module construit depuis le modèle Go, un `gremlins` espion qui note ses arguments, et une ligne Go changée depuis `MUTATION_BASE`
- **Quand** `mise run mutation:go` est lancé, puis `MUTATION_FULL=1 mise run mutation:go`
- **Alors**
  - au premier appel, les arguments de `gremlins unleash` ne contiennent ni `--cross-package` ni `--test-selection`
  - au second appel, ils contiennent `--cross-package` et pas `--test-selection`
  - la dernière ligne de chaque exécution est celle de la porte
- **Frontière** : tâche `mutation:go` du modèle

### GRM-005 — Un monorepo à deux services passe son check avec prek 0.6.1
- **Étant donné** un monorepo construit depuis les modèles (prek 0.6.1), avec deux services
- **Quand** `mise run check` est lancé à la racine
- **Alors**
  - il réussit
  - la sortie ne contient pas `prek-install.lock`
  - le hook `pre-commit` est installé : `git hook list pre-commit` le liste (git ≥ 2.54, où prek 0.6 déclare ses hooks dans la configuration git), sinon `.git/hooks/pre-commit` existe
- **Frontière** : tâche `check` racine du modèle monorepo
- **Cas réel** : MR #180, `TestMNR004_CheckedResultsSucceed` rouge sur `Failed to lock hook installation … File exists`

### GRM-006 — Le code « sans verdict » de gremlins laisse juger la porte
- **Étant donné** un module construit depuis le modèle Go et un `gremlins` qui écrit son rapport puis sort en code 19 (« sans verdict » de gremlins 0.8.0 : aucun mutant tué ni vivant, au moins un TIMED OUT, ERRORED ou NOT VIABLE)
- **Quand** `mise run mutation:go` est lancé sur diff (`MUTATION_BASE`)
- **Alors**
  - si le rapport ne contient sur les lignes changées que des mutants NOT VIABLE, la tâche réussit et sa dernière ligne est le PASS de la porte
  - si le rapport contient un mutant TIMED OUT sur une ligne changée, la tâche échoue et sa dernière ligne est le FAIL de la porte
  - un autre code de sortie non nul de gremlins fait toujours échouer la tâche
- **Frontière** : tâche `mutation:go` du modèle
- **Cas réel** : gremlins 0.8.0 `internal/report/report.go:308` ; une modification de `harness/internal/app/gate/mutation.go:20` (concaténation de chaînes, mutant NOT VIABLE seul) arrêtait la tâche avant la porte (revue finale du lot)
