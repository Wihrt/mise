# syntax=docker/dockerfile:1
# Image agent : Claude Code avec les outils du poste (config.toml) et le harnais,
# posés par le profil agent de mise (config.agent.toml, MISE_ENV=agent).
#
# Le contexte de build est la racine du dépôt :
#   docker build -f docker/agent/Dockerfile -t mise-agent .
# Lancer (le dépôt de travail monté dans /workspace) :
#   docker run --rm -it -e ANTHROPIC_API_KEY -e GITHUB_TOKEN -v "$PWD:/workspace" mise-agent
#
# Ce n'est pas une image de service Kubernetes : elle garde un shell et des
# outils, et écrit dans son HOME. Les règles de `dockerfile-restricted` qui
# valent ici sont la base épinglée par condensat et l'utilisateur numérique.
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# Ce que mise et les outils attendent du système ; Docker et skopeo (paquets du
# poste) n'y sont pas : le conteneur n'a pas de démon.
# hadolint ignore=DL3008 # la base est épinglée par condensat, les paquets suivent sa version
RUN apt-get update \
  && apt-get install -y --no-install-recommends \
    bash-completion bzip2 ca-certificates curl git less openssh-client procps unzip xz-utils zstd \
  && rm -rf /var/lib/apt/lists/*

# L'UID de l'agent est celui du propriétaire du dépôt monté : passer
# --build-arg AGENT_UID="$(id -u)" quand il diffère.
ARG AGENT_UID=10001
RUN useradd --uid "${AGENT_UID}" --user-group --create-home --shell /bin/bash agent \
  && install -d -o agent -g agent /workspace

USER ${AGENT_UID}:${AGENT_UID}
ENV HOME=/home/agent \
    MISE_ENV=agent \
    MISE_TRUSTED_CONFIG_PATHS=/workspace \
    PATH=/home/agent/.local/bin:/home/agent/.local/share/mise/shims:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
WORKDIR /home/agent

# mise, à la version essayée avec le profil agent (mise.run n'est pas joignable
# depuis toutes les sandbox, mise.jdx.dev sert le même installeur).
ARG MISE_VERSION=v2026.12.6
RUN curl -fsSL https://mise.jdx.dev/install.sh | MISE_VERSION="${MISE_VERSION}" sh

# Le dépôt est la configuration globale de mise, comme sur un poste.
COPY --chown=${AGENT_UID}:${AGENT_UID} . /home/agent/.config/mise

# Outils et liens du profil agent. `packages` (apt, démon Docker) et `task`
# (secrets demandés au terminal, rtk) sont du poste : un profil ne peut pas les
# retirer, l'appel les saute. Le secret github_token, facultatif, évite la
# limite de l'API GitHub anonyme (60 appels par heure).
RUN --mount=type=secret,id=github_token,uid=${AGENT_UID} \
  if [ -s /run/secrets/github_token ]; then GITHUB_TOKEN="$(cat /run/secrets/github_token)"; export GITHUB_TOKEN; fi \
  && mise bootstrap --yes --skip packages,task \
  && mise cache clear

# Ce que tasks/bootstrap fait sur un poste et qui vaut aussi pour un agent :
# le binaire du harnais, compilé depuis ce commit (les hooks de
# settings.agent.json et le binaire changent ensemble), le serveur MCP de
# Semble, et git authentifié sur GitHub par gh (GITHUB_TOKEN à l'exécution).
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
