# Un critère peut être prévu avant d'être prouvé

## Intention

`harness criteria` exige que chaque critère défini dans une spec soit une entrée de `TESTS.md` prouvée par un fichier qui le cite (`harness/internal/domain/criteria/check.go:51-59` et `:77-79`). Une spec arrive pourtant avant ses tests, et une pile livre ses critères tâche après tâche. Constat du 2026-12-18 sur la merge request 228 (specs seules) : la CI échoue sur `CMP-005: not in TESTS.md`, et chaque merge request d'une pile de plusieurs tâches échouerait de même, sauf la dernière. Décision d'Arnaud (2026-12-18) : le registre reçoit un état « prévu ».

## Objectifs

- Une spec et son plan se committent avec une CI verte avant que leurs tests existent.
- Chaque merge request d'une pile est verte : les critères des tâches suivantes sont prévus, ceux de la tâche sont prouvés.
- Le contrôle reste déterministe : un critère prévu nomme un plan suivi par git, et ce plan nomme le critère.

## Non-objectifs

- Donner une échéance à un critère prévu.
- Changer la porte des tests (`harness gate tests`) : un commit qui déclare `Criteres: <ID>` exige toujours un test réussi.

## Anti-objectifs

- Qu'un critère reste « prévu » alors qu'une preuve est nommée : l'état prévu ne coexiste pas avec `Implemented by`.
- Qu'un critère soit prévu par un fichier qui n'est pas un plan, ou par un plan qui ne parle pas de lui.

## Approches

1. **Un état « prévu » dans le registre** (retenue par Arnaud) : `- Planned by:` au lieu de `- Implemented by:`.
2. Une merge request par spec, avec toutes ses tâches. Écartée : la règle « une merge request par fonctionnalité » saute.
3. Laisser rouges les merge requests sous le sommet. Écartée : « finie quand la CI est verte » ne vaut plus que pour la dernière.

## Conception

- **Entrée prévue.** Dans `TESTS.md`, une entrée peut porter `- Planned by:` suivi d'un ou plusieurs chemins entre backticks, depuis la racine. Une entrée prévue n'a pas besoin de `- Implemented by:`.
- **Règles ajoutées à `harness criteria`.**
  - Chaque chemin de `Planned by` est un fichier `.md` suivi par git dont un segment du chemin est `plans` ; sinon violation `<chemin>: not a tracked plan`.
  - Ce plan contient l'ID du critère ; sinon violation `<chemin>: does not name <ID>`.
  - Une entrée qui porte à la fois `Implemented by` et `Planned by` est une violation `both implemented and planned` : la livraison retire `Planned by`.
- **Sortie.** Quand le registre a des entrées prévues, `harness criteria` écrit une ligne `PLANNED <n>` avant sa dernière ligne ; le verdict et le code de sortie ne changent pas.
- **Textes.** L'en-tête de `TESTS.md`, le gabarit des critères (`claude/skills/stacked-tdd-mr/templates/acceptance-criteria.md`, ligne « Registre »), `claude/skills/stacked-tdd-mr/SKILL.md` et `claude/agents/acceptance-writer.md` disent : l'orchestrateur inscrit les critères d'une spec comme prévus dans le commit du plan ; l'acceptance-writer remplace `Planned by` par `Implemented by` dans son commit.
- ADR : aucun. La règle complète l'ADR 0014 sans la contredire (mon appel).

## Diagramme

```mermaid
flowchart LR
  cmd["harness/cmd/harness"]
  app["harness/internal/app/criteria"]
  domain["harness/internal/domain/criteria"]
  cmd --> app
  app --> domain
```

```mermaid
classDiagram
  class Registry
  class Entry
  class Violation
  Registry --> Entry
  Entry --> Violation
```

### Laissé au constructeur

- Le texte exact des violations au-delà des fragments cités.
- La façon dont le cas d'usage transmet au domaine les IDs que chaque plan nomme.

## Critères d'acceptation

### PLN-001 — Un critère prévu par un plan qui le nomme passe
- **Étant donné** un dépôt dont une spec définit `### ABC-001 — titre`, dont le plan suivi `docs/superpowers/plans/p.md` contient `ABC-001`, et dont `TESTS.md` porte l'entrée `ABC-001` avec `- Planned by: `docs/superpowers/plans/p.md`` et sans `Implemented by`
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - le code de sortie est 0
  - la sortie contient la ligne `PLANNED 1`
- **Frontière** : `harness criteria`

### PLN-002 — Un critère prévu par un fichier qui n'est pas un plan suivi échoue
- **Étant donné** le dépôt de PLN-001, où `Planned by` nomme `docs/notes.md` (suivi, hors d'un dossier `plans`) ou `docs/superpowers/plans/absent.md` (non suivi)
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - le code de sortie est 1
  - une ligne nomme `ABC-001` et le chemin fautif
- **Frontière** : `harness criteria`

### PLN-003 — Un plan qui ne nomme pas le critère ne le prévoit pas
- **Étant donné** le dépôt de PLN-001, où le plan ne contient pas `ABC-001`
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - le code de sortie est 1
  - une ligne nomme `ABC-001` et le plan
- **Frontière** : `harness criteria`

### PLN-004 — Un critère à la fois prouvé et prévu échoue
- **Étant donné** le dépôt de PLN-001, où l'entrée `ABC-001` porte aussi `- Implemented by:` vers un fichier suivi qui cite `[ABC-001]`
- **Quand** on lance `harness criteria --repo .`
- **Alors**
  - le code de sortie est 1
  - une ligne nomme `ABC-001`
- **Frontière** : `harness criteria`
