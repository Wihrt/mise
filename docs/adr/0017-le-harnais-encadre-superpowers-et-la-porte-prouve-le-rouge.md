# 17. Le harnais encadre superpowers, et la porte prouve le rouge

Date : 2026-12-21

## Statut

Proposé

## Contexte

- Le harnais exécute un plan par `stacked-tdd-mr`, une surcharge de `superpowers:subagent-driven-development` (SDD). Elle lance trois sous-agents par tâche : `acceptance-writer`, `implementer`, puis le relecteur de SDD (`claude/skills/stacked-tdd-mr/SKILL.md:10`).
- La surcharge réécrit des étapes internes de SDD et se dit validée pour la version 6.4.2 (`SKILL.md:6` et `:9`). La version installée le 2026-12-21 est la 7.1.0 (`~/.claude/plugins/cache/anthropic-plugin-directory/superpowers/7.1.0-522986dabe61`).
- Deux garanties tiennent à des consignes données à un agent, que rien ne contrôle :
  - le test d'acceptation échoue avant le code (`claude/agents/acceptance-writer.md:89`) ;
  - le rédacteur ne lit pas l'implémentation (`acceptance-writer.md:25`). Le hook `agent-guard` ne juge que les écritures et `git push` (`harness/internal/app/agentguard.go:31-50`).
- Les autres garanties sont déjà des commandes, indépendantes de l'auteur du changement : registre des critères (ADR 0014), mutation (ADR 0003), couverture de frontière (ADR 0002), preuve jugée en CI (ADR 0014), et la porte des tests, qui refuse un commit touchant un fichier posé par un commit `test(<slug>): acceptance` (`harness/internal/domain/evidence/acceptance.go:16-37`).
- Décision d'Arnaud (2026-12-21) : la valeur du harnais est l'outillage qui cadre un dépôt (mise, prek, `stack.toml`, les portes). L'orchestration des agents est laissée à superpowers. La vérification reste isolée de celui qui construit, et contraignante. Une consigne donnée à un agent n'est pas une garantie.
- Mesure du 2026-12-21 sur les transcriptions locales du dépôt : 88 des 341 sous-agents lancés sont des `acceptance-writer`.

Spec : `docs/superpowers/specs/2026-12-21-cadre-autour-de-superpowers-design.md` (RGE-001 à RGE-007, PRG-001 et PRG-002).

Options :

1. Garder les trois rôles et faire appliquer par un hook l'interdiction de lire. Compromis : la garantie reste liée à un découpage d'agents que le harnais doit maintenir au-dessus de SDD.
2. Un constructeur unique et un vérificateur par modèle, isolé, dont le verdict bloque. Compromis : la garantie repose sur un modèle qui passe après le code.
3. Faire prouver le rouge par la porte des tests, à partir de l'ordre des commits, et laisser SDD exécuter sans rôle propre au harnais. Compromis : une exécution de tests de plus par merge request en CI ; que le test vérifie le bon « Alors » reste un jugement, comme aujourd'hui.

## Décision

Nous retenons l'option 3.

La porte des tests prouve elle-même, au niveau `full`, qu'un test d'acceptation échouait avant le code : elle rejoue les suites au commit `test(<slug>): acceptance` et refuse la merge request si un test d'un critère déclaré par ce commit y passe déjà. Un critère livré par une merge request est déclaré par un commit d'acceptation.

Le harnais ne définit plus d'agent d'exécution. `stacked-tdd-mr` ne réécrit aucune étape de SDD : il dit quelles commandes du harnais lancer autour, une merge request par tâche, et jamais de fusion. Toute règle qui doit tenir est portée par une porte, un hook ou la CI.

## Conséquences

- Plus facile : la garantie vaut quel que soit l'outil qui écrit le code. Une montée de version de superpowers ne casse plus de surcharge. Un sous-agent de moins par tâche.
- Plus difficile : la porte crée une copie de travail temporaire et y lance les suites ; c'est du code à maintenir. L'écriture à l'aveugle disparaît : rien n'empêche plus celui qui écrit le test de connaître le code.
- Inchangé : qu'un test vérifie bien le « Alors » de son critère reste un jugement (ADR 0014, Conséquences). `TESTS.md` le rend lisible par un humain.
- Le catalogue des frontières de `acceptance-writer.md` devient une skill, sinon ce savoir part avec l'agent.
- À revoir si : sur un plan exécuté avec SDD seul, des tests passent les portes sans être à la frontière du livrable ; ou si la copie temporaire dépasse le budget de temps de la CI sur une pile lourde.
