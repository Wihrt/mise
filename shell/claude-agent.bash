# The `claude` wrapper: runs the real `claude` with the agent tokens (robot account)
# for that process only; nothing is exported in the calling shell.
claude() {
  local pair secret value
  # `command` bypasses the fnox shell function (absolute path) of `fnox activate`.
  # The launch happens in a subshell: the tokens go through the environment only,
  # never through an argument list (visible in the process table), and the calling
  # shell keeps neither variable.
  (
    for pair in AGENT_GITHUB_TOKEN:GH_TOKEN AGENT_GITLAB_TOKEN:GITLAB_ACCESS_TOKEN; do
      secret=${pair%%:*}
      value=$(command fnox get "$secret" 2>/dev/null)
      if [[ -n $value ]]; then
        export "${pair##*:}=$value"
      else
        echo "claude: $secret absent" >&2
      fi
    done
    # The agent has its own mise folders; the user's installs are read-only to it.
    export MISE_DATA_DIR=$HOME/.local/share/mise-agent
    export MISE_CACHE_DIR=$HOME/.cache/mise-agent
    export MISE_SHARED_INSTALL_DIRS=$HOME/.local/share/mise/installs
    # The function is unset in the subshell: `exec` runs the `claude` executable of PATH.
    unset -f claude
    exec claude "$@"
  )
}
