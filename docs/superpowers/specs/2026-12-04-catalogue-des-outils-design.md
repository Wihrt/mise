# Catalogue des outils du harnais

## Intention

Ajouter un outil au harnais doit suivre une seule règle déterministe, que l'outil soit une pile applicative (Go, Python, demain HTMX) ou un outil transverse (Docker, Helm, demain Lighthouse, axe-core). Ajouter un outil, c'est ajouter une entrée de catalogue, son skill et ses critères. Les mêmes principes s'appliquent partout : tests de frontière, mutation, dépendances déclarées dans le dépôt, tâches mise, CI, diagramme de changement.

L'utilisateur l'a demandé pour généraliser au-delà de ses besoins actuels, sans compromis : la détection produit une liste d'outils, `stack.toml` peut en ajouter à la main, et le harnais fait respecter le tout.

Aujourd'hui, ajouter une pile touche au moins sept endroits dispersés, que rien ne relie :
- `Detect` (`harness/internal/domain/layout/layout.go:66`) ;
- la table de `claude/skills/repo-stack/SKILL.md:17-21`, censée « refléter » `Detect`, sans contrôle ;
- un skill `stack-<x>` ;
- la liste fermée `languages` (`harness/internal/domain/tooling/declaration.go:35`) ;
- les règles de `Coherence` (`tooling/requirements.go:76-83`) ;
- `Required` (`tooling/requirements.go:9-17`, besoins codés en dur par langage et pour `helm`) ;
- l'enregistrement d'un extracteur de diagramme (`harness/cmd/harness/diagram.go`).

Seule une phrase de `repo-stack` (ligne 33) en parle.

## Objectifs

- Un catalogue unique, en Go, est la source de vérité des outils. Une entrée = identifiant, nature (`stack` ou `transverse`), règle de détection, besoins `[tests.*]` exigés, dépendances requises (outils d'exécution et de test), skill, et, pour une pile, image (Dockerfile) et extracteur de diagramme.
- `stack.toml` déclare `tools = [...]` dans `[project]`. L'audit `harness local tooling` :
  - refuse un outil détecté absent de la liste ;
  - refuse un identifiant inconnu ;
  - exige les besoins de chaque outil listé, détecté ou ajouté à la main ;
  - exige que les dépendances de chaque outil listé soient déclarées dans le dépôt (outil mise, paquet du projet ou tâche d'installation, voir Précisions).
- `harness local tools --repo <dir>` imprime les outils détectés, une ligne par outil : c'est ce que `repo-init` écrit dans `tools`.
- `layout.Detect`, `Required`, `Coherence`, la validation de la déclaration et le registre des extracteurs de diagramme lisent le catalogue au lieu de listes et de conditions codées en dur.
- Un test du harnais échoue quand une entrée de catalogue n'a pas son skill (`claude/skills/<skill>/SKILL.md`), ou quand une entrée `stack` n'a pas sa ligne dans la table de `repo-stack`.
- Un skill `add-harness-tool` décrit la marche à suivre pour ajouter un outil ; `repo-stack` y renvoie à la place de sa phrase de la ligne 33.
- Le comportement de l'audit est inchangé pour `go` et `python` (`unit`, `architecture`, `acceptance`, `mutation`). `docker` et `helm` sont durcis, à la demande de l'utilisateur : `docker` exige `vuln`, `secrets` et `acceptance` ; `helm` exige `unit`, `mutation`, `architecture` et `sast` (voir Précisions).
- Une commande `harness k8s pss --level restricted` applique aux manifestes rendus le code d'admission officiel de Kubernetes (`k8s.io/pod-security-admission`) : aucune règle de sécurité des pods n'est maintenue à la main.

## Non-objectifs

- Les entrées HTMX, Lighthouse et axe-core : projet suivant. Elles seront les premiers ajouts faits en suivant `add-harness-tool`, ce qui éprouve le skill sur trois cas réels.
- Un catalogue en fichier de données (option 3 écartée, voir Approches).
- La migration des autres dépôts de l'utilisateur : chaque dépôt la fait par une MR `chore(tooling)`, la voie que l'audit ouvre déjà quand il rend `ERROR` (`repo-init`, « An audit error (exit 2) … `chore(tooling)` and `docs` commits pass »).

## Anti-objectifs

- Une liste d'outils que le harnais ne fait pas respecter : un outil listé sans ses besoins ou sans ses dépendances rend l'audit `FAIL`.
- Une règle de détection hors du code testé par mutation.
- Une compatibilité silencieuse avec l'ancien format : `languages` ou `packages` dans `stack.toml` donnent `ERROR` avec la ligne `tools = [...]` à écrire, jamais une conversion implicite.

## Approches

1. **Catalogue unique en Go dans le harnais** : retenue par l'utilisateur. Une seule source pour la détection, les besoins, la cohérence et le skill ; la mutation protège les règles. Coût : une refonte de `tooling` et de `layout` avant HTMX.
2. **Garder la dispersion et ajouter un test de cohérence** : moins de travail tout de suite, mais chaque outil transverse demande du code ad hoc dans `Required`, et la règle « détection ⇒ besoins » reste éclatée.
3. **Catalogue en fichier TOML lu par le harnais** : on ajoute un outil sans toucher au Go, mais les règles de détection deviennent un mini-langage dans un fichier, moins bien protégé par la mutation que du code. Contraire au déterminisme demandé.

## Conception

### Catalogue

Le package `harness/internal/domain/catalog` est pur (bibliothèque standard seulement). Il expose :
- `type Kind string`, avec `Stack` et `Transverse` ;
- `type Inputs struct`, les faits du dossier jugé : fichiers présents, plus `exposes` et `layout` de la déclaration. Ainsi une règle peut dépendre d'une déclaration, comme `exposes = ["ui"]` pour Lighthouse plus tard ;
- `type Tool struct { ID string; Kind Kind; Detect func(Inputs) bool; Needs []string; Requires []Requirement; Skill string; Diagram bool }` (voir Précisions pour `Requirement`) ;
- `func All() []Tool` dans un ordre fixe, `func Lookup(id string) (Tool, bool)` et `func Detected(in Inputs) []Tool`.

Les entrées initiales reprennent exactement les règles actuelles :

| ID | Nature | Détection | Besoins | Skill | Diagramme |
|---|---|---|---|---|---|
| `go` | stack | `go.mod` et un dossier `cmd/` ou `internal/` | unit, architecture, acceptance, mutation | `stack-go-app` | oui |
| `python` | stack | `pyproject.toml` et un dossier `src/` | unit, architecture, acceptance, mutation | `stack-py-app` | oui |
| `docker` | transverse | `Dockerfile` | vuln, secrets, acceptance | `docker-build-strategies` | non |
| `helm` | transverse | `Chart.yaml` | unit, mutation, architecture, sast | `helm-chart-authoring` | non |

Les dépendances de chaque entrée sont fixées dans Précisions.

Les besoins `[tests.*]` restent la liste fermée actuelle (`declaration.go:31`). Un outil transverse futur qui demande un besoin nouveau ajoute ce besoin à cette liste.

### `stack.toml`

```toml
[project]
tools   = ["go", "docker"]
layout  = "single"
exposes = []
```

- `languages` et `packages` disparaissent. Leur présence donne `ERROR` avec un message qui donne la ligne `tools = [...]` équivalente : les valeurs `go` et `python` de `languages`, `docker` et `helm` de `packages`.
- `tools` absent donne `MISSING tools` (FAIL), avec la liste détectée.
- Un identifiant inconnu donne `ERROR` (exit 2), comme les autres valeurs fermées aujourd'hui.

### Besoins par outil (décision de l'utilisateur, 2026-12-04, après essai sur neon-drifters)

Un besoin partagé entre outils laissait le `vuln` de `docker` rempli par `govulncheck`, et le `unit` de `helm` par les tests Go (essai sur neon-drifters). Chaque besoin est donc déclaré sous l'outil qui l'exige :

```toml
[tests.go.unit]
task = "test:go"
tool = "gotestsum"

[tests.docker.vuln]
task = "test:image"

[exceptions.helm]
sast = "raison"
```

- Chaque outil listé doit avoir chacun de ses `Needs` sous `[tests.<outil>.<besoin>]`, avec la règle actuelle : la tâche existe et `check` (ou un hook) l'atteint. Une ligne d'audit nomme l'outil et le besoin : `MISSING <outil>/<besoin>: <détail>`.
- Une même tâche peut remplir les besoins de deux outils ; elle est alors écrite sous chacun.
- Les besoins facultatifs (`api`, `ui`, `load`, `dast`, `deadcode`, et tout besoin hors des `Needs` de l'outil) peuvent figurer sous n'importe quel outil listé ; ils doivent alors nommer une tâche existante.
- `[tests.<outil>...]` pour un outil absent de `tools`, ou un besoin hors de la liste fermée, donne `ERROR`.
- Les exceptions passent sous l'outil : `[exceptions.<outil>] <besoin> = "<raison>"` ; une raison vide donne `ERROR`, comme aujourd'hui.
- L'ancien format, `[tests.<besoin>]` (une table de besoin directement sous `tests`) ou `[exceptions] <besoin> = ...`, donne `ERROR` avec la liste des clés à écrire : pour chaque outil listé, dans l'ordre de `tools`, `[tests.<outil>.<besoin>]` pour chacun de ses `Needs`.

### La CI lance `check` (décision de l'utilisateur, 2026-12-04)

`check` dépend de `setup` (le cache de la CI rend `setup` bon marché). Rien ne vérifiait que la CI lance `check` : neon-drifters lance `lint`, `test` et `build` séparément. Nouvelle exigence de l'audit, à la racine :

- Un fichier suivi par git, `.github/workflows/*.yml` (ou `.yaml`) ou `.gitlab-ci.yml`, lu en YAML, a une étape qui lance `mise run check` : une ligne d'un `run:` (GitHub, `jobs.<job>.steps[].run`) ou d'un `script:` (GitLab, `<job>.script`, chaîne ou liste) dont la commande est `mise run check`, avec ou sans arguments après.
- Sinon : `MISSING ci: no CI step runs mise run check` (FAIL).
- Une CI faite d'`include:` seuls ne se lit pas : elle passe par une exception motivée, `[exceptions.ci] check = "<raison>"`.

### Audit `harness local tooling`

- `Coherence` devient : pour chaque outil détecté (`catalog.Detected`) absent de `tools`, une ligne `MISSING tool <id>: detected by <règle>`.
- Les besoins exigés sont, pour chaque outil listé, ses `Needs`, jugés sous `[tests.<outil>.<besoin>]` (section « Besoins par outil ») ; le rapport garde l'ordre fixe des besoins, puis l'ordre de `tools`. `Required` disparaît.
- Pour chaque outil listé, chaque dépendance non déclarée donne `MISSING dependency <name> (<source>, for <id>)`.
- Le reste de l'audit (socle, monorepo, exceptions, `shell-guard`) ne change pas.

### Consommateurs

- `layout.Detect` rend une ligne par outil `stack` détecté (son `Skill`), `image=yes` quand `docker` est détecté. Sa sortie (`harness local stack`) est inchangée.
- `harness diagram` choisit ses extracteurs parmi les outils `stack` détectés qui ont `Diagram = true`. La correspondance identifiant → extracteur est câblée dans `cmd/harness`.
- `harness local tools --repo <dir>` imprime les identifiants détectés, un par ligne, dans l'ordre du catalogue ; exit 0.

### Cohérence catalogue ↔ skills

`harness local catalog --repo <racine du dépôt harnais>` imprime une ligne par entrée : `<id> kind=<kind> skill=<skill> needs=<a,b> diagram=<yes|no>`. Elle rend `FAIL` (exit 1) quand :
- `claude/skills/<skill>/SKILL.md` n'existe pas sous `--repo` ;
- une entrée `stack` n'a pas, dans la table de `claude/skills/repo-stack/SKILL.md`, une ligne qui nomme son skill.

`mise run check` du dépôt harnais la lance, si bien qu'une entrée incomplète rend la CI rouge.

### Skill `add-harness-tool`

Il s'applique à tout ajout d'outil, pile ou transverse. Il dit dans l'ordre :
1. Le cadrage (brainstorming et spec) ; ajouter un outil est une décision d'architecture, donc un ADR.
2. L'entrée de catalogue : règle de détection, besoins, dépendances (outils d'exécution et de test, avec leur source), skill, diagramme.
3. Le skill de l'outil, qui dit quelles tâches mise et quels tests remplissent chaque besoin.
4. Pour une pile : sa ligne dans la table de `repo-stack` et son extracteur de diagramme.
5. Les critères d'acceptation : détection, besoins exigés, dépendances exigées.
6. La migration des dépôts concernés : `harness local tools`, puis une MR `chore(tooling)`.

La phrase de `repo-stack` (ligne 33) renvoie vers ce skill.

### Durcissement de `docker` (demande de l'utilisateur)

| Besoin | Rempli par | Échoue quand |
|---|---|---|
| `vuln` | `trivy image --exit-code 1 --severity HIGH,CRITICAL --ignore-unfixed <image>` | une vulnérabilité HIGH ou CRITICAL corrigeable est dans l'image |
| `secrets` | `trivy image --scanners secret --exit-code 1 <image>` et `trivy config --exit-code 1 <Dockerfile>` | un secret est dans l'image, ou le Dockerfile a une erreur de configuration |
| `acceptance` | `test:container`, qui lance l'image construite | le processus tourne en root, ou le conteneur ne démarre pas et ne répond pas avec un système de fichiers racine en lecture seule (règles de `dockerfile-restricted`) |

`dockle` est écarté : il n'est plus maintenu (utilisateur). Les skills `docker-build-strategies` et `dockerfile-restricted` disent quelle tâche remplit chaque besoin. Les dépôts qui ont un `Dockerfile` passent en `FAIL` jusqu'à ce que leur MR `chore(tooling)` branche ces trois besoins : c'est voulu.

### Durcissement de `helm` (demande de l'utilisateur)

| Besoin | Rempli par | Échoue quand |
|---|---|---|
| `unit` | `test:helm` : `helm unittest` sur chaque chart | une suite helm-unittest échoue |
| `mutation` | `mutation:helm:<chart>` (helm-mutation-test) | un mutant du chart survit |
| `architecture` | `lint:k8s` sur chaque rendu : `helm lint --strict`, `kubeconform -strict`, `harness k8s pss --level restricted` | un manifeste sort du schéma Kubernetes, ou un pod viole le niveau « restricted » |
| `sast` | `trivy config` sur le rendu du chart | une erreur de configuration Kubernetes connue de trivy |

`helm-schema` et `helm-docs` régénèrent `values.schema.json` et la doc du chart, dont la sortie est commitée (`helm-render-diff-check`).

**Pourquoi la bibliothèque Kubernetes, et pas conftest ou Kyverno** :
- conftest n'embarque aucune politique. `claude/skills/k8s-restricted/policy/pss-restricted.rego` est un fichier écrit par nous, qu'il faudrait maintenir ; l'utilisateur refuse de maintenir des règles.
- Kyverno 1.20 refuse les anciennes politiques (`ClusterPolicy`) qui portaient `validate.podSecurity` (essai du 2026-12-04 avec Kyverno v1.20.0 : « Kyverno v1.20 removed execution of legacy kyverno.io policy types »). Les politiques CEL de `kyverno/policies` divergent de Kubernetes sur 14 contrôles sur 19 (kyverno/policies#1537, ouvert) ; par exemple, un pod sans seccomp y passe.

**`harness k8s pss`** :
- Il lit un flux YAML de plusieurs documents (sortie de `helm template` ou `kustomize build`), depuis un fichier ou l'entrée standard.
- Pour chaque objet qui porte un pod (`Pod`, `Deployment`, `StatefulSet`, `DaemonSet`, `ReplicaSet`, `Job`, `CronJob`), il applique `policy.NewEvaluator(policy.DefaultChecks(), nil)` au niveau demandé, en version `latest`.
- Sortie : une ligne `DENY <Kind>/<name>: <détail>` par objet refusé (exit 1), ou `PASS` (exit 0). Un document illisible donne `ERROR` (exit 2).
- Renovate met la bibliothèque à jour avec Kubernetes, par le `go.mod` du harnais.

**Essai** (2026-12-04, `k8s.io/pod-security-admission` v0.37.3, niveau « restricted ») :
- un Deployment sans `allowPrivilegeEscalation: false` est refusé (`allowPrivilegeEscalation != false (container "web" must set securityContext.allowPrivilegeEscalation=false)`) ;
- le même avec le champ ajouté est accepté ;
- un pod sans seccomp est refusé (`seccompProfile (… must set securityContext.seccompProfile.type to "RuntimeDefault" or "Localhost")`).

Le skill `k8s-restricted` remplace conftest par `harness k8s pss`, et `policy/pss-restricted.rego` est supprimé. Les dépôts de charts passent en `FAIL` jusqu'à leur MR `chore(tooling)` : c'est voulu.

### Gabarits et skills de `repo-tooling`

`repo-tooling` dit que `setup` installe toutes les dépendances hors mise et que `check` en dépend. Son gabarit `templates/mise-tasks/setup` garde `prek install`, et la composition de `check` ajoute `setup`. Le skill de chaque outil qui a des dépendances `setup` donne sa ligne d'installation idempotente.

### Migration de ce dépôt

Le `stack.toml` de ce dépôt (`languages = ["go"]`) devient `tools = [...]`, tel que `harness local tools --repo .` le rend, dans le même stack.

### Précisions (choix de l'orchestrateur, issus de la relecture du constructeur)

- **Dépendances exigées par entrée** : outils d'exécution et outils de test. Elles sont relevées dans la table « Stack | Tools » de `repo-tooling` et dans ses gabarits. Chacune a une source, la règle de `repo-tooling` (« Every dependency of a repo is declared in the repo ») : un outil mise, un paquet du manifeste du projet, ou une installation faite par la tâche `setup`.

  **Tâche `setup`, demande de l'utilisateur** : `mise run setup` installe toutes les dépendances hors mise (paquets du projet, plugins, navigateurs…), en plus de `prek install`. `check` dépend de `setup`, si bien qu'une machine neuve comme la CI installe tout par le même chemin, sans étape à part. Chaque installation est idempotente (« déjà fait, on passe »), ce qui reste du bash selon la règle des scripts.

  | Entrée | Outils mise (`[tools]`) | Paquets du projet | Installés par `setup` |
  |---|---|---|---|
  | `go` | `go`, `gotestsum`, `golangci-lint`, `gremlins` | — | — |
  | `python` | `uv`, `ruff`, `ty` | `pytest`, `pytest-gremlins` (dans `[dependency-groups]` de `pyproject.toml`, avec `uv.lock` suivi) | les paquets du projet (`uv sync --frozen`) |
  | `docker` | `hadolint`, `trivy` | — | — |
  | `helm` | `helm`, `kubeconform`, `trivy`, `helm-mutation-test`, `helm-schema`, `helm-docs` | — | `helm-unittest` (plugin Helm absent du registre mise, installé dans le dépôt : `HELM_PLUGINS = "{{config_root}}/.helm/plugins"`) |

  Le champ `Requires []Requirement` du `Tool` porte ces dépendances, avec `Requirement{Source, Name}` et `Source` parmi `mise`, `pyproject`, `setup`. Une dépendance `setup` est installée quand le fichier de la tâche `setup`, ou d'une tâche dont `setup` dépend, sous `mise-tasks/`, la nomme avec sa commande d'installation (`uv sync`, `helm plugin install … helm-unittest`). L'audit donne `MISSING dependency <name> (<source>, for <id>)`. Pour la source `mise`, un outil est déclaré quand une clé `[tools]` d'une configuration mise suivie par git du dossier jugé (racine, ou service en monorepo) le nomme. La comparaison porte sur le nom qui suit le préfixe de backend et le `owner/` (`"github:go-gremlins/gremlins"` vaut `gremlins`), comme le contrôle d'outils existant du socle (`tooling/socle.go`). Une version épinglée ou non compte pareil : l'épinglage reste l'affaire de `repo-tooling`.
- **Ce dépôt** : son Go est dans `harness/`, sans `go.mod` à la racine. La détection ne trouve donc rien à la racine. `tools = ["go"]` y est un ajout manuel, exactement ce que la spec permet ; la migration écrit `tools = ["go"]`. Ses outils mise (`.config/mise.toml`) déclarent déjà `go`, `golangci-lint`, `gotestsum` et `gremlins`.
- **Monorepo** : chaque dossier jugé (la racine et chaque dossier de `config_roots`) a son `stack.toml` et liste les outils détectés chez lui ; la détection d'un dossier ignore les dossiers de `config_roots` qu'il contient. L'audit juge pour chaque dossier ses outils, ses besoins et leurs dépendances ; un outil mise compte quand la configuration mise du dossier ou d'un dossier parent le déclare (mise en hérite). `setup` est jugé à la racine. `harness local tools` imprime l'union des dossiers, dans l'ordre du catalogue.
- **Ancien format** :
  - la présence de `languages` ou de `packages`, même vides, donne `ERROR` ; c'est le cas de ce dépôt (`packages = []`) ;
  - la traduction liste les valeurs de `languages` puis celles de `packages`, dans leur ordre ;
  - `ERROR` (exit 2) l'emporte sur tout `FAIL`.
- **`tools`** :
  - `tools = []` est valide quand rien n'est détecté ;
  - un outil listé mais non détecté n'est pas une erreur, c'est l'ajout manuel ;
  - la tâche `setup` doit exister et être atteinte par `check` (une ligne du socle), sinon `MISSING setup`.
  - un doublon donne `ERROR` ;
  - l'ordre des besoins dans le rapport reste l'ordre fixe actuel, quel que soit l'ordre de `tools`.
- **Table de `repo-stack`** : une ligne compte quand elle commence par `|`, se trouve dans la section `## Detect` et contient le skill entre backticks.
- **`harness local catalog`** : sans `claude/skills/` sous `--repo`, exit 2 `ERROR`. Une tâche `lint:catalog` (fichier `mise-tasks/lint/catalog`, ADR 0006) la lance avec `--repo` à la racine du dépôt, et `check` l'atteint.
- **Diagramme** : le comportement de `harness diagram` ne change pas. Qu'une entrée `Diagram = true` ait bien un extracteur câblé est vérifié par un test unitaire de `cmd/harness`, pas à l'exécution.

### Laissé au constructeur

- Les noms internes et le découpage (par exemple un fichier par entrée de catalogue).
- Le format exact des messages, tant qu'ils nomment l'outil, la règle ou le besoin en cause.

## Critères d'acceptation

### CAT-001 — Un outil détecté absent de `tools` fait échouer l'audit
- **Étant donné** un dépôt Go (`go.mod`, `internal/`) avec un `Dockerfile`, dont le `stack.toml` déclare `tools = ["go"]` et dont les besoins de `go` sont tous branchés
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1 et la dernière ligne est `FAIL`
  - une ligne `MISSING` nomme l'outil `docker`
- **Frontière** : binaire `harness`

### CAT-002 — Un outil ajouté à la main impose ses besoins
- **Étant donné** un dépôt sans `Chart.yaml`, dont le `stack.toml` déclare `tools = ["helm"]` sans `[tests.unit]` ni `[tests.mutation]`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme le besoin `unit`
  - une ligne `MISSING` nomme le besoin `mutation`
- **Frontière** : binaire `harness`

### CAT-003 — L'ancien format est refusé avec sa traduction
- **Étant donné** un `stack.toml` qui déclare `languages = ["go"]` et `packages = ["docker"]`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 2 et la sortie contient `ERROR`
  - la sortie contient `tools = ["go", "docker"]`
- **Frontière** : binaire `harness`

### CAT-004 — Identifiant inconnu
- **Étant donné** un `stack.toml` qui déclare `tools = ["cobol"]`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors** le code de sortie est 2 et la sortie nomme `cobol`
- **Frontière** : binaire `harness`

### CAT-005 — Les outils détectés sont listés
- **Étant donné** un dossier avec `go.mod`, `internal/` et un `Dockerfile`
- **Quand** `harness local tools --repo .` est lancé
- **Alors**
  - le code de sortie est 0
  - la sortie est exactement les lignes `go` puis `docker`
- **Frontière** : binaire `harness`

### CAT-006 — Comportement préservé pour un dépôt Go complet
- **Étant donné** un dépôt Go dont le `stack.toml` déclare `tools = ["go"]` et branche `unit`, `architecture`, `acceptance` et `mutation` sur des tâches atteintes par `check`, avec les dépendances de `go` déclarées
- **Quand** `harness local tooling --repo .` est lancé
- **Alors** le code de sortie est 0 et la dernière ligne est `PASS`
- **Frontière** : binaire `harness`

### CAT-007 — Un outil listé sans ses dépendances fait échouer l'audit
- **Étant donné** le dépôt de CAT-006 dont la configuration mise suivie ne déclare pas `gremlins`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme `gremlins` et l'outil `go`
- **Frontière** : binaire `harness`

### CAT-010 — Les dépendances de test d'un projet Python sont exigées
- **Étant donné** un dépôt Python (`pyproject.toml`, `src/`) dont le `stack.toml` déclare `tools = ["python"]`, dont la configuration mise déclare `uv`, `ruff` et `ty`, et dont `pyproject.toml` n'a pas `pytest-gremlins` dans `[dependency-groups]`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme `pytest-gremlins` et l'outil `python`
- **Frontière** : binaire `harness`

### CAT-011 — Une dépendance installée par une tâche est exigée
- **Étant donné** un dépôt dont le `stack.toml` déclare `tools = ["helm"]`, avec `helm` et `kubeconform` déclarés dans mise, et une tâche `setup` (atteinte par `check`) qui n'installe pas `helm-unittest`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme `helm-unittest` et l'outil `helm`
- **Frontière** : binaire `harness`

### CAT-008 — Catalogue et skills restent alignés
- **Étant donné** le dépôt harnais
- **Quand** `harness local catalog --repo <racine>` est lancé
- **Alors**
  - le code de sortie est 0
  - une ligne par entrée nomme `go`, `python`, `docker` et `helm`, chacune avec son skill
- **Et étant donné** une copie du dépôt où `claude/skills/stack-go-app/SKILL.md` est supprimé
- **Alors** le code de sortie est 1 et la sortie nomme `stack-go-app`
- **Frontière** : binaire `harness`

### CAT-009 — Le skill d'ajout existe et `repo-stack` y renvoie
- **Étant donné** les fichiers `claude/skills/add-harness-tool/SKILL.md` et `claude/skills/repo-stack/SKILL.md`
- **Quand** on les lit
- **Alors**
  - `add-harness-tool` nomme l'entrée de catalogue, le skill de l'outil, la table de `repo-stack`, les critères d'acceptation et `harness local tools`
  - `repo-stack` nomme `add-harness-tool`
- **Frontière** : contenu des fichiers versionnés

### CAT-012 — `setup` installe et `check` l'atteint
- **Étant donné** le dépôt de CAT-006 dont `check` ne dépend pas de `setup`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme `setup`
- **Frontière** : binaire `harness`

### CAT-013 — Un dépôt avec Dockerfile doit brancher le durcissement de l'image
- **Étant donné** un dépôt avec un `Dockerfile`, dont le `stack.toml` déclare `tools = ["docker"]`, avec `hadolint` et `trivy` déclarés dans mise, et sans `[tests.vuln]`, `[tests.secrets]` ni `[tests.acceptance]`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme chacun des besoins `vuln`, `secrets` et `acceptance`
- **Frontière** : binaire `harness`

### CAT-014 — Un dépôt de charts doit brancher le durcissement Helm
- **Étant donné** un dépôt avec un `Chart.yaml`, dont le `stack.toml` déclare `tools = ["helm"]`, dont toutes les dépendances de `helm` sont déclarées, et qui ne branche que `[tests.unit]` et `[tests.mutation]`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme le besoin `architecture`
  - une ligne `MISSING` nomme le besoin `sast`
- **Frontière** : binaire `harness`

### CAT-015 — Le niveau « restricted » est jugé par le code officiel de Kubernetes
- **Étant donné** un flux YAML de deux documents : un Deployment `web` qui pose `runAsNonRoot`, `seccompProfile: RuntimeDefault` et `capabilities.drop: [ALL]` mais pas `allowPrivilegeEscalation: false`, et un Deployment `ok` conforme au niveau « restricted »
- **Quand** `harness k8s pss --level restricted` le lit
- **Alors**
  - le code de sortie est 1
  - une ligne `DENY` nomme `Deployment/web` et `allowPrivilegeEscalation`
  - aucune ligne `DENY` ne nomme `Deployment/ok`
- **Et étant donné** le seul Deployment `ok`
- **Alors** le code de sortie est 0
- **Frontière** : binaire `harness`

### CAT-020 — Un besoin est déclaré sous l'outil qui l'exige

- **Étant donné** un dépôt Go outillé avec `tools = ["go", "docker"]`, dont `[tests.go.vuln]` nomme une tâche atteinte par `check`, sans `[tests.docker.vuln]`
- **Quand** `harness local tooling` l'audite
- **Alors**
  - le code de sortie est 1, la dernière ligne `FAIL`
  - une ligne `MISSING` nomme `docker` et `vuln`
- **Frontière** : binaire `harness`

### CAT-021 — L'ancien format des besoins est refusé avec sa traduction

- **Étant donné** un dépôt avec `tools = ["go"]` et une table `[tests.unit]`
- **Quand** `harness local tooling` l'audite
- **Alors**
  - le code de sortie est 2
  - la sortie contient `[tests.go.unit]`
- **Frontière** : binaire `harness`

### CAT-022 — Un besoin sous un outil non listé est refusé

- **Étant donné** un dépôt avec `tools = ["go"]` et une table `[tests.helm.unit]`
- **Quand** `harness local tooling` l'audite
- **Alors** le code de sortie est 2 et la sortie nomme `helm`
- **Frontière** : binaire `harness`

### CAT-023 — La CI doit lancer `mise run check`

- **Étant donné** un dépôt Go outillé dont le seul workflow GitHub lance `mise run lint` et `mise run test`
- **Quand** `harness local tooling` l'audite
- **Alors**
  - le code de sortie est 1, la dernière ligne `FAIL`
  - une ligne `MISSING` nomme `ci`
- **Et étant donné** le même dépôt dont un `run:` lance `mise run check`
- **Alors** aucune ligne `MISSING` ne nomme `ci`
- **Et étant donné** le même dépôt sans workflow GitHub mais avec un `.gitlab-ci.yml` dont un `script:` lance `mise run check`
- **Alors** aucune ligne `MISSING` ne nomme `ci`
- **Frontière** : binaire `harness`
