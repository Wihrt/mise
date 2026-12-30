# `harness` parle à GitHub par l'API REST

## Intention

`harness merge-stack` et `harness cleanup` échouent dans une session Claude Code cloud : dix des onze appels de l'adaptateur GitHub passent par `gh pr …` ou `gh repo view`, donc par GraphQL, que ces sessions refusent.

Cas réel, le 2026-12-27, sur une pile de dix-huit PR vertes de `Wihrt/software-factory` :

```text
FAIL merge request https://github.com/Wihrt/software-factory/pull/20: gh pr: HTTP 403: GitHub GraphQL is not available from Claude Code sessions; use the REST API
```

Le but : les mêmes commandes, les mêmes lignes de sortie et les mêmes preuves, avec REST seul. L'[ADR 0022](../../adr/0022-l-agent-fusionne-une-pile-sur-demande-par-harness-merge-stack.md) autorise l'agent à lancer la fusion sur demande ; cette spec la rend possible.

## Objectifs

1. L'adaptateur GitHub (`harness/internal/adapters/github/forge.go`) n'appelle plus que `gh api <chemin REST>`.
2. Un contrôle annulé puis remplacé ne bloque pas une pile verte.
3. Un contrôle rouge, en cours ou illisible bloque toujours.

## Non-objectifs

- L'adaptateur GitLab, le port `Forge` et le cœur (`mergestack.go`, `cleanup.go`) : inchangés.
- Le hook `never-merge` : inchangé.
- Les autres usages de `gh pr` dans les skills.
- La publication d'une version de `harness` et sa mise à jour dans les sessions cloud : après la fusion.

## Anti-objectifs

- Une fusion qui part sur un autre commit que celui qui a été vérifié.
- Un `PASS` alors qu'un contrôle est rouge, ou que la liste des contrôles est incomplète.
- Un repli sur GraphQL quand REST échoue : deux chemins à tester, et une panne cachée.

## Approches

1. **Retenue : `gh api` avec des chemins REST, dans l'adaptateur existant.** `gh` garde l'authentification et le dépôt (`{owner}/{repo}`). C'est déjà la forme de `CommitChecks`, et celle de l'adaptateur GitLab avec `glab api`. Compromis : l'attente des contrôles, que `gh pr checks --watch` faisait, est à écrire.
2. Écartée : un client HTTP en Go. Il faudrait refaire l'authentification, le proxy et la lecture du dépôt.
3. Écartée : GraphQL d'abord, REST en secours. Voir les anti-objectifs.

Pas d'ADR pour ce choix : il reste derrière le port et une merge request suffit à le défaire.

## Ce qui a été décidé

### Appels

Lectures essayées dans une session cloud le 2026-12-28, avec `gh` 2.89.0. Les deux écritures n'ont pas été essayées.

| Méthode du port | Appel REST | Essai |
|---|---|---|
| `Get` | `GET repos/{owner}/{repo}/pulls/<n>` ; pour une branche, comme `ByHead` | oui |
| `ByHead` | `GET …/pulls?state=open&head={owner}:<branche>` | oui |
| `ByBase` | `GET …/pulls?state=open&base=<branche>` | oui |
| `WasHead` | `GET …/pulls?state=all&head={owner}:<branche>` | oui |
| `Default` | `GET repos/{owner}/{repo}`, champ `default_branch` | oui |
| `Checks` | `GET …/commits/<sha>/check-runs` et `GET …/commits/<sha>/status` | oui |
| `CommitChecks` | les mêmes | oui |
| `Retarget` | `PATCH …/pulls/<n>`, champ `base` | non |
| `Merge` | `GET …/pulls/<n>`, puis `PUT …/pulls/<n>/merge` avec `sha` et `merge_method=merge` | lecture seule |

- **Filtre `head`** : il exige le préfixe `{owner}:`. Sans lui, GitHub ignore le filtre et renvoie toutes les PR (essai : 18 PR pour `head=main`). Le nom de branche est encodé, et l'adaptateur vérifie que la PR reçue porte bien la branche demandée.
- **Forks** : une PR dont le dépôt source n'est pas celui de la base est écartée, comme aujourd'hui dans `WasHead`.
- **État** : REST répond `closed` pour une PR fusionnée ; `merged_at` fait la différence. Le port continue de recevoir `open`, `closed` ou `merged`.
- **Référence par URL** : si l'URL ne désigne pas le dépôt du clone, c'est un `FAIL` et rien n'est fusionné. Le numéro seul viserait une autre PR.
- **Pages** : les listes sont lues par `per_page=100&page=N` jusqu'au bout, sans `--paginate`, qui peut s'arrêter à la première page dans une session cloud.

### Contrôles

Une même règle pour `Checks` (une PR) et `CommitChecks` (la branche cible après la fusion).

- Un contrôle en cours est attendu, au rythme de `HARNESS_POLL_INTERVAL` et au plus `HARNESS_CHECKS_TIMEOUT`. Passé ce délai : `CHECKS UNKNOWN`, rien n'est fusionné.
- `success`, `skipped` et `neutral` passent. Toute autre conclusion est un échec.
- Une exécution `cancelled` est mise de côté si une exécution plus récente porte le même nom, pour la même application, le même commit et le même événement (`pull_request`, `workflow_dispatch`…). La plus récente décide alors. Cas réel : [PR 11 de software-factory](https://github.com/Wihrt/software-factory/pull/11), commit `2cef167`, `check` annulé à 18:09:15 puis vert à 18:12:44 ; GitHub renvoie les deux, même avec `filter=latest`.
- L'événement vient de `GET …/actions/runs?head_sha=<sha>` : `check_suite_id` y rejoint `check_suite.id` du contrôle (vérifié sur `2cef167`). Cette lecture n'a lieu que si un contrôle est annulé. Un contrôle sans exécution GitHub Actions n'a pas d'événement : il se compare à ceux de la même application, comme avant.
- Un `failure` n'est jamais mis de côté par une exécution plus récente : deux workflows peuvent avoir un job du même nom, et le vert de l'un cacherait le rouge de l'autre. Une relance depuis GitHub remplace l'exécution au lieu d'en ajouter une, donc elle suffit à débloquer.
- Les statuts de commit (l'ancienne API, que `gh pr checks` lit aussi) comptent : `failure` et `error` bloquent, `pending` est attendu. Un commit sans statut répond `pending` avec `total_count: 0` : il est ignoré.
- Ni contrôle ni statut : « pas de pipeline », comme aujourd'hui. `CommitChecks` garde son délai de grâce (`HARNESS_CHECKS_GRACE`).

### Fusion

- `mergeable` vaut `null` tant que GitHub calcule : l'adaptateur attend, comme aujourd'hui. `false` arrête la pile (`STOPPED`).
- `mergeable_state` à `blocked` (une règle de la branche n'est pas remplie, par exemple l'approbation requise) ou à `behind` (branche en retard, quand la règle l'interdit) arrête la pile avant l'appel de fusion. `gh pr merge` refusait ces deux cas sans `--admin` (`blockedReason`, `pkg/cmd/pr/merge/merge.go`, gh 2.89.0). REST laisse GitHub décider, et GitHub accepte quand le jeton peut contourner la règle, ce qui est le cas d'un administrateur.
- Le `sha` vérifié accompagne la fusion : GitHub la refuse si la branche a bougé.
- Un refus de GitHub (approbation manquante, droit absent) donne `STOPPED #n: <message de GitHub>`, avec les lignes `MERGED:` et `REMAINING:` actuelles.

### Tests

- Le faux `gh` (`claude/hooks/tests/fake-forge/gh`) ne répond plus qu'à `gh api` sur des chemins REST. Toute autre commande échoue avec le message de refus des sessions cloud : la suite entière prouve ainsi que GraphQL n'est plus utilisé.
- Les scénarios bats existants de `merge-stack` et de `cleanup` gardent leurs assertions.
- `forge_test.go` suit les réponses REST.

## Risques et inconnues

- **Le droit de fusionner en REST depuis une session cloud n'est pas vérifié.** Seule une vraie fusion le dira. S'il manque, la sortie sera `STOPPED #1`, sans rien de fusionné, et la commande restera à lancer du terminal.
- **Le nettoyage** supprime les branches distantes par `git push --delete`. Une session cloud peut le refuser : la pile serait fusionnée, et la dernière ligne `FAIL stack merged, cleanup incomplete`. `harness cleanup`, lancé du poste, termine alors.
- **GitHub Enterprise.** `gh api` appelle l'hôte par défaut de `gh`, pas celui du clone (`pkg/cmd/api/api.go`, gh 2.89.0). Avec un compte sur github.com et un autre sur un serveur Enterprise, il faut poser `GH_HOST` pour un clone de ce serveur. Aucun clone de ce genre n'est en service.
- **Deux verdicts sont plus stricts qu'avec `gh pr checks`** : un contrôle annulé sans relance bloque, et un échec suivi d'une autre exécution verte du même nom aussi. Relancer l'exécution en échec sur GitHub débloque la pile.

## Laissé au constructeur

- Le découpage de l'adaptateur en fichiers et fonctions.
- La forme du faux `gh`, tant qu'il refuse tout ce qui n'est pas REST.

## Critères d'acceptation

Section `TESTS.md` : `harness-github-rest`. Les tests passent par le binaire `harness`, avec le faux `gh` sur le `PATH`.

### RST-001 — Une pile GitHub se fusionne sans GraphQL
- **Étant donné** une pile de trois PR ouvertes et vertes, et un `gh` qui refuse tout sauf les appels REST
- **Quand** `harness merge-stack 3`
- **Alors**
  - les trois PR sont fusionnées
  - l'arbre de la branche par défaut est celui de la tête de la PR 3
  - la sortie se termine par `PASS` et le code de sortie est 0
- **Frontière** : binaire `harness`, faux `gh`
- **Cas réel** : `merge-stack --dry-run` sur la PR 20 de software-factory, 2026-12-27

### RST-002 — `cleanup` range une branche fusionnée sans GraphQL
- **Étant donné** une PR fusionnée dans la branche par défaut, sa branche locale et distante, et le `gh` de RST-001
- **Quand** `harness cleanup`
- **Alors**
  - la branche locale n'existe plus
  - la branche distante n'existe plus
- **Frontière** : binaire `harness`, faux `gh`

### RST-003 — Un contrôle annulé puis rejoué au vert ne bloque pas la pile
- **Étant donné** la pile de RST-001, dont la PR 2 porte un `check` annulé et un `check` plus récent en succès
- **Quand** `harness merge-stack --dry-run 3`
- **Alors** la sortie se termine par `PASS nothing merged (dry run)`
- **Frontière** : binaire `harness`, faux `gh`
- **Cas réel** : PR 11 et 12 de software-factory

### RST-004 — Un statut de commit en échec bloque la pile
- **Étant donné** la pile de RST-001, dont le commit de tête de la PR 2 porte un statut de commit `failure`
- **Quand** `harness merge-stack 3`
- **Alors**
  - la sortie contient `CHECKS FAIL #2`
  - aucune PR n'est fusionnée
- **Frontière** : binaire `harness`, faux `gh`

### RST-005 — Un contrôle en cours est attendu avant de fusionner
- **Étant donné** la pile de RST-001, dont le `check` de la PR 2 est en cours puis finit selon le profil
- **Quand** `harness merge-stack 3`
- **Alors**
  - s'il finit en succès, la pile est fusionnée
  - s'il finit en échec, la sortie contient `CHECKS FAIL #2` et aucune PR n'est fusionnée
  - s'il ne finit pas avant `HARNESS_CHECKS_TIMEOUT`, la sortie contient `CHECKS UNKNOWN #2` et aucune PR n'est fusionnée
- **Frontière** : binaire `harness`, faux `gh`

### RST-006 — L'URL d'un autre dépôt est refusée
- **Étant donné** la pile de RST-001
- **Quand** `harness merge-stack` reçoit l'URL de la PR 3 d'un autre dépôt
- **Alors**
  - la dernière ligne commence par `FAIL` et contient `not a pull request of this clone`
  - aucune PR n'est fusionnée
- **Frontière** : binaire `harness`, faux `gh`

### RST-007 — Une branche qui a bougé après la vérification n'est pas fusionnée
- **Étant donné** la pile de RST-001, dont la branche de la PR 1 reçoit un commit entre la vérification et la fusion
- **Quand** `harness merge-stack 3`
- **Alors**
  - la sortie contient `STOPPED #1`
  - aucune PR n'est fusionnée
- **Frontière** : binaire `harness`, faux `gh`

### RST-008 — Une PR que les règles de la branche bloquent n'est pas fusionnée, même par un administrateur
- **Étant donné** la pile de RST-001, dont la PR 1 est dans l'état du profil, et un GitHub qui accepterait sa fusion
- **Quand** `harness merge-stack 3`
- **Alors**
  - la sortie contient `STOPPED #1`
  - aucune PR n'est fusionnée
- **Profils** : `mergeable_state` à `blocked` ; à `behind`
- **Frontière** : binaire `harness`, faux `gh`
- **Cas réel** : le jeton des sessions cloud est administrateur de `Wihrt/mise` et de `Wihrt/software-factory` (relevé du 2026-12-28) ; l'ADR 0016 prévoit une approbation requise sur la branche par défaut

### RST-009 — Un contrôle qui n'a pas réussi bloque toujours la pile
- **Étant donné** la pile de RST-001, dont la PR 2 porte le contrôle du profil
- **Quand** `harness merge-stack 3`
- **Alors**
  - la sortie contient `CHECKS FAIL #2`
  - aucune PR n'est fusionnée
- **Profils** : `check` annulé sans exécution plus récente ; `check` en échec suivi d'un `check` du même nom en succès
- **Frontière** : binaire `harness`, faux `gh`
- **Caractérisation** : ce comportement existe avant RST-003, qui ne doit pas le casser. Les tests vivent dans une branche sans commit `feat`, comme la porte des tests le demande (RGE-003, RGE-008).

### RST-010 — Un contrôle d'un autre événement ne remplace pas un contrôle annulé
- **Étant donné** la pile de RST-001, dont la PR 2 porte un `check` de l'événement `pull_request` annulé, puis un `check` plus récent en succès de l'événement `workflow_dispatch`
- **Quand** `harness merge-stack 3`
- **Alors**
  - la sortie contient `CHECKS FAIL #2`
  - aucune PR n'est fusionnée
- **Frontière** : binaire `harness`, faux `gh`
- **Cas réel** : `.github/workflows/ci.yml` de software-factory, dont le job `check` joue tout sur une PR, et seulement les suites demandées sur un lancement manuel avec `suites`
