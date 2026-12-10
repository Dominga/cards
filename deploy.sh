#!/usr/bin/env bash
# Builds Cards and puts it on a server: the files of the app into
# /var/www/cards, the binary of the server into /opt/cards/cards. The service is
# restarted and asked whether it is well.
#   ./deploy.sh user@host [--arch amd64|arm64] [--dry-run]
#
# infra/prod/install.sh has to have run on the server once. The user there has
# to be root, or one that sudo lets through without a password: the last steps
# are the ones of the service and of the two directories.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# A directory in the home of the user on the server; it goes away with the end.
UPLOAD="cards-deploy"
# The address of the server as install.sh leaves it, read on the server itself.
DEFAULT_ADDR="127.0.0.1:8620"

TARGET=""
ARCH=""
DRY=0
die() { echo "ERROR: $*" >&2; exit 1; }

usage() {
  cat <<EOF
Usage: $0 user@host [--arch amd64|arm64] [--dry-run]

Builds the backend for the server and the frontend, copies both there and
restarts the service. The architecture is asked from the server unless given.
With --dry-run nothing is built or copied: the steps of the server are printed.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --arch) ARCH="${2:-}"; shift ;;
    --dry-run) DRY=1 ;;
    -h|--help) usage; exit 0 ;;
    -*) die "unknown argument: $1" ;;
    *) [[ -z "$TARGET" ]] || die "one server at a time: $TARGET and $1"; TARGET="$1" ;;
  esac
  shift
done
# The steps of the server can be read without a server.
if [[ $DRY -eq 0 ]]; then
  [[ -n "$TARGET" ]] || { usage >&2; exit 2; }
  [[ "$TARGET" == *@* ]] || die "the server is user\@host, got $TARGET"
fi

VERSION="$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)"

# plan is what runs on the server, as root. It takes the directory of the
# upload and the version that is being put on.
plan() {
  cat <<'REMOTE'
set -eu
upload=$1
version=$2
# The server listens where its environment file says.
addr=127.0.0.1:8620
if [[ -f /opt/cards/cards.env ]]; then
  addr="$(sed -n 's/^CARDS_ADDR=//p' /opt/cards/cards.env | tail -1)"
  [[ -n "$addr" ]] || addr=127.0.0.1:8620
fi

# The app: the new files next to the old ones, then in their place in one step.
mkdir -p /var/www /opt/cards
rm -rf /var/www/cards.new
mkdir /var/www/cards.new
cp -a "$upload/www/." /var/www/cards.new/
chown -R root:root /var/www/cards.new
chmod -R u=rwX,go=rX /var/www/cards.new
rm -rf /var/www/cards.old
if [[ -d /var/www/cards ]]; then mv /var/www/cards /var/www/cards.old; fi
mv /var/www/cards.new /var/www/cards
rm -rf /var/www/cards.old

# The server: the new binary takes the place of the old one in one step.
install -o cards -g cards -m 0755 "$upload/cards" /opt/cards/cards.new
mv /opt/cards/cards.new /opt/cards/cards
rm -rf "$upload"

systemctl restart cards
# The server is given half a minute to answer.
for _ in $(seq 1 30); do
  if curl -fsS -o /dev/null "http://$addr/health" 2>/dev/null; then
    echo "Cards $version is on the server and answers."
    exit 0
  fi
  sleep 1
done
echo "the server does not answer on $addr. Last lines of its log:" >&2
journalctl -u cards -n 30 --no-pager >&2
exit 1
REMOTE
}

# ── The server ───────────────────────────────────────────────────────────────
if [[ $DRY -eq 1 ]]; then
  echo "Nothing is built and nothing is copied. These are the steps of the server after the upload:"
  plan
  exit 0
fi

command -v rsync >/dev/null || die "rsync is not installed here"
RIGHTS="$(ssh "$TARGET" 'if [ "$(id -u)" = 0 ]; then echo root; elif sudo -n true 2>/dev/null; then echo sudo; else echo none; fi')"
case "$RIGHTS" in
  root) SUDO=() ;;
  sudo) SUDO=(sudo) ;;
  *) die "the user of $TARGET is neither root nor let through by sudo without a password" ;;
esac
if [[ -z "$ARCH" ]]; then
  case "$(ssh "$TARGET" uname -m)" in
    x86_64) ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    *) die "the server runs on an architecture this script does not know" ;;
  esac
fi

echo "Building Cards $VERSION for linux/$ARCH"
(cd "$ROOT/backend" && CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" \
  go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o bin/cards ./cmd/cards)
(cd "$ROOT/frontend" \
  && { [[ -d node_modules ]] || npm ci --no-audit --no-fund; } \
  && npm run build)

echo "Copying to $TARGET"
WHERE="$(ssh "$TARGET" "rm -rf $UPLOAD && mkdir -p $UPLOAD/www && cd $UPLOAD && pwd")"
rsync -a --delete "$ROOT/frontend/dist/" "$TARGET:$WHERE/www/"
rsync -a "$ROOT/backend/bin/cards" "$TARGET:$WHERE/cards"

ssh "$TARGET" "${SUDO[@]}" bash -s -- "$WHERE" "$VERSION" < <(plan)
