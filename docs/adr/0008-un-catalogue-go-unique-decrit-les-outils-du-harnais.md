# 8. Un catalogue Go unique décrit les outils du harnais

Date : 2026-12-04

## Statut

Proposé

## Contexte

Ce que le harnais sait d'un outil (son nom, sa version, la tâche qui le lance, la politique qu'il applique, les dépôts qui le déclarent) est dispersé en sept endroits sans lien entre eux. Ajouter un outil oblige à les retrouver et les modifier tous ; l'oubli d'un seul ne se voit que plus tard, dans un dépôt qui échoue.

Spec : `docs/superpowers/specs/2026-12-04-catalogue-des-outils-design.md`.

Options considérées :

- Garder la dispersion et ajouter un test de cohérence : aucune migration, mais le test copie la liste qu'il vérifie et les sept endroits restent à éditer.
- Un catalogue en TOML : lisible sans compiler, mais la logique de dépendance (par source) et sa validation retombent dans du code qui relit le TOML ; deux endroits au lieu d'un.
- conftest avec une politique `.rego` : conftest ne livre aucune politique ; `claude/skills/k8s-restricted/policy/pss-restricted.rego` est la nôtre (ajoutée en caf83d5, 2026-11-06), donc une réécriture à maintenir contre les évolutions de Pod Security Admission.
- Kyverno : la version 1.20.0 refuse un `kyverno.io/v1 ClusterPolicy` portant `podSecurity` (« Kyverno v1.20 removed execution of legacy kyverno.io policy types ») ; sa ValidatingPolicy CEL n'a pas de sous-règle `podSecurity` ; les politiques CEL de `kyverno/policies` s'écartent de PSA (https://github.com/kyverno/policies/issues/1537 : 14 contrôles sur 19, par exemple un seccomp absent passe dans le jeu vpol).
- Pod Security Admission officiel par bibliothèque : un essai avec `k8s.io/pod-security-admission` v0.37.3 a refusé un Deployment sans `allowPrivilegeEscalation: false` et un pod sans seccomp, et accepté un pod conforme.

## Décision

Nous déclarons les outils du harnais dans un seul catalogue écrit en Go, dans le code du harnais. Un dépôt liste ses outils dans une clé `tools` de `stack.toml` ; les dépendances d'un outil se déduisent de leur source (mise, binaire, bibliothèque) et non d'une liste séparée. La tâche `setup` est atteinte par `check` : un outil du catalogue absent du dépôt est un échec, pas une omission silencieuse. Le contrôle Pod Security Standards restricted passe par la bibliothèque officielle `k8s.io/pod-security-admission`, pas par une politique réécrite ni par Kyverno ni par conftest.

## Conséquences

- Ajouter un outil se fait à un seul endroit, et le catalogue est testé en Go.
- Chaque dépôt existant migre par un commit `chore(tooling)` qui déclare `tools` dans `stack.toml`.
- Les dépôts Docker et Helm restent en FAIL tant que leur outil n'est pas branché au catalogue.
- Le harnais embarque une dépendance Go de plus (`k8s.io/pod-security-admission`) à tenir à jour avec Kubernetes.
- La politique `pss-restricted.rego` devient inutile pour ce contrôle.
- À revoir si Kyverno rétablit une sous-règle `podSecurity` fidèle à PSA, ou si le catalogue dépasse ce qu'un fichier Go se lit sans effort.

## Complément du 2026-12-04 (essai sur neon-drifters)

- Les besoins se déclarent par outil, `[tests.<outil>.<besoin>]`, et non plus par besoin partagé : un `vuln` partagé laissait `govulncheck` remplir le scan d'image exigé par `docker`. Écarté : des besoins renommés par outil (`image-vuln`), moins extensible.
- L'audit exige qu'une étape de CI lance `mise run check` ; `check` dépend de `setup`, rendu bon marché par le cache de la CI. Écarté : une CI qui lance `setup` puis `check` sans lien entre eux, que l'audit aurait dû déduire de deux étapes.
