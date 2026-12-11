# Установка и обновление

[In English](deploy.en.md)

Рассчитано на Debian 13 без Docker: nginx завершает TLS и раздаёт приложение,
сервер работает службой systemd. Нужны домен с записью A (или AAAA) на адрес
хоста и доступ с правами root или sudo. Порты 80 и 443 должны быть свободны на
этом адресе и открыты наружу: по 80-му Let's Encrypt проверяет домен, по 443-му
семья открывает приложение.

На своей машине: Git, Go 1.27+, Node.js 22.12+, rsync — и репозиторий.

## 1. Сервер

```bash
apt update && apt install -y nginx certbot rsync curl
```

Каталог `infra/prod` нужен на сервере: скопируйте его (`scp -r infra/prod
root@cards.example.com:/root/`) или склонируйте репозиторий туда.

## 2. Первый запуск install.sh

```bash
sudo infra/prod/install.sh --domain cards.example.com
```

Скрипт создаёт системного аккаунта `cards`, каталоги, юнит systemd
`cards.service` с файлом окружения `/opt/cards/cards.env` (адрес в нём уже
прописан) и сайт nginx из двух частей. Часть по HTTP (`cards-http`) включается
сразу и отвечает только на проверку Let's Encrypt, остальное перенаправляя на
HTTPS; часть с TLS (`cards`) ждёт сертификата. Повторный запуск приводит хост
к тому же состоянию и не трогает файл окружения и данные.

Файл окружения читает не только служба: команды сервера, запущенные руками,
берут из него то, чего нет в их окружении, и находят базу там, где её держит
служба. Запускайте их от имени сервера: `sudo -u cards /opt/cards/cards …`.

Сайту нужен сертификат, поэтому в первый раз его часть с TLS только
записывается, а скрипт печатает, что делать дальше.

## 3. Сертификат

Проверка Let's Encrypt идёт по HTTP через nginx — останавливать его не нужно:

```bash
certbot certonly --webroot -w /var/www/letsencrypt -d cards.example.com
```

Продляется сертификат сам, по расписанию `certbot.timer`, через ту же
проверку. После продления nginx перезагружает хук, который уже положил
`install.sh`, — `/etc/letsencrypt/renewal-hooks/deploy/cards-reload-nginx.sh`.

## 4. Снова install.sh

```bash
sudo infra/prod/install.sh --domain cards.example.com
```

Теперь часть с TLS включается, nginx проверяет конфигурацию и перезагружается.

## 5. Приложение — со своей машины

```bash
./deploy.sh root@cards.example.com        # или пользователь с правом sudo
```

Скрипт собирает бэкенд под архитектуру сервера и фронтенд, копирует их,
заменяет файлы за один шаг, перезапускает службу и ждёт полминуты ответа
`/health`. Если сервер не отвечает, печатает последние строки его журнала.

`./deploy.sh --dry-run` показывает шаги сервера, ничего не делая.

## 6. Первый администратор

Откройте `https://cards.example.com`: приложение предложит создать первого
администратора по одноразовому токену. Токен — в журнале службы:

```bash
journalctl -u cards | grep -i token
```

## 7. Проверка CalDAV

Со своей машины, с тем же логином и паролем:

```bash
cd backend
go run ./cmd/cards caldav-check -url https://cards.example.com -name NAME -password-stdin
```

Команда повторяет запросы Календаря и Напоминаний iPhone и печатает ответ на
каждый. Дальше — подключить телефон по инструкции в профиле и проверить на нём.

## За обратным прокси

Если TLS уже завершает другой прокси — центральный nginx домашней сети,
панель, туннель, — второй сертификат не нужен. Сервер ставится так же, а сайт
говорит по HTTP на 80-м порту своего хоста и включается сразу:

```bash
sudo infra/prod/install.sh --domain cards.example.com --behind-proxy
./deploy.sh user@host
```

Прокси перед хостом обязан:

- пересылать всё для домена на 80-й порт хоста, все методы и тело как есть:
  календарное приложение начинает с `OPTIONS` и `PROPFIND` на корне сайта, и
  ответить ему страницей приложения нельзя;
- допускать тело до 26 МБ (`client_max_body_size 26m`) — это вложения;
- называть клиента в `X-Real-IP` (`proxy_set_header X-Real-IP $remote_addr;`):
  сервер верит этому заголовку и по нему считает неудачные входы;
- не сжимать и не кешировать ответы `/caldav/`: объект сравнивается по хешу
  тела.

Хост должен принимать запросы на 80-м порту только от прокси: иначе клиент мог
бы сам подставить чужой адрес в `X-Real-IP`. Обычно это делает файрвол хоста.

Пример такого vhost'а для nginx — `infra/prod/nginx-front-example.conf`.

## Что где лежит

| Путь | Что там |
|---|---|
| `/opt/cards/cards` | бинарник сервера |
| `/opt/cards/cards.env` | окружение службы и команд сервера; правится руками, install.sh не трогает |
| `/opt/cards/data/cards.db` | база (SQLite, WAL) |
| `/opt/cards/data/files/` | загруженные файлы |
| `/opt/cards/data/backup/` | ежедневные копии базы |
| `/var/www/cards` | собранное приложение |
| `/etc/nginx/snippets/cards.conf` | то, что отвечает сайт nginx |
| `/var/www/letsencrypt` | файлы проверки Let's Encrypt (webroot) |
| `/etc/nginx/sites-available/cards-http` | сайт по HTTP: проверка сертификата и перенаправление на HTTPS (с `--behind-proxy` его нет) |
| `/etc/nginx/sites-available/cards` | сайт с TLS, а за обратным прокси — сайт по HTTP |
| `/etc/letsencrypt/renewal-hooks/deploy/cards-reload-nginx.sh` | перезагружает nginx после продления сертификата |
| `/var/log/nginx/cards.*.log` | журнал nginx |

Служба может писать только в каталог данных; остальная файловая система для
неё read-only.

## Обновление

```bash
git pull
./deploy.sh root@cards.example.com
```

Миграции базы применяются при старте новой версии. Схема назад не
совместима: вернуться к старой версии можно только вместе с копией базы,
сделанной до обновления.

## Копии базы

Пока сервер работает, раз в сутки он копирует базу в `/opt/cards/data/backup/`
и хранит последние 14 (`CARDS_BACKUP_KEEP`; `0` выключает). Копию можно
сделать и руками на сервере, не останавливая службу:

```bash
sudo -u cards /opt/cards/cards backup   # службу останавливать не нужно
```

Копия делается самой базой за один момент и читается обратно, прежде чем
считаться готовой.

**Вложения в копию базы не входят.** Чтобы не потерять файлы, забирайте каталог
`data/files/` тем же rsync'ом, что и копии, — например, на свой компьютер:

```bash
rsync -a root@cards.example.com:/opt/cards/data/backup/ cards-backup/
rsync -a root@cards.example.com:/opt/cards/data/files/ cards-files/
```

Восстановление из копии:

```bash
systemctl stop cards
cd /opt/cards/data
mv cards.db cards.db.broken && rm -f cards.db-wal cards.db-shm
cp backup/cards-20260101-030000.db cards.db
chown cards:cards cards.db
systemctl start cards
```

## Диагностика

```bash
systemctl status cards              # состояние службы
journalctl -u cards -f              # журнал сервера
nginx -t && systemctl reload nginx  # после правки сайта nginx
certbot renew --dry-run           # проба продления сертификата, без его замены
tail /var/log/nginx/cards.error.log
curl http://127.0.0.1:8620/health   # на сервере: отвечает ли сервер
```

Если приложение открылось, а учётная запись CalDAV на телефоне не подключается —
почти всегда DAV-запрос с корня сайта не дошёл до сервера: проверьте, что сайт
nginx тот, что в `infra/prod/nginx-cards.conf`, и запустите `caldav-check`.

## Ограничения

Один хост, одна семья. Горизонтального масштабирования, репликации и
отказоустойчивости нет: копия базы и файлы на другом носителе — вся защита от
потери.
