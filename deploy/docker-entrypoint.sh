#!/bin/sh
# Drop root while keeping access to the mounted Docker socket.
#
# The image starts as root only so it can join the socket's host group. After
# that it immediately switches back to the unprivileged application user.
set -eu

RUN_UID="${APP_UID:-10001}"
RUN_GID="${APP_GID:-10001}"
SOCKET="${DOCKER_SOCKET_PATH:-/var/run/docker.sock}"

if [ "$(id -u)" = "0" ]; then
    if [ -n "${DOCKER_GID:-}" ]; then
        RUN_GID="$DOCKER_GID"
    elif [ -S "$SOCKET" ]; then
        detected="$(stat -c '%g' "$SOCKET" 2>/dev/null || true)"
        if [ -n "$detected" ]; then
            RUN_GID="$detected"
        fi
    fi
    case "$RUN_GID" in
        ''|*[!0-9]*)
            echo "docker-entrypoint: DOCKER_GID must be a numeric group id" >&2
            exit 1
            ;;
    esac
    exec su-exec "${RUN_UID}:${RUN_GID}" "$@"
fi

exec "$@"
