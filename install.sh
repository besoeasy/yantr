#!/usr/bin/env bash
# yantr node installer — rootless Podman + Quadlet systemd.
#
#   curl -fsSL https://raw.githubusercontent.com/besoeasy/yantr/main/install.sh | PUBLIC_KEY=<panel key> bash
#
# Optional environment:
#   PUBLIC_KEY     panel Ed25519 public key (64 hex chars) — required
#   RABTA          comma-separated relay URLs (required)
#   YANTR_IMAGE  container image (default: ghcr.io/besoeasy/yantr:heatblast)

set -euo pipefail

INSTALL_URL="https://raw.githubusercontent.com/besoeasy/yantr/main/install.sh"
IMAGE="${YANTR_IMAGE:-ghcr.io/besoeasy/yantr:heatblast}"

MODE="install"
PURGE=0
for arg in "$@"; do
  case "$arg" in
    --help|-h|help) MODE="help" ;;
    --uninstall|-u|uninstall) MODE="uninstall" ;;
    --purge|-p) PURGE=1 ;;
    --yes|-y) ;;
    --no-color) export NO_COLOR=1 ;;
    *) echo "warning: unknown option '$arg' (ignored)" ;;
  esac
done

use_color=1
if [ -n "${NO_COLOR:-}" ] || [ ! -t 1 ] || [ "${TERM:-xterm}" = "dumb" ]; then
  use_color=0
fi
if [ "$use_color" -eq 1 ]; then
  BOLD=$'\033[1m'; DIM=$'\033[2m'; RED=$'\033[31m'; GREEN=$'\033[32m'
  YELLOW=$'\033[33m'; CYAN=$'\033[36m'; NC=$'\033[0m'
else
  BOLD=""; DIM=""; RED=""; GREEN=""; YELLOW=""; CYAN=""; NC=""
fi

log()  { echo "${CYAN}▸${NC} $*"; }
ok()   { echo "${GREEN}✔${NC} $*"; }
warn() { echo "${YELLOW}⚠${NC} $*" >&2; }
die()  { echo "${RED}✖${NC} $*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

if [ "$MODE" = "help" ]; then
  cat <<EOF
${BOLD}yantr node installer${NC}

Usage:
  curl -fsSL ${INSTALL_URL} | PUBLIC_KEY=<hex> bash
  curl -fsSL ${INSTALL_URL} | bash -s -- --uninstall [--purge]

Environment:
  PUBLIC_KEY     panel Ed25519 public key (64 hex chars, required for install)
  RABTA          comma-separated relay URLs (required, for example https://rabta.space)
  YANTR_IMAGE  container image to run (default: ghcr.io/besoeasy/yantr:heatblast)
  YANTR_CLOUDFLARED_IMAGE  cloudflared image for internet sharing
                 (default: docker.io/cloudflare/cloudflared:latest)
  NO_COLOR=1     disable colored output

Options:
  --uninstall, -u   remove the yantr service and container
  --purge, -p       with --uninstall, also delete the yantr_data volume
  --help, -h        show this help
EOF
  exit 0
fi

if [ "$(uname -s)" != "Linux" ]; then
  die "yantr runs on Linux with rootless Podman."
fi
if [ "$(id -u)" -eq 0 ]; then
  die "Run as your normal user, not root. Rootless Podman keeps deployed apps unprivileged."
fi

if have sudo; then SUDO="sudo"; else SUDO=""; fi

export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
if [ -z "${DBUS_SESSION_BUS_ADDRESS:-}" ] && [ -S "${XDG_RUNTIME_DIR}/bus" ]; then
  export DBUS_SESSION_BUS_ADDRESS="unix:path=${XDG_RUNTIME_DIR}/bus"
fi

QUADLET_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/containers/systemd"
QUADLET_FILE="$QUADLET_DIR/yantr.container"
SYSTEMCTL="systemctl --user"

if [ "$MODE" = "uninstall" ]; then
  log "Stopping yantr service..."
  $SYSTEMCTL stop yantr.service 2>/dev/null || true
  $SYSTEMCTL disable yantr.service 2>/dev/null || true
  if have podman && podman container exists yantr 2>/dev/null; then
    podman rm -f yantr >/dev/null 2>&1 || true
  fi
  log "Removing Quadlet file..."
  rm -f "$QUADLET_FILE"
  $SYSTEMCTL daemon-reload 2>/dev/null || true
  if [ "$PURGE" -eq 1 ]; then
    log "Purging yantr_data volume..."
    if have podman; then
      podman volume rm -f yantr_data >/dev/null 2>&1 || warn "Could not remove yantr_data (in use?)."
    fi
  fi
  ok "yantr uninstalled."
  exit 0
fi

# ---------------------------------------------------------------------------
# Validate PUBLIC_KEY
# ---------------------------------------------------------------------------
PUBLIC_KEY="${PUBLIC_KEY:-${YANTR_ADMIN_PUBLIC_KEY:-}}"
PUBLIC_KEY="${PUBLIC_KEY#ed25519:}"
PUBLIC_KEY="$(printf '%s' "$PUBLIC_KEY" | tr -d '[:space:]' | tr '[:upper:]' '[:lower:]')"
if [ -z "$PUBLIC_KEY" ]; then
  die "PUBLIC_KEY is required: re-run with PUBLIC_KEY=<your panel public key>."
fi
if ! printf '%s' "$PUBLIC_KEY" | grep -Eq '^[0-9a-f]{64}$'; then
  die "PUBLIC_KEY must be 64 hex characters (the panel's public key, not the node's)."
fi

# ---------------------------------------------------------------------------
# Validate RABTA (comma- or whitespace-separated relay URLs)
# ---------------------------------------------------------------------------
RELAY_URLS=()
IFS=$', \t\n' read -r -a _relay_parts <<< "${RABTA:-}"
for _relay in "${_relay_parts[@]}"; do
  _relay="${_relay#"${_relay%%[![:space:]]*}"}"
  _relay="${_relay%"${_relay##*[![:space:]]}"}"
  _relay="${_relay%/}"
  [ -n "$_relay" ] && RELAY_URLS+=("$_relay")
done
if [ "${#RELAY_URLS[@]}" -eq 0 ]; then
  die "RABTA is required: re-run with RABTA=<relay URLs> (for example https://rabta.space,https://rabta.gupt.app)."
fi
RABTA_JOINED="$(IFS=,; printf '%s' "${RELAY_URLS[*]}")"

# ---------------------------------------------------------------------------
# Podman + rootless socket
# ---------------------------------------------------------------------------
if ! have podman; then
  log "Installing Podman..."
  if have dnf; then
    $SUDO dnf install -y podman uidmap
  elif have apt-get; then
    $SUDO apt-get update -y
    $SUDO apt-get install -y podman uidmap
  elif have pacman; then
    $SUDO pacman -S --noconfirm podman
  elif have zypper; then
    $SUDO zypper install -y podman
  elif have apk; then
    $SUDO apk add podman
  else
    die "No supported package manager found; install Podman manually and retry."
  fi
else
  log "Podman is already installed ($(podman --version 2>/dev/null || echo unknown))."
fi

# The agent shells out to `podman compose` or `podman-compose` to deploy
# stacks; Podman alone ships neither provider.
if ! have podman-compose && ! podman compose version >/dev/null 2>&1; then
  log "Installing podman-compose..."
  if have dnf; then
    $SUDO dnf install -y podman-compose
  elif have apt-get; then
    $SUDO apt-get update -y
    $SUDO apt-get install -y podman-compose
  elif have pacman; then
    $SUDO pacman -S --noconfirm podman-compose
  elif have zypper; then
    $SUDO zypper install -y podman-compose
  elif have apk; then
    $SUDO apk add podman-compose
  else
    warn "No compose provider found; install podman-compose so stacks can deploy."
  fi
else
  log "Compose provider already available."
fi

if have loginctl; then
  linger_now="$(loginctl show-user "$USER" --property=Linger 2>/dev/null || true)"
  if [ "$linger_now" != "Linger=yes" ]; then
    loginctl --no-ask-password enable-linger "$USER" >/dev/null 2>&1 \
      || $SUDO loginctl --no-ask-password enable-linger "$USER" >/dev/null 2>&1 \
      || warn "Could not enable lingering; run: sudo loginctl enable-linger $USER"
  fi
fi

if ! $SYSTEMCTL show-environment >/dev/null 2>&1; then
  log "Starting systemd user manager..."
  $SUDO systemctl start "user@$(id -u).service" >/dev/null 2>&1 || true
  for _ in {1..5}; do
    $SYSTEMCTL show-environment >/dev/null 2>&1 && break
    sleep 1
  done
fi
if ! $SYSTEMCTL show-environment >/dev/null 2>&1; then
  die "Cannot reach the systemd user manager for $USER. Re-run from an SSH login or start user@$(id -u).service."
fi

log "Enabling rootless Podman socket..."
$SYSTEMCTL enable --now podman.socket >/dev/null 2>&1 || $SYSTEMCTL enable --now podman.socket

HOST_SOCK="${XDG_RUNTIME_DIR}/podman/podman.sock"
if [ ! -S "$HOST_SOCK" ]; then
  warn "Podman socket not found at $HOST_SOCK; using it anyway (start podman.socket if needed)."
fi

# ---------------------------------------------------------------------------
# Quadlet unit
# ---------------------------------------------------------------------------
mkdir -p "$QUADLET_DIR"

ENV_LINES="Environment=PUBLIC_KEY=${PUBLIC_KEY}
Environment=CONTAINER_HOST=unix:///run/podman/podman.sock
Environment=PODMAN_SOCKET=/run/podman/podman.sock
Environment=HOST_PODMAN_SOCKET=${HOST_SOCK}
Environment=RABTA=${RABTA_JOINED}"
if [ -n "${PORT:-}" ]; then
  ENV_LINES="${ENV_LINES}
Environment=PORT=${PORT}"
fi
if [ -n "${YANTR_CLOUDFLARED_IMAGE:-}" ]; then
  ENV_LINES="${ENV_LINES}
Environment=YANTR_CLOUDFLARED_IMAGE=${YANTR_CLOUDFLARED_IMAGE}"
fi

cat > "$QUADLET_FILE" <<EOF
[Unit]
Description=yantr node agent
After=network-online.target
Wants=network-online.target

[Container]
Image=${IMAGE}
ContainerName=yantr
Network=host
SecurityLabelDisable=true
${ENV_LINES}
Volume=yantr_data:/data:z
Volume=${HOST_SOCK}:/run/podman/podman.sock
# Read-only host root gives the agent host disk usage, OS release and DMI
# details without granting write access. Submounts follow the host (rslave).
Volume=/:/host:ro,rslave
Volume=/sys:/sys:ro
AutoUpdate=registry

[Service]
Restart=always

[Install]
WantedBy=default.target
EOF

if have podman && podman container exists yantr 2>/dev/null; then
  log "Removing existing standalone yantr container..."
  podman rm -f yantr >/dev/null 2>&1 || true
fi

log "Starting yantr service (first run pulls ${IMAGE})..."
$SYSTEMCTL daemon-reload
$SYSTEMCTL restart yantr.service

for _ in $(seq 1 30); do
  if have curl && curl -fsS -m 2 http://127.0.0.1:2468/api/health >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

if have curl && curl -fsS -m 2 http://127.0.0.1:2468/api/health >/dev/null 2>&1; then
  ok "yantr is running."
else
  warn "Service started; it may still be pulling the image. Check: $SYSTEMCTL status yantr"
fi

NODE_KEY=""
if have curl; then
  NODE_KEY="$(curl -fsS -m 3 http://127.0.0.1:2468/api/node 2>/dev/null | sed -n 's/.*"node_id":"\([0-9a-f]*\)".*/\1/p' | head -n1 || true)"
fi

echo ""
echo "  ${BOLD}Node page:${NC} http://localhost:2468"
if [ -n "$NODE_KEY" ]; then
  echo "  ${BOLD}Node key:${NC}  ${NODE_KEY}"
fi
echo "  ${BOLD}Status:${NC}    $SYSTEMCTL status yantr"
echo "  ${BOLD}Logs:${NC}      journalctl --user -u yantr -f"
echo "  ${BOLD}Uninstall:${NC} curl -fsSL ${INSTALL_URL} | bash -s -- --uninstall"
echo ""
echo "  The node should appear in your yantr panel while the relay is reachable."
echo ""
