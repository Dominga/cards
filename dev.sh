#!/usr/bin/env bash
# Local development environment: the Go backend and the Vite dev server.
#   ./dev.sh init                Create backend/data and .env from .env.example (once, idempotent)
#   ./dev.sh up                  Start backend and frontend in the background, wait until both answer
#   ./dev.sh down                Stop them
#   ./dev.sh restart             Stop then start
#   ./dev.sh status              Show what is running
#   ./dev.sh logs [target]       Follow logs: backend | frontend (default: both)
#   ./dev.sh caldav-check        Send the requests a calendar application sends and report each answer
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RUN="$ROOT/run"
ENV_FILE="$ROOT/.env"
CMD=${1:-}
FRONTEND_URL="http://127.0.0.1:3000"

# .env feeds the backend through the environment; the Go server reads no dotenv files itself.
load_env() {
  if [[ -f "$ENV_FILE" ]]; then
    set -a
    # shellcheck source=/dev/null
    source "$ENV_FILE"
    set +a
  fi
  : "${CARDS_ADDR:=127.0.0.1:8620}"
  # The Vite dev server proxies to the same address.
  export CARDS_DEV_API="${CARDS_DEV_API:-http://$CARDS_ADDR}"
}

# Each target runs in its own process group whose id is stored in the pid file,
# so the whole tree (go run and its binary, Vite and its workers) is found and stopped together.
group_alive() {
  local pid
  [[ -f "$RUN/$1.pid" ]] || return 1
  pid="$(cat "$RUN/$1.pid")"
  pgrep -g "$pid" >/dev/null 2>&1
}

# run_detached <pidfile> <logfile> <dir> <command...>: runs the command in a session of
# its own. The session leader records its own process id, which is also the group id.
run_detached() {
  local pidfile=$1 logfile=$2 dir=$3
  shift 3
  (
    cd "$dir"
    setsid nohup bash -c 'echo $$ > "$1"; shift; exec "$@"' _ "$pidfile" "$@" >"$logfile" 2>&1 &
  )
}

start() {
  local target=$1
  if group_alive "$target"; then
    echo "$target is already running (pid $(cat "$RUN/$target.pid"))"
    return
  fi
  rm -f "$RUN/$target.pid"
  case "$target" in
    backend)
      run_detached "$RUN/backend.pid" "$RUN/backend.log" "$ROOT/backend" go run ./cmd/cards serve
      ;;
    frontend)
      run_detached "$RUN/frontend.pid" "$RUN/frontend.log" "$ROOT/frontend" \
        node node_modules/vite/bin/vite.js --host 127.0.0.1 --port 3000 --strictPort
      ;;
  esac
  for _ in $(seq 1 50); do
    [[ -s "$RUN/$target.pid" ]] && break
    sleep 0.1
  done
  echo "$target started (pid $(cat "$RUN/$target.pid" 2>/dev/null || echo '?'))"
}

stop() {
  local target=$1 pid
  if ! group_alive "$target"; then
    rm -f "$RUN/$target.pid"
    echo "$target is not running"
    return
  fi
  pid="$(cat "$RUN/$target.pid")"
  kill -TERM -- -"$pid" 2>/dev/null || true
  for _ in $(seq 1 50); do
    group_alive "$target" || break
    sleep 0.1
  done
  kill -KILL -- -"$pid" 2>/dev/null || true
  rm -f "$RUN/$target.pid"
  echo "$target stopped"
}

# wait_for <url> <target>: polls up to a minute; gives up early when the process group is gone.
wait_for() {
  local url=$1 target=$2
  for _ in $(seq 1 300); do
    if curl -fsS -o /dev/null "$url" 2>/dev/null; then
      echo "$target answers at $url"
      return 0
    fi
    group_alive "$target" || break
    sleep 0.2
  done
  echo "$target did not come up; last lines of run/$target.log:" >&2
  tail -n 20 "$RUN/$target.log" >&2 || true
  return 1
}

up() {
  mkdir -p "$RUN"
  load_env
  start backend
  start frontend
  if ! wait_for "http://$CARDS_ADDR/health" backend; then
    stop frontend
    exit 1
  fi
  wait_for "$FRONTEND_URL/" frontend
  echo "Backend:  http://$CARDS_ADDR   (health: /health)"
  echo "App:      $FRONTEND_URL"
}

case "$CMD" in
  init)
    mkdir -p "$RUN" "$ROOT/backend/data"
    if [[ ! -f "$ENV_FILE" ]]; then
      cp "$ROOT/.env.example" "$ENV_FILE"
      echo "Created .env from .env.example"
    fi
    if [[ ! -d "$ROOT/frontend/node_modules" ]]; then
      (cd "$ROOT/frontend" && npm ci --no-audit --no-fund)
    fi
    echo "Ready: $0 up"
    ;;
  up|start)
    up
    ;;
  down|stop)
    stop frontend
    stop backend
    ;;
  restart)
    "$0" down
    up
    ;;
  status|ps)
    for target in backend frontend; do
      if group_alive "$target"; then
        echo "$target: running (pid $(cat "$RUN/$target.pid"))"
      else
        echo "$target: stopped"
      fi
    done
    ;;
  logs)
    target=${2:-}
    case "$target" in
      backend|frontend) tail -n 40 -f "$RUN/$target.log" ;;
      *) tail -n 40 -f "$RUN/backend.log" "$RUN/frontend.log" ;;
    esac
    ;;
  caldav-check)
    load_env
    # The administrator of development mode, unless other credentials are given.
    (cd "$ROOT/backend" && go run ./cmd/cards caldav-check \
      -url "$FRONTEND_URL" \
      -name "${CARDS_CHECK_USER:-admin@cards.local}" \
      -password "${CARDS_CHECK_PASSWORD:-Changeme123!}")
    ;;
  *)
    sed -n '2,8p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
    exit 1
    ;;
esac
