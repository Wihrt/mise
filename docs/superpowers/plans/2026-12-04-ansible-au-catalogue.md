# Ansible au catalogue — plan

> **For agentic workers:** REQUIRED SUB-SKILL: stacked-tdd-mr (wrapper over superpowers:subagent-driven-development).

**Goal:** le harnais détecte Ansible, exige Molecule et ansible-lint, ses outils mise et `ansible-galaxy` dans `setup`, et décrit tout cela dans le skill `ansible-role`.

**Spec:** `docs/superpowers/specs/2026-12-04-ansible-au-catalogue-design.md` (ADR 9).

## Global Constraints

- Entrée `ansible`, `Kind` `Transverse`, `Rule` « ansible.cfg at the root, or roles/<role>/tasks/main.yml at any depth », `Skill` `ansible-role`, sans `Diagram` ni `Image`.
- `Needs` : `acceptance`, `sast` (déjà dans la liste fermée).
- `Requires` : mise `ansible-core`, `ansible-lint`, `yamllint`, `molecule` ; setup `ansible-galaxy` (`Install` : `ansible-galaxy`).
- Le catalogue est la seule source : `lint:catalog` (`harness local catalog`) doit rester `PASS`.

## Review Focus

- Un `main.yml` sous `tasks/` hors d'un dossier `roles/<rôle>/` ne déclenche pas la détection (ANS-003).
- Le rôle profond (`infra/ansible/roles/web/tasks/main.yml`) est trouvé par le même parcours que `Chart.yaml` (exclusions `.git`, `.claude`, `node_modules` comprises).

---

### Task 1: Entrée `ansible` et skill `ansible-role`

Criteria: ANS-001, ANS-002, ANS-003, ANS-004, ANS-005, ANS-006, ANS-007. Slug `ansible`, préfixe `ANS`, mise task `check`.

**Files:**
- Modify: `harness/internal/domain/catalog/catalog.go` (entrée ; détection d'un chemin `roles/<x>/tasks/main.yml` à toute profondeur : étendre `Inputs` d'une fonction de recherche par suffixe de chemin si `Named` ne suffit pas, avec son adaptateur dans `harness/internal/adapters/fsys/files.go` et `harness/internal/app/local/tools.go`)
- Create: `claude/skills/ansible-role/SKILL.md`
- Modify: `config.toml` (`[dotfiles]` : `~/.claude/skills/ansible-role`, exigé par `lint:harness`/HAR-004)
- Test: tests unitaires du catalogue et de l'adaptateur

**Skill `ansible-role`** (modèle : `helm-chart-authoring`, `docker-build-strategies`) :
- arborescence d'un rôle (`defaults/`, `tasks/main.yml`, `handlers/`, `templates/`, `meta/main.yml`, `molecule/default/{molecule.yml,converge.yml,verify.yml}`) ;
- `molecule.yml` : pilote `docker`, images `geerlingguy/docker-<distro>-ansible`, `privileged: true`, `cgroupns_mode: host`, volume `/sys/fs/cgroup:/sys/fs/cgroup:rw`, `command: ""` pour systemd ;
- besoins : `acceptance` = tâche `test:ansible` (`molecule test` par rôle : converge, idempotence, verify), `sast` = tâche `lint:ansible` (`ansible-lint --profile production`, qui lance `--syntax-check` et yamllint) ;
- `[tools]` mise épinglés : `ansible-core`, `pipx:ansible-lint`, `yamllint`, `pipx:molecule` avec `uvx_args = "--with molecule-plugins[docker]"` ;
- `setup` : `[ -f requirements.yml ] && ansible-galaxy install -r requirements.yml` (idempotent) ;
- CI : démon Docker requis (docker-in-docker sur GitLab).

- [ ] Acceptance (acceptance-writer) → implementer → `MUTATION_BASE=origin/main mise run check` → revue → PR.
