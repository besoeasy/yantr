#!/bin/sh
# Runtime entrypoint: runs the bundled Rabta relay beside the yantr agent.
# Extra arguments replace the default startup (useful for debugging).
set -u

if [ "$#" -gt 0 ]; then
  exec "$@"
fi

rabta_bin="/usr/local/bin/rabta"
yantr_bin="/usr/local/bin/yantr"
rabta_data="/data/rabta"
rabta_port="2469"
rabta_storage="2GB"

mkdir -p "$rabta_data"

# Rabta reads DATA and PORT, so give Rabta fixed values and run it with a
# clean environment: container env such as SYNC, POLICY or RUST_LOG cannot
# change Rabta's behavior. Rabta stays on the container-internal port; yantr
# proxies it at /rabta on port 2468, the only published port.
(
  exec env -i DATA="$rabta_data" PORT="$rabta_port" STORAGE="$rabta_storage" "$rabta_bin"
) &
rabta_pid=$!

"$yantr_bin" &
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
