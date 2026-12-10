#!/bin/sh
set -eu

[ -f "${PWD}/.dev.env" ] && . "${PWD}/.dev.env"

: ${PROJECT_NAME=$(basename "$PWD")}
: ${PODMAN_NAME=${PROJECT_NAME}_dev}
: ${IMAGE_NAME=${PROJECT_NAME}_dev:latest}
: ${SSH_PORT=2222}

mkdir -p "${PWD}/shared"

podman network create --ignore "${PODMAN_NAME}-net"

podman run --rm -d \
    --name "${PODMAN_NAME}-db" \
    --network "${PODMAN_NAME}-net" \
    --network-alias db \
    -v "${PODMAN_NAME}-db-data:/var/lib/postgresql/data" \
    -v "${PWD}/src/db/init.sql:/docker-entrypoint-initdb.d/init.sql:ro" \
    -e POSTGRES_DB="${POSTGRES_DB}" \
    -e POSTGRES_PASSWORD="${POSTGRES_PASSWORD}" \
    docker.io/postgres:16-alpine

podman run --rm -d \
    --name "${PODMAN_NAME}" \
    --network "${PODMAN_NAME}-net" \
    --passwd=false \
    --userns=keep-id:uid=1000,gid=1000 \
    -v "${NIX_STORE}:/nix/store:ro" \
    -v "${PWD}/shared:/home/runner" \
    -v "${PWD}/src:/srv/app" \
    --env-file "${PWD}/.env" \
    -e SSH_PUBKEY="${SSH_PUBKEY}" \
    -p "127.0.0.1:8080:8080" \
    -p "127.0.0.1:${SSH_PORT}:2222" \
    "$IMAGE_NAME"

trap "podman stop '${PODMAN_NAME}' && podman stop '${PODMAN_NAME}-db'" EXIT

eval "$DEV_CMD"
