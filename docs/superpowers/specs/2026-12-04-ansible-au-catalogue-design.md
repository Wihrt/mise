# Ansible au catalogue des outils

Date : 2026-12-04. Conception validée par l'utilisateur (« Yep yep, ça me va ! »). Procédure : skill `add-harness-tool`. ADR : `docs/adr/0009-ansible-entre-au-catalogue-teste-par-molecule.md`.

## Intention

Un dépôt qui contient des rôles ou des playbooks Ansible doit être outillé et testé comme les autres : le harnais le détecte, exige ses tests et ses outils, et un skill dit comment les brancher. L'utilisateur se sert peu d'Ansible aujourd'hui (pas de collections) ; le provisionnement passe par Terraform/OpenTofu.

## Approches

- **Molecule + ansible-lint (retenue).** Molecule converge le rôle dans un conteneur, rejoue pour prouver l'idempotence, puis vérifie avec un `verify.yml` en Ansible. ansible-lint, en profil `production`, applique ses règles, lance `ansible-playbook --syntax-check` (règle `syntax-check`) et yamllint (règle `yaml`).
- **ansible-test** : écarté, il vise les collections.
- **Testinfra** : écarté, `verify.yml` en Ansible suffit.
- **KICS** : écarté, ansible-lint couvre le statique ; le provisionnement se fait en Terraform.

## Conception

- **Entrée du catalogue** `ansible`, `Kind` `Transverse`, sans diagramme ni image.
- **Détection** (`Rule` : « ansible.cfg at the root, or roles/<role>/tasks/main.yml at any depth ») : un fichier `ansible.cfg` à la racine du dossier jugé, ou un fichier `tasks/main.yml` dont le dossier parent est directement sous un dossier `roles`, à n'importe quelle profondeur.
- **Besoins** : `acceptance` (Molecule : `molecule test`, avec converge, idempotence, verify) et `sast` (`ansible-lint --profile production`). Ni `unit` ni `mutation` : Ansible n'a pas d'outil de mutation, et Molecule est déjà le test de frontière.
- **Dépendances mise** : `ansible-core`, `ansible-lint`, `yamllint`, `molecule`.
- **Dépendance `setup`** : `ansible-galaxy`, qui installe `requirements.yml` (`ansible-galaxy install -r requirements.yml`).
- **Skill** `ansible-role` :
  - arborescence d'un rôle ;
  - scénario Molecule `default` avec le pilote Docker et les images geerlingguy (`geerlingguy/docker-<distro>-ansible`), en `privileged` avec `/sys/fs/cgroup` monté et `cgroupns_mode: host` pour systemd ;
  - tâches mise `test:molecule` (acceptance) et `lint:ansible` (sast) ;
  - la CI a besoin d'un démon Docker (runner GitHub standard ; docker-in-docker sur GitLab) ;
  - la ligne d'installation idempotente de `setup`.

## Questions ouvertes (reprise prévue le lundi 2026-12-07 ou plus tard)

Relu par l'utilisateur le 2026-12-04 : spec et plan sauvegardés, exécution reportée.

1. **Le pilote Docker de Molecule doit être vérifié par l'audit** (décision de l'utilisateur : « Il faut qu'on le vérifie »). Fait trouvé dans homelab : les outils Ansible y sont des dépendances du `pyproject.toml` (`ansible-core>=2.22.0`, `ansible-lint>=26.6.0`, `molecule>=26.12.0`, `molecule-plugins[docker]>=26.11.0`, installés par uv), pas des outils mise. La source `Pyproject` du catalogue sait déjà vérifier un paquet : décider si les `Requires` d'Ansible passent en `Pyproject` (ce qui vérifie `molecule-plugins`), ou acceptent l'une ou l'autre source, et écrire le critère du pilote Docker.
2. **homelab est le dépôt à migrer** (étape 6). Il a 4 rôles sous `ansible/roles/` (`bootstrap`, `k0sctl`, `prerequisites`, `quadlet`), pas d'`ansible.cfg` (la configuration est dans `[env]` de `mise.toml`), `ansible/requirements.yml`, et des scénarios Molecule pour `prerequisites` et `quadlet` (images `geerlingguy/docker-rockylinux10-ansible`, `privileged`, `cgroupns_mode: host`). La détection par rôle le trouve.
3. **Molecule hors de `check` dans homelab** : `mise.toml` dit « test:molecule stays local (not reached by test, check or CI) ». Le besoin `acceptance` exige une tâche nommée ; décider si elle doit être atteinte par `check` et la CI (démon Docker, conteneurs `privileged`) ou faire l'objet d'une exception raisonnée. Avis de l'utilisateur (2026-12-04) : Molecule peut coûter cher à chaque tour ; à traiter avec un `check:full` / `check:lite` (sujet à ouvrir lundi).

## Critères d'acceptation

### ANS-001 — Un `ansible.cfg` à la racine fait détecter Ansible
- **Étant donné** un dépôt qui contient seulement `ansible.cfg` à la racine
- **Quand** `harness local tools --repo .` est lancé
- **Alors** la sortie nomme l'outil `ansible`
- **Frontière** : binaire `harness`

### ANS-002 — Un rôle à n'importe quelle profondeur fait détecter Ansible
- **Étant donné** un dépôt sans `ansible.cfg` qui contient `infra/ansible/roles/web/tasks/main.yml`
- **Quand** `harness local tools --repo .` est lancé
- **Alors** la sortie nomme l'outil `ansible`
- **Frontière** : binaire `harness`

### ANS-003 — Un `tasks/main.yml` hors d'un rôle ne fait pas détecter Ansible
- **Étant donné** un dépôt qui contient seulement `.github/tasks/main.yml`
- **Quand** `harness local tools --repo .` est lancé
- **Alors** la sortie ne nomme pas l'outil `ansible`
- **Frontière** : binaire `harness`

### ANS-004 — Un dépôt Ansible doit brancher Molecule et ansible-lint
- **Étant donné** un dépôt avec `ansible.cfg`, dont le `stack.toml` déclare `tools = ["ansible"]` sans table `[tests.ansible.*]`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme `ansible/acceptance`
  - une ligne `MISSING` nomme `ansible/sast`
  - aucune ligne ne nomme `ansible/unit` ni `ansible/mutation`
- **Frontière** : binaire `harness`

### ANS-005 — Les outils Ansible sont exigés dans mise
- **Étant donné** le dépôt d'ANS-004, dont le `mise.toml` ne déclare aucun outil
- **Quand** `harness local tooling --repo .` est lancé
- **Alors** une ligne `MISSING` nomme l'outil `ansible` et chacune des dépendances `ansible-core`, `ansible-lint`, `yamllint`, `molecule`
- **Frontière** : binaire `harness`

### ANS-006 — `setup` installe les dépendances Galaxy
- **Étant donné** le dépôt d'ANS-004, avec une tâche `setup` atteinte par `check` qui ne lance pas `ansible-galaxy`
- **Quand** `harness local tooling --repo .` est lancé
- **Alors**
  - le code de sortie est 1
  - une ligne `MISSING` nomme `ansible-galaxy` et l'outil `ansible`
- **Frontière** : binaire `harness`

### ANS-007 — Le catalogue nomme Ansible et son skill
- **Étant donné** le dépôt harnais
- **Quand** `harness local catalog --repo <racine>` est lancé
- **Alors**
  - le code de sortie est 0
  - une ligne nomme `ansible` avec le skill `ansible-role`
- **Frontière** : binaire `harness`
