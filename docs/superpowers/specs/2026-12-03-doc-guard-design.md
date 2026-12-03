# Garde des specs et des plans au commit

## Intention

La règle « chaque spec a une section `Critères d'acceptation` ; chaque tâche de plan liste ses IDs de critères » (`claude/CLAUDE.md`, section Development ; `claude/skills/stacked-tdd-mr/templates/acceptance-criteria.md`) n'est aujourd'hui qu'une consigne. Rien ne refuse une spec sans critères, un critère sans `Frontière`, ni une tâche qui cite un ID inexistant : l'écart se découvre à l'exécution (acceptance-writer) ou jamais.

Constat sur ce dépôt le 2026-12-03 :

- `claude/docs/specs/2026-11-10-harnais-deterministe-design.md` : PRV-001 à PRV-017 sans ligne `Frontière`.
- Plans : la liste des critères d'une tâche s'écrit dans le titre (`### Task 1: refus REST (NMA-001, NMA-002, NMA-004)`, plan never-merge-api) ou sur une ligne `**Criteria:**` / `**Critères :**` (plans worktree-location, merge-stack-gitlab) ; une tâche sans comportement s'écrit `(sans critère)` (plan renovate-unblock, tâches 2 et 3).
- Un plan cite des critères d'une autre spec du même dossier : `**Critères :** FGL-010 (et FUS-001…009 restent verts)` (plan merge-stack-gitlab).
- Deux plans portent leur propre section `## Critères d'acceptation` (flux Debugging) : `2026-11-27-mutation-outillee.md`, `2026-12-02-harness-cleanup.md`.

## Objectifs

- Un hook PreToolUse refuse un `git commit` qui enregistre une spec ou un plan non conforme, dans tout dépôt, avec un message qui nomme le fichier, l'ID ou la tâche, et ce qui manque.
- Seuls les fichiers que le commit ajoute ou modifie sont jugés : les anciens fichiers non conformes ne bloquent rien tant qu'on ne les touche pas.

## Non-objectifs

- Juger le fond d'un critère (hypothétique, doublon, recopie de config) : reste à la revue.
- Les specs et plans hors de `docs/superpowers/specs/` et `docs/superpowers/plans/` (emplacements par défaut des skills) ; `claude/docs/specs/` de ce dépôt n'est lu que comme source d'IDs (voir Design).
- Mettre en conformité les anciens fichiers.
- Un hook prek ou un job CI (approche 2 écartée par l'utilisateur).

## Approches

1. **Retenue (choix de l'utilisateur)** : garde Claude Code au commit, dans le binaire `harness`, sur le modèle de `require-worktree`. Vaut pour tous les dépôts sans rien y installer.
2. Hook prek par dépôt : couvre aussi la CI et les commits humains, mais à poser dans chaque dépôt.
3. Commande lancée par `stacked-tdd-mr` : consigne seule, rien ne bloque.

## Design

Nouveau hook `harness hook doc-guard` (nom laissé au constructeur), branché dans `claude/settings.json` sur `Bash` comme `require-worktree`.

Fichiers jugés : ceux que le commit enregistrera, sous `docs/superpowers/specs/*.md` (spec) ou `docs/superpowers/plans/*.md` (plan), lus dans leur version à enregistrer (index).

**Spec** :
- a une section `## Critères d'acceptation` ou `## Acceptance criteria` ;
- elle contient au moins un critère `### <ID> — <titre>`, ID de forme `[A-Z]{2,5}-[0-9]{3}` ;
- chaque critère a les lignes `Étant donné`, `Quand`, `Alors`, `Frontière` (ou `Given`, `When`, `Then`, `Boundary`) ;
- aucun ID n'apparaît deux fois.

**Plan** :
- chaque `### Task <n>` cite au moins un ID dans son titre ou sur une ligne `**Critères :**` / `**Criteria:**` de la tâche, ou porte `sans critère` / `no criterion` à l'un de ces deux endroits ;
- chaque ID ainsi cité existe comme titre de critère dans : la section de critères du plan lui-même, la spec nommée par sa ligne `**Spec:**`, ou une autre spec du même dossier que celle-ci. Les IDs du texte libre (étapes, contraintes) ne sont pas lus.
- une section `## Critères d'acceptation` du plan suit les règles de spec.

## Décisions

- Pas d'ADR : un hook de plus dans le binaire existant, même architecture (ports git dans `harness/internal/adapters/git/`).

## Laissé au constructeur

- Le nom du hook, la façon de lister les fichiers du commit (index, `-a`, chemins explicites), le texte exact des messages, tant qu'ils nomment fichier et manque.

## Critères d'acceptation

### DOC-001 — Une spec sans critères bien formés est refusée au commit
- **Étant donné** un dépôt git où une spec `docs/superpowers/specs/x-design.md` est indexée
- **Quand** la commande Bash `git commit` est jugée et la spec, dans sa version indexée :
  - n'a pas de section `## Critères d'acceptation` ;
  - ou a un critère sans ligne `Frontière` ;
  - ou a deux critères de même ID
- **Alors**
  - la décision est un refus
  - le message nomme le fichier
  - le message nomme l'ID en cause et le manque (section absente, clause absente, ID en double)
- **Frontière** : `harness hook <garde>` alimenté en JSON
- Cas réel : PRV-001..017 sans `Frontière` (`claude/docs/specs/2026-11-10-harnais-deterministe-design.md`)

### DOC-002 — Une tâche de plan sans critère déclaré est refusée au commit
- **Étant donné** un plan indexé dont une `### Task` ne cite aucun ID ni `sans critère`, ni dans son titre ni sur une ligne `**Critères :**` / `**Criteria:**`
- **Quand** `git commit` est jugé
- **Alors**
  - la décision est un refus
  - le message nomme le plan et la tâche
- **Frontière** : `harness hook <garde>`
- Cas réel : plan writing-plans par défaut (`### Task N: [Component Name]`, sans IDs)

### DOC-003 — Un ID cité par un plan et défini nulle part est refusé
- **Étant donné** un plan indexé dont une tâche cite un ID absent du plan, de sa spec et des autres specs du dossier de sa spec
- **Quand** `git commit` est jugé
- **Alors**
  - la décision est un refus
  - le message nomme le plan, la tâche et l'ID
- **Frontière** : `harness hook <garde>`

### DOC-004 — Specs et plans conformes, ou non touchés, passent
- **Étant donné** un commit qui enregistre l'un de :
  - un plan dont les tâches citent leurs IDs dans le titre, sur une ligne `**Criteria:**` ou `**Critères :**`, ou portent `(sans critère)` ;
  - un plan qui cite un ID d'une autre spec du dossier de sa spec ;
  - un plan qui porte sa propre section de critères et cite ces IDs ;
  - aucun fichier sous `docs/superpowers/`, alors qu'une ancienne spec non conforme y existe
- **Quand** `git commit` est jugé
- **Alors**
  - aucune décision de refus n'est rendue
- **Frontière** : `harness hook <garde>`
- Cas réel : plans never-merge-api, worktree-location, renovate-unblock, merge-stack-gitlab (`FUS-001…009`), harness-cleanup (section propre)
