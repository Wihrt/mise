# `harness cleanup` — ranger ce qu'une fusion laisse derrière elle

## Intention

Une fois une PR ou une MR fusionnée, son worktree, sa branche locale et sa branche distante restent. Ils s'accumulent : le dépôt `Wihrt/mise` garde quatre worktrees de PR fusionnées (#1, #51, #53, #54) sous `.claude/worktrees/` ; sur `Wihrt/neon-drifters`, le 2026-12-02, il a fallu supprimer à la main deux worktrees, deux branches locales et trois branches distantes après #142, #143 et #144.

Le harnais les range : à la fin de `harness merge-stack`, pour la pile qu'il vient de fusionner, et à la demande, par `harness cleanup`, pour toute fusion, faite par le harnais ou ailleurs (interface de la forge).

Ranger ne doit jamais perdre de code. Cas réel : #143 (`neon-drifters`) a été fusionnée dans sa base `outillage-impose` quinze secondes après que #142 a rejoint `main` ; son code (`cb5aa2a`) n'existait plus que sur `outillage-impose`. Supprimer cette branche parce que #142 est fusionnée l'aurait effacé sans bruit.

## Objectifs

- `harness cleanup`, lancé dans un clone (n'importe lequel de ses worktrees), supprime le worktree, la branche locale et la branche distante de chaque PR/MR fusionnée dont le code a atteint la branche par défaut.
- `harness merge-stack`, après `PASS`, fait le même rangement, limité aux branches de la pile fusionnée.
- Chaque action et chaque refus s'écrit sur une ligne ; la dernière ligne est `PASS` ou `FAIL`.
- GitHub et GitLab.

## Non-objectifs

- Pas de déclenchement automatique (hook de début de session) : l'utilisateur lance `harness cleanup` quand il veut (décision de l'utilisateur).
- Pas de `--dry-run` : la commande ne supprime que ce qui est prouvé fusionné et intact ; un essai à blanc n'a pas été demandé.
- Les branches sans PR/MR, les PR/MR ouvertes ou fermées sans fusion : on n'y touche pas.
- Pas de nettoyage d'autres dépôts que celui où la commande est lancée.

## Anti-objectifs

- Perdre un commit : un fichier modifié d'un worktree, un commit local ou distant au-delà de la tête fusionnée, un code fusionné qui n'a pas atteint la branche par défaut.
- Supprimer le répertoire où la commande tourne (la session qui l'a lancée perdrait son répertoire courant).
- Forcer : jamais `git worktree remove --force`, jamais une suppression de branche distante dont la pointe n'est pas la tête fusionnée.

## Contraintes

- Architecture du harnais : un cas d'usage dans `harness/internal/app` (à côté de `mergestack.go`), des ports définis par lui, les adaptateurs `git`, `github`, `gitlab` existants complétés.
- Le choix de la forge est celui de `merge-stack` (`harness local forge`, `~/.claude/local/forges`).
- Les fusions peuvent être des squash (#142, #143, #144 de `neon-drifters`) : « fusionné » ne se déduit pas de l'ascendance git d'une branche, mais de l'état de la PR/MR donné par la forge.
- GitLab supprime déjà la branche source à la fusion de `merge-stack` (`should_remove_source_branch=true`) ; GitHub non (`gh pr merge --merge --match-head-commit`).

## Approches

1. **Cas d'usage Go dans le harnais** (retenue). `cleanup` réutilise le port `Forge` (`WasHead` trouve une PR/MR de la branche dans tout état) et les adaptateurs `gh`/`glab` ; `merge-stack` l'appelle sur sa pile après `PASS`. Testable avec les faux `gh`/`glab` des tests `merge-stack`.
2. **Script bash sur `gh`/`git`.** Écartée : il déciderait lui-même (comparer des sha, lire des états), ce qui doit être en Go selon la règle de l'utilisateur.
3. **Réglage GitHub « supprimer la branche à la fusion », `git fetch --prune`, `git worktree prune`.** Écartée comme solution : ni worktrees ni branches locales, et rien contre le piège de #143.

L'utilisateur a choisi : `merge-stack` range sa pile, et `harness cleanup` range le reste à la demande.

## Ce qui a été décidé

### Ce que `cleanup` examine

- D'abord `git fetch` d'`origin` (le distant de `merge-stack`) ; s'il échoue, `FAIL` et rien n'est supprimé : une référence périmée ferait conclure à tort. *Décision de l'orchestrateur.*
- Chaque branche locale, qu'elle ait un worktree ou non, et la PR/MR de la forge dont elle est la branche source, en tout état (`WasHead`). Plusieurs PR/MR pour une branche : celle de plus grand numéro ; si elle n'est pas fusionnée, la branche est ignorée. *Décision de l'orchestrateur.*
- Le worktree principal du clone n'est jamais supprimé ; sa branche non plus : si elle est fusionnée, `KEPT <branche>: checked out in the main worktree`.
- Une branche sans PR/MR, ou dont la PR/MR est ouverte ou fermée sans fusion : ignorée, sans ligne.

### Quand une branche est rangée

Toutes ces conditions, dans cet ordre ; la première qui manque donne une ligne `KEPT` ou `NOT LANDED` et rien n'est supprimé pour cette branche :

1. La PR/MR est fusionnée.
2. **Le code a atteint la branche par défaut**, en remontant les bases :
   - la base de la PR/MR est la branche par défaut : atteint ;
   - sinon, la base `B` a elle-même une PR/MR (la plus grande, `WasHead(B)`) fusionnée **après** celle-ci (date de fusion donnée par la forge) : le code est parti avec `B` ; on recommence avec la PR/MR de `B` ;
   - sinon (la base n'a pas de PR/MR fusionnée, ou elle a été fusionnée avant celle-ci) : `NOT LANDED #n: merged into <base>, not in <default>`.

   La date, et non l'ascendance git, parce que les fusions par squash ne laissent pas d'ancêtre. Cas réel : #143 fusionnée dans `outillage-impose` à 14:38:11, #142 (`outillage-impose` → `main`) fusionnée à 14:37:56, donc avant : `NOT LANDED`. Si #143 avait été fusionnée avant #142, son code serait parti dans le squash de #142 : atteint. *Décision de l'orchestrateur.*
3. La pointe locale de la branche est la tête fusionnée de la PR/MR. Sinon `KEPT <branche>: local commits after the merged head`.
4. Son worktree, s'il en a un, n'a ni fichier modifié ni fichier non suivi. Sinon `KEPT <chemin>: uncommitted changes`. Le test est `git status --porcelain`, qui ne voit pas les fichiers ignorés par git : ils ne sont pas protégés et partent avec le worktree (`git worktree remove` sans `--force` les supprime en silence, vérifié avec git 2.53.0), par exemple le registre SDD sous `.superpowers/` ou les rapports sous `.tdd/`. *Décision de l'utilisateur.*
5. Son worktree ne contient pas le répertoire courant. Sinon `KEPT <chemin>: current directory`.

Puis, dans cet ordre : `REMOVED worktree <chemin>`, `REMOVED branch <branche>`, et la branche distante. Une suppression qui échoue arrête cette branche-là (les étapes suivantes ne sont pas tentées), la commande continue avec les autres branches et finit par `FAIL`. *Décision de l'orchestrateur.*

### La branche distante

- Absente (GitLab l'a supprimée, ou quelqu'un d'autre) : rien, sans ligne.
- Présente et sa pointe est la tête fusionnée : supprimée, `REMOVED remote <branche>`.
- Présente avec une autre pointe : gardée, `KEPT remote <branche>: commits after the merged head`. C'est ce qui protège `outillage-impose` dans le cas de #143 : sa pointe (`cb5aa2a`) n'était plus la tête fusionnée de #142 (`2b48f92`).

### Sortie et code de sortie

- Une ligne par action et par refus, préfixe en majuscules comme `merge-stack`.
- Dernière ligne `FAIL` (code 1) quand une PR/MR est `NOT LANDED` ou qu'une suppression a échoué (le message de git ou de la forge suit) ; `PASS` (code 0) sinon, `KEPT` compris : un worktree modifié est un choix de l'utilisateur, pas une faute.
- Erreur d'usage ou d'environnement (pas un dépôt git, forge inconnue) : comme `merge-stack`.
*Décision de l'orchestrateur : `NOT LANDED` fait échouer parce que c'est du code à rapatrier ; `KEPT` non.*

### `merge-stack`

- Après `PASS` (et seulement : sur `FAIL`, « ne rien réparer, ne rien défaire »), il range les branches des PR/MR qu'il vient de fusionner, avec les mêmes règles, et imprime les mêmes lignes. Une branche de la pile sans branche locale : seule sa branche distante est traitée.
- Si ce rangement échoue, la dernière ligne devient `FAIL stack merged, cleanup incomplete` ; la fusion, elle, est faite et prouvée (`TREE IDENTICAL`, `CHECKS PASS` restent imprimés au-dessus).
- Lancé depuis le worktree de la pile, ce worktree est gardé (`KEPT … current directory`) ; les skills disent de lancer `merge-stack` depuis le worktree principal. *Décision de l'orchestrateur.*
- Une pile qui vise une autre branche que la branche par défaut (FGL-011, `docs/superpowers/specs/2026-11-19-merge-stack-gitlab-design.md`) n'est pas rangée : son code n'a pas atteint la branche par défaut, chaque branche serait `NOT LANDED`, et FGL-011 exige que la sortie se termine par `PASS`. *Décision de l'orchestrateur, critère CLN-012.*

### Tests

- Acceptation : `bats`, à côté des tests `merge-stack` (`claude/hooks/tests/`), binaire `harness`, vrais dépôts git temporaires avec un dépôt nu comme `origin`, faux `gh` et faux `glab`.
- Unitaires : Go, dans `harness/internal/app` et les adaptateurs.

### Documentation

- `usage` de `harness` et commentaire de `main.go`.
- Skills : `stacked-tdd-mr` (« Merging a stack » : le rangement suit `PASS` ; lancer depuis le worktree principal), `forge-gh` et `forge-glab` (`harness cleanup` après une fusion faite hors du harnais).

## Laissé au constructeur

- Forme des ports : ce qui s'ajoute à `History` (worktrees, pointe d'une branche, état d'un worktree, suppressions) ou un port à part ; champ de la date de fusion dans `domain.PullRequest` (`mergedAt` côté `gh`, `merged_at` côté `glab`).
- Lecture de la branche par défaut (déjà connue de `merge-stack` ou à lire de la forge).
- Comment `merge-stack` transmet sa pile au rangement sans dupliquer les règles.

## Hors périmètre, après la livraison

- Ranger les worktrees déjà orphelins (répertoire disparu) : `git worktree prune` le fait.

## Critères d'acceptation

### CLN-001 — Une PR fusionnée dans la branche par défaut est rangée entièrement
- **Étant donné** un clone avec un worktree sur la branche `feat/a`, sans modification, dont la PR (faux `gh`) est `MERGED` dans `main` avec pour tête la pointe locale de `feat/a`, et `feat/a` présente sur `origin` à cette même pointe
- **Quand** `harness cleanup` est lancé depuis le worktree principal
- **Alors**
  - le worktree de `feat/a` n'existe plus (ni répertoire, ni entrée de `git worktree list`)
  - la branche locale `feat/a` n'existe plus
  - `feat/a` n'existe plus sur `origin`
  - le code de sortie est 0
- **Frontière** : binaire `harness`, dépôt git et `origin` nu réels, faux `gh`
- Cas réel : les quatre worktrees de `Wihrt/mise` (#1, #51, #53, #54), PR `MERGED`, pointe locale = tête fusionnée = pointe distante.

### CLN-002 — Une fusion par squash est reconnue
- **Étant donné** CLN-001, la PR fusionnée par squash : le commit de `main` n'a pas `feat/a` pour ancêtre
- **Quand** `harness cleanup`
- **Alors** le worktree, la branche locale et la branche distante de `feat/a` n'existent plus
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Cas réel : `neon-drifters` #142 et #144, fusionnées par squash.

### CLN-003 — Un code fusionné qui n'a pas atteint la branche par défaut n'est pas rangé, et la commande échoue
- **Étant donné** `feat/b`, dont la PR est `MERGED` dans `feat/a`, et la PR de `feat/a` fusionnée dans `main` par squash **avant** celle de `feat/b`
- **Quand** `harness cleanup`
- **Alors**
  - le worktree, la branche locale et la branche distante de `feat/b` existent toujours
  - la sortie nomme la PR de `feat/b` comme non arrivée sur `main`
  - le code de sortie est 1
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Cas réel : `neon-drifters` #143, fusionnée dans `outillage-impose` après la fusion de #142.

### CLN-004 — Une branche distante qui a bougé après la tête fusionnée est gardée
- **Étant donné** CLN-001, mais `feat/a` sur `origin` porte un commit de plus que la tête fusionnée
- **Quand** `harness cleanup`
- **Alors**
  - `feat/a` existe toujours sur `origin`, à sa pointe d'avant
  - la sortie nomme `feat/a` comme gardée sur la forge
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Cas réel : `outillage-impose` (`neon-drifters`), pointe `cb5aa2a` après la fusion de #143, alors que la tête fusionnée de #142 était `2b48f92`.

### CLN-005 — Un worktree modifié est gardé
- **Étant donné** CLN-001, et un fichier modifié non commité dans le worktree de `feat/a`
- **Quand** `harness cleanup`
- **Alors**
  - le worktree de `feat/a` et le fichier modifié existent toujours
  - la branche locale `feat/a` existe toujours
  - la sortie nomme le worktree comme gardé
  - le code de sortie est 0
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Demandé : anti-objectif « perdre un fichier modifié ».

### CLN-006 — Des commits locaux après la tête fusionnée sont gardés
- **Étant donné** CLN-001, et un commit local sur `feat/a` après la tête fusionnée
- **Quand** `harness cleanup`
- **Alors**
  - la branche locale `feat/a` existe toujours, à sa pointe d'avant
  - son worktree existe toujours
  - la sortie nomme `feat/a` comme gardée
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Demandé : anti-objectif « perdre un commit local ».

### CLN-007 — Le worktree où la commande tourne est gardé
- **Étant donné** CLN-001
- **Quand** `harness cleanup` est lancé depuis le worktree de `feat/a`
- **Alors**
  - le worktree de `feat/a` existe toujours
  - la sortie nomme le worktree comme gardé
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Demandé : anti-objectif « supprimer le répertoire où la commande tourne ».

### CLN-008 — Une branche sans PR fusionnée n'est pas touchée
- **Étant donné** `feat/c` avec un worktree, dont la PR est `OPEN`, et `feat/d` sans PR
- **Quand** `harness cleanup`
- **Alors** les worktrees, branches locales et branches distantes de `feat/c` et `feat/d` existent toujours
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Demandé : non-objectif « les PR ouvertes, les branches sans PR ».

### CLN-009 — `merge-stack` range la pile qu'il a fusionnée
- **Étant donné** la pile de deux PR des tests `merge-stack` (faux `gh`), chacune avec son worktree, et `merge-stack` lancé depuis le worktree principal
- **Quand** `harness merge-stack <haut>` finit par `PASS`
- **Alors**
  - les worktrees et branches locales des deux PR n'existent plus
  - leurs branches n'existent plus sur `origin`
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Demandé : l'utilisateur, « harness cleanup at the end of merge stack ».

### CLN-010 — `merge-stack` en échec ne range rien
- **Étant donné** la pile de CLN-009, la cible rouge après fusion (faux `gh` : pipeline du commit de `main` en échec)
- **Quand** `harness merge-stack <haut>` finit par `FAIL`
- **Alors** les worktrees et branches locales des deux PR existent toujours
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Demandé : règle de l'utilisateur, sur `FAIL` « repair nothing, revert nothing ».

### CLN-011 — Sur GitLab, une branche source déjà supprimée n'est pas une erreur
- **Étant donné** CLN-001 sur GitLab (faux `glab`, MR `merged`), `feat/a` absente de `origin`
- **Quand** `harness cleanup`
- **Alors**
  - le worktree et la branche locale de `feat/a` n'existent plus
  - le code de sortie est 0
- **Frontière** : binaire `harness`, dépôt git réel, faux `glab`
- Cas réel : `merge-stack` GitLab supprime la branche source (`should_remove_source_branch=true`, `harness/internal/adapters/gitlab/forge.go:238`).

### CLN-012 — `merge-stack` vers une autre branche que la branche par défaut ne range rien et réussit
- **Étant donné** une PR #1 de `fix` vers `dev`, `dev` n'étant la branche source d'aucune PR et `main` étant la branche par défaut (faux `gh`), `fix` avec son worktree, `merge-stack` lancé depuis le worktree principal
- **Quand** `harness merge-stack 1` finit sa preuve
- **Alors**
  - le worktree et la branche locale de `fix` existent toujours
  - la sortie se termine par `PASS`
- **Frontière** : binaire `harness`, dépôt git réel, faux `gh`
- Cas réel : FGL-011 (`docs/superpowers/specs/2026-11-19-merge-stack-gitlab-design.md`) ; avec le rangement sur toute pile, sa variante GitHub finissait par `FAIL stack merged, cleanup incomplete` (`NOT LANDED #1: merged into dev, not in main`), commit `e60eb5e`.
