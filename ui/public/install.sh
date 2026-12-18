#!/usr/bin/env bash
# yantr node installer — rootless Podman + Quadlet systemd.
#
#   curl -fsSL https://yantr.org/install.sh | PUBLIC_KEY=<panel key> bash
#
# Optional environment:
#   PUBLIC_KEY     panel Ed25519 public key (64 hex chars) — required
#   BOOTSTRAP_NODES comma-separated relay URLs (required on first install)
#   YANTR_IMAGE  container image (default: ghcr.io/besoeasy/yantr:heatblast)

set -euo pipefail

INSTALL_URL="https://yantr.org/install.sh"
IMAGE="${YANTR_IMAGE:-ghcr.io/besoeasy/yantr:heatblast}"

MODE="install"
PURGE=0
AUTO_UPDATE=1
for arg in "$@"; do
  case "$arg" in
    --help|-h|help) MODE="help" ;;
    --uninstall|-u|uninstall) MODE="uninstall" ;;
    --purge|-p) PURGE=1 ;;
    --no-auto-update) AUTO_UPDATE=0 ;;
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
  BOOTSTRAP_NODES comma-separated relay URLs (required on first install, for example
                  https://rabta.space,https://rabta.yantr.org)
  YANTR_IMAGE  container image to run (default: ghcr.io/besoeasy/yantr:heatblast)
  NO_COLOR=1     disable colored output

Supported package managers:
  apt-get (Debian/Ubuntu), dnf (Fedora), pacman (Arch Linux)

Options:
  --uninstall, -u     remove the yantr service and container
  --purge, -p         with --uninstall, also delete the yantr_data volume
  --no-auto-update    keep the current image and do not enable podman-auto-update.timer
  --help, -h          show this help
EOF
  exit 0
fi

if [ "$(uname -s)" != "Linux" ]; then
  die "yantr runs on Linux with rootless Podman."
fi
if [ "$(id -u)" -eq 0 ]; then
  die "Run as your normal user, not root. Rootless Podman keeps deployed apps unprivileged."
fi

USER_NAME="$(id -un)"
if have sudo; then SUDO="sudo"; else SUDO=""; fi

PKG_MANAGER=""
if have apt-get; then
  PKG_MANAGER="apt-get"
elif have dnf; then
  PKG_MANAGER="dnf"
elif have pacman; then
  PKG_MANAGER="pacman"
else
  die "No supported package manager found (apt-get, dnf or pacman). Install Podman manually and offer one of these package managers on PATH."
fi

case "$PKG_MANAGER" in
  dnf) ROOTLESS_DEPS=(podman uidmap); ROOTLESS_HELPER_PKG="uidmap" ;;
  pacman) ROOTLESS_DEPS=(podman shadow); ROOTLESS_HELPER_PKG="shadow" ;; # shadow provides newuidmap/newgidmap
  *) ROOTLESS_DEPS=(podman uidmap); ROOTLESS_HELPER_PKG="uidmap" ;;
esac

log "Using package manager: ${PKG_MANAGER} (rootless helper package: ${ROOTLESS_HELPER_PKG})."
APT_UPDATED=0
apt_update_once() {
  if [ "$APT_UPDATED" -eq 0 ]; then
    $SUDO apt-get update -y
    APT_UPDATED=1
  fi
}
install_pkg() {
  case "$PKG_MANAGER" in
    dnf)
      $SUDO dnf install -y "$@"
      ;;
    pacman)
      $SUDO pacman -Sy --needed --noconfirm "$@"
      ;;
    apt-get)
      apt_update_once
      $SUDO apt-get install -y "$@"
      ;;
  esac
}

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

# The container's own hostname is a container ID unless the Quadlet sets it.
# Resolve the host's canonical name (FQDN when configured) at install time and
# pass it both to the container and to the agent as its node name.
NODE_NAME="$(hostname -f 2>/dev/null || true)"
if [ -z "$NODE_NAME" ]; then
  NODE_NAME="$(hostname 2>/dev/null || true)"
fi
if [ -z "$NODE_NAME" ] && [ -r /etc/hostname ]; then
  NODE_NAME="$(head -n 1 /etc/hostname)"
fi
case "$NODE_NAME" in
  ""|*[!A-Za-z0-9._-]*|-*)
    die "Could not resolve a valid host hostname (hostname -f returned '${NODE_NAME}')."
    ;;
esac
log "Using host hostname: ${NODE_NAME}"

# ---------------------------------------------------------------------------
# Validate PUBLIC_KEY
# ---------------------------------------------------------------------------
PUBLIC_KEY="${PUBLIC_KEY:-}"
PUBLIC_KEY="${PUBLIC_KEY#ed25519:}"
PUBLIC_KEY="$(printf '%s' "$PUBLIC_KEY" | tr -d '[:space:]' | tr '[:upper:]' '[:lower:]')"
if [ -z "$PUBLIC_KEY" ]; then
  die "PUBLIC_KEY is required: re-run with PUBLIC_KEY=<your panel public key>."
fi
if ! printf '%s' "$PUBLIC_KEY" | grep -Eq '^[0-9a-f]{64}$'; then
  die "PUBLIC_KEY must be 64 hex characters (the panel's public key, not the node's)."
fi

# ---------------------------------------------------------------------------
# Validate BOOTSTRAP_NODES (comma- or whitespace-separated relay URLs)
# ---------------------------------------------------------------------------
RELAY_URLS=()
declare -A _seen_relays=()
IFS=$', \t\n' read -r -a _relay_parts <<< "${BOOTSTRAP_NODES:-}"
for _relay in "${_relay_parts[@]}"; do
  _relay="${_relay#"${_relay%%[![:space:]]*}"}"
  _relay="${_relay%"${_relay##*[![:space:]]}"}"
  _relay="${_relay%/}"
  [ -n "$_relay" ] || continue
  if ! [[ "$_relay" =~ ^https?://[^/?#]+ ]]; then
    die "BOOTSTRAP_NODES entries must start with http:// or https:// and include a host (got '$_relay')."
  fi
  case "$_relay" in
    *\?*|*\#*) die "BOOTSTRAP_NODES entries must not include a query or fragment (got '$_relay')." ;;
  esac
  if [ -z "${_seen_relays[$_relay]:-}" ]; then
    _seen_relays[$_relay]=1
    RELAY_URLS+=("$_relay")
  fi
done
if [ "${#RELAY_URLS[@]}" -eq 0 ]; then
  die "BOOTSTRAP_NODES is required: re-run with BOOTSTRAP_NODES=<relay URLs> (for example https://rabta.space,https://rabta.yantr.org)."
fi
BOOTSTRAP_NODES_JOINED="$(IFS=,; printf '%s' "${RELAY_URLS[*]}")"

# ---------------------------------------------------------------------------
# Podman + rootless socket
# ---------------------------------------------------------------------------
if ! have podman; then
  log "Installing Podman..."
  install_pkg "${ROOTLESS_DEPS[@]}"
  hash -r
else
  log "Podman is already installed ($(podman --version 2>/dev/null || echo unknown))."
fi

if ! have newuidmap || ! have newgidmap; then
  warn "newuidmap/newgidmap not found; install the ${ROOTLESS_HELPER_PKG} package for rootless Podman."
fi

if ! grep -q "^${USER_NAME}:" /etc/subuid 2>/dev/null || ! grep -q "^${USER_NAME}:" /etc/subgid 2>/dev/null; then
  warn "Missing subordinate UID/GID ranges for $USER_NAME; add them with: sudo usermod --add-subuids 100000-165535 --add-subgids 100000-165535 $USER_NAME"
fi

# The agent shells out to `podman compose` or `podman-compose` to deploy
# stacks; Podman alone ships neither provider.
if ! have podman-compose && ! podman compose version >/dev/null 2>&1; then
  log "Installing podman-compose..."
  if ! install_pkg podman-compose; then
    warn "Could not install podman-compose; install a compose provider so stacks can deploy."
  fi
else
  log "Compose provider already available."
fi

if have loginctl; then
  linger_now="$(loginctl show-user "$USER_NAME" --property=Linger 2>/dev/null || true)"
  if [ "$linger_now" != "Linger=yes" ]; then
    loginctl --no-ask-password enable-linger "$USER_NAME" >/dev/null 2>&1 \
      || $SUDO loginctl --no-ask-password enable-linger "$USER_NAME" >/dev/null 2>&1 \
      || warn "Could not enable lingering; run: sudo loginctl enable-linger $USER_NAME"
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
  die "Cannot reach the systemd user manager for $USER_NAME. Re-run from an SSH login or start user@$(id -u).service."
fi

log "Enabling rootless Podman socket..."
$SYSTEMCTL enable --now podman.socket >/dev/null 2>&1 || $SYSTEMCTL enable --now podman.socket

# Resolve the real host socket rather than assuming ${XDG_RUNTIME_DIR}. The
# systemd user unit's listener is authoritative; podman info and the standard
# runtime dir are fallbacks for custom setups.
systemd_socket_path() {
  $SYSTEMCTL show podman.socket -p Listen --value 2>/dev/null \
    | head -n 1 | sed 's/ (Stream)$//' || true
}

resolve_host_socket() {
  local candidate
  local -a candidates=()

  candidate="$(systemd_socket_path)"
  [ -n "$candidate" ] && candidates+=("$candidate")

  if have podman; then
    candidate="$(podman info --format '{{.Host.RemoteSocket.Path}}' 2>/dev/null | head -n 1 || true)"
    [ -n "$candidate" ] && candidates+=("$candidate")
  fi

  if [ -n "${XDG_RUNTIME_DIR:-}" ]; then
    candidates+=("${XDG_RUNTIME_DIR}/podman/podman.sock")
  fi
  candidates+=("/run/user/$(id -u)/podman/podman.sock")

  for candidate in "${candidates[@]}"; do
    if [ -S "$candidate" ]; then
      printf '%s' "$candidate"
      return 0
    fi
  done

  # Not present yet: return the path the unit was configured to listen on so
  # the caller can wait briefly before failing with a precise message.
  candidate="$(systemd_socket_path)"
  if [ -n "$candidate" ]; then
    printf '%s' "$candidate"
  else
    printf '%s' "/run/user/$(id -u)/podman/podman.sock"
  fi
  return 1
}

HOST_SOCK="$(resolve_host_socket || true)"
if [ -z "$HOST_SOCK" ]; then
  HOST_SOCK="/run/user/$(id -u)/podman/podman.sock"
fi
if [ ! -S "$HOST_SOCK" ]; then
  log "Waiting for Podman socket at $HOST_SOCK..."
  for _ in {1..10}; do
    [ -S "$HOST_SOCK" ] && break
    sleep 1
  done
fi
if [ ! -S "$HOST_SOCK" ]; then
  die "Podman socket not found at $HOST_SOCK. Check: $SYSTEMCTL status podman.socket and $SYSTEMCTL show podman.socket -p Listen."
fi

# ---------------------------------------------------------------------------
# Quadlet unit
# ---------------------------------------------------------------------------
mkdir -p "$QUADLET_DIR"

AUTO_UPDATE_LINE=""
AUTO_UPDATE_MODE="off"
if [ "$AUTO_UPDATE" -eq 1 ]; then
  AUTO_UPDATE_LINE="AutoUpdate=registry"
  AUTO_UPDATE_MODE="registry"
fi

ENV_LINES="Environment=PUBLIC_KEY=${PUBLIC_KEY}
Environment=BOOTSTRAP_NODES=${BOOTSTRAP_NODES_JOINED}
Environment=NAME=${NODE_NAME}
Environment=HOST_PODMAN_SOCKET=${HOST_SOCK}
Environment=AUTO_UPDATE=${AUTO_UPDATE_MODE}"

cat > "$QUADLET_FILE" <<EOF
[Unit]
Description=yantr node agent
After=network-online.target
Wants=network-online.target

[Container]
Image=${IMAGE}
ContainerName=yantr
HostName=${NODE_NAME}
PublishPort=2468:2468
SecurityLabelDisable=true
${ENV_LINES}
Volume=yantr_data:/data:z
Volume=${HOST_SOCK}:/run/podman/podman.sock
# Read-only host root gives the agent host disk usage, OS release and DMI
# details without granting write access. Submounts follow the host (rslave).
Volume=/:/host:ro,rslave
Volume=/sys:/sys:ro
${AUTO_UPDATE_LINE}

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

if [ "$AUTO_UPDATE" -eq 1 ]; then
  log "Enabling daily Podman auto-update timer..."
  if $SYSTEMCTL enable --now podman-auto-update.timer >/dev/null 2>&1; then
    ok "Daily container updates enabled (podman-auto-update.timer)."
  else
    warn "Could not enable podman-auto-update.timer; update the image manually or run: $SYSTEMCTL enable --now podman-auto-update.timer"
  fi
else
  log "Automatic container updates disabled (--no-auto-update)."
fi

if have curl; then
  for _ in $(seq 1 30); do
    if curl -fsS -m 2 http://127.0.0.1:2468/api/health >/dev/null 2>&1; then
      break
    fi
    sleep 1
  done

  if curl -fsS -m 2 http://127.0.0.1:2468/api/health >/dev/null 2>&1; then
    ok "yantr is running as ${NODE_NAME} (http://127.0.0.1:2468)."
  else
    warn "Service started as ${NODE_NAME}; it may still be pulling the image. Check: $SYSTEMCTL status yantr"
  fi
else
  warn "curl is not installed; cannot verify startup. Check: $SYSTEMCTL status yantr"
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
echo "  The node will follow the relay list configured in your yantr panel."
echo ""
