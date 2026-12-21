# syntax=docker/dockerfile:1
# Agent image: mise, Claude Code and the harness (conf.d/harness.toml, claude/, the harness binary). Nothing of
# the workstation (config.toml) and no project tool: a repository brings its own tools by its mise.toml (ADR 0013).
#
# The build context is the root of the repository:
#   docker build -f docker/agent/Dockerfile -t mise-agent .
# Run it with the working repository mounted on /workspace:
#   docker run --rm -it -e ANTHROPIC_API_KEY -e GITHUB_TOKEN -v "$PWD:/workspace" mise-agent
#
# This is not a Kubernetes service image: it keeps a shell and tools, and writes into its HOME. Of the rules of
# `dockerfile-restricted`, the base pinned by digest and the numeric user hold here.

# mise, at the version the harness part was tried with. mise.run cannot be reached from every sandbox;
# mise.jdx.dev serves the same installer.
ARG MISE_VERSION=v2026.12.6

# The harness binary, built from this commit with the Go of the repository (.config/mise.toml): the hooks of
# settings.harness.json and the binary change together.
FROM alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc AS build
ARG MISE_VERSION
SHELL ["/bin/ash", "-o", "pipefail", "-c"]
# hadolint ignore=DL3018 # the base is pinned by digest, the packages follow its release
RUN apk add --no-cache bash ca-certificates curl
ENV MISE_TRUSTED_CONFIG_PATHS=/src \
    PATH=/root/.local/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
RUN curl -fsSL https://mise.jdx.dev/install.sh | MISE_VERSION="${MISE_VERSION}" sh
WORKDIR /src
COPY .config/mise.toml .config/mise.toml
RUN mise install go
COPY harness harness
WORKDIR /src/harness
RUN CGO_ENABLED=0 mise exec go -- go build -trimpath -ldflags="-s -w" -o /out/harness ./cmd/harness
RUN CGO_ENABLED=0 mise exec go -- go build -trimpath -ldflags="-s -w" -o /out/qg ./cmd/qg

FROM alpine:3.25@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc
ARG MISE_VERSION
SHELL ["/bin/ash", "-o", "pipefail", "-c"]

# What mise, Claude Code and git expect from the system.
# hadolint ignore=DL3018 # the base is pinned by digest, the packages follow its release
RUN apk add --no-cache bash ca-certificates curl git less openssh-client

# The agent has the UID of the owner of the mounted repository: pass --build-arg AGENT_UID="$(id -u)" when it
# is not 10001.
ARG AGENT_UID=10001
RUN addgroup -g "${AGENT_UID}" agent \
  && adduser -D -u "${AGENT_UID}" -G agent -s /bin/bash agent \
  && install -d -o agent -g agent /workspace

USER ${AGENT_UID}:${AGENT_UID}
ENV HOME=/home/agent \
    MISE_TRUSTED_CONFIG_PATHS=/workspace \
    PATH=/home/agent/.local/bin:/home/agent/.local/share/mise/shims:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
WORKDIR /home/agent

RUN curl -fsSL https://mise.jdx.dev/install.sh | MISE_VERSION="${MISE_VERSION}" sh

# The harness part of the global mise config, and what its links point to. config.toml, tasks/ and rtk/ stay out.
COPY --chown=${AGENT_UID}:${AGENT_UID} conf.d /home/agent/.config/mise/conf.d
COPY --chown=${AGENT_UID}:${AGENT_UID} claude /home/agent/.config/mise/claude
COPY --from=build --chown=${AGENT_UID}:${AGENT_UID} /out/harness /home/agent/.local/bin/harness
COPY --from=build --chown=${AGENT_UID}:${AGENT_UID} /out/qg /home/agent/.local/bin/qg

# The tools and the links of the harness. The optional secret github_token lifts the anonymous quota of the
# GitHub API (60 calls an hour). git is authenticated on GitHub by gh (GITHUB_TOKEN at run time).
RUN --mount=type=secret,id=github_token,uid=${AGENT_UID} \
  if [ -s /run/secrets/github_token ]; then GITHUB_TOKEN="$(cat /run/secrets/github_token)"; export GITHUB_TOKEN; fi \
  && mise bootstrap --yes --skip packages,task \
  && mise cache clear \
  && for host in github.com gist.github.com; do \
    git config --global --add "credential.https://$host.helper" "" \
    && git config --global --add "credential.https://$host.helper" "!/home/agent/.local/share/mise/shims/gh auth git-credential"; \
  done

WORKDIR /workspace
ENTRYPOINT ["claude"]
