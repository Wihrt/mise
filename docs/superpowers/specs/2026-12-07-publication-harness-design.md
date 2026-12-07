# Publication de harness pour les dépôts consommateurs

ADR : [0009 — harness est publié en release GitHub et consommé par mise](../../adr/0009-harness-est-publie-en-release-github-et-consomme-par-mise.md)

## Intention

Les dépôts de charts Helm doivent valider PSS restricted sur chaque rendu (`helm template … | harness k8s pss --level restricted`, skill `k8s-restricted`). Aujourd'hui le binaire n'existe que sur le poste où `tasks/bootstrap` l'a compilé : un dépôt de charts ne peut ni le déclarer dans son `mise.toml`, ni le lancer en CI. On publie `harness` en release GitHub de ce dépôt pour qu'un dépôt consommateur le déclare comme tout autre outil.

## Objectifs

- R1 : chaque merge sur `main` qui touche `harness/` produit une release GitHub `vX.Y.Z`, versionnée depuis les commits conventionnels, avec une archive par plateforme et un fichier de sommes.
- R2 : un dépôt consommateur installe `harness` par mise, avec `"github:Wihrt/mise" = "X.Y.Z"`, vérifié après chaque release.
- R3 : `harness version` affiche la version publiée.
- R4 : les skills qui demandent le contrôle PSS disent comment déclarer `harness`.
- R5 : l'audit du harnais (`harness local tooling`) exige cette déclaration dans un dépôt qui a un `Chart.yaml`.

## Non-objectifs

- Changer l'installation sur le poste : `tasks/bootstrap` continue de compiler `harness` depuis le dépôt.
- Un binaire dédié au PSS, ou un autre outil (Kyverno…) : écartés par l'ADR 0009.
- Windows.
- Signature des archives (cosign, attestation) : hors de ce lot.

## Anti-objectifs

- Un commit de version poussé sur `main` par la CI : le tag seul porte la version (aucun commit sur la branche par défaut hors merge request).
- Un tag posé à la main.
- Une release sans changement de `harness/`.

## Approches

| Approche | Retenue | Pourquoi |
|---|---|---|
| Release GitHub de `harness` tel quel, backend `github:` de mise | oui | Rien de nouveau à maintenir ; 12,2 Mo contre 9,6 Mo pour un binaire PSS seul (mesure, ADR 0009) |
| Backend `go:` (compilation depuis les sources) | non | Le consommateur doit déclarer Go et recompile à chaque CI |
| Binaire `pss` dédié | non | 2,6 Mo de gagnés pour une seconde chaîne de release |
| CLI Kyverno | non | Quatre fois plus lourd, une policy à porter dans chaque dépôt |
| goreleaser | non | Un outil de plus à déclarer ; quatre `go build` suffisent |

## Conception

### Version

- `cog bump --auto --dry-run` écrit la prochaine version sans `v` (`0.1.0`) ; le tag est `v` + cette version. Sans tag précédent, cog part de 0.0.0 : la première release est `v0.1.0` ; en 0.y.z, `--auto` ne passe jamais seul à 1.0.0 (documentation cocogitto, guide « bump »).
- Le tag est créé par `gh release create v<version> --target <sha du commit déclencheur>` : tag et release naissent ensemble, aucun tag sans archives, aucun commit de version.
- cog compte tous les commits depuis le dernier tag, y compris hors de `harness/` ; seul le déclenchement est limité à `harness/**`. Accepté : la taille du saut de version peut venir d'un commit hors `harness/`.
- Si cog ne trouve aucun commit qui fait monter la version (`chore`, `docs`… seulement), aucune release n'est faite.
- La version est injectée à la compilation : `-ldflags "-X main.version=vX.Y.Z"` ; sans injection (compilation du poste), `harness version` affiche `dev`.

### Construction

Une tâche `mise-tasks/build/release` (bash : elle enchaîne des commandes, ne décide rien) prend la version et le dossier de sortie en arguments (le workflow passe `dist`) ; elle vide ce dossier puis y écrit :
- `harness_<version sans v>_<os>_<arch>.tar.gz` pour `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, chaque archive contenant un seul fichier `harness` ;
- `checksums.txt` au format de `sha256sum` (lisible par `sha256sum -c`).
Compilation : `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=<version>"`. `dist/` est ignoré par git.

### Workflow

`.github/workflows/release.yml`, déclenché par `push` sur `main` avec `paths: harness/**` :
1. checkout avec l'historique complet et les tags ;
2. `mise install` (outils déclarés par le dépôt) ;
3. version par `cog bump --auto --dry-run` ; aucune : fin, succès ;
4. `mise run build:release v<version> dist` ;
5. `gh release create v<version> dist/* --target <sha> --generate-notes` ;
6. vérification de consommation, dans un job suivant, sur une installation de mise sans la configuration du dépôt : `mise exec github:Wihrt/mise@<version> -- harness version` affiche `v<version>`.
`concurrency` : un groupe unique `release`, sans annulation, pour que deux merges rapprochés ne calculent pas la même version. Permissions : `contents: write` pour ce workflow seul (le défaut du dépôt est `read`). Jeton : `GITHUB_TOKEN` du workflow ; aucun ruleset ne vise les tags (`gh api repos/Wihrt/mise/rulesets` : seul `main`, cible `branch`, 2026-12-07).

### Consommation

- Déclaration dans le `mise.toml` d'un dépôt de charts : `"github:Wihrt/mise" = "X.Y.Z"`.
- Skills `k8s-restricted` et `helm-chart-authoring` : la ligne ci-dessus, la mention qu'en CI `MISE_GITHUB_TOKEN` (ou `GITHUB_TOKEN`) doit être fourni, et que la version suit Renovate.
- Gabarit `claude/skills/repo-tooling/templates/helm/` : la déclaration figure dans le `mise.toml` du gabarit Helm, s'il en porte un ; sinon dans `templates/mise.toml` commenté pour Helm.
- mise (documentation du backend `github`, 2026-12-07) : la version est le tag sans `v` ; l'archive est choisie selon l'OS et l'architecture de son nom ; elle est extraite et `harness` est trouvé à la racine de l'installation. Aucune option `exe` n'existe : la déclaration est la forme simple. Jeton lu : `MISE_GITHUB_TOKEN`, puis `GITHUB_API_TOKEN`, puis `GITHUB_TOKEN` ; une release publique n'en exige pas, mais la limite de débit de l'API le rend nécessaire en CI.
- Renovate : son gestionnaire `mise` suit le backend `github` (liste des backends de https://docs.renovatebot.com/modules/manager/mise/) ; rien à ajouter.

### Audit

L'entrée `helm` du catalogue (`harness/internal/domain/catalog/catalog.go:114-119`) exige la déclaration de `harness`. Le nom tiré d'une déclaration par `tooling.MiseName` (`github:Wihrt/mise` → `mise`) ne nomme pas l'outil : l'exigence se reconnaît à la clé déclarée entière `github:Wihrt/mise`. La ligne `MISSING` nomme `github:Wihrt/mise`. Toute valeur de la clé compte comme déclaration. Ce dépôt n'a aucun `Chart.yaml` (`find . -name Chart.yaml` vide) et n'est donc pas visé.

### Ordre des MR

1. `harness version` et `build:release` ; 2. workflow de release ; 3. skills ; 4. audit, en dernier : à la fusion de la pile, la release `v0.1.0` est produite par le merge de la MR 2, avant que l'audit réclame la déclaration aux dépôts de charts.

### Précisions (choix de l'orchestrateur, issus de la relecture du constructeur)

- Le binaire du poste (`tasks/bootstrap:91`) reste compilé sans version et affiche `dev`.
- La construction est éprouvée à chaque merge request par le test d'acceptation de REL-001 (`mise run test`), pas seulement au premier merge.

## Laissé au constructeur

- Le découpage du workflow en jobs.
- Le moyen de reconnaître une exigence par clé entière dans le catalogue (nouvelle `Source`, ou champ de `Requirement`).

## Critères d'acceptation

### REL-001 — La construction produit une archive par plateforme et leurs sommes
- **Étant donné** ce dépôt et un dossier de sortie hors du dépôt, contenant déjà un fichier étranger
- **Quand** `mise run build:release v9.9.9 <dossier>` est lancé
- **Alors**
  - le dossier contient exactement `harness_9.9.9_linux_amd64.tar.gz`, `harness_9.9.9_linux_arm64.tar.gz`, `harness_9.9.9_darwin_amd64.tar.gz`, `harness_9.9.9_darwin_arm64.tar.gz` et `checksums.txt`
  - `sha256sum -c checksums.txt`, lancé dans le dossier, réussit pour les quatre archives
  - chaque archive contient un seul fichier, `harness`
  - le `harness` de l'archive linux/amd64, lancé avec `version`, affiche `v9.9.9`
- **Frontière** : tâche mise `build:release`

### REL-002 — Un binaire compilé sans version se dit `dev`
- **Étant donné** le binaire `harness` compilé sans `-X main.version`
- **Quand** `harness version` est lancé
- **Alors**
  - la sortie est `dev` et le code de sortie 0
- **Frontière** : binaire `harness`

### REL-003 — Le workflow de release est branché
- **Étant donné** `.github/workflows/release.yml`
- **Quand** on le lit
- **Alors**
  - il se déclenche sur `push` vers `main` limité à `harness/**`
  - il calcule la version par `cog bump --auto --dry-run`, lance `mise run build:release` avec elle, pose un tag et crée la release avec `dist/*`
  - quand cog ne donne aucune version, il ne construit ni ne publie, et finit en succès
  - il ne pousse aucun commit et ne pose aucun tag hors de `gh release create … --target`
  - sa permission `contents` est `write` et il porte un groupe `concurrency`
  - un job vérifie, après la release, que `mise exec github:Wihrt/mise@<version> -- harness version` affiche la version
- **Frontière** : fichier de workflow

### REL-004 — Les skills disent comment déclarer harness
- **Étant donné** `claude/skills/k8s-restricted/SKILL.md` et `claude/skills/helm-chart-authoring/SKILL.md`
- **Quand** on les lit
- **Alors**
  - chacune contient la déclaration `"github:Wihrt/mise" = "X.Y.Z"` (version en exemple)
  - `k8s-restricted` nomme `MISE_GITHUB_TOKEN` pour la CI
- **Frontière** : fichiers de skill

### REL-005 — Un dépôt de charts sans harness déclaré échoue à l'audit
- **Étant donné** un dépôt de test avec un `Chart.yaml` et un outillage complet hormis `harness`
- **Quand** `harness local tooling --repo <dépôt>` est lancé
- **Alors**
  - la sortie contient une ligne `MISSING` qui nomme `github:Wihrt/mise`
  - le verdict est `FAIL`
- **Frontière** : binaire `harness`

### REL-006 — Avec harness déclaré, l'audit ne le réclame plus
- **Étant donné** le même dépôt dont le `mise.toml` déclare `"github:Wihrt/mise" = "0.1.0"`
- **Quand** `harness local tooling --repo <dépôt>` est lancé
- **Alors**
  - aucune ligne ne nomme `github:Wihrt/mise`
- **Frontière** : binaire `harness`
