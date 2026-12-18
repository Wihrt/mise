# The `claude` wrapper: runs the real `claude` with the agent tokens (robot account)
# for that process only; nothing is exported in the calling shell.
claude() {
  # `command` bypasses the fnox shell function (absolute path) of `fnox activate`.
  local env_args=() pair secret value
  for pair in AGENT_GITHUB_TOKEN:GH_TOKEN AGENT_GITLAB_TOKEN:GITLAB_ACCESS_TOKEN; do
    secret=${pair%%:*}
    value=$(command fnox get "$secret" 2>/dev/null)
    if [[ -n $value ]]; then
      env_args+=("${pair##*:}=$value")
    else
      echo "claude: $secret absent" >&2
    fi
  done
  # `env` does not see functions: it runs the `claude` executable of PATH.
  env "${env_args[@]}" claude "$@"
}
