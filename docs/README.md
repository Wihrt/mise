# Documentation de l'application

Ce dépôt est la configuration mise globale d'un poste et le harnais de Claude Code qu'il déploie (`README.md` à la racine : déploiement d'un poste).

## Ce que fait l'application

- `config.toml` est le modèle de la configuration mise globale (`~/.config/mise`) : outils, activation de mise et fnox, `[dotfiles]` qui lie le harnais dans `~/.claude`. Ce n'est pas la configuration de ce dépôt, qui est `.config/mise.toml`.
- `claude/` est le harnais déployé : instructions (`CLAUDE.md`), skills, agents, hooks, `settings.json`.
- `harness/` est un module Go : la commande `harness` fait tourner les hooks de Claude Code (`harness hook <nom>`), la preuve de `quality-gate` (`harness check run|verify`) et la fusion d'une pile de merge requests (`harness merge-stack`) ; la commande `qg` (même module, `cmd/qg`) porte les validations : les portes de couverture, de mutation et de tests (`qg gate`), les consultations de fichiers locaux (`qg local forge|stack|tooling`), le résumé d'une passe de `check`, par suite puis par test en échec (`qg check summary`), `qg criteria`, `qg diagram` et `qg lint`.
- `qg local tooling --repo DIR` dit si un dépôt est outillé, d'après son `stack.toml` (la tâche `check` et ses niveaux, `CHECK_TASKS` et les `sources` des suites comprises) ; les hooks `tooling-guard` et `tooling-status` s'appuient dessus, et `shell-guard` refuse un shell lancé pour exécuter une chaîne (`bash -c`, `eval`).

## Comment c'est construit

- Le code Go suit l'architecture hexagonale (`claude/skills/hexagonal-go`) : `internal/domain` ne connaît que la bibliothèque standard, `internal/app` porte un cas d'usage par hook ou commande, `internal/adapters` parle au monde (git, mise, prek, shell, forges) ; le câblage est dans `cmd/harness`.
- Les décisions d'architecture sont dans `docs/adr/` (`.adr-dir` à la racine). Les spécifications et les plans sont sous `claude/docs/specs/` et `docs/superpowers/`.
- Toutes les commandes sont des tâches mise, décrites dans `MISE.md` (généré par `mise run docs:mise`, vérifié par `lint:mise-docs`).

## Comment la lancer

- `mise run setup` installe les hooks git ; `mise run quality-gate` (`qg run` : tout, depuis `CHECK_BASE`) rend le verdict d'une merge request, en local comme en CI : lancez-le avant d'en ouvrir une. `mise run check lite` (prek sur l'index) et `mise run check normal` (lint et les suites que le diff depuis `CHECK_BASE` touche) sont des aides locales, sans valeur de preuve.
- `mise run build:harness` construit les binaires dans `.tdd/harness` et `.tdd/qg` ; `qg local tooling --repo .` audite ce dépôt.
