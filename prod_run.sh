#!/bin/sh
set -eu

[ -f "${PWD}/.prod.env" ] && . "${PWD}/.prod.env"

: ${PROJECT_NAME=$(basename "$PWD")}
: ${PODMAN_NAME=${PROJECT_NAME}_prod}
: ${IMAGE_NAME=${PROJECT_NAME}_prod:latest}

docker run -d \
    --name "${PODMAN_NAME}" \
    --restart unless-stopped \
    -v "${PODMAN_NAME}_store-images:/srv/app/images" \
    -v "${PODMAN_NAME}_store-uploads-garantias:/srv/app/uploads/garantias" \
    --env-file "${PWD}/.env" \
    "$@" \
    "$IMAGE_NAME"

