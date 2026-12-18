# Mutation fluide

## Intention

Les tests de mutation sont utiles et coûteux (Arnaud, 2026-12-18). Le but est de payer ce coût une fois par correction, pas une passe `check` entière à chaque fois, et d'éviter qu'une machine chargée fasse échouer une mutation saine.

État au 2026-12-18 :

- La mutation ne porte déjà que sur le diff : `gremlins unleash … --diff "$CHECK_BASE"` (`claude/skills/repo-tooling/templates/go/mise-tasks/mutation/go:16`).
- Mesure du 2026-12-08 sur le harnais : 83 s pour la mutation du diff (`docs/superpowers/specs/2026-12-08-gremlins-080-design.md:61`). Sur iam-core, une passe de vérification entière dure 10 à 15 minutes (`docs/superpowers/specs/2026-12-08-preuve-de-check-design.md:5`).
- L'implementer lance `mise run <tâche>` jusqu'au vert, puis `harness check run` (`claude/agents/implementer.md:29`). Rien ne dit quoi relancer quand la passe échoue sur un mutant survivant : il relance la passe entière.
- `check` lance ses suites en série (`mise-tasks/check:184`), mais rien n'empêche deux agents de muter en même temps dans deux worktrees. Un mutant en dépassement de délai sur une ligne changée fait échouer la porte.

## Objectifs

- Après un mutant survivant, l'implementer ne relance que la tâche de mutation concernée ; la passe `check` entière tourne une fois, à la fin.
- Une seule mutation tourne à la fois sur une machine.

## Non-objectifs

- Accélérer gremlins lui-même (parallélisme interne, cache de résultats).
- Lever `--jobs 1` ou `--force` dans `check`.
- Retirer la mutation du poste pour la laisser à la seule CI (option M2, écartée par Arnaud).
- Verrouiller les autres suites (tests, conteneurs).

## Anti-objectifs

- Une preuve de `check` qui ne couvrirait plus la mutation : `harness check run` reste la preuve, inchangée.
- Un verrou qui survit à la mort du processus qui le tient.

## Approches

1. **Boucle courte et verrou** (choisie par Arnaud, option M1).
2. Mutation en CI seulement. Écartée : retour plus lent, piles empilées sur une base non prouvée.
3. Mesurer d'abord. Écartée comme préalable ; le relevé des durées se fait au passage.

Pour le verrou, deux voies :

1. `flock` dans chaque tâche. Écartée : l'outil n'est pas déclaré dans les dépôts et manque sur macOS.
2. **Une sous-commande du harnais** (retenue) : le harnais est déjà déclaré dans chaque dépôt outillé (ADR 0009, ADR 0012).

## Conception

- **Verrou.** `harness lock <nom> -- <commande> [arguments…]` prend un verrou exclusif de ce nom pour l'utilisateur de la machine, lance la commande, rend son code de sortie et libère le verrou. Si le verrou est tenu, la commande attend, et écrit une ligne sur la sortie d'erreur qui dit ce qu'elle attend. Le verrou est tenu par le noyau (verrou consultatif sur un fichier) : il tombe quand le processus meurt.
- **Tâches de mutation.** Les gabarits `mutation:go`, `mutation:py` et `mutation:helm`, ainsi que `mise-tasks/mutation/go` de ce dépôt, lancent l'outil de mutation sous `harness lock mutation --`. Le verdict (`harness gate mutation`) reste hors du verrou.
- **Boucle de l'implementer.** `claude/agents/implementer.md` et l'étape 4 de `claude/skills/stacked-tdd-mr/SKILL.md` disent : quand `harness check run` échoue sur un mutant, corriger puis relancer `CHECK_BASE=<branche N-1> mise run mutation:<langage>` jusqu'au vert, et seulement alors relancer `harness check run`, une fois. Ce sont des textes : ils n'ont pas de critère.
- **Attente et délai.** L'attente du verrou compte dans le délai de l'appel Bash de l'agent ; la consigne existante (commande passée en arrière-plan après 180 s, lecture du fichier de sortie) s'applique telle quelle.
- **Relevé.** La merge request cite les durées par suite de `harness check summary` avant et après, sur ce dépôt.

## Diagramme

```mermaid
flowchart TD
    main["harness/cmd/harness"]
    app["harness/internal/app"]
    domain["harness/internal/domain"]
    fsys["harness/internal/adapters/fsys"]
    main --> app
    main --> fsys
    app --> domain
```

```mermaid
classDiagram
    class Lock
    class Locker
    class Runner
    Lock --> Locker
    Lock --> Runner
```

### Laissé au constructeur

- Le dossier du fichier de verrou (dossier d'exécution de l'utilisateur, sinon dossier temporaire) et le paquet qui porte l'appel système.
- La forme exacte de la ligne d'attente.

## Critères d'acceptation

### MFL-001 — Deux commandes sous le même verrou ne se chevauchent pas
- **Étant donné** une première commande lancée par `harness lock essai -- <commande>` qui écrit son début, attend, puis écrit sa fin dans un fichier
- **Quand** une seconde commande est lancée sous `harness lock essai --` pendant que la première tourne
- **Alors**
  - le début de la seconde est écrit après la fin de la première
- **Frontière** : `harness lock`

### MFL-002 — Deux verrous de noms différents n'attendent pas l'un l'autre
- **Étant donné** une commande en cours sous `harness lock essai-a --`
- **Quand** une commande est lancée sous `harness lock essai-b --`
- **Alors**
  - la seconde commence avant la fin de la première
- **Frontière** : `harness lock`

### MFL-003 — Le code de sortie de la commande est rendu
- **Étant donné** une commande qui sort avec le code 3
- **Quand** elle est lancée sous `harness lock essai --`
- **Alors**
  - `harness lock` sort avec le code 3
- **Frontière** : `harness lock`

### MFL-004 — Le verrou tombe quand son détenteur est tué
- **Étant donné** une commande en cours sous `harness lock essai --`, dont le processus `harness` est tué par SIGKILL
- **Quand** une seconde commande est lancée sous `harness lock essai --`
- **Alors**
  - la seconde commande s'exécute et se termine
- **Frontière** : `harness lock`
- **Cas réel** : un agent silencieux est arrêté et relancé (`claude/skills/stacked-tdd-mr/SKILL.md`, étape 2, « seen twice »)

### MFL-005 — Les tâches de mutation des gabarits tournent sous le verrou
- **Étant donné** un dépôt construit depuis les gabarits, avec un diff qui touche un fichier de production, et le verrou `mutation` tenu par un autre processus
- **Quand** `mise run mutation:go` est lancé
- **Alors**
  - l'outil de mutation ne démarre pas tant que le verrou est tenu
  - il démarre une fois le verrou libéré, et la tâche rend son verdict
- **Frontière** : tâche mise `mutation:go` du gabarit
- **Profils** : gabarits Go, Python, Helm
