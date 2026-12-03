# `never-merge` refuse la fusion par l'API de la forge

## Intention

« Never merge on your own » (`claude/CLAUDE.md`, section Merge requests) n'est garanti que pour `gh pr merge` et `glab mr merge` (`harness/internal/app/nevermerge.go`, `forgeMerge`). La même fusion passe par l'API REST ou GraphQL de la forge sans aucune décision du hook.

Cas réel (2026-12-03, entrée JSON envoyée à `harness hook never-merge`, cwd `~/.config/mise`) :

- `glab api -X PUT projects/1/merge_requests/2/merge` → sortie vide, exit 0 ;
- `gh api -X PUT repos/Wihrt/mise/pulls/1/merge` → sortie vide, exit 0 ;
- témoin : `gh pr merge 1` → `permissionDecision: deny`.

De plus `claude/settings.json:8` autorise `Bash(glab api -X PUT projects/*/merge_requests/*)` : la fusion GitLab par l'API passe sans prompt.

## Objectifs

- `never-merge` refuse un appel `gh api` / `glab api` qui fusionne une PR/MR (REST) ou l'active en fusion automatique (GraphQL), avec le message de `gh pr merge` / `glab mr merge`.
- Une lecture (`GET` explicite) et les autres appels d'API restent permis.

## Non-objectifs

- `curl` ou tout autre client HTTP vers l'API : relève du chantier « gardes shell : refus par défaut des lanceurs inconnus ».
- Retirer ou resserrer la permission `settings.json:8` : elle sert à fermer des MR (`claude/skills/parallel-repo-plan-dispatch/SKILL.md:72`, `-f state_event=close`). Un `deny` de hook PreToolUse l'emporte sur une règle `allow` (vérifié dans la documentation des hooks, voir Décisions).
- `gh api graphql --input <fichier>` : la requête n'est pas lisible dans la commande ; elle reste permise (cas jamais vu).

## Approches

1. **Retenue** : reconnaître dans `never-merge` le sous-commande `api` de `gh`/`glab`, lire l'endpoint et la méthode. Petit, dans la garde qui porte déjà la règle.
2. Retirer l'`allow` de `settings.json` : ne ferme que le cas GitLab sans prompt, la fusion reste possible après un « oui » distrait ; ne couvre pas `gh api`.
3. Interdire `gh api` / `glab api` en écriture : casse les usages légitimes des skills (fermeture de MR, lectures paginées).

## Design

Dans `NeverMerge.Evaluate`, pour `gh` et `glab`, quand le premier opérande est `api` :

- **REST** : l'endpoint (premier opérande après `api`) se termine, sans query string, par `/merge` précédé de `merge_requests/<x>` (glab) ou `pulls/<x>` (gh). Refus sauf si la méthode est explicitement `GET` (`-X GET`, `-XGET`, `--method GET`, `--method=GET`, casse indifférente). Sans méthode explicite, refus : glab/gh passent en POST dès qu'un champ est donné, la garde ne recalcule pas cette règle.
- **GraphQL** : endpoint `graphql`, refus si une valeur de `-f`, `-F`, `--raw-field`, `--field` contient `mergePullRequest` ou `enablePullRequestAutoMerge` (gh) ou `mergeRequestAccept` (glab).
- Les options à valeur de `gh api` / `glab api` (`-X`, `--method`, `-f`, `-F`, `--raw-field`, `--field`, `-H`, `--header`, `--hostname`, `--input`, `-q`, `--jq`, `-t`, `--template`, `-p`, `--preview`, `--cache`) ne sont pas prises pour l'endpoint.
- `--help` laisse passer, comme `forgeMerge`.

## Décisions

- Un `deny` de hook l'emporte sur une règle `allow` : la documentation des hooks (https://code.claude.com/docs/en/hooks, champ `permissionDecision` de PreToolUse, lu le 2026-12-03) dit « `"deny"` prevents the tool call », sans exception pour les règles `allow`. La permission `settings.json:8` reste donc en place.

## Critères d'acceptation

### NMA-001 — La fusion d'une MR par l'API GitLab est refusée
- **Étant donné** une commande Bash `glab api -X PUT projects/1/merge_requests/2/merge`
- **Quand** `harness hook never-merge` la juge
- **Alors**
  - la décision est `deny`
  - le message renvoie à `harness merge-stack`
- **Frontière** : `harness hook never-merge`
- **Profils** : `-X PUT`, `--method PUT`, `--method=put`, sans méthode avec `-f merge_when_pipeline_succeeds=true`, endpoint `projects/group%2Frepo/merge_requests/2/merge`
- Cas réel : `glab api -X PUT projects/1/merge_requests/2/merge` → exit 0 sans décision (2026-12-03)

### NMA-002 — La fusion d'une PR par l'API REST GitHub est refusée
- **Étant donné** une commande Bash `gh api -X PUT repos/o/r/pulls/1/merge`
- **Quand** `harness hook never-merge` la juge
- **Alors**
  - la décision est `deny`
  - le message renvoie à `harness merge-stack`
- **Frontière** : `harness hook never-merge`
- **Profils** : `-X PUT`, `--method PUT`, `-XPUT`, `/repos/o/r/pulls/1/merge` (slash initial), `-R o/r` avant `api`
- Cas réel : `gh api -X PUT repos/Wihrt/mise/pulls/1/merge` → exit 0 sans décision (2026-12-03)

### NMA-003 — La fusion ou la fusion automatique par GraphQL est refusée
- **Étant donné** une commande Bash `gh api graphql -f query='mutation { mergePullRequest(input: {pullRequestId: "X"}) { clientMutationId } }'`
- **Quand** `harness hook never-merge` la juge
- **Alors**
  - la décision est `deny`
- **Frontière** : `harness hook never-merge`
- **Profils** : `mergePullRequest` via `-f`, `enablePullRequestAutoMerge` via `-F`, `glab api graphql -f query='mutation { mergeRequestAccept(input: {projectPath: "g/r", iid: "2"}) { errors } }'`

### NMA-004 — Les lectures et les autres appels d'API passent
- **Étant donné** une commande Bash parmi :
  - `gh api -X GET repos/o/r/pulls/1/merge`
  - `glab api projects/:id/merge_requests/2`
  - `glab api -X PUT projects/1/merge_requests/2 -f state_event=close`
  - `gh api graphql -f query='{ viewer { login } }'`
  - `gh api --help`
- **Quand** `harness hook never-merge` la juge
- **Alors**
  - aucune décision `deny` n'est rendue
- **Frontière** : `harness hook never-merge`
- Cas réel : la fermeture de MR de `parallel-repo-plan-dispatch/SKILL.md:72` doit rester possible
