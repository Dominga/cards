# Installation and updates

[По-русски](deploy.md)

Made for Debian 13 without Docker: nginx ends TLS and serves the app, the
server runs as a service of systemd. A domain with an A (or AAAA) record for
the address of the host is needed, and access as root or through sudo. Ports
80 and 443 have to be free on that address and open to the outside: Let's
Encrypt checks the domain over 80, the family opens the app over 443.

On your own machine: Git, Go 1.27 or newer, Node.js 22.12 or newer, rsync, and
the repository.

## 1. The server

```bash
apt update && apt install -y nginx certbot rsync curl
```

The folder `infra/prod` is needed on the server: copy it there (`scp -r
infra/prod root@cards.example.com:/root/`) or clone the repository there.

## 2. The first run of install.sh

```bash
sudo infra/prod/install.sh --domain cards.example.com
```

The script creates the system account `cards`, the directories, the unit of
systemd `cards.service` with its environment file `/opt/cards/cards.env` (the
address is already written in it) and the site of nginx in two parts. The
part over HTTP (`cards-http`) is switched on at once and answers only the
check of Let's Encrypt, sending everything else to HTTPS; the part with TLS
(`cards`) waits for the certificate. A second run brings the host to the same
state and leaves the environment file and the data alone.

The environment file is read by more than the service: the commands of the
server run by hand take from it what their environment does not carry and
find the database where the service keeps it. Run them as the server:
`sudo -u cards /opt/cards/cards …`.

The site needs a certificate, so the first time its part with TLS is only
written, and the script prints what to do next.

## 3. The certificate

The check of Let's Encrypt goes over HTTP through nginx: it does not have to
be stopped.

```bash
certbot certonly --webroot -w /var/www/letsencrypt -d cards.example.com
```

The certificate renews itself, on the schedule of `certbot.timer`, through
the same check. After a renewal nginx is reloaded by a hook that `install.sh`
has already put there: `/etc/letsencrypt/renewal-hooks/deploy/cards-reload-nginx.sh`.

## 4. install.sh again

```bash
sudo infra/prod/install.sh --domain cards.example.com
```

Now the part with TLS is switched on, nginx checks its configuration and
reloads.

## 5. The app, from your own machine

```bash
./deploy.sh root@cards.example.com        # or a user with the right to sudo
```

The script builds the backend for the architecture of the server and the
frontend, copies them, replaces the files in one step, restarts the service
and waits half a minute for `/health` to answer. If the server does not
answer, it prints the last lines of its log.

`./deploy.sh --dry-run` shows the steps of the server and does nothing.

## 6. The first administrator

Open `https://cards.example.com`: the app offers to create the first
administrator with a one-time token. The token is in the log of the service:

```bash
journalctl -u cards | grep -i token
```

## 7. The check of CalDAV

From your own machine, with the same user name and password:

```bash
cd backend
go run ./cmd/cards caldav-check -url https://cards.example.com -name NAME -password-stdin
```

The command repeats the requests of Calendar and Reminders of an iPhone and
prints the answer to each. What remains is to connect the phone by the steps
in the profile and to check it there.

## Behind a reverse proxy

When another proxy already ends TLS — the central nginx of a home network, a
panel, a tunnel — a second certificate is not needed. The server is installed
the same way, and the site speaks HTTP on port 80 of its host and is switched
on at once:

```bash
sudo infra/prod/install.sh --domain cards.example.com --behind-proxy
./deploy.sh user@host
```

The proxy in front of the host has to:

- pass everything of the domain to port 80 of the host, every method and the
  body as they came: a calendar application starts with `OPTIONS` and
  `PROPFIND` on the root of the site, and it cannot be answered with the page
  of the app;
- let a body through up to 26 MB (`client_max_body_size 26m`): those are the
  attachments;
- name the client in `X-Real-IP` (`proxy_set_header X-Real-IP $remote_addr;`):
  the server trusts this header and counts the failed sign-ins by it;
- not compress and not cache the answers of `/caldav/`: an object is compared
  by the hash of its body.

The host has to take the requests on port 80 from the proxy alone: otherwise
a client could put another address into `X-Real-IP` itself. Usually the
firewall of the host does that.

An example of such a virtual host for nginx is
`infra/prod/nginx-front-example.conf`.

## What is where

| Path | What is there |
|---|---|
| `/opt/cards/cards` | the binary of the server |
| `/opt/cards/cards.env` | the environment of the service and of the commands of the server; edited by hand, install.sh leaves it alone |
| `/opt/cards/data/cards.db` | the database (SQLite, WAL) |
| `/opt/cards/data/files/` | the uploaded files |
| `/opt/cards/data/backup/` | the daily copies of the database |
| `/var/www/cards` | the built app |
| `/etc/nginx/snippets/cards.conf` | what the site of nginx answers |
| `/var/www/letsencrypt` | the files of the check of Let's Encrypt (webroot) |
| `/etc/nginx/sites-available/cards-http` | the site over HTTP: the check of the certificate and the redirect to HTTPS (not there with `--behind-proxy`) |
| `/etc/nginx/sites-available/cards` | the site with TLS, and behind a reverse proxy the site over HTTP |
| `/etc/letsencrypt/renewal-hooks/deploy/cards-reload-nginx.sh` | reloads nginx after a renewal of the certificate |
| `/var/log/nginx/cards.*.log` | the log of nginx |

The service can write only into the data directory; the rest of the file
system is read-only for it.

## An update

```bash
git pull
./deploy.sh root@cards.example.com
```

The migrations of the database are applied when the new version starts. The
schema is not compatible backwards: going back to the old version is possible
only together with a copy of the database made before the update.

## Copies of the database

While the server runs, once a day it copies the database into
`/opt/cards/data/backup/` and keeps the last 14 (`CARDS_BACKUP_KEEP`; `0`
turns them off). A copy can be made by hand on the server too, without
stopping the service:

```bash
sudo -u cards /opt/cards/cards backup   # the service does not have to be stopped
```

The copy is made by the database itself in one moment and is read back before
it counts as ready.

**The attachments are not part of the copy of the database.** So as not to
lose the files, take the folder `data/files/` with the same rsync as the
copies, for example to your own computer:

```bash
rsync -a root@cards.example.com:/opt/cards/data/backup/ cards-backup/
rsync -a root@cards.example.com:/opt/cards/data/files/ cards-files/
```

Restoring from a copy:

```bash
systemctl stop cards
cd /opt/cards/data
mv cards.db cards.db.broken && rm -f cards.db-wal cards.db-shm
cp backup/cards-20260101-030000.db cards.db
chown cards:cards cards.db
systemctl start cards
```

## Diagnostics

```bash
systemctl status cards              # the state of the service
journalctl -u cards -f              # the log of the server
nginx -t && systemctl reload nginx  # after a change to the site of nginx
certbot renew --dry-run           # a trial of the renewal, without replacing the certificate
tail /var/log/nginx/cards.error.log
curl http://127.0.0.1:8620/health   # on the server: whether the server answers
```

If the app opens but the CalDAV account on the phone does not connect, a DAV
request from the root of the site has almost never reached the server: check
that the site of nginx is the one in `infra/prod/nginx-cards.conf`, and run
`caldav-check`.

## Limits

One host, one family. There is no horizontal scaling, no replication and no
failover: a copy of the database and the files on another medium is the whole
protection against loss.
