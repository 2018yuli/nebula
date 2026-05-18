ARG BASE_IMAGE=lscr.io/linuxserver/code-server:4.115.0-ls332
ARG CHATGPT_VSIX=openai.chatgpt-0.4.78.vsix
ARG CODEX_CLI_PACKAGE=@openai/codex
ARG MAVEN_VERSION=3.9.9
ARG NPM_REGISTRY=https://registry.npmmirror.com
FROM ${BASE_IMAGE}
ARG CHATGPT_VSIX=openai.chatgpt-0.4.78.vsix
ARG CODEX_CLI_PACKAGE=@openai/codex
ARG MAVEN_VERSION=3.9.9
ARG NPM_REGISTRY=https://registry.npmmirror.com
ENV MAVEN_HOME=/opt/maven
ENV NEBULA_CODEX_API_KEY=__REPLACE_WITH_YOUR_LLM_API_KEY__

USER root

RUN set -eux; \
    if command -v apt-get >/dev/null 2>&1; then \
        apt-get update; \
        DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
            bash \
            ca-certificates \
            curl \
            git \
            golang-go \
            jq \
            nodejs \
            npm \
            openjdk-21-jdk \
            openssh-client \
            python3 \
            python3-pip \
            python3-venv \
            tar \
            sudo \
            fonts-noto-cjk; \
        rm -rf /var/lib/apt/lists/*; \
    elif command -v apk >/dev/null 2>&1; then \
        apk add --no-cache \
            bash \
            ca-certificates \
            curl \
            git \
            go \
            jq \
            nodejs \
            npm \
            openjdk21 \
            openssh-client \
            py3-pip \
            python3 \
            tar \
            sudo \
            font-noto-cjk; \
    elif command -v dnf >/dev/null 2>&1; then \
        dnf install -y \
            bash \
            ca-certificates \
            curl \
            golang \
            jq \
            git \
            java-21-openjdk-devel \
            nodejs \
            npm \
            openssh-clients \
            python3 \
            python3-pip \
            tar \
            sudo \
            google-noto-sans-cjk-fonts; \
        dnf clean all; \
    else \
        echo "No supported package manager found in ${BASE_IMAGE}; choose a Debian/Ubuntu, Alpine, or Fedora base image." >&2; \
        exit 1; \
    fi

RUN set -eux; \
    curl -fsSL "https://archive.apache.org/dist/maven/maven-3/${MAVEN_VERSION}/binaries/apache-maven-${MAVEN_VERSION}-bin.tar.gz" -o /tmp/apache-maven.tar.gz; \
    mkdir -p /opt; \
    tar -xzf /tmp/apache-maven.tar.gz -C /opt; \
    ln -sfn "/opt/apache-maven-${MAVEN_VERSION}" /opt/maven; \
    ln -sfn /opt/maven/bin/mvn /usr/local/bin/mvn; \
    rm -f /tmp/apache-maven.tar.gz; \
    mvn -version

RUN set -eux; \
    npm config set registry "${NPM_REGISTRY}"; \
    npm install -g "${CODEX_CLI_PACKAGE}"; \
    codex --version; \
    npm cache clean --force

COPY ${CHATGPT_VSIX} /opt/nebula/extensions/openai.chatgpt.vsix

COPY root/ /

RUN chmod +x /custom-cont-init.d/50-nebula-code-server-dev-env
