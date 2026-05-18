ARG BASE_IMAGE=lscr.io/linuxserver/nextcloud:33.0.2-ls425
FROM ${BASE_IMAGE}

COPY root/ /

RUN chmod +x /custom-cont-init.d/50-nebula-nextcloud-init
