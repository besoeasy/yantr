#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

CONTAINER_NAME="${YANTR_CONTAINER:-yantr-test}"
DATA_VOLUME="${YANTR_DATA_VOLUME:-yantr_test_data}"
IMAGE="${YANTR_IMAGE:-ghcr.io/besoeasy/yantr:heatblast}"
PUBLIC_KEY="${PUBLIC_KEY:-8ac1fc0eb6952d813350bf40de5736c5ec7dedbdb667371a8d7bd22824553858}"
BOOTSTRAP_NODES="${BOOTSTRAP_NODES:-https://rabta.space,https://rabta.yantr.org}"
PORT="${PORT:-2468}"
PODMAN_SOCKET_PATH="${PODMAN_SOCKET_PATH:-/run/user/1000/podman/podman.sock}"
HEALTH_PID=""
CONTAINER_STARTED=0

cleanup() {
  if [ -n "$HEALTH_PID" ]; then
    kill "$HEALTH_PID" >/dev/null 2>&1 || true
  fi
  # Only touch this test container. Other containers, images, volumes and the
  # installed yantr's yantr_data volume stay untouched.
  if [ "$CONTAINER_STARTED" = "1" ]; then
    podman rm -f "$CONTAINER_NAME" >/dev/null 2>&1 || true
  fi
}
on_signal() {
  cleanup
  exit 130
}
trap cleanup EXIT
trap on_signal INT TERM HUP

echo "Stopping and removing old ${CONTAINER_NAME} container..."
podman rm -f "$CONTAINER_NAME" >/dev/null 2>&1 || true

echo "Building ${IMAGE}..."
podman build -t "$IMAGE" .

echo "Starting ${CONTAINER_NAME} in the foreground (removed when this terminal closes)..."
(
  echo "Waiting for yantr health..."
  for _ in $(seq 1 30); do
    if curl -fsS "http://127.0.0.1:${PORT}/api/health" >/dev/null 2>&1; then
      echo "yantr is healthy on port ${PORT}"
      podman ps --filter "name=^${CONTAINER_NAME}$" --format '{{.Names}} {{.Status}}'
      exit 0
    fi
    sleep 1
  done
  echo "yantr did not become healthy on port ${PORT}" >&2
  podman logs --tail 30 "$CONTAINER_NAME" >&2 || true
  podman stop "$CONTAINER_NAME" >/dev/null 2>&1 || true
) &
HEALTH_PID=$!
CONTAINER_STARTED=1

podman run --rm --name "$CONTAINER_NAME" \
  -p "${PORT}:2468" \
  --security-opt label=disable \
  -e PUBLIC_KEY="$PUBLIC_KEY" \
  -e BOOTSTRAP_NODES="$BOOTSTRAP_NODES" \
  -e CONTAINER_HOST=unix:///run/podman/podman.sock \
  -e PODMAN_SOCKET=unix:///run/podman/podman.sock \
  -e HOST_PODMAN_SOCKET="$PODMAN_SOCKET_PATH" \
  -v "${DATA_VOLUME}":/data:z \
  -v "${PODMAN_SOCKET_PATH}":/run/podman/podman.sock \
  -v /:/host:ro,rslave \
  -v /sys:/sys:ro \
  "$IMAGE"
