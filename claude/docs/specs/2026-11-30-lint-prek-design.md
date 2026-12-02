# Le lint est le pre-commit

Date : 2026-11-30. Statut : approuvé. MR : #125. Pas d'ADR (convention d'outillage, réversible en une MR).

## Intention

Le `lint` de CI et les hooks pre-commit étaient deux listes tenues à la main (`lint` = `depends lint:*`, les hooks appelant les mêmes tâches) : `lint:harness` et `lint:go` n'avaient pas de hook. La validation de la config Renovate passait par `npx`, donc par un `node` épinglé dans chaque dépôt, alors qu'on n'a plus de Node par défaut. On veut une seule vérification : `lint` lance les hooks prek sur tout l'arbre, et le validateur Renovate est le hook amont, mis à jour par Renovate.

## Objectifs

- `mise run lint` = `prek run --all-files --skip no-commit-to-branch`, dans ce dépôt et dans les gabarits de `repo-tooling`. `no-commit-to-branch` garde les commits, pas l'arbre ; la CI tourne aussi sur `main`.
- Chaque tâche `lint:*` a son hook local.
- La config Renovate est validée par `renovatebot/pre-commit-hooks` (`renovate-config-validator`, `--strict`), `language: node` : prek télécharge Node lui-même. Plus de `node` ni de `RENOVATE_VERSION` dans `[tools]`/`[env]`.
- Renovate met à jour la `rev` de ce hook : `:enablePreCommit` (le gestionnaire pre-commit est `enabled: false` par défaut).

## Non-objectifs

- Changer les tâches `lint:*` elles-mêmes, ou la CI (toujours `mise run check`).

## Monorepo

- Un seul `renovate.json`, à la racine : Renovate ne lit sa config qu'à des chemins fixes depuis la racine (`lib/config/app-strings.ts`). Le hook Renovate n'existe donc que dans le `.pre-commit-config.yaml` de la racine.
- Chaque service a son propre `.pre-commit-config.yaml` : prek cherche la config en remontant depuis le dossier courant et s'arrête à la première (`docs/reference/workspace.md`, Discovery). Le `lint` d'un service, lancé dans son dossier, ne lance donc que ses hooks.
- Ce fichier vient d'un gabarit de service : les hooks `builtin` d'hygiène (sans `no-commit-to-branch`), puis les hooks amont de typos, shellcheck et shfmt (décision du 2026-12-02), puis un hook local par autre tâche `lint:*` du service. Pas de hook Renovate, pas de `lint:secrets` (historique git, racine), pas de `hook:commit-msg` ni de `test` pre-push (racine).

## Approches

1. **Un `.pre-commit-config.yaml` par service** (retenue) : c'est le modèle de workspace de prek, et lint = pre-commit à chaque niveau.
2. Hooks à la racine seulement, `lint` de service = `depends lint:*` par surcharge dans `monorepo.toml` : plus simple, mais dans un service le lint n'est plus le pre-commit.

## Laissé au constructeur

- Le nom du gabarit de service et le hook d'exemple qu'il porte.
- L'ordre des sections dans `repo-tooling/SKILL.md`.

## Critères d'acceptation

### PRK-001 — Le lint d'un dépôt construit depuis les gabarits valide la config Renovate sans Node épinglé
- **Étant donné** un dépôt jetable dont `mise.toml`, `.pre-commit-config.yaml` et `renovate.json` viennent des gabarits de `repo-tooling`, sans tâche écrite à la main
- **Quand** on lance `mise run lint` à la racine
- **Alors**
  - la tâche sort en succès avec le `renovate.json` du gabarit
  - la tâche sort en échec quand `renovate.json` porte une option de type invalide
  - le `[tools]` du gabarit `mise.toml` ne contient pas `node`
- **Frontière** : `mise run lint` dans un dépôt git jetable (réseau requis au premier lancement de prek)

### PRK-002 — Le lint d'un service de monorepo ne lance que les hooks du service
- **Étant donné** un monorepo jetable construit depuis les gabarits (`monorepo.toml` à la racine, un service dont `mise.toml` et `.pre-commit-config.yaml` viennent des gabarits)
- **Quand** on lance `mise run lint` dans le dossier du service
- **Alors**
  - la tâche sort en succès sur un service propre
  - la tâche sort en échec quand un fichier du service se termine par des espaces en fin de ligne
  - le hook `renovate-config-validator` ne s'exécute pas
- **Frontière** : `mise run lint` dans le dossier du service

### MNR-004 — inchangé
Le critère de `claude/docs/specs/2026-11-27-monorepo-design.md` reste tel quel. Son test d'acceptation suit les gabarits : chaque service prend aussi le pin `prek` et le `.pre-commit-config.yaml` du gabarit de service.
