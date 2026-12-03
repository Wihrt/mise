# Emplacement des worktrees : `<dépôt>/.claude/worktrees/`

## Intention

Chaque worktree vit sous `<checkout principal>/.claude/worktrees/<nom>`, jamais à côté du clone, pour qu'aucun dossier `xxx-wt-yyy` ne s'accumule à la racine des dossiers de projets.

Cas réel : `~/Documents/Projects/gitlab-tech-orange/c-iam-integration/ui-mfe-domain-b2b-wt-rf-main` et `…-wt-tags`, dossiers frères du clone `ui-mfe-domain-b2b`, créés suivant `claude/skills/parallel-repo-plan-dispatch/SKILL.md:38` (`<main>-wt-<sujet>`) et `templates/task-brief.md:10` (`../REPO_NAME-BRANCH`). Les dépôts `github/*` ont déjà leurs worktrees sous `.claude/worktrees/` (emplacement de Claude Code).

## Objectifs

- La règle est imposée par la garde `require-worktree` : éditions et commits sont refusés dans un worktree mal placé, avec un message qui donne l'emplacement attendu.
- `.claude/worktrees/` est ignoré par git dans tout dépôt, via le gitignore global posé par `mise dot apply`.
- La règle est écrite dans `claude/CLAUDE.md` (section Worktrees) et le skill `parallel-repo-plan-dispatch` ne crée plus de worktree frère.

## Non-objectifs

- Migrer les worktrees existants mal placés : la garde y bloque le travail, l'utilisateur recrée le worktree au bon endroit (choix de l'utilisateur, option 2 sans migration).
- Corriger `HAR-001` en local : il échoue depuis tout dossier sous `$HOME` (mise remonte jusqu'à `/home/<user>` et charge `~/.config/mise/config.toml` avant `MISE_CONFIG_DIR`), sans lien avec l'emplacement des worktrees. La CI reste la référence pour `test:dotfiles`.
- Empêcher `git worktree add` lui-même : la garde agit sur éditions et commits, comme aujourd'hui pour le checkout principal.

## Anti-objectifs

- Bloquer les dépôts jetables (repros dans le scratchpad, dépôts créés par les tests bats) : un dépôt sans remote `origin` n'est pas concerné.
- Changer le comportement actuel de la garde dans le checkout principal (refus, exemption des fichiers ignorés).

## Contraintes

- La garde reste dans `RequireWorktree` (`harness/internal/app/worktree.go`) derrière le port `Checkout` ; git n'est appelé que par l'adaptateur `harness/internal/adapters/git/repo.go` (architecture hexagonale existante).
- Le gitignore global est `~/.config/git/ignore` (chemin par défaut de git, `core.excludesFile` non défini sur le poste). Son contenu actuel (`**/.claude/settings.local.json`) est conservé : l'entrée est posée en mode `line` de `[dotfiles]` (`config.toml`), sur le modèle de `~/.bashrc/local-bin`.

## Approches

1. **Étendre la garde `require-worktree` (retenue).** Même mécanique que le refus dans le checkout principal ; c'est la seule qui garantit le résultat.
2. Consigne seule (CLAUDE.md, skill, gitignore) : écartée par l'utilisateur, rien n'empêche une dérive.
3. Hook git `post-checkout` : ne voit que les créations par git et ne peut pas bloquer proprement ; écartée.

## Décisions

- Un worktree est bien placé quand sa racine se trouve sous `<racine du checkout principal>/.claude/worktrees/`.
- La garde ne s'applique qu'aux dépôts qui ont un remote `origin` (arbitrage de l'orchestrateur, voir anti-objectifs).
- Dans un worktree mal placé, aucune exemption pour les fichiers ignorés (pas de cas réel qui la demande).
- Pas d'ADR : une règle de plus dans une garde existante, pas de décision d'architecture.

## Laissé au constructeur

- La forme de la méthode ajoutée au port `Checkout` et la façon de calculer la racine du checkout principal.
- Le texte exact du message de refus, tant qu'il nomme l'emplacement attendu et une commande `git worktree add` vers cet emplacement.

## Tests

- Garde : bats dans `claude/hooks/tests/`, nouveau fichier, lancé par `test:hooks`, binaire `harness hook require-worktree` alimenté en JSON comme `require-worktree.bats`.
- Gitignore : `.config/tests/dotfiles.bats`, lancé par `test:dotfiles`, sur un `HOME` jetable.

## Critères d'acceptation

### WTL-001 — Édition refusée dans un worktree hors de `.claude/worktrees/`
- **Étant donné** un dépôt avec un remote `origin` et un commit, et un worktree lié créé à côté du clone (hors de `<checkout principal>/.claude/worktrees/`)
- **Quand** un outil d'édition (`Edit`, `Write`, `NotebookEdit`) vise un fichier de ce worktree
- **Alors**
  - la décision est un refus
  - le message nomme le chemin `<checkout principal>/.claude/worktrees/`
  - le message donne une commande `git worktree add` vers ce chemin
- **Frontière** : `harness hook require-worktree`
- Cas réel : `ui-mfe-domain-b2b-wt-rf-main` (voir Intention)

### WTL-002 — Commit refusé dans un worktree hors de `.claude/worktrees/`
- **Étant donné** le même worktree mal placé
- **Quand** la commande Bash est `git commit`, lancée depuis ce worktree, ou `git -C <ce worktree> commit` lancée d'ailleurs
- **Alors**
  - la décision est un refus dans les deux cas
  - le message nomme le chemin `<checkout principal>/.claude/worktrees/`
- **Frontière** : `harness hook require-worktree`

### WTL-003 — Édition et commit autorisés dans un worktree sous `.claude/worktrees/`
- **Étant donné** un dépôt avec un remote `origin` et un worktree lié sous `<checkout principal>/.claude/worktrees/<nom>`
- **Quand** un outil d'édition vise un fichier de ce worktree, puis `git commit` est lancé depuis ce worktree
- **Alors**
  - l'édition est autorisée
  - le commit est autorisé
- **Frontière** : `harness hook require-worktree`

### WTL-004 — Dépôt sans `origin` : emplacement libre
- **Étant donné** un dépôt sans remote, avec un worktree lié créé à côté du clone
- **Quand** un outil d'édition vise un fichier de ce worktree, puis `git commit` est lancé depuis ce worktree
- **Alors**
  - l'édition est autorisée
  - le commit est autorisé
- **Frontière** : `harness hook require-worktree`
- Cas réel : repros dans le scratchpad de session (ledger harness-cleanup, reproduction I3) et dépôts des tests bats (`claude/hooks/tests/cleanup-garde.bats`)

### WTL-005 — `.claude/worktrees/` ignoré par git après déploiement
- **Étant donné** un `HOME` jetable dont `~/.config/git/ignore` contient déjà une ligne `**/.claude/settings.local.json`
- **Quand** `mise dot apply` est lancé avec ce dépôt comme configuration globale
- **Alors**
  - dans un dépôt git neuf sous ce `HOME`, `git check-ignore` reconnaît `.claude/worktrees/x/f`
  - la ligne `**/.claude/settings.local.json` est toujours présente dans `~/.config/git/ignore`
- **Frontière** : `mise dot apply` sur `HOME` jetable (`test:dotfiles`)
- Cas réel : `.claude/` non suivi dans le checkout principal `~/Documents/Projects/github/mise` ; `~/.config/git/ignore` du poste

### WTL-006 — Le refus propose de déplacer le worktree mal placé
- **Étant donné** un dépôt avec un remote `origin` et un worktree lié mal placé, dont la branche est extraite (cas de tout worktree existant : git refuse `git worktree add` d'une branche déjà extraite)
- **Quand** un outil d'édition vise un fichier de ce worktree
- **Alors**
  - le message de refus donne la commande `git worktree move <racine du worktree> <checkout principal>/.claude/worktrees/<nom du dossier du worktree>`
- **Frontière** : `harness hook require-worktree`
- Cas réel : `~/.config/mise-wt-harness`, branche `feat/harness-copilot-fixes-3` extraite (revue finale)
