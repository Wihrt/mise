#!/usr/bin/env bats
# Tests for the forge-API merge rule of never-merge (NMA-*).
hook() { "${HARNESS:?set HARNESS to the harness binary}" hook never-merge "$@"; }

cmd() { jq -nc --arg k "$1" --arg c "$PWD" '{tool_name:"Bash",cwd:$c,tool_input:{command:$k}}'; }
out() { hook <<<"$(cmd "$1")"; }
# denied <command>: deny decision whose message points to harness merge-stack
denied() {
  local o; o=$(out "$1")
  jq -e '.hookSpecificOutput.permissionDecision == "deny"' >/dev/null <<<"$o"
  jq -e '.hookSpecificOutput.permissionDecisionReason | contains("harness merge-stack")' >/dev/null <<<"$o"
}
# allowed <command>: no deny decision
allowed() {
  local o; o=$(out "$1")
  ! jq -e '.hookSpecificOutput.permissionDecision == "deny"' >/dev/null 2>&1 <<<"$o"
}

@test "[NMA-001] glab api -X PUT" { denied 'glab api -X PUT projects/1/merge_requests/2/merge'; }
@test "[NMA-001] glab api --method PUT" { denied 'glab api --method PUT projects/1/merge_requests/2/merge'; }
@test "[NMA-001] glab api --method=put" { denied 'glab api --method=put projects/1/merge_requests/2/merge'; }
@test "[NMA-001] glab api without method, merge_when_pipeline_succeeds" { denied 'glab api projects/1/merge_requests/2/merge -f merge_when_pipeline_succeeds=true'; }
@test "[NMA-001] glab api encoded project path" { denied 'glab api -X PUT projects/group%2Frepo/merge_requests/2/merge'; }

@test "[NMA-002] gh api -X PUT" { denied 'gh api -X PUT repos/o/r/pulls/1/merge'; }
@test "[NMA-002] gh api --method PUT" { denied 'gh api --method PUT repos/o/r/pulls/1/merge'; }
@test "[NMA-002] gh api -XPUT" { denied 'gh api -XPUT repos/o/r/pulls/1/merge'; }
@test "[NMA-002] gh api leading slash" { denied 'gh api -X PUT /repos/o/r/pulls/1/merge'; }
@test "[NMA-002] gh -R before api" { denied 'gh -R o/r api -X PUT repos/o/r/pulls/1/merge'; }

@test "[NMA-004] gh api -X GET merge endpoint" { allowed 'gh api -X GET repos/o/r/pulls/1/merge'; }
@test "[NMA-004] glab api read MR" { allowed 'glab api projects/:id/merge_requests/2'; }
@test "[NMA-004] glab api close MR" { allowed 'glab api -X PUT projects/1/merge_requests/2 -f state_event=close'; }
@test "[NMA-004] gh api graphql read" {
  q='gh api graphql -f query='"'"'{ viewer { login } }'"'"
  allowed "$q"
}
@test "[NMA-004] gh api --help" { allowed 'gh api --help'; }

# NMA-003: GraphQL merge / auto-merge mutations
is_denied() { jq -e '.hookSpecificOutput.permissionDecision == "deny"' >/dev/null <<<"$(out "$1")"; }
@test "[NMA-003] gh api graphql mergePullRequest via -f" {
  is_denied 'gh api graphql -f query='"'"'mutation { mergePullRequest(input: {pullRequestId: "X"}) { clientMutationId } }'"'"
}
@test "[NMA-003] gh api graphql enablePullRequestAutoMerge via -F" {
  is_denied 'gh api graphql -F query='"'"'mutation { enablePullRequestAutoMerge(input: {pullRequestId: "X"}) { clientMutationId } }'"'"
}
@test "[NMA-003] glab api graphql mergeRequestAccept" {
  is_denied 'glab api graphql -f query='"'"'mutation { mergeRequestAccept(input: {projectPath: "g/r", iid: "2"}) { errors } }'"'"
}
