# 13. Le harnais est le socle, le poste s'ajoute par-dessus

Date : 2026-12-11

## Statut

Proposé

## Contexte

- Ce dépôt sert deux usages : amorcer le poste d'un humain, et poser le harnais d'un agent (binaire `harness`, hooks, skills, règles). Les deux sont mêlés dans `config.toml`.
- La PR 201 a ajouté un profil `config.agent.toml` qui part du poste et en retire des morceaux, et une image Debian qui préinstalle les 45 outils restants (1,6 Go).
- Un dépôt déclare ses dépendances dans son `mise.toml` et ne s'appuie jamais sur la configuration globale (`claude/CLAUDE.md`, « Development »). Une machine d'agent n'a donc besoin que de `mise` et du harnais (décision d'Arnaud, 2026-12-11).
- Les outils interactifs (TUI) et Semble sont des outils d'humain (décision d'Arnaud, 2026-12-11).
- Essais du 2026-12-11 : mise charge `conf.d/harness.toml` à côté de `config.toml`, seul ou avec lui, et `config.toml` l'emporte sur une même clé. Alpine 3.23 fait tourner `mise`, Claude Code et les outils du harnais ; Semble ne s'y installe pas.

Spec : `claude/docs/specs/2026-12-11-harnais-socle-poste-par-dessus-design.md` (SEP-001 à SEP-007).

Options :
1. Deux fichiers dans le même dépôt : `conf.d/harness.toml` pour le harnais, `config.toml` pour le poste, qui charge les deux. Compromis : l'image est « mise plus harnais » par construction, mais deux `settings.json` sont à garder en accord.
2. Garder le profil d'exclusion (`MISE_ENV=agent`, `disable_tools`). Compromis : rien à restructurer, mais tout outil ajouté au poste entre dans l'image tant qu'on ne pense pas à l'exclure.
3. Deux dépôts. Compromis : séparation la plus nette, mais deux releases, deux CI et une migration des postes.

## Décision

Option 1. Le harnais est une configuration qui se pose seule (`conf.d/harness.toml`, `claude/`, le binaire `harness`). Le poste est cette configuration plus `config.toml`. Le sens de dépendance est unique : le poste connaît le harnais, jamais l'inverse.

En conséquence :
- l'image agent ne copie que la partie harnais, sur Alpine, et ne préinstalle aucun outil de projet ;
- le profil `config.agent.toml` est supprimé ;
- Semble, rtk, fnox et les outils interactifs sont du poste ;
- `harness lint claude` cherche les liens des skills dans `conf.d/harness.toml` ;
- le hook `search-hint` se tait quand Semble n'est pas installé.

## Conséquences

- Plus facile : savoir ce qu'un agent reçoit, c'est lire un fichier. Ajouter un outil au poste ne change pas l'image.
- Plus facile : un dépôt qui s'appuyait en douce sur la configuration globale échoue dans l'image, donc se voit.
- Plus difficile : deux `settings.json` portent les mêmes gardes ; un test de parité les tient, et tout nouveau hook s'écrit deux fois.
- Plus difficile : un conteneur neuf installe les outils du projet à son premier démarrage (réseau, jeton GitHub, quelques minutes).
- Un agent en image n'a pas la recherche sémantique : il travaille au grep.
- À revoir si : un autre agent que Claude Code demande une troisième configuration, ou si Semble publie un paquet musl.
