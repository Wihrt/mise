# La preuve d'une merge request est jugée en CI, et elle dit ce qui a tourné

Date : 2026-12-14. Statut : proposé. ADR : `docs/adr/0014-la-preuve-d-une-merge-request-est-ce-que-la-ci-a-juge.md`. Plan : `docs/superpowers/plans/2026-12-14-preuve-jugee-en-ci.md`. Suite de `2026-12-08-preuve-de-check-design.md` et de `claude/docs/specs/2026-12-10-regles-hors-de-claude-design.md` (HOR, non implémentée à ce jour).

## Intention

Le harnais doit standardiser la sortie des merge requests et donner une preuve de qualité. La règle voulue (Arnaud, 2026-12-14) : les tests passent, et le harnais vérifie que les tests ont bien été lancés.

Aujourd'hui la première moitié tient, la seconde non. La CI joue `mise run check full` ; une suite qui échoue rend la merge request rouge. Mais `harness check summary` affiche le nombre de tests de chaque suite sans le juger : par conception il ne change jamais le statut de la passe (`mise-tasks/check`, fonction `summarize`). Une revue du 2026-12-14 n'a trouvé aucun contrôle qui fasse échouer :

- une suite qui joue zéro test ;
- une suite sans rapport de tests ;
- un test sauté ;
- un critère de la spec sans test ;
- un test d'acceptation modifié après son commit (`stacked-tdd-mr/SKILL.md:12` : « Nothing checks this order any more ») ;
- une règle affaiblie par la merge request qu'elle juge (suite retirée de `CHECK_TASKS`, exception ajoutée).

Cas réel : mise#211 (2026-12-14), cinq checks verts. Aucun fichier Go n'y change, donc `mutation:go` n'a rien jugé ; la merge request prouve « les tests passent », et rien ne dit lesquels ont tourné pour quels critères.

## Objectifs

- `check full` échoue quand une suite de tests n'a pas tourné, n'a écrit aucun rapport, ou n'a joué aucun test.
- `check full` échoue quand un test est sauté sans exception motivée dans le dépôt.
- `check full` échoue quand un critère livré par la merge request n'a aucun test réussi à son identifiant.
- `check full` échoue quand un fichier d'un commit d'acceptation est modifié par un commit suivant qui n'est pas un commit d'acceptation.
- `check full` liste ce que la merge request change à la règle qui la juge, sans refuser : c'est le relecteur qui tranche.
- Tout cela est écrit dans le résumé du job, à côté du tableau des suites.

## Non-objectifs

- Rejouer les tests d'acceptation sur le commit d'avant pour prouver qu'ils échouent sans le changement : lot suivant, voir « Hors périmètre ».
- Publier la preuve dans un commentaire de merge request, générer son corps, ou la faire relire par `harness merge-stack` : lot suivant.
- Changer les règles de la forge (checks requis).
- Remplacer la mutation ou la couverture : elles répondent à une autre question (les tests détectent-ils une régression).
- Durcir contre un contournement volontaire (réécriture de l'historique, faux rapport JUnit) : ce sont des gardes contre l'erreur et la facilité.

## Anti-objectifs

- Une porte qui refuse le commit de critère légitime : un changement de critère passe par un nouveau commit d'acceptation et doit rester possible.
- Une merge request rouge parce qu'elle modifie la CI ou `CHECK_TASKS` pour une bonne raison : ces changements sont montrés, pas refusés.
- Une passe `normal` locale ralentie : rien ici ne lance de test en plus.
- Un résumé qui décide : `check summary` reste sans effet sur le statut ; c'est une commande distincte qui juge.

## Ce qui est établi

- Les suites écrivent déjà leur JUnit dans `CHECK_REPORT_DIR`, sous le nom de leur tâche (`test-go.xml` pour `test:go`) ; `internal/domain/testreport` les lit et compte total, échecs et sautés (`testreport.go:66`).
- Le rapport de mise (`--report-file`) donne le statut de chaque tâche de la passe ; `internal/domain/checkreport` le lit.
- Les tests portent l'identifiant de leur critère dans leur nom : `TestSEP004_…` en Go (`harness/acceptance/lint_claude_test.go`), `SEP-001 …` et `[WTL-005] …` en bats (`.config/tests/dotfiles.bats`).
- Ce dépôt a un test sauté selon l'environnement : `t.Skip("mise is not on PATH")` (`harness/internal/adapters/mise/config_test.go:191`).

Relevés du 2026-12-14 (tâche 0 du plan) :

- **Tests sautés en CI : aucun.** Passe `tooling` verte sur `main` (`2a4f9bd`, run 49258071896), tableau du résumé dans le journal du job : `test:go` 2510 tests, `test:dotfiles` 15 tests, `test:hooks` 218 tests, aucun « skipped », aucune ligne `# skip` de bats. Le test sauté sans `mise` sur le `PATH` (`config_test.go:191`) ne l'est donc pas en CI. Ce dépôt ne demande aucune exception. L'artefact `check-report` lui-même n'a pas pu être lu depuis la session (hôte de stockage refusé par le réseau de la session) ; le journal du job porte les mêmes nombres.
- **Noms de tests par outil** (`claude/agents/acceptance-writer.md:79-86`, `:52`, `:62`) : l'identifiant vient en premier dans le nom du test, pour chaque outil du catalogue. Go `TestCALC003_…` ; pytest `test_CALC003_…` ou `test_CALC_003_…` ; helm-unittest `it: "[CALC-003] …"` ; Bruno `test("[<ID>] …")`, dont le JUnit reprend le titre (prouvé le 12/11, Bruno CLI 4.3.0) ; bats `SEP-001 …` ou `[WTL-005] …` ; un outil dont le rapport nomme autre chose passe par un test pytest `test_<ID>_…` qui l'enveloppe. La comparaison « lettres et chiffres seuls, sans la casse » retrouve l'identifiant dans toutes ces formes.

Non relevé : les noms que Playwright écrit dans son JUnit (`pytest-playwright` passe par pytest, donc par la forme pytest ; aucun exemple de rapport dans le dépôt), et le nombre de tests sautés dans les autres dépôts outillés, à lire au moment de leur migration.

## Approches

1. **Rendre `check summary` jugeant.** Le moins de code, mais il casse une règle posée (`2026-12-10-resume-de-check-design.md` : le résumé ne change jamais le statut) et mêle affichage et verdict.
2. **Une tâche de plus dans `CHECK_TASKS`.** Conforme à l'ADR 0010, mais une suite ne voit pas le rapport de la passe qui la contient : il n'existe qu'à la fin.
3. **Une commande `harness` appelée par la tâche `check` après les suites, dont le code de sortie compte** (retenue, choix de Claude à confirmer). `check` reste un script qui enchaîne ; le verdict est dans le binaire, testé. Coût : le gabarit de `check` change, donc un commit `chore(tooling)` par dépôt outillé.

## Conception

### La porte des tests

À la fin d'une passe `normal` ou `full`, après les suites et avant le résumé, `check` appelle `harness gate tests` avec le rapport de mise, le dossier des JUnit, le niveau et `CHECK_BASE`. Son code de sortie fait échouer une passe qui réussissait ; il ne rend jamais verte une passe rouge.

Une **suite de tests** est une tâche de `CHECK_TASKS` dont le nom commence par `test:` (choix de Claude : la convention de `repo-tooling` nomme déjà ainsi toutes les suites).

| Ligne | Quand | Niveau |
|---|---|---|
| `NOT RUN <tâche>` | une suite de tests de `CHECK_TASKS` n'a pas de statut réussi ou échoué dans le rapport | `full` |
| `NO REPORT <tâche>` | une suite de tests qui a tourné n'a écrit aucun JUnit à son nom | `normal`, `full` |
| `NO TESTS <tâche>` | son JUnit ne contient aucun test | `normal`, `full` |
| `SKIPPED <tâche> <test>` | un test sauté, sans exception | `full` |
| `NO TEST FOR <ID>` | un critère livré n'a aucun test réussi | `full` |
| `NO CRITERION` | la plage porte un commit `feat` et aucune ligne `Criteres:` | `full` |
| `ACCEPTANCE TOUCHED <fichier> <sha>` | voir plus bas | `normal`, `full` |

Dernière ligne `PASS` ou `FAIL`, codes 0, 1, et 2 pour une erreur d'usage, comme les autres portes.

`STALE EXCEPTION` n'est jugée qu'en `full` : en `normal`, une suite que le diff ne touche pas ne tourne pas, et son exception paraîtrait inutile.

Un code de sortie 1 ne suffit pas à dire que la porte a refusé : un `harness` cassé sort aussi en 1. Cas réel : en CI, la mutation rejoue les tests d'acceptation avec, sur le `PATH`, un shim mise de `harness` sans version, qui sort en 1 à tout appel (`No version is set for shim: harness`, run 49269776986 du 2026-12-14) ; la première version de la porte lisait ce 1 comme un refus et faisait échouer `check normal`. `check` demande donc d'abord à la commande si elle connaît la porte (`gate tests --help`, code 0), et ne lit son verdict qu'ensuite.

Quand la commande ne peut pas tourner (pas de `harness`, un `harness` qui ne connaît pas `gate tests`, ou un `harness` qui échoue à tout appel), `check full` échoue avec une ligne qui le dit ; `check normal` continue avec un avertissement sur stderr, comme pour le résumé (choix de Claude). Une preuve absente ne doit pas passer pour une preuve en CI ; en local, un `harness` en retard ne bloque pas le travail.

La plage lue est celle des commits atteignables depuis `HEAD` et pas depuis `CHECK_BASE`, sans les commits de fusion : en CI GitHub, `HEAD` est le commit de fusion de la merge request (`.github/workflows/ci.yml`), qui n'est pas jugé. Dans une pile, chaque merge request ne prouve que ses propres commits.

Les exceptions vont dans `stack.toml`, avec une raison obligatoire, comme les exceptions de l'audit :

```toml
[exceptions.tests]
"test:py test_import_ldap" = "demande un annuaire, absent de la CI"
"test:container" = "pas de démon Docker en CI ; joué au pre-push"
```

Ces deux lignes illustrent la forme ; aucune n'est à poser telle quelle. Le test sauté de ce dépôt (`config_test.go:191`) ne l'est que sans `mise` sur le `PATH`, donc pas en CI : il ne demande probablement aucune exception, le premier relevé le dira.

`<test>` est le nom du test tel que le JUnit le donne (`Name` de `testreport.Case`), comparé à l'identique, sans la classe ni le paquet. Deux tests de même nom dans une suite sont couverts par la même exception (choix de Claude : plus simple, et la raison écrite vaut pour les deux ou doit être précisée).

Une clé `<tâche> <test>` accepte un test sauté ; une clé `<tâche>` seule accepte `NOT RUN`, `NO REPORT` et `NO TESTS` pour cette suite. Une exception qui n'excuse plus rien est une ligne `STALE EXCEPTION` et fait échouer, comme pour la couverture.

### Les critères livrés

Le commit d'acceptation porte les critères qu'il livre, dans une ligne de fin de message :

```
test(preuve): acceptance

Criteres: PRF-001 PRF-002
```

La porte lit les commits de `CHECK_BASE..HEAD`. Pour chaque identifiant ainsi déclaré :

- `UNKNOWN CRITERION <ID>` s'il n'est le titre d'aucun `### <ID> — …` sous une section `## Critères d'acceptation` d'un fichier suivi par git ;
- `NO TEST FOR <ID>` si aucun test réussi de la passe ne porte l'identifiant dans son nom. La comparaison ignore la casse et tout ce qui n'est ni lettre ni chiffre : `PRF-001` est trouvé dans `TestPRF001_…`, `PRF-001 the gate…` et `[PRF-001] …`.

Pourquoi le commit et pas la spec : une spec couvre souvent une pile de merge requests, et chacune n'en livre qu'une partie. Pourquoi pas le corps de la merge request : la règle doit se juger sans la forge (ADR 0012). Le corps pourra être généré depuis ces mêmes lignes (lot suivant).

`acceptance-writer` écrit la ligne ; `stacked-tdd-mr` la demande à l'étape 3.

### Les tests d'acceptation ne sont pas retouchés

Pour chaque commit `test(<slug>): acceptance` de `CHECK_BASE..HEAD`, la porte prend les fichiers qu'il ajoute ou modifie, hors du registre `TESTS.md` (ADR 0014) : un changement de critère passe par un commit `docs(spec)` qui le tient aussi à jour. Si un commit suivant de la plage, qui n'est pas lui-même un commit d'acceptation, modifie ou supprime l'un d'eux : `ACCEPTANCE TOUCHED <fichier> <sha court>`, et la passe échoue.

Un changement de critère reste possible : c'est un nouveau commit d'acceptation (`stacked-tdd-mr`, étape 5), que la porte accepte.

### Ce que la merge request change à sa propre règle

`harness gate tests` imprime aussi, sans effet sur le verdict, une ligne `RULE CHANGED <quoi> <fichier>` pour chaque changement de `CHECK_BASE..HEAD` qui touche :

- la valeur de `CHECK_TASKS`, ou une ligne `#MISE sources=` d'un fichier de tâche ;
- `[exceptions]` de `stack.toml`, `COVERAGE.md`, ou les exclusions de mutation d'un fichier de tâche `mutation:*` ;
- `.pre-commit-config.yaml` ou un fichier de CI ;
- un fichier de test supprimé.

Sous GitHub Actions, ces lignes forment une section « La règle a changé » du résumé du job, écrite avant le tableau des suites. Elles ne refusent rien : un commit `chore(tooling)` les produit légitimement.

### Ce qui change dans ce dépôt

- `harness/` : la commande, son domaine, la lecture des lignes `Criteres:`. Les tests d'acceptation PRF vont dans `harness/acceptance`, qui lance déjà le binaire compilé sur des dépôts jetables ; le dépôt jetable reçoit ce binaire par `CHECK_HARNESS`.
- `mise-tasks/check` et `claude/skills/repo-tooling/templates/mise-tasks/check` : l'appel après le résumé.
- `claude/agents/acceptance-writer.md`, `claude/skills/stacked-tdd-mr/SKILL.md`, `claude/skills/repo-tooling/SKILL.md`, `README.md`.
- `stack.toml` : les exceptions que le premier relevé aura justifiées.
- Un ADR, dans la même merge request : la preuve d'une merge request est ce que la CI a jugé, et le commit d'acceptation déclare les critères livrés.

### Critères antérieurs que cette spec change

La spec du résumé (`claude/docs/specs/2026-12-10-resume-de-check-design.md`) promet qu'une passe garde son code de sortie sans `harness` (RES-007, RES-030 : `check full` avec un `CHECK_HARNESS` absent sort 0, `harness/acceptance/check_summary_test.go:777-780`). Avec la porte, ce n'est plus vrai en `full` : le résumé reste sans effet, mais la porte absente fait échouer. De même, des tests d'acceptation existants jouent `check full` sur des suites `test:*` qui n'écrivent aucun JUnit et attendent un succès.

Inventaire fait à la tâche 1 du plan (2026-12-14, `mise run test:go` et `mise run test:dotfiles` après le commit `13b5b0b`) ; arbitrage de l'orchestrateur pour chacun :

| Critère | Test | Ce qui change |
|---|---|---|
| NIV-003 | `check_levels_test.go:185` | montage seul : la passe reçoit un `harness` ; le critère (« `full` joue tout ») ne visait pas l'absence de `harness` |
| RES-028 | `check_summary_test.go:742` | sans fichier de rapport de mise, `full` échoue avec `no gate on the tests` ; `normal` garde son statut |
| RES-030 | `check_summary_test.go:766`, `:780` | un `harness` qui échoue ou absent fait échouer `full` ; le résumé coûte toujours une seule ligne |
| RNV-001 | `.config/tests/check-order.bats:36` | montage seul : la passe reçoit un `harness`, et ses suites `test:*` écrivent un JUnit |

RES-007 n'a pas changé : il joue une passe `normal`.

Ce sont des changements de critère, à traiter comme tels (`stacked-tdd-mr`, étape 5) : inventaire en tête de la première tâche du plan, nouveau commit d'acceptation pour chaque test concerné, bloc « Critères modifiés » de la merge request.

## Migration

1. Ce dépôt.
2. Les dépôts outillés : un commit `chore(tooling)` chacun, qui pose ensemble le nouveau `check` et la version de `harness` qui connaît la porte, pour que `check full` ne casse pas entre les deux. Une merge request ouverte avant la porte reçoit ses lignes `Criteres:` à son rebase : sans elles, `check full` échoue sur `NO CRITERION` (PRF-007).

## Risques

- **Une merge request sans ligne `Criteres:` ne prouve aucun critère.** C'est le cas voulu pour `chore`, `docs` et le correctif direct, mais un `feat` peut aussi l'oublier. Voir la question ouverte 1.
- **Tests sautés nombreux dans un dépôt existant.** Le premier relevé le dira ; au-delà d'une poignée, une option `--baseline` comme pour la couverture.
- **Identifiant de critère absent du nom des tests** pour un outil du catalogue (Bruno, helm-unittest). Le second relevé le dira ; l'outil concerné reçoit alors une règle de nommage dans `acceptance-writer`.
- **OpenTofu.** `test:tofu` écrit `.tdd/tofu.json`, pas un JUnit (`claude/agents/acceptance-writer.md`, formats par défaut) : dans un dépôt OpenTofu la porte dira `NO REPORT test:tofu`. À sa migration, ce dépôt pose l'exception de suite `"test:tofu"`, ou la porte apprend ce format ; à trancher sur le premier dépôt concerné.
- **Dépendance à HOR.** L'audit d'outillage ne tourne toujours que sous les hooks Claude : `CHECK_TASKS` peut perdre une suite sans que la CI le refuse. La section « La règle a changé » le montre ; le refus viendra de `lint:tooling` (HOR-008).

## Hors périmètre

Lots suivants, chacun avec sa spec :

- **Rouge d'abord.** La CI rejoue les tests d'acceptation de la merge request sur le commit d'avant le premier `feat` : ils doivent échouer. Preuve directe, valable pour tous les langages. Demande des essais : coût d'une passe en plus (10 à 15 minutes par `check` sur iam-core, `2026-12-08-preuve-de-check-design.md`), cas du test qui ne compile pas sans le code.
- **La merge request porte sa preuve.** Corps généré par le harnais depuis les lignes `Criteres:`, preuve publiée sur la merge request, relue par `harness merge-stack`.
- **HOR-001 à HOR-010**, déjà spécifiés.
- **rtk dans le socle** (décision d'Arnaud, 2026-12-14) : spec à part.

## Décisions

Les deux questions laissées ouvertes à la première écriture sont tranchées par les propositions de Claude, sur l'accord donné par Arnaud le 2026-12-14 ; à confirmer à la relecture de ce document.

1. Une plage qui porte un commit `feat` et aucune ligne `Criteres:` est refusée en `full` : `NO CRITERION`. Une plage sans `feat` (`fix`, `chore`, `docs`, `refactor`) n'est pas concernée, ce qui laisse passer le correctif direct et `chore(tooling)`.
2. Un test sauté est refusé dès `full`, sans période d'observation. Le relevé qui ouvre le plan dit combien il y en a ; les exceptions justifiées sont posées dans la même merge request que la porte.

## Diagramme

```mermaid
flowchart LR
  n1["cmd/harness"]
  n2["internal/app/gate"]
  n3["internal/domain/checkreport"]
  n4["internal/domain/testreport"]
  n5["internal/domain/evidence"]
  n6["internal/domain/tooling"]
  n1 --> n2
  n2 --> n3
  n2 --> n4
  n2 --> n5
  n2 --> n6
  n5 --> n4
```

### Laissé au constructeur

- Le nom de la commande et de ses options, tant que la frontière des critères tient.
- Le nom du paquet de domaine (`evidence` ci-dessus).
- La façon dont `check` passe le rapport de mise et le dossier des JUnit à la commande.
- La liste exacte des motifs de fichiers de test et de CI lus pour `RULE CHANGED`, à partir de ce que `stack.toml` et l'audit connaissent déjà.

## Critères d'acceptation

### PRF-001 — Une suite de tests qui ne joue aucun test fait échouer `check full`
- **Étant donné** un dépôt jetable construit depuis les gabarits, avec une suite `test:a` dans `CHECK_TASKS`
- **Quand** on lance `mise run check full`
- **Alors**
  - quand `test:a` réussit et écrit un JUnit d'au moins un test réussi, la passe réussit
  - quand `test:a` réussit et écrit un JUnit sans aucun test, la passe échoue et la sortie contient `NO TESTS test:a`
  - quand `test:a` réussit sans écrire de JUnit, la passe échoue et la sortie contient `NO REPORT test:a`
- **Frontière** : `mise run check` dans un dépôt git jetable construit depuis les gabarits

### PRF-002 — Un test sauté fait échouer `check full`, sauf exception motivée
- **Étant donné** le même dépôt, dont `test:a` écrit un JUnit avec un test réussi et un test sauté `T2`
- **Quand** on lance `mise run check full`
- **Alors**
  - la passe échoue et la sortie contient `SKIPPED test:a T2`
  - avec `"test:a T2" = "<raison>"` sous `[exceptions.tests]` de `stack.toml`, la passe réussit
  - avec cette exception et un JUnit où `T2` n'est plus sauté, la passe échoue et la sortie contient `STALE EXCEPTION`
- **Frontière** : `mise run check` dans un dépôt git jetable construit depuis les gabarits
- **Cas réel** : `harness/internal/adapters/mise/config_test.go:191`

### PRF-003 — Un critère livré sans test réussi fait échouer `check full`
- **Étant donné** le même dépôt, une spec suivie par git qui porte le critère `ABC-001`, et un commit `test(x): acceptance` dont le message finit par `Criteres: ABC-001`, le test déclaré étant en échec à ce commit
- **Quand** on lance `mise run check full`
- **Alors**
  - quand le JUnit de la passe porte un test réussi nommé `TestABC001_x`, la passe réussit
  - quand il porte un test réussi nommé `ABC-001 x`, la passe réussit
  - quand aucun test réussi ne porte l'identifiant, la passe échoue et la sortie contient `NO TEST FOR ABC-001`
  - quand le message déclare `ABC-999`, absent de toute spec, la passe échoue et la sortie contient `UNKNOWN CRITERION ABC-999`
- **Frontière** : `mise run check` dans un dépôt git jetable construit depuis les gabarits
- **Cas réel** : `harness/acceptance/lint_claude_test.go` (`TestSEP004_…`), `.config/tests/dotfiles.bats` (`SEP-001 …`)

### PRF-004 — Un test d'acceptation retouché par un commit de code fait échouer la passe
- **Étant donné** le même dépôt, un commit `test(x): acceptance` qui ajoute `a_test`, puis un commit `feat(x): y`
- **Quand** on lance `mise run check`
- **Alors**
  - quand le commit `feat` ne touche pas `a_test`, la passe réussit
  - quand le commit `feat` modifie `a_test`, la passe échoue et la sortie contient `ACCEPTANCE TOUCHED a_test`
  - quand c'est un second commit `test(x): acceptance` qui modifie `a_test`, la passe réussit
  - quand le commit d'acceptation modifie aussi `TESTS.md` et qu'un commit `docs(x): y` modifie ensuite `TESTS.md`, la passe réussit et la sortie ne contient pas `ACCEPTANCE TOUCHED TESTS.md`
- **Frontière** : `mise run check` dans un dépôt git jetable construit depuis les gabarits
- **Cas réel** : `claude/skills/stacked-tdd-mr/SKILL.md:12` ; pour `TESTS.md`, Wihrt/mise#210 (commits `5a74fd5` puis `49dc7d4`)

### PRF-005 — La passe montre ce que la merge request change à sa règle, sans refuser
- **Étant donné** le même dépôt, dont un commit de la plage retire une suite de `CHECK_TASKS` et ajoute une entrée sous `[exceptions]` de `stack.toml`
- **Quand** on lance `mise run check full`
- **Alors**
  - la sortie contient une ligne `RULE CHANGED` qui nomme `CHECK_TASKS`
  - la sortie contient une ligne `RULE CHANGED` qui nomme `stack.toml`
  - ces lignes seules ne font pas échouer la passe
  - avec `GITHUB_STEP_SUMMARY` défini, le fichier porte une section « La règle a changé » avec ces deux lignes
- **Frontière** : `mise run check` dans un dépôt git jetable construit depuis les gabarits

### PRF-006 — La porte ne rend jamais verte une passe rouge
- **Étant donné** le même dépôt, dont `test:a` échoue
- **Quand** on lance `mise run check full`
- **Alors**
  - la passe échoue
  - le résumé de la passe nomme `test:a` en échec
  - quand `test:a` réussit avec un JUnit d'un test réussi et que `CHECK_HARNESS` nomme une commande absente, `check full` et `check normal` échouent (à l'étape `harness criteria`, RES-030)
  - quand `CHECK_HARNESS` nomme une commande qui passe `criteria` et sort en code 1 à tout autre appel, `check normal` réussit et stderr contient `no gate on the tests`
  - dans ce même cas, `check full` échoue et stderr contient `no gate on the tests`
- **Frontière** : `mise run check` dans un dépôt git jetable construit depuis les gabarits
- **Cas réel** : shim mise de `harness` sans version en CI (run 49269776986, check `tooling` de Wihrt/mise#212)
- **Remplace** : la clause « `CHECK_HARNESS` absent, `full` sort 0 » de RES-007 et de RES-030

### PRF-007 — Une merge request de fonctionnalité sans critère déclaré fait échouer `check full`
- **Étant donné** le même dépôt et une spec suivie par git qui porte le critère `ABC-001`
- **Quand** on lance `mise run check full`
- **Alors**
  - quand la plage porte un commit `feat(x): y` et aucune ligne `Criteres:`, la passe échoue et la sortie contient `NO CRITERION`
  - quand la plage porte ce commit `feat` et un commit `test(x): acceptance` qui déclare `Criteres: ABC-001`, avec un test à cet identifiant en échec au commit d'acceptation et réussi en fin de plage, la passe réussit
  - quand la plage ne porte qu'un commit `fix(x): y`, la passe réussit
  - quand la plage ne porte qu'un commit `chore(tooling): y`, la passe réussit
- **Frontière** : `mise run check` dans un dépôt git jetable construit depuis les gabarits
- **Cas réel** : `claude/skills/stacked-tdd-mr/SKILL.md:49` (correctif direct, sans test d'acceptation)

### PRF-008 — Les lignes bloquantes de la porte sont écrites dans le résumé du job
- **Étant donné** le même dépôt, dont `test:a` écrit un JUnit d'un test sauté sans exception, et `GITHUB_STEP_SUMMARY` qui nomme un fichier
- **Quand** on lance `mise run check full`
- **Alors**
  - la passe échoue
  - le fichier du résumé contient une section `## La porte des tests`
  - cette section contient la ligne `SKIPPED` que la sortie de la passe imprime pour `test:a`
- **Frontière** : `mise run check` dans un dépôt git jetable construit depuis les gabarits
- **Cas réel** : objectif « Tout cela est écrit dans le résumé du job » de cette spec, que seules les lignes `RULE CHANGED` tenaient (revue finale de la pile, `harness/internal/app/gate/tests.go:173-183`)
