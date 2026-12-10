# 12. Les règles de livraison vivent dans le dépôt, les hooks Claude gardent l'appel d'outil

Date : 2026-12-10

## Statut

Proposé

## Contexte

- Le harnais tient ses règles par deux moyens : les hooks Claude Code de `claude/settings.json`, posé dans `~/.claude` par des liens, et l'outillage du dépôt (tâches mise, hooks prek, CI), que l'audit `harness local tooling` exige (ADR 0005).
- Plusieurs règles de livraison ne sont tenues que par le premier moyen : l'audit d'outillage et sa conséquence sur les commits (`tooling-guard`), la preuve de `check` avant un push (consigne de `stacked-tdd-mr`).
- Un agent qui n'a pas `~/.claude/settings.json` ne les rencontre pas. Cas réel : une session cloud du 2026-12-10 sur ce dépôt, sans `mise`, sans `prek`, sans `harness` et sans aucun hook.
- Les règles doivent valoir quel que soit l'endroit où l'agent tourne (décision d'Arnaud, 2026-12-10).
- Le binaire `harness` est déjà distribuable à un dépôt : release GitHub, déclarée dans `mise.toml` (ADR 0009).
- Essai du 2026-12-10 : un `~/.claude/settings.json` écrit par le script de setup d'un environnement cloud est lu par la session. Une sandbox peut donc recevoir les hooks Claude par son environnement, mais l'environnement est un réglage du compte, pas du dépôt.

Spec : `claude/docs/specs/2026-12-10-regles-hors-de-claude-design.md` (HOR-001 à HOR-010).

Options :
1. Tout garder dans les hooks Claude, et poser `settings.json` dans chaque sandbox. Compromis : rien à changer dans les dépôts, mais une session sur un autre environnement, ou un autre outil que Claude Code, n'a aucune règle.
2. Un `.claude/settings.json` commité dans chaque dépôt. Compromis : la règle suit le dépôt, mais reste propre à Claude Code, et l'agent peut modifier le fichier qui le contraint.
3. Descendre dans mise, prek et la CI tout ce qui juge un commit ou un push, et ne garder dans les hooks Claude que ce qui juge un appel d'outil. Compromis : deux endroits où une même règle peut être jugée, et prek doit être installé pour que la règle joue avant la CI.

## Décision

Une règle qui juge un commit, un push ou l'état du dépôt vit dans le dépôt : une tâche mise, lancée par un hook prek ou par `check`, et rejouée par la CI. Les hooks Claude Code ne gardent que ce qui juge un appel d'outil (`require-worktree`, `never-merge`, `cluster-guard`, `shell-guard`, `git-bypass-guard`, `config-guard`, `guard-subagent-model`) et ce qui informe (`tooling-status`, `search-hint`).

En conséquence :
- l'audit d'outillage devient la tâche `lint:tooling`, jouée par `check normal`, `check full` et la CI ;
- la règle « seuls `chore(tooling)` et `docs` passent tant que l'audit échoue » devient un hook prek de l'étape `commit-msg` ;
- la preuve de `check` est relue par un hook prek de l'étape `pre-push`, et dit le niveau qu'elle prouve ;
- tout dépôt outillé déclare `harness` dans son `mise.toml`, et l'audit l'exige.

`tooling-guard` reste : c'est le seul garde d'un dépôt qui n'a encore ni prek ni `stack.toml`.

## Conséquences

- Plus facile : une règle de livraison vaut pour tout agent et tout humain qui commite dans un dépôt outillé, sur le poste, dans une sandbox ou ailleurs ; la CI en est le dernier filet sans dépendre de Claude Code.
- Plus difficile : `harness` devient une dépendance de chaque dépôt outillé, avec sa version épinglée ; elle peut différer de celle du poste, et les deux peuvent juger différemment le temps d'une montée de version.
- Plus difficile : dans un dépôt outillé, `tooling-guard` et le hook `commit-msg` jugent deux fois le même commit sur le poste.
- Un dépôt qui n'a rien ne peut rien imposer : hors du poste, un dépôt non outillé n'est gardé que par l'environnement de la session.
- À revoir si : la double version de `harness` produit des refus contradictoires répétés, ou si un autre moyen que prek s'impose pour les hooks git.
