#!/usr/bin/env bash
# Starts a packed Shepherdr beside a real Herdr 0.9.5 and a real Herdr Core 0.1.23, once without
# sign-in and once with it.
#
#     scripts/release/smoke.sh PROGRAM TOOLS NEW_FOLDER
#
# TOOLS is what herdrs.sh makes. NEW_FOLDER's path must be short, because sockets go below it. It uses port 18787, or PORT.
set -euo pipefail
packaged_binary=$1
mkdir "$3"
smoke_root=$(cd "$3" && pwd)
port=${PORT:-18787}
here=$(cd "$(dirname "$0")" && pwd)
tools_dir=$(cd "$2" && pwd)
herdr_binary="$tools_dir/herdr"
core_binary="$tools_dir/herdr-core-0.1.23/herdr-core"
test "$(PATH="$tools_dir:$PATH" command -v herdr)" = "$herdr_binary"

# The core runs in its own session with scratch XDG folders, and its
# update source points nowhere. The names stay short: core refuses
# socket paths, holder sockets included, that the OS cannot bind.
core_root="$smoke_root/hc"
core_socket="$core_root/run/herdr-core/smoke.sock"
mkdir -m 0700 "$core_root"
mkdir -m 0700 "$core_root/config" "$core_root/run" "$core_root/state"
run_core() {
  HC_SESSION=smoke \
    XDG_CONFIG_HOME="$core_root/config" \
    XDG_RUNTIME_DIR="$core_root/run" \
    XDG_STATE_HOME="$core_root/state" \
    HERDR_RELEASES_URL=http://127.0.0.1:9 \
    "$core_binary" "$@"
}

herdr_pid=
core_pid=
shepherdr_pid=
wait_bounded() {
  local pid=$1
  local label=$2
  local seconds=$3
  local allow_failure=$4
  local attempt status
  for ((attempt = 0; attempt < seconds; attempt++)); do
    if ! kill -0 "$pid" 2>/dev/null; then
      if wait "$pid"; then
        return 0
      else
        status=$?
      fi
      if [[ "$allow_failure" == "true" ]]; then
        return 0
      fi
      echo "$label exited with status $status" >&2
      return "$status"
    fi
    sleep 1
  done
  echo "$label did not exit within ${seconds}s" >&2
  return 124
}
terminate_bounded() {
  local pid=$1
  local label=$2
  if ! kill -0 "$pid" 2>/dev/null; then
    wait "$pid" >/dev/null 2>&1 || true
    return 0
  fi
  kill -TERM "$pid" 2>/dev/null || true
  if wait_bounded "$pid" "$label" 10 true; then
    return 0
  fi
  echo "$label ignored TERM; sending KILL" >&2
  kill -KILL "$pid" 2>/dev/null || true
  wait_bounded "$pid" "$label after KILL" 5 true || echo "$label could not be reaped" >&2
  return 1
}
stop_herdr_bounded() {
  local stop_pid
  HERDR_CONFIG_PATH="$smoke_root/herdr/config.toml" HERDR_SOCKET_PATH="$smoke_root/herdr/herdr.sock" "$herdr_binary" server stop >"$smoke_root/herdr-stop.log" 2>&1 &
  stop_pid=$!
  if ! wait_bounded "$stop_pid" "herdr stop command" 10 false; then
    terminate_bounded "$stop_pid" "herdr stop command cleanup" || true
    return 1
  fi
  wait_bounded "$herdr_pid" "Herdr server" 15 false
}
# herdr-core detaches from the command that starts it, so this shell
# cannot wait for it; it watches the process instead.
wait_gone_bounded() {
  local pid=$1
  local label=$2
  local seconds=$3
  local attempt
  for ((attempt = 0; attempt < seconds; attempt++)); do
    if ! kill -0 "$pid" 2>/dev/null; then
      return 0
    fi
    sleep 1
  done
  echo "$label did not exit within ${seconds}s" >&2
  return 124
}
stop_core_bounded() {
  local stop_pid
  run_core server stop --json >"$smoke_root/core-stop.json" 2>"$smoke_root/core-stop.log" &
  stop_pid=$!
  if ! wait_bounded "$stop_pid" "herdr-core stop command" 15 false; then
    terminate_bounded "$stop_pid" "herdr-core stop command cleanup" || true
    return 1
  fi
  if ! grep -F '"stopped":true' "$smoke_root/core-stop.json"; then
    echo "herdr-core did not report that it stopped" >&2
    return 1
  fi
  wait_gone_bounded "$core_pid" "herdr-core" 15
}
cleanup() {
  status=$?
  trap - EXIT
  cleanup_failed=0
  if [[ -n "$shepherdr_pid" ]]; then
    if kill -0 "$shepherdr_pid" 2>/dev/null; then
      if ! terminate_bounded "$shepherdr_pid" "Shepherdr cleanup"; then
        cleanup_failed=1
      fi
    else
      wait "$shepherdr_pid" >/dev/null 2>&1 || true
    fi
  fi
  if [[ -S "$core_socket" ]] || { [[ -n "$core_pid" ]] && kill -0 "$core_pid" 2>/dev/null; }; then
    if ! stop_core_bounded; then
      cleanup_failed=1
      if [[ -n "$core_pid" ]]; then
        kill -KILL "$core_pid" 2>/dev/null || true
        wait_gone_bounded "$core_pid" "herdr-core after KILL" 5 || echo "herdr-core could not be stopped" >&2
      fi
    fi
  fi
  if [[ -n "$herdr_pid" ]]; then
    if kill -0 "$herdr_pid" 2>/dev/null; then
      HERDR_CONFIG_PATH="$smoke_root/herdr/config.toml" HERDR_SOCKET_PATH="$smoke_root/herdr/herdr.sock" "$herdr_binary" server stop >"$smoke_root/herdr-cleanup-stop.log" 2>&1 &
      cleanup_stop_pid=$!
      if ! wait_bounded "$cleanup_stop_pid" "herdr cleanup stop command" 10 false; then
        cleanup_failed=1
        terminate_bounded "$cleanup_stop_pid" "herdr cleanup stop command" || true
      fi
      if ! wait_bounded "$herdr_pid" "Herdr cleanup" 10 true; then
        cleanup_failed=1
        terminate_bounded "$herdr_pid" "Herdr cleanup" || true
      fi
    else
      wait "$herdr_pid" >/dev/null 2>&1 || true
    fi
  fi
  if [[ "$status" -eq 0 && "$cleanup_failed" -ne 0 ]]; then
    status=1
  fi
  exit "$status"
}
trap cleanup EXIT

mkdir -p "$smoke_root/herdr"
HERDR_CONFIG_PATH="$smoke_root/herdr/config.toml" HERDR_SOCKET_PATH="$smoke_root/herdr/herdr.sock" "$herdr_binary" server >"$smoke_root/herdr.log" 2>&1 &
herdr_pid=$!
for _ in $(seq 1 60); do
  if [[ -S "$smoke_root/herdr/herdr.sock" ]]; then
    break
  fi
  sleep 1
done
test -S "$smoke_root/herdr/herdr.sock"
test "$(ps -o uid= -p "$herdr_pid" | tr -d ' ')" = "$(id -u)"
HERDR_CONFIG_PATH="$smoke_root/herdr/config.toml" HERDR_SOCKET_PATH="$smoke_root/herdr/herdr.sock" "$herdr_binary" status server --json >"$smoke_root/herdr-status.json"
grep -F '"running":true' "$smoke_root/herdr-status.json"
grep -F '"version":"0.9.5"' "$smoke_root/herdr-status.json"

run_core server start --json >"$smoke_root/core-start.json" 2>"$smoke_root/core-start.log" &
core_start_pid=$!
if ! wait_bounded "$core_start_pid" "herdr-core start command" 30 false; then
  terminate_bounded "$core_start_pid" "herdr-core start command cleanup" || true
  cat "$smoke_root/core-start.json" "$smoke_root/core-start.log" >&2 || true
  exit 1
fi
core_pid=$(jq -er '.pid | select(type == "number" and . > 0 and . == floor)' "$smoke_root/core-start.json")
test -S "$core_socket"
test "$(ps -o uid= -p "$core_pid" | tr -d ' ')" = "$(id -u)"
run_core server status --json >"$smoke_root/core-status.json"
grep -F "\"pid\":$core_pid," "$smoke_root/core-status.json"
grep -F '"version":"0.1.23"' "$smoke_root/core-status.json"

mkdir -p "$smoke_root/sign-in-off/config" "$smoke_root/sign-in-off/uploads"
XDG_CONFIG_HOME="$smoke_root/sign-in-off/config" PATH="$tools_dir:$PATH" "$packaged_binary" -no-sign-in -listen "127.0.0.1:$port" -herdr-socket "$smoke_root/herdr/herdr.sock" -herdr-core-socket "$core_socket" -upload-parent "$smoke_root/sign-in-off/uploads" >"$smoke_root/sign-in-off.log" 2>&1 &
shepherdr_pid=$!
for _ in $(seq 1 60); do
  if curl -fsS "http://127.0.0.1:$port/healthz" >"$smoke_root/health.txt"; then
    break
  fi
  sleep 1
done
test "$(cat "$smoke_root/health.txt")" = "ok"
test "$(ps -o uid= -p "$shepherdr_pid" | tr -d ' ')" = "$(id -u)"
curl -fsS "http://127.0.0.1:$port/" >"$smoke_root/home.html"
grep -F '<title>Shepherdr</title>' "$smoke_root/home.html"
curl -fsS "http://127.0.0.1:$port/page.wasm" >"$smoke_root/page.wasm"
test -s "$smoke_root/page.wasm"
curl -fsS -D "$smoke_root/brotli.txt" -o /dev/null -H 'Accept-Encoding: gzip, br' "http://127.0.0.1:$port/page.wasm"
grep -i '^content-encoding: br' "$smoke_root/brotli.txt"
if grep -F 'Browser assets are not built' "$smoke_root/home.html"; then
  exit 1
fi
grep -F "herdr_core_socket=$core_socket" "$smoke_root/sign-in-off.log"
# The Home check waits, bounded, until Home reports the Herdr TUI side
# Live and the Herdr Core side Live with its Home at version 0.1.23.
python3 "$here/home_live.py" "$port" 0.1.23
kill -TERM "$shepherdr_pid"
wait_bounded "$shepherdr_pid" "sign-in-off Shepherdr" 15 false
shepherdr_pid=

mkdir -p "$smoke_root/protected/config" "$smoke_root/protected/uploads"
XDG_CONFIG_HOME="$smoke_root/protected/config" PATH="$tools_dir:$PATH" "$packaged_binary" -public-origin https://shepherdr.test -listen "127.0.0.1:$port" -herdr-socket "$smoke_root/herdr/herdr.sock" -herdr-core-socket "$core_socket" -upload-parent "$smoke_root/protected/uploads" >"$smoke_root/protected.log" 2>&1 &
shepherdr_pid=$!
for _ in $(seq 1 60); do
  if curl -fsS -H 'Host: shepherdr.test' -H 'X-Forwarded-Proto: https' "http://127.0.0.1:$port/healthz" >"$smoke_root/protected-health.txt"; then
    break
  fi
  sleep 1
done
test "$(cat "$smoke_root/protected-health.txt")" = "ok"
test "$(ps -o uid= -p "$shepherdr_pid" | tr -d ' ')" = "$(id -u)"
curl -fsS -H 'Host: shepherdr.test' -H 'X-Forwarded-Proto: https' "http://127.0.0.1:$port/" >"$smoke_root/protected-home.html"
grep -F '<title>Shepherdr</title>' "$smoke_root/protected-home.html"
grep -F 'Trust this device' "$smoke_root/protected.log"
kill -TERM "$shepherdr_pid"
wait_bounded "$shepherdr_pid" "protected Shepherdr" 15 false
shepherdr_pid=

stop_core_bounded
core_pid=
stop_herdr_bounded
herdr_pid=
