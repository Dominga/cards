#!/usr/bin/env bash
# Prepares a Debian host for Cards, once: the account and the directories of the
# server, its systemd unit with the environment file, and the site of nginx.
#   sudo ./install.sh --domain cards.example.com [--behind-proxy]
#
# Running it again brings the host to the same state. The environment file and
# the data are left as they are. The part of the site of nginx that speaks plain
# HTTP is switched on at once: it answers the challenge of Let's Encrypt. The
# part with the certificate is switched on once the certificate of the domain
# is there; until then the script says how to get one. With --behind-proxy TLS
# ends at a proxy in front of the host: the site speaks plain HTTP, there is no
# certificate here, and it is switched on at once.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

APP_USER="cards"
APP_DIR="/opt/cards"
DATA_DIR="$APP_DIR/data"
WEB_DIR="/var/www/cards"
UNIT="/etc/systemd/system/cards.service"
ENV_FILE="$APP_DIR/cards.env"
SITE="/etc/nginx/sites-available/cards"
SITE_LINK="/etc/nginx/sites-enabled/cards"
# What both shapes of the site answer.
LOCATIONS="/etc/nginx/snippets/cards.conf"
# The part of the site that speaks plain HTTP: the challenge of Let's Encrypt,
# and a way to HTTPS.
HTTP_SITE="/etc/nginx/sites-available/cards-http"
HTTP_LINK="/etc/nginx/sites-enabled/cards-http"
# Where certbot puts the files of the challenge, with --webroot.
ACME_ROOT="/var/www/letsencrypt"
# Where certbot looks for what to run on the host after a certificate is renewed.
HOOK_DIR="/etc/letsencrypt/renewal-hooks/deploy"
HOOK="$HOOK_DIR/cards-reload-nginx.sh"

DOMAIN=""
BEHIND_PROXY=0
die() { echo "ERROR: $*" >&2; exit 1; }
step() { echo; echo "── $*"; }

usage() {
  cat <<EOF
Usage: $0 --domain NAME [--behind-proxy]

Prepares this host for Cards: the account, the directories, the systemd unit
with its environment file, and the site of nginx for the domain. Without a
certificate of the domain the site answers, over plain HTTP, the challenge of
Let's Encrypt alone, and the script says how to get the certificate through it.

  --domain NAME     the address the family opens, e.g. cards.example.com
  --behind-proxy    TLS ends at a proxy in front of this host: the site speaks
                    plain HTTP on port 80, and there is no certificate here
  -h, --help        show this message
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --domain) DOMAIN="${2:-}"; shift ;;
    --behind-proxy) BEHIND_PROXY=1 ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
  shift
done
[[ -n "$DOMAIN" ]] || { usage >&2; exit 2; }
[[ "$DOMAIN" =~ ^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$ ]] \
  || die "--domain must look like cards.example.com, got $DOMAIN"

# ── Guards ───────────────────────────────────────────────────────────────────
[[ $EUID -eq 0 ]] || die "run as root: sudo $0 --domain $DOMAIN"
grep -qx 'ID=debian' /etc/os-release 2>/dev/null \
  || die "this script is written for Debian: nginx and systemd are placed as Debian places them"
command -v systemctl >/dev/null || die "systemd is not here"
command -v nginx >/dev/null || die "nginx is not installed: apt install nginx"

CERT="/etc/letsencrypt/live/$DOMAIN/fullchain.pem"

step "the account of the server"
if id "$APP_USER" >/dev/null 2>&1; then
  echo "the account $APP_USER is there"
else
  adduser --system --group --home "$APP_DIR" --no-create-home --shell /usr/sbin/nologin "$APP_USER"
  echo "made the system account $APP_USER"
fi

step "the directories"
install -d -o root -g "$APP_USER" -m 0750 "$APP_DIR"
install -d -o "$APP_USER" -g "$APP_USER" -m 0750 "$DATA_DIR" "$DATA_DIR/files"
install -d -o root -g root -m 0755 "$WEB_DIR"
echo "$APP_DIR for the binary, $DATA_DIR for the database and the files, $WEB_DIR for the app"

step "the environment of the server"
# The file is written once: what the family changed in it stays.
if [[ -f "$ENV_FILE" ]]; then
  echo "$ENV_FILE is there and stays as it is"
else
  sed "s#https://cards\.example\.com#https://$DOMAIN#" "$HERE/cards.env.example" >"$ENV_FILE"
  echo "wrote $ENV_FILE with the address https://$DOMAIN"
fi
chown root:"$APP_USER" "$ENV_FILE"
chmod 0640 "$ENV_FILE"

step "the systemd unit"
install -m 0644 "$HERE/cards.service" "$UNIT"
systemctl daemon-reload
systemctl enable cards
if [[ -x "$APP_DIR/cards" ]]; then
  systemctl restart cards
  echo "the server is restarted"
else
  echo "the server starts with the first deploy"
fi

step "the site of nginx"
# What the site answers is the same whichever way TLS arrives.
install -m 0644 "$HERE/snippets/cards.conf" "$LOCATIONS"
# A host without IPv6 cannot listen on [::]: the lines are left out there.
without_ipv6() {
  if [[ ! -e /proc/net/if_inet6 ]]; then grep -v 'listen \[::\]:'; else cat; fi
}

if [[ $BEHIND_PROXY -eq 1 ]]; then
  # TLS ends at the proxy in front; this site speaks plain HTTP and is on at
  # once. A site of the other shape, from an earlier run, goes.
  sed "s/cards\.example\.com/$DOMAIN/g" "$HERE/nginx-cards-behind-proxy.conf" | without_ipv6 >"$SITE"
  ln -sfn "$SITE" "$SITE_LINK"
  rm -f "$HTTP_LINK"
else
  sed "s/cards\.example\.com/$DOMAIN/g" "$HERE/nginx-cards-http.conf" | without_ipv6 >"$HTTP_SITE"
  sed "s/cards\.example\.com/$DOMAIN/g" "$HERE/nginx-cards.conf" | without_ipv6 >"$SITE"

  # The challenge of Let's Encrypt is answered from the first run on: the
  # certificate is asked for and renewed through it, and nginx is never stopped.
  install -d "$ACME_ROOT"
  ln -sfn "$HTTP_SITE" "$HTTP_LINK"
  # A certificate that was renewed is read by nginx when it is told to reload.
  install -d "$HOOK_DIR"
  install -m 0755 "$HERE/reload-nginx.sh" "$HOOK"

  if [[ -f "$CERT" ]]; then
    ln -sfn "$SITE" "$SITE_LINK"
  else
    # The site with the certificate cannot be loaded without it.
    rm -f "$SITE_LINK"
  fi
fi
nginx -t
if systemctl is-active --quiet nginx; then systemctl reload nginx; else systemctl restart nginx; fi

if [[ $BEHIND_PROXY -eq 1 ]]; then
  echo
  echo "The site of $DOMAIN is on over plain HTTP: TLS ends at the proxy in front of this host."
  echo "The proxy sends everything of the domain to port 80 here, names the client in X-Real-IP,"
  echo "and is the only one that reaches port 80 of this host."
  echo "From your own machine, with the repository at hand:"
  echo
  echo "  ./deploy.sh <user>@$(hostname)"
  echo
  echo "Then open https://$DOMAIN and create the first administrator."
elif [[ -f "$CERT" ]]; then
  echo
  echo "Cards is installed here, and the site of $DOMAIN is on."
  echo "From your own machine, with the repository at hand:"
  echo
  echo "  ./deploy.sh <user>@$(hostname)"
  echo
  echo "Then open https://$DOMAIN and create the first administrator."
else
  echo
  echo "The site of $DOMAIN is written to $SITE and waits for its certificate."
  echo "Over plain HTTP it answers one thing: the challenge of Let's Encrypt."
  echo
  echo "Next: the certificate, through that challenge (apt install certbot)."
  echo "Port 80 has to be open to the internet; nginx keeps running:"
  echo
  echo "  certbot certonly --webroot -w $ACME_ROOT -d $DOMAIN"
  echo
  echo "and run this script again: sudo ./install.sh --domain $DOMAIN"
fi
