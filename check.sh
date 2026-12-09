#!/usr/bin/env bash
# Everything CI should run, on your own machine.
#   ./check.sh            backend, frontend, secrets
#   ./check.sh backend    one part: backend | frontend | secrets
set -euo pipefail
cd "$(dirname "$0")"

part="${1:-all}"
step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }

backend() {
  step "backend: gofmt, vet, tests, build"
  local bad
  bad="$(cd backend && gofmt -l .)"
  if [[ -n "$bad" ]]; then
    echo "gofmt needed:" >&2
    echo "$bad" >&2
    exit 1
  fi
  (cd backend && go vet ./... && go test -count=1 ./... && go build -o /dev/null ./cmd/cards)
}

frontend() {
  step "frontend: lint, types, tests, build"
  # A clean install where CI runs (or nothing is installed); locally the running
  # dev server keeps its modules.
  (cd frontend \
    && { [[ -n "${CI:-}" || ! -d node_modules ]] && npm ci --no-audit --no-fund || true; } \
    && npm run lint && npm run typecheck && npm test && npx vite build --outDir "$(mktemp -d)" --emptyOutDir)
}

secrets() {
  step "secrets: gitleaks over the whole history"
  if ! git rev-parse --verify HEAD >/dev/null 2>&1; then
    echo "no commits yet, nothing to scan"
  elif command -v gitleaks >/dev/null 2>&1; then
    gitleaks git . --no-banner --redact
  elif command -v docker >/dev/null 2>&1; then
    docker run --rm -v "$PWD:/repo" zricethezav/gitleaks:latest git /repo --no-banner --redact
  else
    echo "gitleaks is not installed and Docker is unavailable: secrets check skipped"
  fi
}

case "$part" in
  all) backend; frontend; secrets ;;
  backend|frontend|secrets) "$part" ;;
  *)
    echo "Usage: $0 [backend|frontend|secrets]" >&2
    exit 1
    ;;
esac

step "all checks passed"
