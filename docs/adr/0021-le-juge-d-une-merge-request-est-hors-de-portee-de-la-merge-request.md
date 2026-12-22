# 21. Le juge d'une merge request est hors de portée de la merge request

Date : 2026-12-22

## Statut

Proposé

## Contexte

- L'ADR 0014 pose que la preuve d'une merge request est ce que la CI a jugé. L'ADR 0019 (branche `docs/poc-fabro`) sépare `qg`, qui juge, de `harness`, qui garde les appels d'outil.
- La CI lance les règles que la merge request apporte : `mise-tasks/check`, `CHECK_TASKS`, `.golangci.yml`, `.gremlins.yaml`. Essai du 2026-12-22 sur un dépôt Go jetable, avec le `check` de la pile Fabro et un `qg` qui y ajoute la preuve du rouge : 13 triches sur 15 finissent vertes en `check full`. Sept d'entre elles modifient une règle ; quatre affichent `RULE CHANGED`, qui ne bloque pas.
- Sur `Wihrt/mise`, le ruleset de `main` n'exige aucun check. Sur `Wihrt/devkit`, il est désactivé (API GitHub, 2026-12-22).
- Un hook ne peut pas servir de garantie : il lit une commande, et un `sed -i` sur `mise.toml` passe `config-guard`, `shell-guard` et `git-bypass-guard`. L'ADR 0016 a fait le même constat pour les commandes.
- Les agents de Fabro tournent hors de Claude Code : aucun hook ne s'y déclenche.
- Faits GitHub, lus dans sa documentation le 2026-12-22 : un workflow `pull_request_target` tourne depuis la branche par défaut ; un environnement peut exiger un relecteur, sans surcoût sur un dépôt public ; donner cet accord par l'API demande `deployments: write`, et modifier l'environnement ou le ruleset demande `administration: write`.

Options quand une merge request modifie une règle :

1. Afficher le changement sans bloquer (l'existant). Compromis : aucun frein, mais la porte ne vaut que si quelqu'un lit le résumé.
2. Bloquer jusqu'à l'accord d'Arnaud sur GitHub. Compromis : un geste humain par changement de règle, et un jeton d'agent qui ne peut pas faire ce geste.
3. Toujours refuser. Compromis : le plus strict, mais il faut lever la protection à la main à chaque évolution, mises à jour Renovate comprises.
4. Rejouer les règles de la branche par défaut sur le code de la merge request. Compromis : aucun accord à donner, mais une merge request qui ajoute une suite et son code ne peut jamais être jugée par elle-même.

## Décision

Nous retenons l'option 2 (choix d'Arnaud, 2026-12-22). Un workflow lu depuis la branche par défaut compare les règles de la merge request à celles de sa base, sans exécuter le code proposé. Si une règle change, le check obligatoire `regle` reste bloqué jusqu'à l'accord d'Arnaud dans l'environnement GitHub `regle`. L'agent travaille avec un jeton qui n'a ni `deployments: write` ni `administration: write`.

`qg` est le seul juge. Il échoue quand il ne peut pas conclure. Un hook de `harness` évite une erreur ou fait gagner du temps ; aucune garantie ne repose sur lui.

## Conséquences

- Plus facile : quand `regle` est vert, les règles qui ont tourné sont celles de la base, ou Arnaud a accepté leur changement. Le verdict vaut pour tout agent, sous Claude Code, OpenCode ou Fabro.
- Plus facile : une exception reste possible, puisqu'elle passe par le même accord.
- Plus difficile : un nouveau commit sur une merge request qui change une règle redemande l'accord.
- Plus difficile : dans ce dépôt, `qg` est à la fois le produit et le juge. Le juge est donc la version publiée et épinglée, jamais celle que la merge request construit : une règle nouvelle ne s'applique ici qu'après sa release.
- Un agent qui utilise un jeton d'administrateur annule la décision. Les jetons sont un préalable, pas une amélioration.
- GitLab n'est pas couvert : `qg rules` y fonctionne, mais le mécanisme d'accord reste à concevoir.
- Amende l'ADR 0010 : `mise run quality-gate` remplace le niveau `full` ; `lite` et `normal` restent des aides locales.
- À revoir si les accords deviennent assez fréquents pour être donnés sans lire, ou si un essai montre qu'un autre workflow peut satisfaire le check `regle`.

Spec : `docs/superpowers/specs/2026-12-22-juge-hors-de-portee-design.md`. Le numéro 0020 est laissé à la proposition « sortie de PSS ».
