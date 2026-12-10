# Outil OpenTofu : le harnais impose l'outillage d'un dépôt d'infrastructure

Date : 2026-12-10. Statut : proposé. Prolonge `2026-12-01-outillage-impose-design.md` et l'ADR `docs/adr/0008-un-catalogue-go-unique-decrit-les-outils-du-harnais.md`. Procédure : skill `add-harness-tool`. ADR : `docs/adr/0011-opentofu-entre-au-catalogue-et-architecture-est-reserve-aux-piles.md`, dans cette merge request (étape 1 de `add-harness-tool`).

## Intention

Le catalogue (`harness/internal/domain/catalog/catalog.go`) connaît quatre outils : `go`, `python`, `docker`, `helm`. Un dépôt OpenTofu ou Terraform n'en déclenche aucun : `repo-stack` le classe `stack=none` et « n'impose rien » (`claude/skills/repo-stack/SKILL.md:30`).

Les règles existent pourtant, mais en texte seulement :

- `repo-tooling` donne les outils de la pile (`claude/skills/repo-tooling/SKILL.md:64`) : `tofu fmt -check`, `tofu validate`, tflint, `trivy config` ;
- `opentofu-local` donne les tâches `lint:tofu` et `test:tofu`, les tests `tofu test` avec `mock_provider`, et l'épinglage de `opentofu`, `tflint` et `trivy`.

C'est exactement ce que `2026-12-01-outillage-impose-design.md` a écarté : « c'est encore le skill qui décide d'obéir ». Pour un chart Helm, l'audit exige des besoins, des outils épinglés et leur branchement ; pour un dépôt d'infrastructure, rien ne vérifie, et un agent peut livrer sans lint, sans scan de sécurité, sans test.

On veut qu'un dépôt qui contient du code OpenTofu soit traité comme un dépôt qui contient un chart : l'outil est détecté, ses besoins sont exigés, ses dépendances vérifiées, et `tooling-guard` refuse tout commit autre que d'outillage tant que l'audit échoue.

## Objectifs

- Une entrée `opentofu` dans le catalogue, détectée par la présence de code OpenTofu ou Terraform.
- Des besoins exigés nommés par leur rôle, remplis par les tâches que `opentofu-local` décrit déjà : `unit` et `sast`. Le lint (fmt, validate, tflint) est du socle, pas un besoin.
- La même confusion corrigée pour Helm : `architecture` y nomme aujourd'hui du lint et une politique de sécurité (voir « Correction de l'entrée Helm »).
- Un invariant du catalogue, pour que la confusion ne revienne pas avec la prochaine entrée : seule une pile de code (`Kind: Stack`) exige `architecture` (voir « Invariant : `architecture` est réservé aux piles »).
- Des dépendances vérifiées : `opentofu`, `tflint` et `trivy` épinglés dans `[tools]`, les plugins tflint installés par `setup`.
- Le skill `opentofu-local` gagne la table « besoin, tâche, quand elle échoue », sur le modèle de `helm-chart-authoring`.
- `harness local catalog --repo .` passe : catalogue et skills d'accord.

## Non-objectifs

- La mutation : il n'existe pas d'outil de mutation standard pour OpenTofu. Le besoin `mutation` n'est pas exigé (`repo-tooling` le dit déjà : « a repo with no Mutation fragment, such as OpenTofu or Ansible, leaves `mutation` out of it »).
- L'acceptation sur un plan réel (`tofu plan` contre un fournisseur, pytest sur `tofu show -json`) : elle demande des identifiants et du réseau, donc un appel potentiellement payant, interdit à `check lite` et `check normal` (`2026-12-09-niveaux-de-check-design.md`). Elle reste possible, déclarée par le dépôt, non exigée.
- Le binaire `terraform` : le harnais suit `opentofu-local` (« use `tofu`, never `terraform` »). Un dépôt Terraform est détecté de la même façon et reçoit les mêmes exigences ; sa migration vers `tofu` est un `chore(tooling)`.
- Terramate : il génère du code OpenTofu, ce sont les fichiers `.tf` générés qui portent les contrôles de cette entrée. Ce que Terramate ajoute (le code généré est à jour) est une question ouverte, hors de cette spec.
- Ansible, Pulumi, CloudFormation : chacun son entrée, s'il vient un jour.
- Les diagrammes de changement : `Diagram` reste faux, comme pour Helm (pas d'extracteur pour HCL).

## Anti-objectifs

- Un dépôt d'infrastructure qui passe l'audit sans aucun contrôle de sécurité de sa configuration.
- Une détection qui manque le dépôt qu'on veut justement attraper : un dépôt ancien, sans `.terraform.lock.hcl` commité, sans `mise.toml`.
- Une détection qui se déclenche sur un dépôt applicatif qui n'a qu'un fichier `.tf` de test ou d'exemple perdu dans `testdata/`.
- Un besoin exigé que rien ne peut remplir sans identifiants cloud.

## Faits établis

- `opentofu-local` (`claude/skills/opentofu-local/SKILL.md`) a vérifié avec tofu 1.13.1 : `tofu test` avec `mock_provider` tourne sans identifiants ni réseau ; un `condition` faux sort en échec ; `-json-into=.tdd/tofu.json` garde la sortie humaine et écrit les événements JSON ; `tofu test` n'a pas d'option JUnit.
- Les tâches attendues sont déjà nommées : `lint:tofu` (`tofu fmt -check -recursive`, `tofu init -backend=false` puis `tofu validate`, `tflint --recursive`, `trivy config --severity HIGH,CRITICAL --exit-code 1 .`) et `test:tofu`.
- `tflint --init` télécharge les plugins de règles déclarés dans `.tflint.hcl` : c'est une installation hors mise, donc une dépendance `Setup`.
- tfsec est intégré à Trivy (`trivy config`) ; `trivy` est déjà une dépendance des entrées `docker` et `helm`.
- La détection actuelle sait dire « ce chemin existe » (`Has`) et « un fichier de ce nom existe à n'importe quelle profondeur » (`Named`, `fsys.Files.HasNamed`, `.git` exclu). Elle ne sait pas chercher par extension.

## Conception

### L'entrée du catalogue

| Champ | Valeur |
|---|---|
| `ID` | `opentofu` |
| `Kind` | `Transverse`, comme `helm` : ce n'est pas une pile applicative, et un dépôt Go peut porter son infrastructure à côté |
| `Rule` | `*.tf files outside testdata/, examples/ and .terraform/` |
| `Detect` | un fichier `*.tf` sous le dossier jugé, hors des dossiers exclus |
| `Needs` | `unit`, `sast` |
| `Requires` | `mise("opentofu", "tflint", "trivy")`, plus `{Source: Setup, Name: "tflint plugins", Install: "tflint --init"}` |
| `Skill` | `opentofu-local` |
| `Diagram`, `Image` | faux |

### Les besoins, et la tâche qui remplit chacun

Sur le modèle de la table de `helm-chart-authoring` :

| Besoin | Tâche | Échoue quand |
|---|---|---|
| `unit` | `test:tofu` : `tofu test` sur chaque module qui a des `*.tftest.hcl`, `mock_provider` pour les fournisseurs | une assertion d'un `run` échoue |
| `sast` | `lint:tofu:sec` : `trivy config --severity HIGH,CRITICAL --exit-code 1 .` | une erreur de configuration de sécurité connue de Trivy, non justifiée dans `.trivyignore` |

### Le lint n'est pas un besoin

`tofu fmt -check -recursive`, `tofu validate` et `tflint --recursive` sont du lint : la tâche `lint:tofu`, avec son hook prek local, jouée par `mise run lint`, `check lite` et `check full`, comme `lint:go` ou `lint:docker` (`repo-tooling`). Le lint fait partie du socle, il ne se déclare pas sous `[tests.*]`. C'est déjà le cas de l'entrée `docker` : hadolint est une dépendance (`Requires`), aucun besoin « lint » n'est exigé. `tflint` est de même une dépendance : l'audit vérifie qu'il est épinglé.

`architecture` n'est pas exigé. Pour Go et Python, il nomme une vraie règle de structure : les couches hexagonales ne se mélangent pas. En OpenTofu, son équivalent honnête serait une règle sur les modules (un module enfant ne déclare ni fournisseur ni backend, un module racine ne fait que composer des modules, pas de `terraform_remote_state` entre périmètres) ; aucun cas réel ne le demande aujourd'hui (question ouverte 2).

`sast` est rempli par une tâche à part (`lint:tofu:sec`), pour que le résumé de `check` dise si c'est le format ou la sécurité qui a échoué. `trivy config` sort donc de `lint:tofu` dans `opentofu-local` (`claude/skills/opentofu-local/SKILL.md:71` l'y met aujourd'hui).

Chaque tâche de besoin est dans `CHECK_TASKS`, avec des `sources` qui couvrent `**/*.tf`, `**/*.tftest.hcl`, `**/*.tfvars`, `.tflint.hcl` et `.trivyignore` (`2026-12-09-niveaux-de-check-design.md`, ligne `check tasks` de l'audit).

### La détection

Option retenue (relecture du 2026-12-10) : chercher un fichier d'extension `.tf`, à n'importe quelle profondeur, hors `.git/`, `.terraform/`, `testdata/` et `examples/`.

- `Inputs` gagne une fonction `HasExt(ext string) bool`, que `InDir` construit comme `Named`. La liste des dossiers exclus est fixe, dans le domaine (`catalog`), pas déclarée dans `stack.toml`.
- Les deux sources de fichiers la fournissent, comme `Named` aujourd'hui : `harness local tools` par `fsys.Files.HasExt` (méthode testée comme `HasNamed`, et ajoutée à l'interface de `internal/app/local/local.go`) ; l'audit (`harness local tooling`) sur les fichiers suivis par git (`internal/app/tooling/audit.go`, à côté de `named`). `internal/domain/layout/layout.go`, qui passe aujourd'hui un `named` toujours faux, passe de même un `HasExt` toujours faux.
- `.terraform/` est exclu : c'est le cache de `tofu init`, il contient des modules téléchargés.
- `testdata/` et `examples/` sont exclus : un dépôt applicatif ou un module peuvent y garder des `.tf` qui ne sont pas l'infrastructure du dépôt.

Options écartées :

1. Détecter par `.terraform.lock.hcl` (`Named`, aucun code nouveau). Écartée : un dépôt ancien, sans fichier de verrou commité, est justement celui qu'il faut attraper ; et un module réutilisable n'a souvent pas de verrou.
2. Détecter par `versions.tf` ou `main.tf`. Écartée : conventions de nommage, pas des faits.

### Le skill `opentofu-local`

- Une section `## Harness` avec la table des besoins ci-dessus, la ligne `[tests.opentofu.<besoin>]` de `stack.toml` pour chacun, et la ligne idempotente de `setup` : `tflint --init`, sautée quand les plugins sont présents.
- Les tâches écrivent dans `$CHECK_REPORT_DIR` quand il est défini (`2026-12-10-resume-de-check-design.md`) : `tofu test` n'a pas de JUnit, la suite reste au niveau suite et le résumé cite la fin de sa sortie. Une conversion de `.tdd/tofu.json` en JUnit est une suite possible, hors de cette spec.
- `repo-stack` : la phrase « Infrastructure-as-code repos (charts, OpenTofu, Ansible) follow their own skills » devient vraie par l'audit et non par le texte ; elle renvoie à `harness local tools`.

### `stack.toml` d'un dépôt OpenTofu

```toml
[project]
tools  = ["opentofu"]
layout = "single"

[tests.opentofu.unit]
task = "test:tofu"
tool = "tofu test"

[tests.opentofu.sast]
task = "lint:tofu:sec"
tool = "trivy"
```

### Migration

Étape 6 de `add-harness-tool`, dans chaque dépôt concerné : `harness local tools --repo .` liste `opentofu`, la liste va dans `tools` de `stack.toml`, puis `harness local tooling --repo .` et un `chore(tooling)` pour ce qui manque. Premier dépôt pilote : `homelab`.

Conséquence attendue : tout dépôt d'infrastructure déjà travaillé avec le harnais échoue à l'audit jusqu'à son `chore(tooling)`, et `tooling-guard` y bloque les commits de fonctionnalité d'ici là, comme pour toute règle ajoutée.

## Correction de l'entrée Helm

Même confusion, déjà en place : l'entrée `helm` exige `architecture` (`harness/internal/domain/catalog/catalog.go:117`), rempli par `lint:k8s` (`claude/skills/helm-chart-authoring/SKILL.md:77`) : `helm lint --strict`, `kubeconform -strict` et `harness k8s pss --level restricted`. Les deux premiers sont du lint ; le troisième est une politique de sécurité.

Proposé :

- `Needs` de `helm` : `unit`, `mutation`, `sast`. `architecture` n'est plus exigé.
- `helm lint --strict` et `kubeconform -strict` restent dans `lint:k8s`, du socle, joué par prek.
- `harness k8s pss --level restricted` rejoint `trivy config` sous `sast` : les deux disent qu'un rendu viole une règle de sécurité connue. La table de `helm-chart-authoring` est mise à jour.
- Les dépôts déjà migrés gardent leur entrée `[tests.helm.architecture]` : une entrée d'un besoin non exigé est encore vérifiée (sa tâche existe) et ne fait pas échouer l'audit (`2026-12-01-outillage-impose-design.md`, « Besoins exigés »). Leur `chore(tooling)` la retire et branche PSS sous `sast`.

Retenue avec cette spec et livrée dans la même merge request que l'entrée `opentofu` (relecture du 2026-12-10) : l'invariant ci-dessous échoue tant que `helm` exige `architecture`.

## Invariant : `architecture` est réservé aux piles

`architecture` a un sens sur du code : des couches qui ne se mélangent pas (hexagonal en Go et en Python, `hexagonal-go`, `hexagonal-py`). Sur de la configuration, des manifestes ou de l'infrastructure (Docker, Helm, OpenTofu, demain Ansible ou Kustomize), ce qu'on vérifie est du lint (socle) ou une règle de sécurité (`sast`). Après la correction Helm, le catalogue respecte déjà cette règle : `go` et `python` exigent `architecture`, `docker`, `helm` et `opentofu` non.

On l'écrit comme un invariant du catalogue :

- une entrée `Transverse` n'a pas `architecture` dans ses `Needs` ;
- le commentaire de `Kind` (`harness/internal/domain/catalog/catalog.go`) et l'étape 2 de `add-harness-tool` le disent, pour que l'auteur de la prochaine entrée le lise avant d'écrire ;
- la preuve est un test unitaire du paquet `catalog`, qui parcourt `All()` et échoue en nommant l'entrée fautive. Le catalogue est compilé dans le binaire : aucune frontière ne peut lui donner une entrée fausse, d'où un test unitaire et pas un critère d'acceptation. La mutation (`mutation:go`) prouve que ce test échoue quand l'invariant casse.

Si un jour une entrée transverse a besoin d'une vraie règle de structure (question ouverte 2 pour OpenTofu), l'invariant se rediscute dans sa spec, avec le cas réel.

## Risques

- **Faux positif de détection** : un dépôt applicatif avec un dossier `deploy/` en OpenTofu reçoit les exigences OpenTofu. C'est voulu (l'infrastructure livrée avec l'application est testée), mais à dire dans le skill.
- **`tflint --init` a besoin du réseau** (téléchargement des plugins depuis GitHub) : même situation que `helm-unittest` et les navigateurs Playwright, installés par `setup`.
- **`tofu validate` sur un module racine demande `tofu init -backend=false`**, donc le téléchargement des fournisseurs : le cache `TF_PLUGIN_CACHE_DIR` de la config globale économise les téléchargements, le dépôt fonctionne sans (`repo-tooling`).
- **`unit` exigé sur un dépôt sans aucun test** : le premier `chore(tooling)` doit écrire au moins un `*.tftest.hcl`. Même règle que pour les autres outils (« a repo with no tests yet: stop and tell the user »).

## Décisions de relecture (2026-12-10)

1. Détection : extension `.tf`, quatre dossiers exclus, liste fixe. Des exclusions configurables viendront avec un faux positif réel.
2. Pas de besoin `architecture` pour OpenTofu : l'invariant l'interdit à toute entrée `Transverse`. Une règle de structure des modules se rediscuterait dans sa propre spec, avec le cas réel.
3. Terramate : hors périmètre (une éventuelle entrée `terramate`, « le code généré est à jour », aura sa spec).
4. `vuln` : non exigé tant qu'aucun outil ne le remplit (`trivy config` ne le couvre pas).
5. Correction Helm : dans cette spec, même merge request.
6. Dépôt pilote : `homelab`.

## Diagramme

Paquets du module `harness` touchés : `catalog` (entrée `opentofu`, `HasExt`, invariant), `fsys` (`HasExt`), `app/local` et `app/tooling` (les deux sources de fichiers), `layout` (le `HasExt` toujours faux). Aucune dépendance nouvelle.

```mermaid
flowchart LR
  cmd["cmd/harness"]
  fsys["internal/adapters/fsys"]
  local["internal/app/local"]
  tooling["internal/app/tooling"]
  layout["internal/domain/layout"]
  catalog["internal/domain/catalog"]
  cmd --> fsys
  cmd --> local
  cmd --> tooling
  cmd --> catalog
  local --> catalog
  local --> layout
  tooling --> catalog
  tooling --> layout
  layout --> catalog
```

## Critères d'acceptation

### TOFU-001 — Un dépôt OpenTofu est détecté
- **Étant donné** un dépôt git jetable qui contient `infra/main.tf`
- **Quand** on lance `harness local tools --repo .`
- **Alors** la sortie liste l'outil `opentofu`
- **Frontière** : `harness local tools` sur un dépôt git jetable

### TOFU-002 — Les `.tf` hors de l'infrastructure du dépôt ne déclenchent rien
- **Étant donné** un dépôt git jetable dont les seuls fichiers `.tf` sont sous `testdata/`, `examples/` ou `.terraform/`
- **Quand** on lance `harness local tools --repo .`
- **Alors** la sortie ne liste pas `opentofu`
- **Frontière** : `harness local tools` sur un dépôt git jetable

### TOFU-003 — Un dépôt OpenTofu non déclaré échoue à l'audit
- **Étant donné** le dépôt de TOFU-001, avec un `stack.toml` dont `tools` ne nomme pas `opentofu`
- **Quand** on lance `harness local tooling --repo .`
- **Alors**
  - la sortie contient une ligne `MISSING declaration: tool opentofu detected by` suivie de la règle
  - la commande sort en échec
- **Frontière** : `harness local tooling` sur un dépôt git jetable

### TOFU-004 — Les besoins exigés sont `unit` et `sast`
- **Étant donné** le dépôt de TOFU-001, dont `stack.toml` déclare `tools = ["opentofu"]` sans aucune entrée `[tests.opentofu.*]`
- **Quand** on lance `harness local tooling --repo .`
- **Alors**
  - la sortie a une ligne `MISSING` pour chacun des besoins `unit` et `sast` de l'outil `opentofu`
  - elle n'en a aucune pour `architecture`, `mutation` ni `acceptance`
- **Frontière** : `harness local tooling` sur un dépôt git jetable

### TOFU-005 — Les dépendances sont exigées
- **Étant donné** le dépôt de TOFU-004, dont `mise.toml` n'épingle ni `opentofu`, ni `tflint`, ni `trivy`, et dont la tâche `setup` ne lance pas `tflint --init`
- **Quand** on lance `harness local tooling --repo .`
- **Alors**
  - la sortie a une ligne `MISSING dependency` pour `opentofu`, pour `tflint` et pour `trivy`, chacune pour l'outil `opentofu`
  - elle a une ligne `MISSING setup` qui nomme les plugins tflint
- **Frontière** : `harness local tooling` sur un dépôt git jetable

### TOFU-006 — Un dépôt OpenTofu outillé passe l'audit
- **Étant donné** un dépôt jetable construit depuis les gabarits de `repo-tooling`, avec `infra/main.tf`, les deux besoins déclarés et branchés dans `CHECK_TASKS`, `lint:tofu` lancé par un hook prek, les trois outils épinglés et `tflint --init` dans `setup`
- **Quand** on lance `harness local tooling --repo .`
- **Alors** la commande sort en succès et sa sortie se termine par `PASS`
- **Frontière** : `harness local tooling` sur un dépôt git jetable

### TOFU-007 — Catalogue et skills sont d'accord
- **Étant donné** ce dépôt, avec l'entrée `opentofu` et le skill `opentofu-local` à jour
- **Quand** on lance `harness local catalog --repo .`
- **Alors** la sortie se termine par `PASS`
- **Frontière** : `harness local catalog` sur ce dépôt

### HELM-001 — Un chart n'a plus à déclarer `architecture`
- **Étant donné** un dépôt jetable construit depuis les gabarits de `repo-tooling`, avec un `Chart.yaml`, outillé pour Helm, dont `stack.toml` déclare `unit`, `mutation` et `sast` de l'outil `helm` et aucune entrée `[tests.helm.architecture]`
- **Quand** on lance `harness local tooling --repo .`
- **Alors**
  - la sortie n'a aucune ligne `MISSING` pour le besoin `architecture`
  - la commande sort en succès et sa sortie se termine par `PASS`
- **Frontière** : `harness local tooling` sur un dépôt git jetable
