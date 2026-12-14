# Harnais de test déterministe — spec

Date : 2026-11-10. Périmètre : `~/.local/bin/harness gate` et ses tests, `~/.claude/skills/stacked-tdd-mr/` (compétence et gabarits), `~/.claude/agents/{acceptance-writer,mutant-writer,implementer}.md`, deux lignes de `~/.claude/skills/repo-tooling/`.

État des lieux et cas réels : `.superpowers/sdd/2026-11-10-elagage-tests/harnais/etat-des-lieux.md` et https://claude.ai/artifact/P1gsNTBiE2eStS5PyVo8TD.

## Objectif

Demande du 10/11 : « que ça génère les tests qui sont strictement nécessaires et qui protègent vraiment d'une régression. De cette manière, le code ne régresse pas entre deux fonctionnalités. »

Aujourd'hui, la porte prouve une seule chose : un test peut échouer. Tout le reste (ce test est-il utile, recopie-t-il la configuration, fait-il doublon) repose sur le jugement d'un agent ou d'un relecteur. La revue des `TESTS.md` a montré le résultat : sur 441 entrées jugées à retirer dans les huit inventaires `scope.psv` du chantier, 164 recopiaient la configuration, 100 faisaient doublon, 18 figeaient un détail, 4 ne pouvaient pas échouer.

**Déterministe** veut dire ici : un test n'entre dans `TESTS.md`, et n'y reste, que si la porte a exécuté trois preuves. Le verdict ne dépend plus de qui relit.

| Preuve | Question | Ce que la porte exécute | Refus |
|---|---|---|---|
| **Sensible** | Le test échoue-t-il quand le comportement promis casse ? | Un mutant du code de production par clause du « Alors » | `SURVIVED`, `MUTANT MISSING` |
| **Spécifique** | Le test laisse-t-il passer un changement légitime ? | Un changement neutre par critère : une modification du dépôt après laquelle le « Alors » reste vrai | `BRITTLE`, `NEUTRAL MISSING` |
| **Nécessaire** | Le test apporte-t-il quelque chose qu'un autre n'apporte pas ? | La table « quel mutant tue quels critères » | `REDUNDANT` |

Et une garantie dans le temps : ce qui a été prouvé ne s'affaiblit pas à la fonctionnalité suivante (test gardé inchangé, rejeu de mutants quand des tests sont remplacés).

Ce que les preuves n'attrapent pas : le test de l'outil (36 entrées) et le cas hypothétique (119). Ils restent des règles d'écriture du critère, lues par l'auteur de la spec et tranchées à la relecture de la spec par l'utilisateur.

## Décisions prises (10/11)

- H1 : les trois lots (textes, contrôles de la porte, preuve par mutants étendue).
- H2 : le contrôle « critère en toutes lettres » ne s'applique qu'au slug en cours d'écriture ; une tâche de réécriture des tests est prévue (voir « Réécriture »).
- H3 : la porte accepte un mutant dans `mise.toml` hors tâches de test.
- H4 : `~/.claude` reste hors git pour ce lot ; chaque fichier modifié garde une copie `.bak-2026-11-10` ; les tests de la porte (87 aujourd'hui) sont cités avant et après chaque changement.

## Conception

### 1. Les trois preuves, dans les deux modes

Les preuves s'appliquent aux tests d'un comportement déjà en place (`characterize`) **et** aux tests d'une fonctionnalité nouvelle (`green`). En mode nouveau, `red` reste : le test échoue avant le code. Après le commit `feat`, le mutant-writer écrit mutants et changements neutres sur ce commit, et `green` les exécute.

**Dossier de preuves** (hors dépôt, un par slug), option `--proofs DIR` (`--mutants DIR` reste accepté comme synonyme) :

- `<ID>.patch` : mutant de la clause 1 ; `<ID>.2.patch`, `<ID>.3.patch`… : clauses suivantes.
- `<ID>.neutral.patch` : changement neutre du critère.

**Clauses.** Le « Alors » d'un critère est une ligne (une clause) ou une ligne suivie d'une liste (une clause par élément). La porte compte les clauses dans l'entrée de `TESTS.md` et exige un mutant par clause.

**Changement neutre.** Une modification du code de production ou de la configuration après laquelle le « Alors » du critère est toujours vrai : autre valeur valide d'un réglage que le critère lit, élément ajouté à un ensemble qui a vocation à grandir (catalogue, liste d'environnements), ordre changé là où aucun ordre n'est promis, renommage d'un élément interne. Si aucune modification de ce genre n'existe parce que le « Alors » recopie une valeur, le critère est une recopie : le mutant-writer répond `NO-NEUTRAL <ID> : <raison>`, et l'orchestrateur tranche (critère retiré, ou réécrit, ou « ce détail est le contrat » consigné).

**Déroulé commun** (`characterize` sur le commit d'acceptation, `green` sur le commit `feat`) : base verte ; pour chaque critère du slug, chaque mutant est appliqué, la tâche lancée, l'arbre restauré ; puis chaque changement neutre de la même façon ; puis la table de redondance.

**Redondance.** Pendant les mutants, la porte note quels critères (du slug et des sections antérieures jugées par la même tâche) ont un test en échec. Un critère A dont tous les mutants font aussi échouer un test d'un même autre critère B est refusé : B le couvre déjà.

> Retiré le 13/11, voir `2026-11-13-filets-de-refactoring-design.md`.

**Code minimal (décision du 10/11, option 2).** Une quatrième preuve porte sur le code, pas sur le test : en `green --proofs`, après les preuves des tests, la porte prend chaque bloc de lignes ajouté par la tâche dans un fichier de production (différence entre le commit d'acceptation et le commit jugé, bloc par bloc), le retire seul, lance la tâche, puis restaure l'arbre. Un bloc dont le retrait ne fait échouer aucun test est refusé : `UNNEEDED <fichier>:<début>-<fin>`. Un bloc refusé à tort (commentaire, message d'erreur sans test) passe par `--unneeded-ok <fichier>:<début>-<fin>` après un `Ruling:`. Limite connue : la preuve ne voit que les blocs entiers. Elle se lance sur le commit d'après refactor.

**Exemption.** `green --proof-exempt` saute les preuves pour une tâche sans changement de comportement (`fix(ci)`, `docs`, `refactor` sous les tests existants) ; comme `--allow-compile-red`, il ne s'emploie qu'après un `Ruling:` consigné.

### 2. Mutant dans `mise.toml`

Un mutant qui touche `mise.toml` est accepté quand toutes ses modifications sont dans des tables `[tasks.…]` autres que la tâche jugée (`--task`), `check`, et toute tâche dont le nom commence par `test`. Le mutant-writer peut lire `mise.toml`.

### 3. Contrôles de forme

| Contrôle | Modes | Refus |
|---|---|---|
| Chaque entrée du slug jugé porte `Étant donné`, `Quand`, `Alors` | `red`, `green`, `characterize` | `INCOMPLETE <ID>: Étant donné/Quand/Alors manquant` |
| Un test dont l'ID existe avant et après, hors `--ac-changed`, est identique au caractère près, même dans un fichier autorisé par `--replaces` | `green`, `characterize` | `KEPT TEST MODIFIED <fichier> <ID>` |
| Rapport absent : le message nomme la tâche et le chemin attendu | les trois | `REPORT missing: <tâche> n'a pas écrit <chemin>` |
| La tâche de la ligne `Commande` du slug est lancée par un hook de commit ou un job CI du dépôt, directement ou par une tâche qui en dépend | `green`, `characterize` | `NOT WIRED <tâche>` |
| La spec passée à `--spec`, quand elle est dans le dépôt, est commitée sans modification en attente | `red`, `characterize` | `SPEC NOT COMMITTED` |

### 4. Rejeu : `harness gate replay`

`harness gate replay --repo R --base <sha> --head <sha> --proofs DIR --task t [--accept-lost <nom>]...` (une fois par perte acceptée)

Pour chaque mutant du dossier, la porte crée deux copies de travail temporaires (base et tête), applique le mutant de chaque côté, lance les tâches, puis retire les copies. Un mutant est tué d'un côté quand une tâche y sort en erreur.

- `KEPT <nom>` : tué des deux côtés. `NEVER <nom>` : vivant des deux côtés (information).
- `LOST <nom>` : tué sur la base, vivant en tête : la pile a perdu une protection. Échec, sauf `--accept-lost` après un `Ruling:`.

Obligatoire avant la revue finale de toute pile dont une tâche a utilisé `--replaces` ou `--ac-changed`. Les mutants du rejeu sont écrits sur la base par le mutant-writer, à partir du code de production seul (relations et logiques que les profils réels exercent).

### 5. Textes

**Règles génériques (demande du 10/11).** Une règle du harnais s'énonce sans nommer un outil de test, un dépôt ni un chart. Les cas réels servent à trouver la règle et restent cités comme exemples, jamais comme règle. Dans le tableau ci-dessous, les points propres à un outil (helm-unittest) sont donc à écrire sous leur forme générique, l'exemple en « Cas réel » ; une table « cas réel → règle générique » accompagne les textes à la relecture.

> Retiré le 13/11, voir `2026-11-13-filets-de-refactoring-design.md`.

**Rouge, vert, refactor (demande du 10/11).** Le déroulé d'une tâche gagne un troisième temps, comme en TDD : après la porte `green`, l'implementer réduit le code de la tâche à son strict minimum (ce qu'aucun test ne demande est retiré), sans toucher aux tests ; commit `refactor(<slug>)` ou réponse `NOTHING TO REDUCE` ; la porte `green` est rejouée sur ce commit avec le même commit d'acceptation. En mode nouveau, mutants et changements neutres s'écrivent sur le commit d'après refactor. Lignes concernées du tableau : `skills/stacked-tdd-mr/SKILL.md`, `agents/implementer.md`.

Aucun critère d'acceptation pour les textes : un test qui vérifierait qu'un fichier contient une phrase serait une recopie. Chaque règle importante est tenue par un contrôle de la porte ; le texte explique comment le passer. Relecture par l'utilisateur.

| Fichier | Changement |
|---|---|
| `templates/TESTS.md` | Entrée avec le critère en toutes lettres (Étant donné / Quand / Alors en sous-liste), plus de renvoi vers la spec |
| `templates/acceptance-criteria.md` | Forme du « Alors » à clauses ; grille unique : quatre raisons de garder (relation entre deux endroits du code, logique, contrat avec l'extérieur, incident réel), six raisons de refuser (teste l'outil, recopie la configuration, fige un détail, cas hypothétique, doublon, ne peut pas échouer), chacune avec la preuve qui la détecte ; règle du catalogue ; règle de plan : une tâche = un fichier de test, la tâche de test écrit un rapport et n'a aucun fichier intermédiaire partagé |
| `agents/acceptance-writer.md` | Critère recopié en toutes lettres dans `TESTS.md` ; un test par critère et par profil, pas davantage ; test de relation en helm-unittest (les deux côtés en littéral dans le même `it`) ; piège `not: true` + `any: true` ; rapport écrit dans le fichier donné par le brief |
| `agents/mutant-writer.md` | Un mutant par clause ; un changement neutre par critère ; constate par un rendu ou une exécution que la sortie change là où la clause le dit (mutant) ou que le « Alors » reste vrai (neutre) ; réponses `NO-MUTANT <ID> clause n`, `NO-NEUTRAL <ID>` ; peut lire `mise.toml` ; mode rejeu (mutants sur la base) |
| `agents/implementer.md` | Rapport écrit dans le fichier donné par le brief |
| `skills/stacked-tdd-mr/SKILL.md` | Mode nouveau : mutant-writer après l'implementer, `green --proofs` ; `characterize --proofs` ; `replay` avant la revue finale ; ordre des commits (`docs(spec)` → `chore(tooling)` → `test(<slug>): acceptance` → `feat` / `fix(ci)`) ; `HEAD` = commit d'acceptation pour `characterize` ; tâche de test branchée avant la première acceptation ; inventaire refait quand la base bouge ; un chiffre n'entre au journal qu'après lecture de la sortie ; procédure de réécriture |
| `skills/repo-tooling` | Gabarit de tâche de test : rapport JUnit, fichiers temporaires propres à la tâche ; `mise run check` rejoué trois fois après un commit d'outillage |

### 6. Réécriture des tests existants (H2)

Procédure ajoutée à la compétence, `Mode: rewrite` : pour un dépôt dont `TESTS.md` a des sections à l'ancien format, une pile dont chaque tâche reprend un fichier de test en `characterize --replaces <anciens slugs>`. Les entrées sont réécrites au nouveau format ; chaque test repasse les trois preuves ; un test qui en échoue une est retiré ou réécrit (`Criterion change:`) ; la pile se termine par `replay` base contre tête.

Cette spec livre la procédure. Son application dépôt par dépôt se planifie dans le chantier d'élagage : d'abord les dépôts qui restent (un dépôt de déploiement, deux dépôts de configuration), ensuite les dépôts déjà élagués (cinq charts, un autre dépôt de déploiement), qui n'ont passé que la preuve « sensible ».

### Contraintes

- Les 87 tests actuels de la porte restent verts à chaque étape ; chaque contrôle nouveau arrive avec ses tests dans `harness/acceptance/` (à l'origine `bin/tests/test_tdd_gate.py`, en pytest), écrits et vus rouges avant le code.
- Les sections de `TESTS.md` autres que le slug jugé ne sont soumises à aucun contrôle nouveau, sauf « test gardé inchangé » et la redondance, qui les lisent sans les juger.
- Coût accepté : une exécution de mutant-writer de plus par tâche en mode nouveau ; durée de la porte environ doublée (un lancement de tâche par mutant et par changement neutre).

### Non retenu, faute de cas réel

- Vérifier que le nom de test cité après `›` existe.
- Comparer le texte du critère entre `TESTS.md` et la spec.
- Détecter le test de l'outil en lançant les linters sous mutant.

## Critères d'acceptation

Frontière de tous les critères : la ligne de commande `harness local` sur un dépôt git jetable (sortie standard et code de sortie).

### LOC-001 — Un hôte déclaré en local donne son outil de forge
- **Étant donné** un dépôt git dont `origin` vaut `https://forge.exemple.test/groupe/depot.git`, et un dossier local (variable `CLAUDE_LOCAL_DIR`) dont le fichier `forges` contient la ligne `forge.exemple.test glab`
- **Quand** `harness local forge --repo <dépôt>` est lancé
- **Alors** la sortie est `glab` et le code de sortie est 0
- **Cas réel** : deux forges internes retirées de la version publique du skill le 11/11 (demande de l'utilisateur : le concret vit hors Git)

### LOC-002 — Sans fichier local, seuls les hôtes publics sont connus
- **Étant donné** un dossier local vide (variable `CLAUDE_LOCAL_DIR`)
- **Quand** `harness local forge --repo <dépôt>` est lancé
- **Alors**
  - pour un dépôt dont `origin` vaut `git@github.com:groupe/depot.git`, la sortie est `gh` et le code de sortie est 0
  - pour un dépôt dont `origin` vaut `https://gitlab.com/groupe/depot.git`, la sortie est `glab` et le code de sortie est 0
  - pour un dépôt dont `origin` vaut `https://forge.exemple.test/groupe/depot.git`, le code de sortie est 1 et la sortie contient `hôte forge.exemple.test inconnu`
- **Cas réel** : version publique du skill, `gitlab.com) forge=glab` et `github.com) forge=gh` ; arrêt « hôte inconnu » déjà prévu par le skill

### LOC-003 — Un cas réel local affine une règle sans être versionné
- **Étant donné** un dossier local (variable `CLAUDE_LOCAL_DIR`) dont le fichier `cas-reels.md` contient une ligne `| PRV-015 | dépôt interne, critère X-103 |`
- **Quand** `harness local cas-reels PRV-015` est lancé
- **Alors**
  - la sortie contient la ligne du fichier qui nomme `PRV-015`, et le code de sortie est 0
  - quand le fichier `cas-reels.md` n'existe pas, la sortie est vide et le code de sortie est 0
- **Cas réel** : les lignes « Cas réel » de la spec et de la table des règles, neutralisées avant publication le 11/11 ; les relecteurs doivent pouvoir retrouver l'exemple concret d'une règle
