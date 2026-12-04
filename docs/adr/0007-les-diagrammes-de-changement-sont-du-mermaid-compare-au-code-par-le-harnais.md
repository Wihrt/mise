# 7. Les diagrammes de changement sont du Mermaid comparé au code par le harnais

Date : 2026-12-04

## Statut

Proposé

## Contexte

Une spec n'a aucun diagramme, et la revue finale Opus (`claude/skills/stacked-tdd-mr/SKILL.md:28`) juge le code sans référence de structure approuvée par l'utilisateur. Celui-ci veut relire les domaines métier avant qu'une ligne de code soit écrite, puis savoir en fin de stack si ce qui a été construit correspond. L'écart doit être établi par un outil, pas par une relecture.

Spec : `docs/superpowers/specs/2026-12-04-diagrammes-de-changement-design.md`.

Options considérées :

1. Mermaid dans la spec, réel généré et comparé par `harness diagram` : rendu natif dans les MR GitHub et GitLab, aucun outil ajouté, comparaison déterministe testée par mutation ; ne voit que packages, types et dépendances.
2. Modèle LikeC4 versionné : plus riche (vues contexte, conteneurs, composants), mais un outil Node en plus, aucun rendu dans les MR, et la génération depuis le code reste à écrire.
3. Mermaid comparé par Opus seul : le plus simple, mais aucun fait mesuré, c'est la faiblesse à éviter.

## Décision

Toute spec d'un dépôt Go ou Python porte une section `## Diagramme` en Mermaid (vue packages et vue domaine), approuvée avec la spec. Le harnais fournit `harness diagram`, qui tire le diagramme réel du code (Go par `go list` et `go/ast`, Python par le module `ast` lancé par le Python du dépôt) et le compare à celui de la spec ; la comparaison est du code Go testé, jamais un jugement de modèle de langage. En fin de stack, la sortie entière va dans le rapport d'état et dans le brief de la revue finale.

## Conséquences

- La structure voulue est relue avant le code, et l'écart avec le réel est reproductible.
- Le contrôle se limite aux structures : une règle métier exprimée seulement en texte n'apparaît pas.
- Un dépôt Python doit déclarer Python dans son `mise.toml` ; sans lui, `harness diagram` sort en erreur.
- À revoir si les écarts révèlent régulièrement des informations que Mermaid ne porte pas : LikeC4 redeviendrait une option.
