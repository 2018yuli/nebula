FROM debian:bookworm-slim

ENV APP_HOME=/opt/nebula

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata \
    && rm -rf /var/lib/apt/lists/*

WORKDIR ${APP_HOME}

COPY package/ ${APP_HOME}/

RUN chmod +x ${APP_HOME}/nebula \
    && mkdir -p ${APP_HOME}/data /tmp/log/nebula

EXPOSE 8199 8089

CMD ["./nebula"]
