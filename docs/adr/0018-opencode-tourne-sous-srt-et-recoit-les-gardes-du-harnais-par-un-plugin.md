# 18. OpenCode tourne sous srt et reçoit les gardes du harnais par un plugin

Date : 2026-12-21

## Statut

Proposé

## Contexte

- Le but est l'indépendance vis-à-vis du fournisseur de modèle : « Avec Claude Code, je suis bloqué avec Claude. Avec OpenCode, je suis bloqué avec rien » (Arnaud, 2026-12-21). Aucun composant ne doit restreindre le choix du modèle.
- Le harnais ne parle qu'à Claude Code : `harness hook <nom>` décode le JSON de ses hooks (`harness/internal/adapters/claudecode/hookio.go:13-47`), et les gardes comparent des noms d'outils de Claude Code (`"Bash"` dans `harness/internal/app/shellguard.go:31`, `Edit`, `Write`, `NotebookEdit` dans `harness/internal/domain/hook.go:17-19`).
- L'ADR 0013 prévoit d'être revu « si un autre agent que Claude Code demande une troisième configuration ». C'est le cas.
- OpenCode n'a pas de sandbox : « `shell` runs with the host user's filesystem, process, and network authority » (documentation des permissions d'OpenCode, tickets 48411 et 68165 de `anomalyco/opencode`, ouverts).
- Trois essais jetables ont tourné sur le poste (WSL2) le 2026-12-21, OpenCode 2.6.6 :
  - sous `srt` 0.0.84 (Sandbox Runtime d'Anthropic, bubblewrap et socat) : `touch /usr/x` rend `Read-only file system`, `ls ~/.ssh` rend `No such file or directory`, un hôte hors liste est refusé, le proxy d'entreprise est chaîné sans réglage, les shims mise tournent quand les dossiers de mise sont lisibles, surcoût de 0,45 s au lancement ;
  - sous Docker Sandboxes (`sbx` 0.57.0, une micro-machine virtuelle par sandbox) : Docker privé, clé d'API hors de la sandbox, serveur de l'agent publiable vers l'hôte ; l'image ne vient pas de mise, et une sandbox réserve par défaut la moitié de la mémoire du poste ;
  - un plugin OpenCode refuse un appel d'outil (`permission.evaluate`, ou une exception dans `execute.before`) : la commande n'est pas exécutée et le modèle reçoit la raison.
- Sous `srt`, les sockets Unix sont tout ou rien sous Linux : ouvrir Docker ouvre toute socket lisible, dont celle de l'agent SSH (essai : `ssh-add -l` répond quand `allowAllUnixSockets` vaut `true`).
- Les 11 PR du sandbox de Claude Code (232, 236 à 245) restent ouvertes ; leur ADR 0016 (« la barrière est ce que le shell de l'agent peut atteindre ») n'est pas sur `main`.

Spec : `docs/superpowers/specs/2026-12-21-opencode-sous-barriere-design.md` (OCB-001 à OCB-013).

Options pour la barrière :
1. `srt` autour du processus OpenCode entier. Compromis : garde les outils de mise et démarre en moins d'une seconde, mais le noyau est partagé et Docker s'ouvre avec toutes les sockets.
2. Docker Sandboxes. Compromis : isolation la plus forte et Docker privé, mais une image à construire hors de mise, un compte Docker et une machine virtuelle par session.
3. Un conteneur fait main (`docker/agent`). Compromis : transportable, mais le filtrage réseau reste à construire.

Options pour les gardes :
1. Une commande du harnais par agent, derrière un adaptateur, et un plugin OpenCode qui ne fait que l'appeler. Compromis : les règles restent en Go et testées une fois, au prix d'un processus par appel d'outil.
2. Réécrire les gardes en TypeScript dans le plugin. Compromis : pas de processus, mais deux implémentations à garder d'accord.
3. Les règles `permission` d'OpenCode seules. Compromis : rien à écrire, mais elles ne lisent ni l'état git ni le dépôt.

## Décision

Nous lançons OpenCode sous `srt`, processus entier, avec une politique que le harnais calcule à partir d'une politique déclarée dans ce dépôt et du dépôt de travail courant (`harness barrier run`). Nous servons les gardes du harnais à OpenCode par une seule commande, `harness guard --agent opencode`, derrière un adaptateur qui traduit l'appel d'outil d'OpenCode vers la requête que les gardes jugent déjà ; le plugin OpenCode ne contient aucune règle. Docker reste joignable depuis la barrière (décision d'Arnaud, 2026-12-21) ; le dossier des sockets de session est masqué pour ne pas ouvrir l'agent SSH avec lui. Docker Sandboxes reste le candidat pour un repli transportable ; il n'entre pas dans cette décision.

## Conséquences

- N'importe quel fournisseur déclaré dans OpenCode tourne sous la même barrière et les mêmes gardes : ajouter un fournisseur, c'est ajouter son hôte à la politique.
- Les gardes ont une seule implémentation, jugée par les mêmes tests pour les deux agents ; un garde ajouté vaut pour les deux.
- La barrière arrête les accidents et la lecture des identifiants du poste. Elle n'arrête pas un agent qui sortirait par Docker : la socket Docker donne un accès équivalent à root sur l'hôte.
- Le serveur d'OpenCode lancé sous `srt` n'est pas joignable depuis l'hôte (essai du 2026-12-21) : le pilotage à distance sort de la première version.
- Deux lanceurs coexistent tant que Claude Code reste en service : `claude` et ses hooks, OpenCode et son plugin.
- `srt` est une préversion de recherche (v0.0.84) et OpenCode publie presque chaque jour : chaque montée de version repasse les tests d'acceptation de la barrière.
- À revoir si : `srt` cesse d'être maintenu ou ne tient plus sous WSL2 ; un besoin de Docker privé ou de pilotage à distance devient bloquant (Docker Sandboxes y répond) ; un second poste sans bubblewrap doit lancer l'agent.
