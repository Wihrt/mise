# RTK sans proxy, compatible avec Remote Control — design

## Intention

Remote Control de Claude Code ne marche pas sur le poste. Deux réglages du
poste en sont la cause :

- `claude/settings.json` met `env.ANTHROPIC_BASE_URL=http://127.0.0.1:8080` :
  Claude passe par `rtk-proxy`. Remote Control refuse une base URL qui n'est pas
  `api.anthropic.com` (rtk, `docs/guide/proxy/overview.md:67`, `:81`).
- `tasks/bootstrap` range la clé de délégation de rtk sous `ANTHROPIC_API_KEY`,
  que `fnox activate` exporte dans chaque shell (`config.toml:109`) : `claude`
  la prend pour s'authentifier à la place du compte claude.ai.

Le poste garde RTK par ses hooks, sans proxy, et la clé de délégation change de
nom.

## Buts, non-buts, anti-buts

- But : une session `claude` du poste peut utiliser Remote Control.
- But : RTK garde ce qui ne dépend pas du proxy : réécriture des commandes
  (`rtk hook claude` sur `PreToolUse`), refus des lectures entières de plus de
  350 lignes renvoyées vers `rtk bulk-read`, tâches `bulk-read` et `code-write`
  vers Haiku.
- But : une session `claude` récupère une part de la compression du proxy par
  le hook `PostToolUse` de `rtk:posthook` : sorties de Bash, Grep, WebFetch et
  WebSearch condensées avant que Claude les lise.
- But : le proxy reste disponible à la demande, par `rtk claude`, pour une
  session qui n'a pas besoin de Remote Control (-56 % de coût mesuré par
  l'utilisateur avec `rtk gain`).
- Non-but : context-mode (évalué le 2026-12-14, test à part plus tard).
- Anti-but : une session `claude` qui perd l'authentification claude.ai, ou un
  bootstrap qui redemande une clé déjà connue.

## Contraintes vérifiées (rtk, branche principale du 2026-12-13)

- Les hooks marchent sans proxy (`docs/guide/proxy/overview.md:22`, `:83`).
- Remote Control est refusé si `ANTHROPIC_BASE_URL` vise autre chose
  qu'`api.anthropic.com`, ou si `ANTHROPIC_API_KEY` est défini
  (https://code.claude.com/docs/en/remote-control.md, « Requirements » et
  « Troubleshooting »).
- `shunt-large-read` est un `[[hook.before_tool.read]]`
  (`engine/builtin/delegate-reads.toml:25`) : le hook l'applique.
- `rtk:posthook` ajoute des règles `hook.after_tool.*`
  (`engine/builtin/posthook.toml`) ; le hook renvoie `updatedToolOutput`
  (`src/hooks/posthook.rs:156`), que Claude Code applique aussi aux outils
  intégrés (https://code.claude.com/docs/en/hooks.md, PostToolUse). Gain non
  publié par rtk (`posthook.toml:7`).
- `rtk claude` démarre le démon s'il ne tourne pas, pose `ANTHROPIC_BASE_URL`
  pour ce seul processus et lance `claude` ; rien n'est écrit
  (`docs/guide/proxy/overview.md:99-105`).
- `bulk-read` et `code-write` appellent `api.anthropic.com` directement avec la
  variable nommée par `api_key_env`, de nom libre (`src/core/task_cmd.rs:355-364`).
- `rtk init --global --auto-patch`, relancé par le bootstrap, ne pose jamais
  `ANTHROPIC_BASE_URL` (`src/hooks/init/mod.rs:1127-1133`).
- Le hook `SessionStart` de rtk ne sert qu'à relancer un démon visé par un
  `ANTHROPIC_BASE_URL` local (`overview.md:89-93`) ; `rtk claude` le démarre
  lui-même.

## Approches

1. **Posthook dans `claude`, proxy à la demande par `rtk claude`** (choisie) :
   Remote Control dans les sessions `claude`, compression partielle par le
   hook ; compression complète quand on lance `rtk claude`, sans Remote
   Control.
2. Posthook seul, `rtk-proxy` retiré : plus simple, mais perd le proxy et ses
   -56 % même quand Remote Control n'est pas utile.
3. Proxy derrière un mitmproxy en `HTTPS_PROXY` (recette Headroom
   `examples/claude_code_remote_control`) : toute la compression avec Remote
   Control, au prix d'une CA locale et d'un démon dont dépend tout le réseau de
   Claude. Écartée.

## Ce qui change

- `claude/settings.json` :
  - plus de `env.ANTHROPIC_BASE_URL` ;
  - plus de hook `SessionStart` `rtk hook claude` ;
  - un hook `PostToolUse` `rtk hook claude` sur
    `Bash|Read|Grep|Glob|WebFetch|WebSearch` (le matcher que `rtk init`
    calcule pour `rtk:posthook`, `src/hooks/constants.rs:192-197`) ;
  - le hook `PreToolUse` `rtk hook claude` reste.
- `rtk/pipeline.toml` :
  - `extends = ["rtk:proxy", "rtk:posthook", "rtk:delegate-reads"]` ; les
    règles du proxy (`rtk:proxy`, `override.normalize`, `ccr`) restent pour
    les sessions `rtk claude` ;
  - `api_key_env = "RTK_ANTHROPIC_API_KEY"`, aussi dans
    `rtk/pipelines/shadow/retire-tooluse.toml` ;
  - `when.file_lines_gt = 350` à la place de `when = { … }`, qui remplaçait
    toute la condition et perdait l'exclusion des images et des PDF
    (`docs/guide/pipelines/writing-pipelines.md:268-270`).
- `config.toml` : `rtk-proxy` reste.
- `tasks/bootstrap` : demande `RTK_ANTHROPIC_API_KEY`. Si fnox a encore
  `ANTHROPIC_API_KEY` et pas le nouveau nom, il reporte la valeur sous le
  nouveau nom et retire l'ancien, sans question.
- `README.md` : table des secrets ; section rtk : `claude` (Remote Control,
  hooks) ou `rtk claude` (proxy, sans Remote Control) ; phrase « ajoute le
  proxy rtk ». L'image agent garde `-e ANTHROPIC_API_KEY` : c'est la clé de
  Claude lui-même, et elle n'a pas rtk.
- `.config/tests/dotfiles.bats` SEP-002 : la clause « porte
  `ANTHROPIC_BASE_URL` » est retirée (remplacée par RCT-001).

Pas d'ADR : on retire une route vers l'API par défaut, le proxy reste tel quel
à la demande.

## Laissé au constructeur

- La forme du test du bootstrap (fnox factice sur le `PATH`, ou migration
  extraite dans un script à part que le bootstrap appelle).
- `rtk` déclaré dans le `mise.toml` du dépôt pour les tests RCT-004 et RCT-005.

## Critères d'acceptation

### RCT-001 — Le poste ne redirige pas l'API de Claude
- **Étant donné** un `HOME` jetable
- **Quand** la configuration du poste est posée (`mise dot apply`)
- **Alors**
  - `~/.claude/settings.json` n'a pas de `env.ANTHROPIC_BASE_URL`
  - `~/.claude/settings.json` lance `rtk hook claude` avant les appels `Bash` et `Read`
  - `~/.claude/settings.json` lance `rtk hook claude` après les appels `Bash`, `Grep` et `WebFetch`
- **Frontière** : `mise dot apply` sur un `HOME` jetable
- **Cas réel** : `claude/settings.json:3`, Remote Control refusé sur le poste

### RCT-002 — Le bootstrap migre la clé de délégation sans question
- **Étant donné** un fnox global qui a `ANTHROPIC_API_KEY=<v>` et pas `RTK_ANTHROPIC_API_KEY`, sans terminal
- **Quand** la tâche `bootstrap` tourne
- **Alors**
  - fnox a `RTK_ANTHROPIC_API_KEY=<v>`
  - fnox n'a plus `ANTHROPIC_API_KEY`
- **Frontière** : tâche `tasks/bootstrap`, fnox global d'un `HOME` jetable
- **Cas réel** : `tasks/bootstrap:47`, secret posé sur le poste sous l'ancien nom

### RCT-003 — La délégation lit la clé que le bootstrap range
- **Étant donné** le nom de secret que la tâche `bootstrap` range pour rtk
- **Quand** on lit chaque fichier de pipeline rtk du dépôt
- **Alors**
  - chaque `upstream` Anthropic lit la clé dans une variable de ce nom
  - ce nom n'est pas `ANTHROPIC_API_KEY`
- **Frontière** : fichiers du dépôt (`tasks/bootstrap`, `rtk/`)

### RCT-004 — Une lecture entière d'image ou de PDF n'est pas renvoyée vers bulk-read
- **Étant donné** la configuration rtk du poste posée dans un `HOME` jetable, un fichier `.png` et un fichier `.go` de plus de 350 lignes
- **Quand** `rtk hook claude` reçoit un `PreToolUse` `Read` sans `offset` ni `limit` sur chacun
- **Alors**
  - la lecture du `.png` n'est pas refusée
  - la lecture du `.go` est refusée
- **Frontière** : `rtk hook claude`, entrée JSON du hook
- **Cas réel** : `rtk/pipeline.toml`, `[override.shunt-large-read] when = { … }` qui écrase `extension_not_in` de `engine/builtin/delegate-reads.toml:27`

### RCT-005 — Une longue sortie de commande arrive condensée, et reste récupérable
- **Étant donné** la configuration rtk du poste posée dans un `HOME` jetable, et une commande Bash non réécrite par rtk dont la sortie fait 1 000 lignes
- **Quand** `rtk hook claude` reçoit le `PostToolUse` `Bash` de cette sortie
- **Alors**
  - la sortie renvoyée à Claude est plus courte que l'originale
  - elle garde la première et la dernière ligne de l'originale
  - `rtk recall` sur la référence qu'elle indique rend la sortie complète
- **Frontière** : `rtk hook claude`, entrée JSON du hook ; `rtk recall`
