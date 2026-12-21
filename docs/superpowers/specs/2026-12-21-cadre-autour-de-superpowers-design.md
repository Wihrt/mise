# Le harnais encadre superpowers, et la porte prouve le rouge

## Intention

Le harnais apporte ce que superpowers n'a pas : l'outillage qui cadre un dépôt (mise, prek, `stack.toml`) et les portes qui jugent une merge request. L'orchestration des agents, elle, double celle de superpowers : `stacked-tdd-mr` réécrit les étapes de `subagent-driven-development` (SDD) et maintient deux agents à lui. Décision d'Arnaud (2026-12-21) : garder le cadre, laisser superpowers exécuter, et ne compter comme garantie que ce qu'un outil vérifie.

Une seule garantie manque pour cela. Aujourd'hui, c'est l'agent `acceptance-writer` qui constate que son test échoue avant le code (`claude/agents/acceptance-writer.md:89`) ; la porte ne le vérifie pas. Cette spec fait porter cette preuve par la porte, puis retire ce qui n'a plus de raison d'être.

ADR : `docs/adr/0017-le-harnais-encadre-superpowers-et-la-porte-prouve-le-rouge.md`.

## Objectifs

- La porte des tests prouve qu'un test d'acceptation échouait au commit qui le pose.
- Un critère livré par une merge request est déclaré par un commit `test(<slug>): acceptance`.
- La preuve de check est protégée dans toute session, sans dépendre d'un fichier d'agent.
- `stacked-tdd-mr` tient en une page et ne cite aucune étape interne de SDD.
- Les agents `acceptance-writer` et `implementer` sont retirés.

## Non-objectifs

- Prouver qu'un test vérifie le bon « Alors ». Cela reste un jugement, comme aujourd'hui (ADR 0014).
- Changer le fix direct : une branche sans commit `feat` ne doit toujours ni critère ni test.
- Exiger une approbation humaine pour retirer un critère. `harness criteria` refuse déjà une entrée dont le fichier de preuve manque, et un critère de spec absent du registre (ADR 0014).
- Contrôler la version de superpowers installée. La skill réduite ne cite plus d'étape de SDD ; le contrôle actuel (`SKILL.md:9`) part avec elle (mon appel).
- Mesurer le coût en jetons par pile.

## Anti-objectifs

- Qu'une règle retirée d'un agent ne soit reprise par aucun outil et ne soit plus dite nulle part.
- Que la porte modifie l'arbre de travail ou laisse une copie derrière elle.
- Que cette pile dépende de la sandbox du shell de Claude (merge requests 236 à 245) : elle part de `main`, ne touche aucun de leurs fichiers, et la porte ne demande aucun accès hors du dépôt.

## Approches

1. Garder les trois rôles et faire refuser par un hook les lectures de l'implémentation. Écartée : la garantie reste liée à un découpage d'agents à maintenir au-dessus de SDD.
2. Un constructeur unique et un vérificateur par modèle, dont le verdict bloque. Écartée : une consigne à un modèle n'est pas une garantie.
3. **La porte prouve le rouge à partir de l'ordre des commits** (retenue par Arnaud). L'ordre « commit de test, puis commit de code » existe déjà, et la porte protège déjà les fichiers du commit de test (`ACCEPTANCE TOUCHED`). Il reste à rejouer les suites au commit de test.

## Conception

La livraison se fait en deux étapes. L'étape 2 attend le feu vert d'Arnaud après un plan réel exécuté avec SDD seul sous les portes de l'étape 1.

### Étape 1 : les portes

**Preuve du rouge (`harness gate tests`, niveau `full`, avec `--base`).**

- Pour chaque commit d'acceptation de `Base..HEAD` (`evidence.IsAcceptance`) qui déclare des critères (`Criteres:`), la porte sort ce commit dans une copie de travail temporaire, y lance les suites de test de `CHECK_TASKS` et lit leurs rapports JUnit.
- Un critère est rouge à ce commit quand aucun test réussi ne porte son identifiant, selon la règle de nom qui sert déjà à `NO TEST FOR` (`evidence.Normalize`). Une suite qui échoue sans écrire de rapport donne donc du rouge : c'est le cas d'un test Go qui appelle un symbole encore absent (`acceptance-writer.md:88`, « compile-red permitted »).
- Sortie : `RED <ID> <sha7>` (information), ou `NOT RED <ID> <sha7>` (bloquant).
- Caractérisation : un commit d'acceptation peut porter une ligne `Caracterisation: <ID> <ID>` pour des tests qui décrivent un comportement déjà en place (`acceptance-writer.md:79`). La ligne n'est acceptée que dans une plage `Base..HEAD` sans commit `feat` (décision d'Arnaud, 2026-12-21) : elle ne peut pas faire passer du code nouveau sans rouge. Ces critères ne sont alors pas jugés ; la porte écrit `CHARACTERIZATION <ID> <sha7>`, aussi dans le résumé du job, pour que l'exception se voie. Dans une plage qui contient un commit `feat`, la ligne est sans effet et la porte écrit `CHARACTERIZATION REFUSED <ID>` (bloquant).
- Un critère déclaré dans `Base..HEAD` par un commit qui n'est pas un commit d'acceptation, alors que la plage contient un commit `feat`, donne `NO ACCEPTANCE FOR <ID>` (bloquant).
- La copie temporaire vit sous `.tdd/` du dépôt (ignoré par git) et est retirée à la fin, que la porte passe ou non.
- Au niveau `normal`, rien n'est rejoué : la preuve d'une merge request est ce que la CI a jugé (ADR 0014).

**Garde de la preuve (`harness hook proof-guard`).** Le refus d'écrire `.tdd/check-proof.json` quitte `agent-guard` pour un hook à lui, inscrit dans `claude/settings.harness.json` sur `Edit|Write|NotebookEdit|Bash`. Il vaut pour la session principale et pour tout sous-agent. Le message de refus ne change pas.

### Étape 2 : les retraits

- **Agents.** `claude/agents/acceptance-writer.md` et `claude/agents/implementer.md` sont supprimés. Le hook `agent-guard` et son code partent avec eux (`harness/internal/app/agentguard.go`, son entrée dans `harness/cmd/harness/main.go`). Le critère CHK-006 est remplacé par PRG-001 (`Replaces:`).
- **Catalogue des frontières.** Le tableau et les règles d'assertion de `acceptance-writer.md` (lignes 27 à 74) deviennent la skill `claude/skills/acceptance-tests/SKILL.md`, sans changement de fond.
- **`stacked-tdd-mr`.** La skill dit seulement : exécuter le plan avec SDD ; par tâche, un commit `test(<slug>): acceptance` avec sa ligne `Criteres:` avant le commit `feat(<slug>)` ; suivre la skill `acceptance-tests` ; lancer `harness check run`, puis la porte de couverture quand le dépôt a une pile ; une merge request par tâche, empilée ; ne pas invoquer `finishing-a-development-branch` ; ne jamais fusionner. Les sections « Merging a stack », « Rebase and conflicts » et « Status report » restent. Le détail des sorties de couverture et de mutation sort du texte : les commandes le disent.
- **`claude/CLAUDE.md`.** Les lignes qui nomment `acceptance-writer` et le fix direct renvoient à la skill réduite. Les sous-agents restent à Sonnet au plus.
- **Gabarit des critères.** `templates/acceptance-criteria.md` renvoie à la skill `acceptance-tests` au lieu de `agents/acceptance-writer.md`.
- Le retrait des agents porte le critère RTA-001, et MUT-005 perd sa clause « `acceptance-writer.md` et `implementer.md` existent ». Les autres textes n'ont pas de critère ; `harness lint claude` continue de passer.

## Diagramme

```mermaid
flowchart LR
  cmd["harness/cmd/harness"]
  gate["harness/internal/app/gate"]
  app["harness/internal/app"]
  evidence["harness/internal/domain/evidence"]
  testreport["harness/internal/domain/testreport"]
  cmd --> gate
  cmd --> app
  gate --> evidence
  gate --> testreport
  evidence --> testreport
```

```mermaid
classDiagram
  class Commit
  class Finding
  class Set
  Commit --> Finding
  Set --> Finding
```

### Laissé au constructeur

- La façon de créer et de retirer la copie temporaire, et le port qui lance une suite dans un autre dossier.
- Le texte exact des lignes au-delà des fragments cités.
- L'ordre des tâches de l'étape 2, et le découpage de `stacked-tdd-mr`.

## Critères d'acceptation

### RGE-001 — Un test rouge au commit d'acceptation est prouvé
- **Étant donné** un dépôt dont une spec définit `ABC-001`, où un commit `test(x): acceptance` portant `Criteres: ABC-001` pose un test qui échoue à ce commit, et où un commit `feat(x)` le fait réussir
- **Quand** on lance `harness gate tests --level full --base <base>` après la passe
- **Alors**
  - le code de sortie est 0
  - la sortie contient `RED ABC-001` suivi des sept premiers caractères du commit d'acceptation
- **Frontière** : `harness gate tests`

### RGE-002 — Un test déjà vert au commit d'acceptation est refusé
- **Étant donné** le dépôt de RGE-001, où le test réussit déjà au commit d'acceptation
- **Quand** on lance `harness gate tests --level full --base <base>`
- **Alors**
  - le code de sortie est 1
  - la sortie contient `NOT RED ABC-001`
- **Frontière** : `harness gate tests`

### RGE-003 — Une caractérisation déclarée passe et se voit
- **Étant donné** un dépôt dont une spec définit `ABC-001`, où le seul commit de la plage est un `test(x): acceptance` portant `Criteres: ABC-001` et `Caracterisation: ABC-001`, avec un test qui réussit à ce commit
- **Quand** on lance `harness gate tests --level full --base <base>` avec `GITHUB_STEP_SUMMARY=<fichier>`
- **Alors**
  - le code de sortie est 0
  - la sortie contient `CHARACTERIZATION ABC-001`
  - le fichier de résumé contient `CHARACTERIZATION ABC-001`
- **Frontière** : `harness gate tests`

### RGE-004 — Un critère déclaré hors d'un commit d'acceptation est refusé
- **Étant donné** un dépôt dont une spec définit `ABC-001`, où le seul commit de la plage est un `feat(x)` portant `Criteres: ABC-001` avec un test réussi
- **Quand** on lance `harness gate tests --level full --base <base>`
- **Alors**
  - le code de sortie est 1
  - la sortie contient `NO ACCEPTANCE FOR ABC-001`
- **Frontière** : `harness gate tests`

### RGE-005 — Le niveau normal ne rejoue rien
- **Étant donné** le dépôt de RGE-002
- **Quand** on lance `harness gate tests --level normal --base <base>`
- **Alors** la sortie ne contient ni `RED` ni `NOT RED`
- **Frontière** : `harness gate tests`

### RGE-006 — Une suite qui échoue sans rapport au commit d'acceptation vaut rouge
- **Étant donné** le dépôt de RGE-001, où la suite sort en erreur au commit d'acceptation sans écrire de fichier JUnit
- **Quand** on lance `harness gate tests --level full --base <base>`
- **Alors**
  - le code de sortie est 0
  - la sortie contient `RED ABC-001`
- **Frontière** : `harness gate tests`
- Cas réel : `claude/agents/acceptance-writer.md:88` (« compile-red permitted »)

### RGE-007 — La porte ne laisse rien derrière elle
- **Étant donné** le dépôt de RGE-002, arbre propre
- **Quand** on lance `harness gate tests --level full --base <base>`
- **Alors**
  - `git status --short` est vide après la commande
  - `git worktree list` ne compte qu'une ligne après la commande
- **Frontière** : `harness gate tests`

### RGE-008 — Une caractérisation à côté d'une fonctionnalité est refusée
- **Étant donné** le dépôt de RGE-002 (plage avec un commit `feat(x)`), où le commit d'acceptation porte aussi `Caracterisation: ABC-001`
- **Quand** on lance `harness gate tests --level full --base <base>`
- **Alors**
  - le code de sortie est 1
  - la sortie contient `CHARACTERIZATION REFUSED ABC-001`
- **Frontière** : `harness gate tests`

### PRG-001 — La preuve de check ne s'écrit pas à la main
- **Étant donné** un appel `Write` vers `.tdd/check-proof.json`, ou un appel `Bash` dont la commande redirige vers ce fichier
- **Quand** on consulte `harness hook proof-guard`
- **Alors** l'appel est refusé, et le refus nomme `harness check run`
- **Frontière** : `harness hook proof-guard`
- **Remplace** : CHK-006

### PRG-002 — Les autres écritures passent
- **Étant donné** un appel `Write` vers `.tdd/junit.xml`
- **Quand** on consulte `harness hook proof-guard`
- **Alors** l'appel n'est pas refusé
- **Frontière** : `harness hook proof-guard`

### RTA-001 — Le harnais ne déploie plus d'agent d'exécution
- **Étant donné** la configuration `[dotfiles]` de la branche
- **Quand** `test:dotfiles` déploie le harnais dans un HOME jetable
- **Alors**
  - `~/.claude/agents/acceptance-writer.md` n'existe pas
  - `~/.claude/agents/implementer.md` n'existe pas
- **Frontière** : `mise dot apply`
