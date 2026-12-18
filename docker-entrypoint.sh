#!/bin/sh
# Runtime entrypoint: runs the bundled Rabta relay beside the yantr agent.
# Extra arguments replace the default startup (useful for debugging).
set -u

if [ "$#" -gt 0 ]; then
  exec "$@"
fi

RABTA_BIN="/usr/local/bin/rabta"
YANTR_BIN="/usr/local/bin/yantr"
RABTA_DATA="/data/rabta"
RABTA_PORT="${RABTA_PORT:-2469}"
RABTA_STORAGE="2GB"

mkdir -p "$RABTA_DATA"

# Rabta and yantr both read DATA and PORT, so give Rabta fixed values and run
# it with a clean environment: only RABTA_PORT is configurable, and container
# env such as SYNC, POLICY or RUST_LOG cannot change Rabta's behavior.
(
  exec env -i DATA="$RABTA_DATA" PORT="$RABTA_PORT" STORAGE="$RABTA_STORAGE" "$RABTA_BIN"
) &
rabta_pid=$!

"$YANTR_BIN" &
yantr_pid=$!

shutting_down=0
stop() {
  shutting_down=1
  kill -TERM "$rabta_pid" "$yantr_pid" 2>/dev/null || true
}
trap stop TERM INT

# Wait for either child to exit (or a signal to interrupt wait).
status=0
wait -n "$rabta_pid" "$yantr_pid" || status=$?
if [ "$shutting_down" -eq 0 ]; then
  printf 'yantr-entrypoint: a child exited (status %s), stopping the other\n' "$status" >&2
fi

kill -TERM "$rabta_pid" "$yantr_pid" 2>/dev/null || true
wait "$rabta_pid" 2>/dev/null || true
wait "$yantr_pid" 2>/dev/null || true
exit "$status"
