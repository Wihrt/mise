# 9. harness est publié en release GitHub et consommé par mise

Date : 2026-12-07

## Statut

Proposé

## Contexte

- Les dépôts de charts doivent lancer `harness k8s pss --level restricted` sur chaque rendu (`claude/skills/k8s-restricted/SKILL.md:34-36`), mais aucune skill ne dit comment le binaire leur parvient : il n'existe que là où `tasks/bootstrap` l'a compilé (`tasks/bootstrap:91`, `~/.local/bin/harness`). Leur `lint:k8s` échoue donc en CI.
- Ce dépôt ne publie rien : aucun tag, aucune release, aucune configuration goreleaser (`git tag --list` vide, `gh release list` vide, 2026-12-07).
- Règle : tout outil d'un dépôt est déclaré dans son `mise.toml` (`repo-tooling`).
- Mesures (2026-12-07, `CGO_ENABLED=0 -trimpath -ldflags="-s -w"`, linux/amd64) : `harness` complet 12,2 Mo ; un binaire ne contenant que le contrôle PSS 9,6 Mo ; CLI Kyverno v1.20.0 46,8 Mo (archive). La bibliothèque `k8s.io/pod-security-admission` fait l'essentiel de la taille.
- Un jeton GitHub est de toute façon nécessaire dans les CI consommatrices (décision de l'utilisateur, 2026-12-07).

Options considérées :
- Release GitHub de `harness` tel quel, backend `github:` de mise : rien de nouveau à maintenir ; le consommateur reçoit des sous-commandes qu'il n'utilise pas.
- Backend `go:` de mise (compilation depuis les sources) : aucune release à produire ; le consommateur doit déclarer Go et recompile à chaque CI.
- Binaire `pss` dédié, publié à part : 2,6 Mo de moins, une seconde chaîne de release.
- CLI Kyverno avec une règle PSS : rien à publier ; quatre fois plus lourd, une policy à porter dans chaque dépôt.

## Décision

Nous publierons `harness` en release GitHub de `Wihrt/mise` : à chaque merge sur `main` qui touche `harness/`, la CI calcule la version depuis les commits conventionnels (`cog bump --auto --dry-run`), pose le tag `vX.Y.Z` sans commit de version, et attache à la release une archive par plateforme (linux et darwin, amd64 et arm64) et un fichier de sommes. Un dépôt consommateur déclare `"github:Wihrt/mise" = { version = "X.Y.Z", exe = "harness" }` dans son `mise.toml`, et l'audit du harnais exige cette déclaration là où le contrôle PSS s'applique.

## Conséquences

- Plus facile : un dépôt de charts lance le contrôle PSS en CI comme tout autre outil déclaré ; une version de `harness` est identifiée et reproductible.
- Plus difficile : chaque merge touchant `harness/` produit une version ; la compatibilité de la ligne de commande devient un contrat (un changement cassant est un commit `feat!`).
- À revoir si : des CI consommatrices ne peuvent pas joindre l'API GitHub, ou si la taille du binaire dépasse nettement celle d'un outil PSS dédié.
- Spec : `docs/superpowers/specs/2026-12-07-publication-harness-design.md`.
