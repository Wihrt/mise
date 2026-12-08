# `merge-stack` ne ferme plus les MR du dessus et se relance sans fausse alerte

## Intention

Deux défauts constatés le 2026-12-08 sur `Wihrt/mise`, cause établie par `superpowers:systematic-debugging` (phases 1 à 3).

**B, la MR du dessus fermée.** `harness merge-stack 182` a fusionné #182 (`feat/mutation-gate` → `main`), puis son nettoyage a supprimé la branche distante `feat/mutation-gate`. GitHub a alors fermé #183, qui avait cette branche pour base (`gh pr view 183` : `CLOSED`, base `feat/mutation-gate`). Il a fallu rebaser la suite de la pile et rouvrir la MR (#186). Cause : `harness/internal/app/cleanup.go:168` appelle `DeleteRemote`, c'est-à-dire `git push origin --delete` (`adapters/git/workspace.go:94`), sans chercher les MR ouvertes basées sur la branche. Seule la suppression faite par GitHub lui-même retarget ces MR. Fusionner la pile en deux temps, nécessaire quand une MR épingle la release produite par une MR plus basse, déclenche ce défaut à chaque fois.

**A, la fausse alerte à la relance.** Lancé sur une pile déjà fusionnée (#177, #178), `harness merge-stack 178` écrit `NOT OPEN #178`, `OUTDATED #178…` puis `FAIL nothing merged`, alors que les deux MR sont fusionnées. Cause : `resolve` ne trouve que des MR ouvertes (`ByHead`, `adapters/github/forge.go:89-103`), puis `ready` refuse une MR fermée (`mergestack.go:165-200`). L'exécution précédente, qui avait fusionné, avait perdu sa sortie ; la relance a masqué le vrai résultat. La cause de cette double exécution n'est pas prouvée. La piste retenue est le délai de l'outil Bash, inférieur à l'attente des pipelines par `merge-stack` (jusqu'à 30 min, `cmd/harness/main.go:144-148`).

## Objectifs

- Avant de supprimer une branche distante fusionnée, le nettoyage retarget sur la branche par défaut chaque MR ouverte qui a cette branche pour base, puis il supprime la branche.
- Relancé sur une MR du haut déjà fusionnée, `merge-stack` le dit et sort avec le code 0, sans `NOT OPEN` ni `OUTDATED`.
- Les skills `forge-gh` et `forge-glab` demandent de lancer `merge-stack` en arrière-plan, avec la sortie dans un fichier.

## Non-objectifs

- Rejouer la preuve et le nettoyage d'une pile fusionnée par une exécution perdue.
- Fusionner les MR retargetées.

## Anti-objectifs

- Supprimer une branche distante quand le retarget d'une MR basée dessus échoue : la branche est gardée (`KEPT remote <branche>: …`).

## Approches

1. Garder la branche distante dès qu'une MR ouverte est basée dessus : sûr, mais la branche reste.
2. **Retarget puis supprimer** (choisie) : la MR du dessus survit et vise `main`, et le nettoyage reste complet. `Forge.Retarget` existe déjà.
3. Laisser GitHub supprimer la branche (« delete head branch ») : ne marche pas sur GitLab et dépend d'un réglage du dépôt.

## Conception

- `Forge` gagne `ByBase(branch) ([]domain.PullRequest, error)` : les MR ouvertes dont la base est `branch`. Elle est implémentée dans les adaptateurs GitHub (`gh pr list --base`) et GitLab (`glab mr list --target-branch`).
- Dans `cleanup.go`, avant `DeleteRemote(branch)` :
  1. lire `ByBase(branch)` ;
  2. pour chaque MR trouvée, appeler `Retarget(n, défaut)` et écrire `RETARGETED #n -> <défaut>` ;
  3. si un retarget échoue, écrire `KEPT remote <branche>: retarget #n failed: <err>` et ne pas supprimer la branche.
- Dans `mergestack.go`, `resolve` lit d'abord la MR du haut avec `Get`. Si elle est fusionnée, il écrit `ALREADY MERGED #n` puis `PASS nothing to merge`, code 0.
- `forge-gh/SKILL.md` et `forge-glab/SKILL.md` : `merge-stack` s'attend en arrière-plan (sortie redirigée vers un fichier, lue à la fin), parce que son attente des pipelines dépasse le délai de l'outil Bash.

Pas d'ADR : c'est une méthode de port et un comportement de nettoyage, sans nouveau composant.

## Diagramme

```mermaid
flowchart TD
    main["cmd/harness"]
    app["internal/app"]
    domain["internal/domain"]
    github["internal/adapters/github"]
    gitlab["internal/adapters/gitlab"]
    main --> app
    main --> github
    main --> gitlab
    app --> domain
    github --> domain
    gitlab --> domain
```

```mermaid
classDiagram
    class MergeStack
    class Forge
    class PullRequest
    MergeStack --> Forge
    Forge --> PullRequest
```

## Critères d'acceptation

### FSC-001 — Une MR ouverte basée sur une branche fusionnée n'est pas fermée
- **Étant donné**
  - une pile d'une MR #1 (`a` → branche par défaut) prête à fusionner
  - une MR ouverte #2 (`b` → `a`) hors de la pile
- **Quand** `harness merge-stack 1` est lancé
- **Alors**
  - #2 est retargetée sur la branche par défaut avant la suppression de la branche distante `a`
  - la sortie contient `RETARGETED #2 -> <branche par défaut>`
  - la branche distante `a` est supprimée
  - la dernière ligne est `PASS`
- **Frontière** : binaire `harness`, forge simulée
- **Cas réel** : #183 fermée par `merge-stack 182` le 2026-12-08

### FSC-002 — Un retarget qui échoue garde la branche
- **Étant donné** la même situation, mais le retarget de #2 refusé par la forge
- **Quand** `harness merge-stack 1` est lancé
- **Alors**
  - la branche distante `a` n'est pas supprimée
  - la sortie contient `KEPT remote a`
- **Frontière** : binaire `harness`, forge simulée

### FSC-003 — Une pile déjà fusionnée ne donne pas de fausse alerte
- **Étant donné** une MR du haut #2 déjà fusionnée
- **Quand** `harness merge-stack 2` est lancé
- **Alors**
  - la sortie contient `ALREADY MERGED #2`
  - elle ne contient ni `NOT OPEN` ni `OUTDATED`
  - la dernière ligne est `PASS nothing to merge`, code 0
- **Frontière** : binaire `harness`, forge simulée
- **Cas réel** : `merge-stack 178` du 2026-12-08, `FAIL nothing merged` sur une pile fusionnée
