# syntax=docker/dockerfile:1
# Agent image: Claude Code with the workstation tools (config.toml) and the harness, laid down by the agent
# profile of mise (config.agent.toml, MISE_ENV=agent).
#
# The build context is the root of the repository:
#   docker build -f docker/agent/Dockerfile -t mise-agent .
# Run it with the working repository mounted on /workspace:
#   docker run --rm -it -e ANTHROPIC_API_KEY -e GITHUB_TOKEN -v "$PWD:/workspace" mise-agent
#
# This is not a Kubernetes service image: it keeps a shell and tools, and writes into its HOME. Of the rules of
# `dockerfile-restricted`, the base pinned by digest and the numeric user hold here.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# What mise and the tools expect from the system. Docker and skopeo, the packages of the workstation, are left
# out: the container has no daemon.
# hadolint ignore=DL3008 # the base is pinned by digest, the packages follow its release
RUN apt-get update \
  && apt-get install -y --no-install-recommends \
    bash-completion bzip2 ca-certificates curl git less openssh-client procps unzip xz-utils zstd \
  && rm -rf /var/lib/apt/lists/*

# The agent has the UID of the owner of the mounted repository: pass --build-arg AGENT_UID="$(id -u)" when it
# is not 10001.
ARG AGENT_UID=10001
RUN useradd --uid "${AGENT_UID}" --user-group --create-home --shell /bin/bash agent \
  && install -d -o agent -g agent /workspace

USER ${AGENT_UID}:${AGENT_UID}
ENV HOME=/home/agent \
    MISE_ENV=agent \
    MISE_TRUSTED_CONFIG_PATHS=/workspace \
    PATH=/home/agent/.local/bin:/home/agent/.local/share/mise/shims:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
WORKDIR /home/agent

# mise, at the version the agent profile was tried with. mise.run cannot be reached from every sandbox;
# mise.jdx.dev serves the same installer.
ARG MISE_VERSION=v2026.12.6
RUN curl -fsSL https://mise.jdx.dev/install.sh | MISE_VERSION="${MISE_VERSION}" sh

# The repository is the global mise config, as on a workstation.
COPY --chown=${AGENT_UID}:${AGENT_UID} . /home/agent/.config/mise

# The tools and the links of the agent profile. `packages` (apt, the Docker daemon) and `task` (secrets asked on
# a terminal, rtk) belong to the workstation: a profile cannot remove them, so the call skips them. The optional
# secret github_token lifts the anonymous quota of the GitHub API (60 calls an hour).
RUN --mount=type=secret,id=github_token,uid=${AGENT_UID} \
  if [ -s /run/secrets/github_token ]; then GITHUB_TOKEN="$(cat /run/secrets/github_token)"; export GITHUB_TOKEN; fi \
  && mise bootstrap --yes --skip packages,task \
  && mise cache clear

# What tasks/bootstrap does on a workstation and an agent needs too: the harness binary, built from this commit
# (the hooks of settings.agent.json and the binary change together), the MCP server of Semble, and git
# authenticated on GitHub by gh (GITHUB_TOKEN at run time).
WORKDIR /home/agent/.config/mise/harness
RUN CGO_ENABLED=0 mise exec -- go build -trimpath -ldflags="-s -w" -o /home/agent/.local/bin/harness ./cmd/harness \
  && mise exec -- go clean -cache -modcache \
  && claude mcp add semble --scope user -- /home/agent/.local/share/mise/shims/semble \
  && for host in github.com gist.github.com; do \
    git config --global --add "credential.https://$host.helper" "" \
    && git config --global --add "credential.https://$host.helper" "!/home/agent/.local/share/mise/shims/gh auth git-credential"; \
  done

WORKDIR /workspace
ENTRYPOINT ["claude"]
