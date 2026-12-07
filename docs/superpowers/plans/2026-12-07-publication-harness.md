# Publication de harness — plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use stacked-tdd-mr (wrapper over superpowers:subagent-driven-development) to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** publier `harness` en release GitHub à chaque merge touchant `harness/`, pour qu'un dépôt de charts le déclare `"github:Wihrt/mise" = "X.Y.Z"` et que l'audit l'exige.

**Architecture:** une sous-commande `harness version` (variable `main.version` injectée par `-ldflags -X`) ; une tâche bash `build:release` qui compile quatre plateformes en archives + sommes ; un workflow `release.yml` (cog → build → `gh release create --target` → vérification par mise) ; deux skills ; une `Source` de catalogue qui reconnaît une clé mise entière.

**Tech Stack:** Go (module `harness/`), mise tasks (bash), GitHub Actions (actions épinglées par sha, comme `ci.yml`), cocogitto, actionlint + zizmor (`lint:ci`).

**Spec:** `docs/superpowers/specs/2026-12-07-publication-harness-design.md` (ADR 0009).

## Global Constraints

- Déclaration consommateur : `"github:Wihrt/mise" = "X.Y.Z"` (pas d'option `exe`).
- Archives : `harness_<version sans v>_<os>_<arch>.tar.gz` pour `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, un seul fichier `harness` dedans ; `checksums.txt` au format `sha256sum`.
- Compilation : `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=<version>"`.
- Tag `v` + sortie de `cog bump --auto --dry-run` ; créé par `gh release create v<version> --target <sha>` ; aucun commit de version, aucun `git tag`/`git push` de tag.
- `bash` seulement pour enchaîner des commandes ; toute décision en Go avec tests unitaires.
- Acceptation écrite par `acceptance-writer` depuis les critères, jamais dans ce plan.

## Review Focus

1. `build:release` lancé sans argument, ou avec une version sans `v` : refus explicite (code ≠ 0, message d'usage), jamais d'archives `harness__linux_amd64`. → Task 1, cas ajouté au test bats/Go de la tâche (`build:release` sans argument → exit ≠ 0).
2. `build:release` relancé alors que `dist/` contient d'anciennes archives : `dist/` est vidé d'abord, sinon `checksums.txt` et la release embarqueraient des restes. → Task 1, l'implémenteur vide le dossier de sortie (REL-001 retiré).
3. Push sur `main` sans commit qui fait monter la version (`docs`, `chore` sous `harness/`) : le workflow finit en succès sans release. → Task 2, étape `if` sur la sortie de cog, vérifiée par la relecture (REL-003 retiré).
4. Déclaration `github:Wihrt/mise` sous forme de table (`{ version = "0.1.0" }`) : reconnue. → Task 4, `TestMiseKeyMatchesTableForm` si le lecteur de `mise.toml` expose ces clés de la même façon (sinon `UNTESTED` à justifier).
5. Un dépôt qui déclare `aqua:quelquun/mise` (autre outil nommé `mise`) ne satisfait pas l'exigence. → Task 4, `TestMiseKeyIsExact`.

---

### Task 1: `harness version` et `build:release`

**Slug** `release-build`, préfixe `REL`, branche `feat/release-build` (renommer `feat/harness-release`, qui porte l'ADR et la spec ; cette MR les livre). **Criteria:** REL-002 (REL-001 retiré : la construction est prouvée par le job `release-build` de `ci.yml`). **Frontière** : tâche `build:release`, binaire `harness`.

**Files:**
- Modify: `harness/cmd/harness/main.go` — `var version = "dev"` ; `case "version"` dans `run` (ligne ~173) qui écrit `version` + `\n` sur stdout, exit 0 ; ligne d'usage `harness version`.
- Test: `harness/cmd/harness/main_test.go` — `TestVersionPrintsDev` (sortie `dev\n`, code 0).
- Create: `mise-tasks/build/release` — `#MISE description="Build the release archives of harness into dist/"`, `#MISE dir="{{config_root}}"`, argument `<version>` obligatoire de la forme `v*` (sinon message d'usage sur stderr, exit 2) ; vide `dist/` ; pour chaque plateforme `GOOS`/`GOARCH`, compile dans un dossier temporaire puis `tar -czf dist/harness_${version#v}_${os}_${arch}.tar.gz -C <tmp> harness` ; enfin `(cd dist && sha256sum *.tar.gz > checksums.txt)`.
- Modify: `.gitignore` (`dist/`) ; `MISE.md` régénéré (`mise generate task-docs`).

**Interfaces:**
- Produces : `harness version` ; tâche `mise run build:release v<X.Y.Z>` → `dist/` (consommés par Task 2).

- [ ] **Step 1:** `TestVersionPrintsDev` → FAIL ; implémenter ; PASS.
- [ ] **Step 2:** tâche `build:release` ; `mise run build:release v9.9.9` puis `cd dist && sha256sum -c checksums.txt` → 4 `OK` ; `tar -xzOf dist/harness_9.9.9_linux_amd64.tar.gz harness > /tmp/h && chmod +x /tmp/h && /tmp/h version` → `v9.9.9` ; `mise run build:release` sans argument → exit 2.
- [ ] **Step 3:** `mise run test`, `mise run lint` → PASS ; commit `feat(release-build): …`.

### Task 2: workflow de release

**Slug** `release-workflow`, préfixe `REL`, branche `feat/release-workflow` (sur Task 1). **Criteria:** aucun (REL-003 retiré : `lint:ci` et le job `verify` prouvent le workflow). **Frontière** : `.github/workflows/release.yml`.

**Files:**
- Create: `.github/workflows/release.yml`
  - `on: push: branches: [main], paths: ['harness/**']` ; `permissions: contents: write` au niveau du workflow ; `concurrency: { group: release, cancel-in-progress: false }`.
  - job `release` : `actions/checkout` (même sha que `ci.yml`, `fetch-depth: 0`, `persist-credentials: false`), `jdx/mise-action` (même sha que `ci.yml`), `version=$(cog bump --auto --dry-run)` dans une étape à `id`, avec sortie vide ou échec de cog → output `version` vide ; étapes suivantes conditionnées par `if: steps.<id>.outputs.version != ''` : `mise run build:release "v$version"`, `gh release create "v$version" dist/* --target "$GITHUB_SHA" --generate-notes` (`GH_TOKEN: ${{ github.token }}`) ; output de job `version`.
  - job `verify` (`needs: release`, `if: needs.release.outputs.version != ''`) : installe mise sans checkout du dépôt (`jdx/mise-action` avec `install: false`), `MISE_GITHUB_TOKEN: ${{ github.token }}`, puis `test "$(mise exec "github:Wihrt/mise@$version" -- harness version)" = "v$version"`.
  - valeurs passées par `env:` aux scripts, jamais `${{ }}` dans `run:` (règle zizmor `template-injection`).
- Modify: rien d'autre.

- [ ] **Step 1:** écrire le workflow ; `mise run lint:ci` → PASS (actionlint + zizmor).
- [ ] **Step 2:** `mise run test`, `mise run lint` → PASS ; commit `feat(release-workflow): …`.

### Task 3: skills

**Slug** `release-skills`, préfixe `REL`, branche `feat/release-skills` (sur Task 2). **Criteria:** aucun (REL-004 retiré : texte de skills). **Frontière** : fichiers de skill.

**Files:**
- Modify: `claude/skills/k8s-restricted/SKILL.md` (près de la l. 34-36) : déclaration `"github:Wihrt/mise" = "0.1.0"` dans `[tools]` du dépôt, version suivie par Renovate, en CI `MISE_GITHUB_TOKEN` (ou `GITHUB_TOKEN`) fourni.
- Modify: `claude/skills/helm-chart-authoring/SKILL.md` (ligne `architecture`, ~l. 77) : la même déclaration.
- Modify: gabarit Helm de `claude/skills/repo-tooling/templates/` — `templates/helm/mise.toml` s'il existe, sinon `templates/mise.toml`, ligne commentée pour Helm.

- [ ] **Step 1:** éditer ; `mise run lint` (dont `lint:harness`, `lint:unicode`, typos) → PASS.
- [ ] **Step 2:** `mise run test` → PASS ; commit `feat(release-skills): …`.

### Task 4: l'audit exige harness dans un dépôt de charts

**Slug** `release-audit`, préfixe `REL`, branche `feat/release-audit` (sur Task 3). **Criteria:** REL-005, REL-006. **Frontière** : binaire `harness local tooling`.

**Files:**
- Modify: `harness/internal/domain/catalog/catalog.go` — `const MiseKey Source = "mise-key"` (une exigence reconnue par la clé déclarée entière) ; entrée `helm` : `Requires` reçoit `{Source: MiseKey, Name: "github:Wihrt/mise"}`.
- Modify: `harness/internal/domain/tooling/dependencies.go` — `provided` : `case catalog.MiseKey: return slices.ContainsFunc(mise, func(t Tool) bool { return t.Name == r.Name })`.
- Test: `harness/internal/domain/tooling/dependencies_test.go` — `TestMiseKeyIsExact` (`aqua:quelquun/mise` ne fournit pas `github:Wihrt/mise` ; `github:Wihrt/mise` le fournit) ; `TestMiseKeyMatchesTableForm` via l'adaptateur qui lit `mise.toml` (`harness/internal/adapters/mise`) si c'est lui qui remplit `Tool.Name`.
- Modify: les tests du catalogue qui listent les exigences de `helm` (`catalog_test.go`) ; la skill `add-harness-tool` si elle énumère les `Source`.

**Interfaces:**
- Consumes : `tooling.Tool.Name` = clé déclarée telle qu'écrite dans `mise.toml` (vérifier dans `adapters/mise` ; sinon le préciser dans le rapport).

- [ ] **Step 1:** tests unitaires → FAIL ; implémenter ; `go test ./...` → PASS.
- [ ] **Step 2:** `mise run test`, `mise run lint`, `MUTATION_BASE=feat/release-skills mise run check` → PASS ; commit `feat(release-audit): …`.
