# Catalogue des outils — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** un catalogue Go unique décrit chaque outil (pile ou transverse : détection, besoins, dépendances, skill, diagramme). `stack.toml` déclare `tools = [...]` ; l'audit exige les outils détectés, les besoins et les dépendances de chaque outil listé, et `setup` atteint par `check`. `docker` et `helm` sont durcis. `harness k8s pss` applique le code d'admission officiel de Kubernetes. Un skill `add-harness-tool` décrit l'ajout d'un outil.

**Architecture:** nouveau package pur `harness/internal/domain/catalog`, lu par `domain/tooling` (déclaration, besoins, cohérence, dépendances), `domain/layout` (`Detect`) et le câblage des extracteurs de diagramme. Nouvelles sous-commandes `harness local tools`, `harness local catalog`, `harness k8s pss`. La lecture de `stack.toml` (`adapters/stacktoml/reader.go`) passe au nouveau format.

**Tech Stack:** Go (harness), `k8s.io/pod-security-admission`, `k8s.io/api`, `sigs.k8s.io/yaml`, acceptation Go (`harness/acceptance`), skills Markdown.

**Spec:** `docs/superpowers/specs/2026-12-04-catalogue-des-outils-design.md` (CAT-001..CAT-015)

**Base du stack :** `feat/diagram-flow` (sommet du stack diagrammes, #153) ; la tâche 1 cible cette branche.

## Global Constraints

- Verdicts de l'audit inchangés : dernière ligne `PASS` (exit 0), `FAIL` (exit 1), `ERROR` (exit 2) ; `ERROR` l'emporte.
- Entrées du catalogue, ordre fixe : `go`, `python`, `docker`, `helm` ; besoins, dépendances et sources exactement ceux de la spec (tableaux « Catalogue », « Précisions », « Durcissement de `docker` », « Durcissement de `helm` »).
- Sources de dépendance : `mise`, `pyproject`, `setup`. Nom mise comparé après le préfixe de backend et `owner/` (`"github:go-gremlins/gremlins"` vaut `gremlins`).
- `languages` ou `packages` présents (même vides) → `ERROR` contenant la ligne `tools = [...]` traduite (valeurs de `languages` puis de `packages`).
- Identifiant inconnu ou doublon dans `tools` → `ERROR`. `tools = []` valide. Outil listé non détecté : permis.
- Ordre des besoins dans le rapport : l'ordre fixe actuel, indépendant de `tools`.
- Messages : `MISSING tool <id>: detected by <règle>`, `MISSING dependency <name> (<source>, for <id>)`, `MISSING setup`.
- `harness k8s pss --level restricted` : niveau `restricted`, version `latest` ; une ligne `DENY <Kind>/<name>: <détail>` par objet refusé ; exit 1 si un refus, 0 sinon, 2 sur YAML illisible.
- Aucune règle de sécurité des pods écrite à la main ; `policy/pss-restricted.rego` supprimé.
- Un script qui décide est en Go ; les tâches mise restent du bash qui enchaîne.

## Review Focus

1. Ce dépôt après migration : `harness local tooling --repo .` doit rester `PASS` avec `tools = ["go"]` (ajout manuel, Go dans `harness/`). → Task 3, l'implémenteur lance l'audit sur ce dépôt et cite la dernière ligne ; Task 4 de même après `setup`.
2. Rendu Helm multi-documents avec `---` vides et objets sans pod (Service, ConfigMap) : ignorés sans erreur. → Task 5, test `TestNonPodObjectsAndEmptyDocsIgnored`.
3. CronJob : le pod est sous `spec.jobTemplate.spec.template`. → Task 5, test `TestCronJobPodEvaluated`.
4. Monorepo : `tools` = union des détections racine + `config_roots`. → Task 3, test `TestDetectedUnionAcrossConfigRoots`.
5. Outil mise déclaré par un backend avec `owner/` (`"aqua:dadav/helm-schema"`) reconnu comme `helm-schema`. → Task 4, test `TestMiseNameAfterBackendAndOwner`.

---

### Task 1: Spec et ADR

**Criteria:** aucun (docs). La spec est déjà commitée (`docs(spec): catalogue des outils du harnais`).

- [ ] **Step 1:** ADR `docs/adr/0008-un-catalogue-go-unique-decrit-les-outils-du-harnais.md` (skill `adr`, style 0001..0007) : contexte (7 endroits dispersés), décision (catalogue Go, `tools` dans `stack.toml`, dépendances par source, `setup` atteint par `check`, PSA officiel via bibliothèque), options écartées (dispersion + test ; catalogue TOML ; conftest + `.rego` ; Kyverno : `podSecurity` retiré en 1.20, politiques CEL en écart avec PSA, ticket kyverno/policies#1537), conséquences (migration `chore(tooling)` de chaque dépôt ; dépôts Docker/Helm en FAIL jusqu'au branchement).
- [ ] **Step 2:** ajouter ce plan ; `mise run check` vert (HAR-001 local connu).
- [ ] **Step 3:** commit `docs(catalog): plan et ADR du catalogue des outils`.

### Task 2: Catalogue, `harness local tools`, `harness local catalog`

**Criteria:** CAT-005, CAT-008.

**Files:**
- Create: `harness/internal/domain/catalog/catalog.go`, `catalog_test.go`
- Create: `harness/internal/app/local/tools.go`, `tools_test.go` (ou dans `local.go` selon le style du package)
- Modify: `harness/cmd/harness/gate.go` (`runLocal` : sous-commandes `tools`, `catalog`) et la ligne d'usage
- Create: `mise-tasks/lint/catalog` (`#MISE description`, lance `harness local catalog --repo "$MISE_PROJECT_ROOT"` ou équivalent, depuis la racine) ; le brancher pour que `check` l'atteigne (comme les autres `lint:*`, via prek/`lint`)

**Interfaces:**
- Produces (package `catalog`) :
  - `type Kind string` ; `const Stack Kind = "stack"`, `Transverse Kind = "transverse"`
  - `type Inputs struct { Has func(rel string) bool; Exposes []string; Layout string }`
  - `type Source string` ; `const Mise Source = "mise"`, `Pyproject Source = "pyproject"`, `Setup Source = "setup"`
  - `type Requirement struct { Source Source; Name string; Install string }` — `Install` : le mot que la tâche `setup` doit contenir pour une source `setup` (`uv sync`, `helm-unittest`)
  - `type Tool struct { ID string; Kind Kind; Rule string; Detect func(Inputs) bool; Needs []string; Requires []Requirement; Skill string; Diagram bool; Image bool }` — `Rule` : texte de la règle pour les messages (`go.mod and cmd/ or internal/`)
  - `func All() []Tool` (ordre `go`, `python`, `docker`, `helm`), `func Lookup(id string) (Tool, bool)`, `func Detected(in Inputs) []Tool`
  - app : `func Tools(has func(rel string) bool, roots []string, exposes []string, layout string) []string` — union ordonnée des ID détectés sur la racine et chaque dossier de `roots`
  - app : `func CatalogLines(repo string, exists func(path string) bool, readFile func(path string) (string, error)) (lines []string, ok bool, err error)` — une ligne `<id> kind=<kind> skill=<skill> needs=<a,b> diagram=<yes|no>` par entrée ; `ok=false` si un skill manque ou si une entrée `stack` n'a pas sa ligne de table dans `## Detect` de `claude/skills/repo-stack/SKILL.md` (ligne qui commence par `|` et contient le skill entre backticks) ; `err` si `claude/skills/` absent.
- Sortie : `harness local tools --repo <dir>` imprime un ID par ligne, exit 0. `harness local catalog --repo <dir>` imprime les lignes, puis `PASS`/`FAIL` (exit 0/1), `ERROR <msg>` exit 2.

- [ ] **Step 1: tests unitaires qui échouent** : `TestAllOrderAndIDs`, `TestDetectGo` (go.mod + internal/ ; go.mod seul → non), `TestDetectPython`, `TestDetectDockerAndHelm`, `TestLookupUnknown`, `TestRequiresPerSpec` (valeurs exactes de la spec, par entrée), `TestToolsUnionAcrossRoots`, `TestCatalogLinesMissingSkill`, `TestCatalogLinesMissingRepoStackRow`, `TestCatalogLinesRowOutsideDetectIgnored`, `TestCatalogNoSkillsDirIsError`.
- [ ] **Step 2:** `mise run test:go` → échec attendu.
- [ ] **Step 3:** implémenter catalogue, fonctions app, câblage, tâche `lint:catalog`.
- [ ] **Step 4:** `mise run test:go` PASS (dont CAT-005, CAT-008) ; `mise run check` vert ; mutation sans survivant.
- [ ] **Step 5:** commit `feat(catalog): catalogue des outils et commandes local tools/catalog`.

### Task 3: `tools` dans `stack.toml`, besoins et cohérence par le catalogue

**Criteria:** CAT-001, CAT-002, CAT-003, CAT-004, CAT-006, CAT-013, CAT-014.

**Files:**
- Modify: `harness/internal/domain/tooling/declaration.go` (`Declaration.Tools []string` remplace `Languages` et `Packages` ; validation via `catalog.Lookup` ; doublon → erreur)
- Modify: `harness/internal/adapters/stacktoml/reader.go` (clé `tools` ; `languages`/`packages` présents → erreur portant `tools = [...]` traduit)
- Modify: `harness/internal/domain/tooling/requirements.go` (`Required` = union des `Needs` des outils listés, dans l'ordre fixe ; `Coherence` = outils détectés absents → `MISSING tool <id>: detected by <Rule>`, plus la règle de layout inchangée)
- Modify: `harness/internal/app/tooling/audit.go` (construit `catalog.Inputs` pour la racine et chaque `config_roots`)
- Modify: `stack.toml` de ce dépôt → `tools = ["go"]`, sans `languages` ni `packages`
- Modify: tests unitaires existants qui construisent `Declaration{Languages: …}`.
- **Fixtures d'acceptation à l'ancien format** (vérifié : `languages` apparaît dans `harness/acceptance/helpers_test.go` (5 fois), `tooling_monorepo_test.go`, `tooling_declaration_test.go`, `tooling_tasks_test.go`) : leur « Étant donné » change de format, pas de sens. L'orchestrateur le ledgère en `Criterion change` et l'acceptance-writer de cette tâche les migre vers `tools = [...]` dans un commit d'acceptation séparé, avant le sien ; l'implémenteur n'y touche pas.

**Interfaces:**
- Consumes: `catalog.Lookup`, `catalog.Detected`, `catalog.Inputs` (Task 2).
- Produces: `Declaration.Tools []string` ; `func Required(d Declaration) []Need` (signature inchangée) ; `func Coherence(d Declaration, detected []catalog.Tool) []Finding`.

- [ ] **Step 1: tests unitaires qui échouent** : `TestRequiredGoUnchanged`, `TestRequiredHelmHardened` (unit, mutation, architecture, sast), `TestRequiredDockerHardened` (vuln, secrets, acceptance), `TestRequiredUnionOrderFixed`, `TestCoherenceDetectedMissing`, `TestCoherenceListedNotDetectedOK`, `TestValidateUnknownTool`, `TestValidateDuplicateTool`, `TestValidateEmptyToolsOK`, `TestReaderLegacyKeysTranslated` (`languages=["go"]`, `packages=["docker"]` → message contient `tools = ["go", "docker"]`), `TestReaderEmptyLegacyKeyIsError`, `TestDetectedUnionAcrossConfigRoots`.
- [ ] **Step 2:** `mise run test:go` → échec attendu.
- [ ] **Step 3:** implémenter ; migrer `stack.toml`.
- [ ] **Step 4:** `mise run test:go` PASS (CAT-001..004, 006, 013, 014) ; `harness local tooling --repo .` sur ce dépôt → citer la dernière ligne (`PASS` attendu) ; `mise run check` vert ; mutation sans survivant.
- [ ] **Step 5:** commit `feat(catalog): tools dans stack.toml, besoins et cohérence par le catalogue`.

### Task 4: Dépendances par source et `setup` atteint par `check`

**Criteria:** CAT-007, CAT-010, CAT-011, CAT-012.

**Files:**
- Create: `harness/internal/domain/tooling/dependencies.go`, `dependencies_test.go`
- Modify: `harness/internal/app/tooling/audit.go` (lit outils mise suivis — déjà relevés pour le socle —, `[dependency-groups]` de `pyproject.toml` du dossier jugé, contenu des fichiers de tâche de `setup` et de ses dépendances ; vérifie que `check` atteint `setup`)
- Modify: adaptateur de lecture de `pyproject.toml` si absent (dans `adapters/repofiles` ou nouveau `adapters/pyproject`)
- Modify: configuration mise de ce dépôt (`.config/mise.toml`) pour que `check` dépende de `setup`, si ce n'est pas déjà le cas ; `mise-tasks/setup` de ce dépôt inchangé sinon

**Interfaces:**
- Consumes: `catalog.Requirement`, `catalog.Lookup` ; `tooling.Tool` (outils mise, `Name`), `tooling.Task` (nom, dépendances, fichier).
- Produces:
  - `func MiseName(declared string) string` — nom après préfixe de backend et `owner/`
  - `func Dependencies(listed []catalog.Tool, mise []Tool, pyprojectPkgs []string, setupScripts []string) []Line` — une ligne `MISSING dependency <name> (<source>, for <id>)` par manque, ou une ligne OK
  - `func SetupReached(tasks map[string]Task, reached map[string]bool) Line` — `MISSING setup` si `setup` absent ou non atteint par `check`

- [ ] **Step 1: tests unitaires qui échouent** : `TestMiseNameAfterBackendAndOwner` (`github:go-gremlins/gremlins`→`gremlins`, `aqua:dadav/helm-schema`→`helm-schema`, `trivy`→`trivy`), `TestMiseDependencyMissing`, `TestPyprojectDependencyMissing`, `TestSetupDependencyInstalledByDependedTask`, `TestSetupDependencyMissing`, `TestSetupNotReachedByCheck`.
- [ ] **Step 2:** `mise run test:go` → échec attendu.
- [ ] **Step 3:** implémenter ; câbler dans l'audit.
- [ ] **Step 4:** `mise run test:go` PASS (CAT-007, 010, 011, 012) ; `harness local tooling --repo .` → `PASS` cité ; `mise run check` vert ; mutation sans survivant.
- [ ] **Step 5:** commit `feat(catalog): dépendances par source et setup atteint par check`.

### Task 5: `harness k8s pss`

**Criteria:** CAT-015.

**Files:**
- Create: `harness/internal/adapters/pss/pss.go`, `pss_test.go` (bibliothèque `k8s.io/pod-security-admission/policy` et `api`, `k8s.io/api`, `sigs.k8s.io/yaml`)
- Create: `harness/cmd/harness/k8s.go` ; Modify: `main.go` (dispatch `k8s`, usage)
- Modify: `harness/go.mod`, `harness/go.sum`

**Interfaces:**
- Produces: `type Denial struct { Kind, Name, Detail string }` (domaine ou adaptateur) ; `func Evaluate(manifests []byte, level string) ([]Denial, error)` — découpe multi-documents, objets porteurs de pod : Pod, Deployment, StatefulSet, DaemonSet, ReplicaSet, Job (`spec.template`), CronJob (`spec.jobTemplate.spec.template`) ; évaluateur `policy.NewEvaluator(policy.DefaultChecks(), nil)`, `api.LevelVersion{Level: restricted, Version: api.LatestVersion()}`, `policy.AggregateCheckResults(...)` (API vérifiée dans l'essai : v0.37.3).
- CLI : `harness k8s pss --level restricted [<fichier>]` (stdin sinon).

- [ ] **Step 1: tests unitaires qui échouent** : `TestDenyMissingAllowPrivilegeEscalation`, `TestDenyMissingSeccomp`, `TestAllowCompliantDeployment`, `TestCronJobPodEvaluated`, `TestNonPodObjectsAndEmptyDocsIgnored`, `TestUnreadableYAMLIsError`, `TestUnknownLevelIsError`.
- [ ] **Step 2:** `mise run test:go` → échec attendu.
- [ ] **Step 3:** implémenter.
- [ ] **Step 4:** `mise run test:go` PASS (CAT-015) ; `mise run check` vert ; mutation sans survivant.
- [ ] **Step 5:** commit `feat(catalog): harness k8s pss, admission officielle Kubernetes`.

### Task 6: `Detect` et extracteurs de diagramme lisent le catalogue

**Criteria:** aucun nouveau (refactor sans changement de comportement) ; garde : tests existants de `harness local stack` et DIA-001..008 inchangés et verts.

**Files:**
- Modify: `harness/internal/domain/layout/layout.go` (`Detect` itère `catalog.All()` de nature `stack`, `Line.Stack = Tool.Skill`, `Image` = détection de `docker`)
- Modify: `harness/cmd/harness/diagram.go` (extracteurs indexés par ID d'outil ; `Diagram == true`)
- Create/Modify: `harness/cmd/harness/diagram_test.go` : `TestEveryDiagramToolHasExtractor`

- [ ] **Step 1:** `TestEveryDiagramToolHasExtractor` (échoue tant que le câblage n'est pas par ID).
- [ ] **Step 2:** refactor ; `mise run test:go` PASS sans toucher aux tests d'acceptation ; `mise run check` vert ; mutation sans survivant.
- [ ] **Step 3:** commit `refactor(catalog): Detect et extracteurs de diagramme lisent le catalogue`.

### Task 7: Skills

**Criteria:** CAT-009.

**Files:**
- Create: `claude/skills/add-harness-tool/SKILL.md` (frontmatter `name`, `description: Use when adding a tool to the harness — an application stack or a cross-cutting tool …`) : les 6 étapes de la spec (cadrage + ADR ; entrée de catalogue ; skill de l'outil ; pour une pile, ligne `repo-stack` + extracteur ; critères ; migration `harness local tools` + `chore(tooling)`).
- Modify: `claude/skills/repo-stack/SKILL.md` (ligne 33 → renvoi vers `add-harness-tool`)
- Modify: `claude/skills/repo-init/SKILL.md` (écrit `tools = [...]` depuis `harness local tools`, plus `languages`/`packages`)
- Modify: `claude/skills/repo-tooling/SKILL.md` (`setup` installe toutes les dépendances hors mise, idempotent ; `check` dépend de `setup`) et `templates/mise.toml` (composition de `check` ajoute `setup`)
- Modify: `claude/skills/k8s-restricted/SKILL.md` (conftest → `harness k8s pss --level restricted` ; supprimer `policy/pss-restricted.rego` et ses mentions)
- Modify: `claude/skills/docker-build-strategies/SKILL.md`, `dockerfile-restricted/SKILL.md`, `helm-chart-authoring/SKILL.md` : quelle tâche remplit chaque besoin (tableaux « Durcissement » de la spec)

- [ ] **Step 1:** rédiger ; `harness local catalog --repo .` → `PASS` cité.
- [ ] **Step 2:** `mise run test:go` PASS (CAT-009) ; `mise run check` vert.
- [ ] **Step 3:** commit `feat(catalog): skill add-harness-tool et skills alignés sur le catalogue`.

### Task 8: Corrections de la revue finale

**Criteria:** CAT-016, CAT-017, CAT-018, CAT-019 (ci-dessous). Slug `catalog-fixes`, branche `feat/catalog-fixes` sur `feat/catalog-skills`.

#### Critères d'acceptation

- **CAT-016 — Un service de monorepo sans ses dépendances échoue.** Étant donné un monorepo (racine `tools = []`, `config_roots` avec un service Go `tools = ["go"]` câblé comme les dépôts outillés), dont ni le service ni la racine ne déclarent `gremlins` dans `[tools]` ; quand on lance `harness local tooling --repo <racine>` ; alors la sortie contient une ligne `MISSING` qui nomme `gremlins` et `go`, et le verdict est `FAIL` (exit 1). Le même monorepo, `gremlins` déclaré à la racine, ne donne pas cette ligne.
- **CAT-017 — `harness k8s pss` dit PASS.** Étant donné un manifeste dont tous les objets sont admis au niveau `restricted` ; quand on lance `harness k8s pss --level restricted <fichier>` ; alors la dernière ligne est `PASS` et l'exit vaut 0.
- **CAT-018 — `uv.lock` non suivi.** Étant donné un dépôt Python outillé dont `uv.lock` n'est pas suivi par git ; quand on lance l'audit ; alors une ligne `MISSING` nomme `uv.lock` et le verdict est `FAIL`.

- **CAT-019 — La racine d'un monorepo ignore les outils de ses services.** Étant donné un monorepo dont un service (`config_roots`) contient `charts/<nom>/Chart.yaml` et liste `tools = ["helm"]`, la racine listant `tools = []` ; quand on lance `harness local tooling --repo <racine>` ; alors aucune ligne `MISSING` ne demande `helm` pour la racine.

**Hors critère (sans changement de comportement, même branche, commits séparés) :**
- `fix` : gabarit `repo-tooling/templates/monorepo.toml` — `check` de la racine dépend de `setup` ; lignes 7 du gabarit et 304 de `repo-tooling/SKILL.md`.
- `docs` : `declaration.go:17` (commentaire), `repo-init/SKILL.md` lignes 15, 41, 62, `docker-build-strategies` (dépendances `hadolint` et `trivy`), `k8s-restricted` (sortie `PASS`).
- `refactor` : lecture de `[tools]` mise et de `[dependency-groups]` pyproject déplacée de `app/tooling/audit.go` vers un adaptateur ; `Tool.Image` lu par `layout.Detect` (ou retiré du catalogue et du skill `add-harness-tool`).

### Task 9: Besoins par outil et CI qui lance `check`

**Criteria:** CAT-020, CAT-021, CAT-022, CAT-023 (spec). Slug `catalog-needs`, branche `feat/catalog-needs` sur `feat/catalog-fixes`.

**Files (indicatifs):** `harness/internal/adapters/stacktoml/reader.go` (`[tests.<outil>.<besoin>]`, `[exceptions.<outil>]`, ancien format → ERROR traduit) ; `harness/internal/domain/tooling/declaration.go` (`Tests map[string]map[Need]Entry`, `Exceptions map[string]map[Need]string`) ; `requirements.go` (`Needs` par outil, ligne `MISSING <outil>/<besoin>`) ; nouvel adaptateur de lecture des fichiers de CI (YAML) derrière un port, règle pure dans le domaine ; `app/tooling/audit.go` (ligne `ci` à la racine).

- Fixtures d'acceptation existantes : `Criterion change` de format seul (`[tests.<besoin>]` → `[tests.<outil>.<besoin>]`, `[exceptions]` → `[exceptions.<outil>]`) ; les dépôts « outillés » des helpers gagnent un workflow qui lance `mise run check`. Commit d'acceptation séparé, avant les nouveaux tests.
- Skills : `repo-init` (format des besoins), `repo-tooling` (CI lance `check`, `check` dépend de `setup`, cache), `add-harness-tool`, skills Docker et Helm (clés `[tests.docker.*]`, `[tests.helm.*]`). Commit `docs`.
- Ce dépôt : sa migration (après fusion) écrit `[tests.go.*]` ; sa CI lance déjà `mise run check` (`.github/workflows/ci.yml:47`).
