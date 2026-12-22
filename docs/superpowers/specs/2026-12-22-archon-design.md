# Archon : la même factory que Fabro, livrée en pile de merge requests

## Intention

Demande d'Arnaud (2026-12-22) : porter la factory sur Archon, en merge requests empilées, pour choisir ensuite entre les deux moteurs. Le graphe Fabro (`2026-12-21-poc-fabro-design.md`) reste en place et ne change pas. Les deux workflows partagent les tâches `factory:*` et `qg` : ce qui juge est identique, seul le moteur diffère.

Ce que ce portage ajoute, et que la spec Fabro excluait : la livraison est une pile, une branche et une merge request par tâche du plan.

## Objectifs

- Un workflow Archon `factory` qui prend une spec approuvée et rend une pile de merge requests, sans fusionner.
- Les mêmes portes que le graphe Fabro, aux mêmes endroits, tenues par des commandes.
- Les gardes `harness hook` actifs pendant le run : les agents sont des Claude Code, dans un worktree que `require-worktree` accepte.
- Le routage rejoué en CI avec un faux Claude Code, sans modèle.

## Non-objectifs

- Choisir entre Fabro et Archon : la décision revient à Arnaud, un ADR la portera et retirera l'autre.
- Le déclenchement par une issue ou un webhook, GitLab compris, et l'exécution dans Kubernetes.
- Rebaser une pile après une correction sur une tâche du bas : `harness merge-stack` et l'humain s'en chargent.

## Anti-objectifs

- Un agent qui décide qu'une porte est passée.
- Un chemin qui publie sans check vert et sans approbation.
- Un nœud qui fusionne ou qui force un push.

## Conception

### Le graphe

Archon exécute un graphe sans cycle : les renvois de Fabro deviennent des groupes en boucle, dont chaque passage relit la réponse du passage précédent (`$LOOP_PREV`).

```
prepare    [cmd]    archon:prepare : spec, base et cible du run, setup, qg local tooling
plan       [boucle] agent de plan ↔ factory:criteria, puis question humaine ; refusé → nouveau passage avec le texte
tasks      [boucle] un passage = un essai sur une tâche
  acceptation (si la tâche commence, ou si l'humain y renvoie)
  implémentation ↔ archon:verify, 3 essais
  check vert → revue de tâche (autre modèle) → OK : tâche suivante ; KO : implémentation ; 3e KO : arbitrage
  rien de livré, ou check toujours rouge → arbitrage : acceptation, implémentation ou arrêt, avec un texte
delivery   [boucle] diagramme, revue finale, question humaine ; refusé → implémentation avec le texte
publish    [cmd]    factory:publish-stack
```

Différence voulue avec Fabro : un check qui reste rouge après trois essais pose la question à l'humain au lieu de faire échouer le run.

L'agent rappelé lit deux choses : la consigne (`factory:feedback`, inchangée) et la dernière sortie en échec d'une porte, rangée par `archon:gate` dans le dossier git du worktree. Les revues sont déclarées `mutates_checkout: false` : le moteur compare l'arbre et HEAD avant et après, et fait échouer le run si la revue a écrit.

### Le worktree

`.archon/config.yaml` place les worktrees sous `.claude/worktrees/`, seul endroit où `require-worktree` accepte éditions et commits. Les worktrees d'un dépôt partagent sa configuration git : `archon:prepare` active `extensions.worktreeConfig` et range `factory.spec`, `factory.base` et `factory.target` par worktree, sans quoi deux runs simultanés s'écraseraient.

### La pile

`qg factory stack` découpe les commits du run : la tranche d'une tâche finit juste avant le premier commit d'acceptation de la tâche suivante, donc sur le commit que le check et la revue de cette tâche ont vu. La première tranche porte aussi le plan. Une correction demandée à la livraison s'ajoute à la dernière tranche. La branche d'une tâche est `factory/<spec>-<slug>` : git ne peut pas tenir à la fois `factory/<spec>`, que Fabro publie, et une branche en dessous.

`factory:publish-stack` pousse chaque tranche et ouvre sa merge request sur la branche du dessous, par `gh` ou `glab` selon l'URL d'origine. Relancée, elle n'ouvre rien deux fois.

### Les tests

Le vrai workflow tourne avec le vrai `archon`, les vraies tâches `archon:*` et `factory:*` et le vrai `qg`. Sont factices : Claude Code (`testdata/fake-claude/claude`, qui parle le protocole `stream-json`), la forge, et ce qui juge le contenu du dépôt d'essai (`setup`, `check`, `qg local tooling`, `qg criteria`, `qg diagram`).

## Diagramme

```mermaid
flowchart TD
    qg["cmd/qg"]
    factory["internal/app/factory"]
    plan["internal/app/plan"]
    dfactory["internal/domain/factory"]
    dplan["internal/domain/plan"]
    qg --> factory
    qg --> plan
    factory --> plan
    factory --> dfactory
    plan --> dplan
```

```mermaid
classDiagram
    class Commit["internal/domain/factory.Commit"]
    class Slice["internal/domain/factory.Slice"]
```

## Critères d'acceptation

### ARN-001 — Un workflow Archon invalide fait échouer le lint
- **Étant donné** un workflow dont un nœud dépend d'un nœud absent, ou porte une clé qu'Archon ignore (`depend_on`)
- **Quand** `mise run lint:archon` est lancé
- **Alors**
  - la commande échoue
  - la sortie nomme le workflow
- **Frontière** : tâche mise

### ARN-002 — La pile a une branche par tâche, sur celle du dessous
- **Étant donné** un run qui a livré deux tâches, la première en deux passages
- **Quand** `qg factory stack` est lancé
- **Alors**
  - il nomme une branche par tâche, dans l'ordre du plan
  - la première a pour base la branche cible du run, la seconde la branche de la première
  - chaque branche finit au dernier commit de sa tâche
- **Frontière** : binaire `qg`

### ARN-003 — Une tâche sans ses commits ne donne aucune pile
- **Étant donné** un plan de deux tâches dont la seconde n'est pas livrée
- **Quand** `qg factory stack` est lancé
- **Alors**
  - il sort en code 2 et nomme la tâche
  - il ne nomme aucune branche
- **Frontière** : binaire `qg`

### ARN-004 — La publication ouvre une merge request par tâche, chacune sur celle du dessous
- **Étant donné** un run de deux tâches et une origine GitHub, puis GitLab
- **Quand** `mise run factory:publish-stack` est lancé
- **Alors**
  - chaque branche est poussée au dernier commit de sa tâche
  - chaque branche a une merge request dont la base est la branche du dessous
- **Frontière** : tâche mise, forge factice

### ARN-005 — Publier deux fois n'ouvre rien de plus
- **Étant donné** une pile déjà publiée
- **Quand** `mise run factory:publish-stack` est relancé
- **Alors** la commande réussit sans nouvelle merge request
- **Frontière** : tâche mise, forge factice

### ARN-006 — Le plan devient une pile de merge requests, tests d'abord
- **Étant donné** un plan de deux tâches et des agents qui livrent juste
- **Quand** le workflow `factory` tourne, ses questions approuvées
- **Alors**
  - la branche de chaque tâche porte son commit d'acceptation avant sa livraison, et rien de l'autre tâche
  - la merge request de la seconde tâche a pour base la branche de la première
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-007 — Un check rouge renvoie à l'implémentation avec sa sortie
- **Étant donné** un agent d'implémentation qui livre faux, puis juste
- **Quand** le workflow `factory` tourne
- **Alors**
  - l'agent rappelé peut lire la sortie du check
  - la pile publiée porte le code juste
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-008 — Un check qui reste rouge pose la question, et arrêter ne publie rien
- **Étant donné** un agent d'implémentation qui livre toujours faux
- **Quand** l'humain répond « arrêter » à l'arbitrage
- **Alors**
  - le run est annulé sans qu'une revue ait eu lieu
  - rien n'est publié
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-009 — Un plan qui oublie un critère est renvoyé, et rien ne commence sans approbation
- **Étant donné** un premier plan qui oublie un critère, le suivant complet
- **Quand** personne ne répond à la question du plan
- **Alors**
  - l'agent de plan rappelé peut lire quel critère manque
  - aucune tâche n'est commencée et rien n'est publié
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-010 — Un plan refusé est repris avec le texte de l'humain
- **Étant donné** un refus du plan avec un texte
- **Quand** le run reprend
- **Alors** l'agent de plan rappelé lit ce texte par `factory:feedback`
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-011 — Un agent qui ne livre rien mène à l'arbitrage, et le texte de l'humain arrive à l'agent
- **Étant donné** un agent d'implémentation qui ne committe rien et dit pourquoi
- **Quand** l'humain renvoie à l'acceptation avec un texte
- **Alors**
  - la question portait le message de l'agent, sans que le check ait tourné
  - l'agent d'acceptation rappelé lit le texte, guillemets et `$` compris
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-012 — Une tâche refusée retourne à l'implémentation, le troisième refus pose la question
- **Étant donné** une revue de tâche qui refuse
- **Quand** le workflow `factory` tourne
- **Alors**
  - l'agent d'implémentation rappelé lit les écarts
  - au troisième refus, la question à l'humain porte les écarts
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-013 — Une revue qui écrit fait échouer le run
- **Étant donné** une revue de tâche qui modifie un fichier suivi
- **Quand** le workflow `factory` tourne
- **Alors** le run échoue et rien n'est publié
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-014 — Une livraison refusée est reprise puis redemandée
- **Étant donné** un refus de la livraison avec un texte
- **Quand** le run reprend
- **Alors**
  - l'agent d'implémentation lit le texte, et le check rejoue
  - la question est posée à nouveau, rien n'étant publié
- **Frontière** : `archon workflow run factory`, agents factices

### ARN-015 — Le worktree du run est un endroit où les gardes laissent éditer
- **Étant donné** un run en cours
- **Quand** un agent édite un fichier de son worktree
- **Alors**
  - `harness hook require-worktree` l'autorise
  - il refuse la même édition dans le dépôt principal
- **Frontière** : `archon workflow run factory`, binaire `harness`

### ARN-016 — Une publication refusée fait échouer le run
- **Étant donné** une origine qui refuse le push
- **Quand** la livraison est approuvée
- **Alors** le run échoue
- **Frontière** : `archon workflow run factory`, agents factices
