# Registre des critères : chaque critère d'acceptation a sa preuve, vérifiée par le harnais

Date : 2026-12-11. Statut : proposé. ADR : `docs/adr/0014-testsmd-est-le-registre-des-criteres-et-le-check-le-verifie.md`, dans cette merge request. Prolonge l’ADR 0010 (la tâche `check` à trois niveaux) et l’ADR 0012 (les règles de livraison vivent dans le dépôt).

## Intention

Le harnais promet des preuves logicielles, mais la promesse « chaque critère d'acceptation a son test » repose aujourd'hui sur un modèle : `stacked-tdd-mr` demande à l'orchestrateur de s'en assurer, et rien ne le vérifie après coup. Un verdict de modèle n'est pas une preuve : il n'est pas déterministe (deux passes sur le même diff peuvent différer), il est rendu par le système qu'il contrôle, il ne laisse aucune trace en CI, et il disparaît dès qu'un autre agent, ou un humain, ouvre la merge request.

Comparer une liste d'identifiants à des fichiers est une décision mécanique. Elle passe donc dans le harnais, en Go, et la tâche `check` la joue : la règle devient vraie quel que soit l'auteur du changement.

Ce que le contrôle ne prouve pas, et ne prétend pas prouver : qu'un test vérifie *bien* son critère. Cela reste un jugement (la revue, l'écriture à l'aveugle par `acceptance-writer`, la mutation), présenté comme tel.

## Objectifs

- `TESTS.md`, à la racine d'un dépôt, est le registre des critères d'acceptation. Une spec ou un plan peut définir ou citer un critère ; il doit exister dans le registre.
- Chaque entrée du registre nomme les fichiers qui la prouvent, et chacun de ces fichiers cite son identifiant `[ID]` : le lien est vérifiable dans les deux sens, sans lire aucun langage de test.
- `harness criteria` rend ce verdict ; `mise run check` le joue à `normal` et à `full` dans chaque dépôt qui suit `repo-tooling`.
- Le dépôt `mise` lui-même suit la règle avant qu'elle soit imposée.

## Non-objectifs

- Juger qu'un test vérifie vraiment son critère.
- Vérifier l'ordre des commits (`test(<slug>): acceptance` avant `feat`).
- Résoudre le nom exact d'un test (titre Playwright, fonction Go, requête Bruno) : le fichier qui cite `[ID]` suffit.
- Migrer `neon-drifters` et `homelab` : chacun a sa merge request, après la publication de la version.
- Un hook prek au niveau `lite` (possible plus tard si le retour en fin de tâche s'avère trop tardif).

## Anti-objectifs

- Un fichier d'exceptions. Un critère sans test sort du registre ; il n'y reste pas excusé.
- Un contrôle opt-in par dépôt (une suite de `CHECK_TASKS` qu'on peut ne pas déclarer) : la règle retomberait sur la discipline.
- Un parseur par type de test.

## Faits établis

- La tâche `check` est un fichier du harnais, `claude/skills/repo-tooling/templates/mise-tasks/check`, copié tel quel dans chaque dépôt (`claude/skills/repo-tooling/SKILL.md:10`), identique à `mise-tasks/check` de ce dépôt (`cmp`). `normal()` (`mise-tasks/check:179`) joue prek puis les suites touchées ; `full()` (`:190`) joue `mise run lint` puis toutes les suites. Le binaire est `$harness` (`CHECK_HARNESS`, sinon `harness`), comme pour `harness check summary`.
- `harness diagram` lit déjà les fichiers changés depuis une base : port `Changes` (`harness/internal/app/diagram/diagram.go:16`), adapter `(*Repo).ChangedFiles` (`harness/internal/adapters/git/repo.go:106`, `git diff --name-only --relative base...HEAD`).
- Le gabarit des critères (`claude/skills/stacked-tdd-mr/templates/acceptance-criteria.md`) : sous `## Critères d'acceptation` (ou `## Acceptance criteria`), un critère est un titre `### <ID> — <titre>`. Pour un correctif sans spec, la section se place à la fin du plan (`claude/skills/stacked-tdd-mr/SKILL.md:47`).
- Les specs vivent à plusieurs endroits : `docs/superpowers/specs/` (neon-drifters, homelab, mise), `claude/docs/specs/` (mise).
- neon-drifters (mesure du 2026-12-11, script jetable) : `TESTS.md` a 271 entrées `**ID Titre**` et 272 lignes `Implemented by:` en texte libre ; 45 entrées sont citées `[ID]` par un test, 13 sans crochets, 213 par aucun ; 21 critères de specs manquent au registre (`CHK-*` ×14, `HLM-001…005`, `CIR-005`, `MIG-021`). mise : 27 specs ont des critères, pas de `TESTS.md`. homelab : 17 specs, pas de `TESTS.md`.

## Approches

1. **Étape imposée par la tâche `check`** (retenue). `normal()` et `full()` appellent `harness criteria` ; chaque dépôt qui reprend le gabarit l'a, sans configuration. Contrepartie voulue : un dépôt non migré ne peut plus reprendre le gabarit ni monter de version tant qu'il échoue.
2. Une suite `test:criteria` déclarée par dépôt dans `CHECK_TASKS`. Écartée : facultative, donc oubliable.
3. L'approche 1 plus un hook prek à `lite`. Reportée : plus de câblage pour un contrôle rapide de toute façon.

Pour le lien entre une entrée et son test, trois options ont été pesées : `[ID]` dans le test seul, la ligne `Implemented by:` seule (un parseur par type de test), ou les deux. Retenu : les deux, avec une ligne `Implemented by:` réduite à des chemins de fichiers, ce qui évite tout parseur.

Pour un critère sans test légitime, trois options : le retirer du registre (la trace reste dans `Replaces:` de son successeur et dans git), un statut « retiré » dans le registre, ou un fichier d'exceptions. Retenu : le retrait.

## Conception

### Le registre

```markdown
**AUTH-01 Register and log back in**
- Given a visitor on the home page
- When they register a local account, jack out and log in again
- Then they land on runner creation, under their username
- Implemented by: `tests/api/02-accounts/01-register.bru`, `tests/e2e/auth.spec.ts`
- Replaces: AUTH-00
```

- Une entrée commence par une ligne `**<ID> <titre>**` et s'étend jusqu'à l'entrée suivante ou au prochain titre Markdown. L'ID suit `[A-Z][A-Z0-9]*-[0-9]+[a-z]?`.
- `- Implemented by:` est suivie d'une liste de chemins entre backticks, séparés par des virgules, relatifs à la racine du dépôt. Elle est obligatoire et non vide.
- `- Replaces:` est facultative : des IDs séparés par des virgules.
- Le reste de l'entrée (Given/When/Then, prose) est libre et n'est pas lu.

### Les règles

1. **Tout critère défini existe au registre.** Chaque titre `### <ID> — …` sous une section de critères, dans un `.md` suivi sous un dossier `specs/` ou `plans/`, est une entrée de `TESTS.md` ou figure dans le `Replaces:` d'une entrée. Un critère peut donc être défini ou recopié dans une spec ou un plan ; il ne peut pas y vivre seul.
2. **Chaque entrée nomme sa preuve** : une ligne `Implemented by:` avec au moins un chemin.
3. **Chaque preuve nommée existe et cite l'entrée** : le fichier est suivi par git et contient la chaîne `[<ID>]`.
4. **Pas de citation orpheline** : chaque `[<ID>]` trouvé dans un fichier suivi hors Markdown, dont le préfixe (`ABC` dans `ABC-001`) est celui d'au moins une entrée du registre, est une entrée du registre. Un préfixe inconnu du registre n'est pas un critère (`[UTF-8]`, les identifiants de fixture des tests du harnais).
5. Un dépôt sans `TESTS.md` ni critère défini passe. Un dépôt qui définit des critères sans `TESTS.md` échoue (règle 1).
6. **Le registre est cohérent** : un ID n'y est défini qu'une fois ; un ID nommé dans `Replaces:` n'est pas aussi une entrée ; un chemin d'`Implemented by:` désigne un fichier (pas un dossier ni un motif).

Portée de la lecture : les définitions (règle 1) sont lues dans les `.md` suivis dont un segment du chemin est `specs` ou `plans` ; les gabarits et exemples des skills n'en font pas partie. Les fichiers suivis sont ceux de `git ls-files`, lus dans l'arbre de travail. Dans `TESTS.md`, ce qui est dans un bloc de code clôturé n'est pas lu.

### La commande

`harness criteria [--repo <dir>] [--base <rev>]`

- Sortie : une ligne par violation, `<fichier>:<ligne>: <ID>: <raison>`, puis `PASS` ou `FAIL`. Codes : 0 passe, 1 violations (tout défaut de contenu, y compris une incohérence du registre), 2 erreur d'exécution (pas un dépôt git, base inconnue, fichier illisible).
- Une violation porte l'emplacement où la corriger, et la liste des fichiers qu'elle met en jeu : la spec ou le plan qui définit le critère, `TESTS.md`, le fichier de preuve, le fichier qui cite.
- Sans `--base`, tout est rapporté. Avec `--base`, seules les violations dont au moins un fichier mis en jeu a changé depuis la base (`git diff --name-only base...HEAD`) sont rapportées ; l'ensemble lu reste le même. Un test qui perd son `[ID]` met en jeu le test et `TESTS.md` : il est rapporté.
- Couches, sur le modèle de `harness diagram` : le domaine (`internal/domain/criteria`) lit le registre et les définitions à partir de textes et rend les violations ; l'application (`internal/app/criteria`) liste les fichiers suivis, les lit et filtre par le diff à travers des ports ; les adapters existants (`git`, `fsys`) les implémentent.

### Le câblage dans `check`

- `normal()` appelle `$harness criteria --base "$CHECK_BASE"` après prek (donc après le retour anticipé « nothing changed »), avant les suites ; `full()` appelle `$harness criteria` après `mise run lint`. `lite()` ne l'appelle pas. `plan()` le mentionne.
- Un harnais trop ancien (sans `criteria`) fait échouer `check` : reprendre le gabarit oblige à monter le harnais.
- Le gabarit `repo-tooling` et `mise-tasks/check` restent identiques.
- `stacked-tdd-mr` (`SKILL.md:47` et le gabarit des critères) dit que le critère d'un correctif s'écrit dans le registre, et que le plan peut le reprendre ; les tests d'acceptation citent `[ID]` (consigne d'`acceptance-writer`).

### Le dépôt mise

Mesure du 2026-12-11 : 262 critères définis dans 32 specs et plans ; 11 cités `[ID]` hors Markdown, 86 dont l'ID apparaît sans crochets (en partie par coïncidence), 165 mentionnés nulle part. Chaque critère demande un jugement : trouver le test qui le prouve et le citer, ou le retirer.

La pile, dans l'ordre :
1. Spec, ADR et diagramme.
2. `harness criteria`, non câblé.
3. Migration de mise, une merge request par lot de specs : `TESTS.md` (créé au premier lot), `[ID]` dans les tests, retraits. Chaque lot laisse `harness criteria --repo .` sans violation sur les specs qu'il a triées.
4. Le câblage dans `check` (gabarit et `mise-tasks/check`) et la mise à jour de `stacked-tdd-mr`, une fois `harness criteria --repo .` sans violation sur tout le dépôt.

La CI de mise utilise le harnais construit par `setup` (`CHECK_HARNESS`), donc la commande de la pile.

## Risques

- **Le gabarit est copié, pas synchronisé.** Un dépôt qui ne reprend pas le nouveau `check` n'a pas l'étape, même en montant le harnais. L'audit `harness local tooling` ne compare pas aujourd'hui le contenu de `check` au gabarit.
- **Faux positifs de la règle 4** : un `[XYZ-12]` dans un fichier de code qui n'est pas un critère. Les fichiers Markdown sont exclus ; le reste se corrige au cas par cas.
- **Coût de migration** de neon-drifters (226 entrées à citer, 272 lignes à reformater, 21 critères à trier) : une merge request mécanique, hors de cette pile.

## Décisions de l'orchestrateur

- Les champs du registre sont en anglais (`Implemented by:`, `Replaces:`), comme le `TESTS.md` existant ; `Remplace` reste le champ des specs, que la commande ne lit pas.
- La règle 1 lit les titres de critères, pas toute mention d'un ID dans la prose : une mention libre (`SHA-256`, `ADR-0009`) produirait des faux positifs.
- La règle 4 exclut les fichiers Markdown (specs, plans, docs citent des IDs sans être des preuves).
- Un critère abandonné sans successeur sort du registre et de la spec qui le définit.
- Relecture constructeur (2026-12-11) : les définitions ne sont lues que sous `specs/` et `plans/` ; la règle 4 ne vise que les préfixes connus du registre (ce qui épargne les fixtures des tests du harnais) ; tout défaut de contenu est une violation (1), seule une erreur d'exécution donne 2 ; une violation est rapportée avec `--base` dès qu'un des fichiers qu'elle met en jeu a changé ; `git ls-files` et l'arbre de travail ; un harnais sans `criteria` fait échouer `check`.

## Diagramme

```mermaid
flowchart LR
  cmd["cmd/harness"]
  app["internal/app/criteria"]
  domain["internal/domain/criteria"]
  git["internal/adapters/git"]
  fsys["internal/adapters/fsys"]
  cmd --> app
  cmd --> git
  cmd --> fsys
  app --> domain
```

```mermaid
classDiagram
  class Registry
  class Entry
  class Definition
  class Citation
  class Violation
  Registry --> Entry
  Entry --> Violation
  Definition --> Violation
  Citation --> Violation
```

## Critères d'acceptation

### CRT-001 — Un critère défini hors du registre fait échouer
- **Étant donné** un dépôt git jetable dont une spec `docs/superpowers/specs/x-design.md` définit `### ABC-001 — titre` sous `## Critères d'acceptation`, et un `TESTS.md` sans entrée `ABC-001`
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - le code de sortie est 1
  - une ligne nomme `ABC-001` et le fichier de la spec
- **Frontière** : `harness criteria` sur un dépôt git jetable
- **Profils** : critère défini dans une spec ; critère défini dans un plan (`docs/superpowers/plans/`) ; spec sous `claude/docs/specs/`

### CRT-002 — Un critère remplacé est accepté
- **Étant donné** le dépôt de CRT-001, où l'entrée `ABC-002` de `TESTS.md` porte `- Replaces: ABC-001` et est prouvée
- **Quand** on lance `harness criteria --repo .`
- **Alors** le code de sortie est 0
- **Frontière** : `harness criteria` sur un dépôt git jetable

### CRT-003 — Une entrée sans preuve nommée fait échouer
- **Étant donné** un `TESTS.md` dont l'entrée `ABC-001` n'a pas de ligne `Implemented by:`, ou une ligne vide
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - le code de sortie est 1
  - une ligne nomme `ABC-001` et `TESTS.md` avec le numéro de ligne de l'entrée
- **Frontière** : `harness criteria` sur un dépôt git jetable
- **Profils** : ligne absente ; ligne sans chemin

### CRT-004 — Une preuve nommée doit exister et citer l'entrée
- **Étant donné** l'entrée `ABC-001` avec `- Implemented by: \`tests/a_test.go\``
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - si `tests/a_test.go` n'est pas suivi par git, le code de sortie est 1 et une ligne nomme le chemin
  - si `tests/a_test.go` est suivi sans contenir `[ABC-001]`, le code de sortie est 1 et une ligne nomme le chemin et `ABC-001`
  - si `tests/a_test.go` est suivi et contient `[ABC-001]`, le code de sortie est 0
- **Frontière** : `harness criteria` sur un dépôt git jetable

### CRT-005 — Une citation orpheline fait échouer
- **Étant donné** un `TESTS.md` dont une entrée prouvée est `ABC-001`, et un fichier suivi `tests/b.test.mjs` qui contient `[ABC-099]`, absent de `TESTS.md`
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - le code de sortie est 1, et une ligne nomme `tests/b.test.mjs` et `ABC-099`
  - la même chaîne dans un fichier `.md` suivi ne fait rien échouer
  - `[XYZ-001]` dans un fichier suivi, quand aucune entrée n'a le préfixe `XYZ`, ne fait rien échouer
- **Frontière** : `harness criteria` sur un dépôt git jetable

### CRT-006 — Un dépôt sans critère passe, un dépôt sans registre échoue
- **Étant donné** un dépôt git jetable
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - sans `TESTS.md` ni titre de critère, le code de sortie est 0
  - avec un titre de critère et sans `TESTS.md`, le code de sortie est 1
  - hors d'un dépôt git, le code de sortie est 2
- **Frontière** : `harness criteria` sur un dépôt git jetable

### CRT-009 — Le registre incohérent fait échouer
- **Étant donné** un `TESTS.md` par ailleurs conforme
- **Quand** on lance `harness criteria --repo .`
- **Alors** le code de sortie est 1 et une ligne nomme l'ID en cause, dans chacun des cas suivants :
  - `ABC-001` est défini deux fois
  - `ABC-001` est une entrée et figure dans le `Replaces:` d'une autre
  - `Implemented by:` nomme un dossier suivi
- **Frontière** : `harness criteria` sur un dépôt git jetable

### CRT-007 — `--base` ne rapporte que ce que le diff touche
- **Étant donné** un dépôt dont le commit de base contient déjà une violation dans un fichier A, puis un commit qui en ajoute une dans un fichier B
- **Quand** on lance `harness criteria --repo . --base <base>`, puis `harness criteria --repo .`
- **Alors**
  - avec `--base`, la sortie nomme B et pas A
  - sans `--base`, la sortie nomme A et B
  - un commit qui retire `[ABC-001]` d'un fichier de preuve est rapporté avec `--base`, bien que `TESTS.md` n'ait pas changé
- **Frontière** : `harness criteria` sur un dépôt git jetable

### CRT-008 — `check` joue le contrôle à `normal` et à `full`, pas à `lite`
- **Étant donné** un dépôt jetable outillé avec le gabarit `mise-tasks/check`, des suites qui passent, et une citation orpheline commise
- **Quand** on lance `mise run check normal`, `mise run check full` et `mise run check lite`
- **Alors**
  - `normal` et `full` échouent et la sortie nomme l'ID orphelin
  - `lite` ne joue pas le contrôle
- **Frontière** : la tâche `check` du gabarit, avec le harnais construit
