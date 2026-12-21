---
name: stacked-tdd-mr
description: Use when executing an implementation plan, after superpowers:writing-plans, in a GitHub or GitLab repo.
---

Execute the plan with superpowers:subagent-driven-development. One plan task = one branch = one merge request, stacked (task 1 on `origin/<default>` or the branch the user names; each next branch on the previous one).

Per task:
1. A commit `test(<slug>): acceptance` carrying a `Criteres: <IDs>` line comes BEFORE the `feat(<slug>)` commit. The tests follow the skill `acceptance-tests`. The gate proves in CI that each declared criterion failed at that commit. Tests of behaviour already in place (characterization) add a line `Caracterisation: <IDs>` to that commit; the gate accepts it only in a branch without `feat` commit.
2. Proof: `CHECK_BASE=<branch N-1> ~/.local/bin/harness check run`. When `repo-stack` names a stack skill, then the coverage gate: `~/.local/bin/harness gate coverage --reuse-check --task test --repo <worktree> --coverage <report>`.
3. Push and open the merge request with the forge skill (`forge-gh` or `forge-glab`): base = branch N-1, body lists the criterion IDs.

Once, after the last task:
8. **End.** When `repo-stack` names a Go or Python stack, run `~/.local/bin/harness diagram --repo <stack folder> --spec <spec> --base <stack base>` on the top of the stack, before the final whole-branch review, and put its whole output beside the spec's `## Diagramme` section in the status report and in the final review brief. Then watch CI of all merge requests (forge skill).

Rules:
- Sub-agents run on Sonnet at most; only the final whole-branch review may exceed it.
- A sub-agent's report is a claim: re-run its decisive check and quote command and output.
- Do not invoke finishing-a-development-branch. Never merge on your own (see "Merging a stack").
- `COVERAGE.md` and `--baseline` are written only after a ruling of the orchestrator recorded in the status report, never to make a task pass.
- A criterion changes after code exists through a new `test(<slug>): acceptance, <clause>` commit, never an amend or an edit by another commit.
- No local failure is recorded as "environmental" or "known" without a proven cause: a local red that recurs goes through `superpowers:systematic-debugging` the first time.

## Work without a test
- Non-behavioural fix (lint, formatting, docs, rename, CI config): no criterion, commit type `fix(ci)`, `refactor` or `docs`, then `CHECK_BASE=<branch N-1> ~/.local/bin/harness check run` green.
- Direct fix (only when the user says `fix direct` or `sans TDD`; never your own choice): `git switch -c fix/<slug> origin/<default>`; commit the fix `fix(<scope>): <summary>`. The gate asks no criterion of a range without `feat` commit. Existing tests still guard: the diff touches no test file (`git diff --name-only origin/<default>..HEAD`, quote it), and `harness check run` is green (quote its last line); a kept test that has to change ends the direct fix: stop and say so. Push, open the merge request with the forge skill, body starting with "Fix direct, sans test d'acceptation" and what was run; watch CI until green, then stop with the link.

## Merging a stack
Only when the user asks for it, in that message, for the stack or the merge request they name. An earlier go does not carry over.
1. Stack behind the default branch: rebase it first ("Rebase and conflicts"), wait for green pipelines, and say what the default branch brought in.
2. `harness merge-stack --dry-run <top MR>`: every obstacle is named (`OUTDATED`, `NOT STACKED`, `DRAFT`, `CHECKS FAIL`). Fix what is yours to fix, report the rest.
3. Before that, copy out of the stack's worktree any ignored file worth keeping (the SDD ledger's rulings belong in the status report anyway): cleanup deletes ignored files with the worktree. Then `harness merge-stack <top MR>` (add `--validate '<repo check command>'` when the repo has no pipeline). The hook asks the user; their go covers this stack only. Never call `gh pr merge` or `glab mr merge`. Run it from the main worktree: after `PASS` it removes the worktrees and the local and remote branches of the merged stack (`KEPT` lines name what it left, a `FAIL stack merged, cleanup incomplete` last line means the merge is done but the cleanup is not).
4. Last line `PASS`: report the merged MRs and quote `TREE IDENTICAL` and the check line. Last line `FAIL`: stop and report the output as is (`STOPPED`, `MERGED:`, `REMAINING:`, `TREE DIFFERS`, `CHECKS FAIL`). Repair nothing, revert nothing, do not run it again without a new go.

## Rebase and conflicts
- Base moves during the stack (review on MR N-1): `git rebase --update-refs` from the top, `git push --force-with-lease` each moved branch, then `git fetch origin && CHECK_BASE=<branch N-1> ~/.local/bin/harness check run` on each moved branch before pushing.

## Status report
On request ("status report", "où en est-on", "topo") and at the end of a stack: one Docs artifact per workstream, updated at the same link. Sections: where we are (MR table read via `gh`/`glab` just before writing), what remains, what awaits a decision, evidence. Chat: short result and link.

Templates: `templates/acceptance-criteria.md` (spec criteria).
