# Cards

Self-hosted family kanban board with a calendar and a read-only CalDAV feed for
iPhone. One Go binary, SQLite, a React single-page app installed as a PWA.

> Work in progress. The feature list below describes the goal, not the current
> state; see the [changelog](CHANGELOG.md) for what is already done.
>
> [Русская версия README](README.ru.md)

## Features

- Boards, lists and cards with drag and drop, labels, members, checklists,
  attachments and recurring tasks. Completing a recurring card makes the next
  one for the next date; pictures are scaled down in the browser before they
  are uploaded.
- Calendar with standalone events plus a layer of dated cards.
- Per-object privacy: a board, card or event is visible to the whole family or
  only to the members listed on it.
- One account per family member; the first admin is created with a one-time
  setup token, there is no open registration.
- iPhone integration over CalDAV: events and dated cards show up in Calendar,
  cards with a due date show up in Reminders. The phone only reads, with one
  exception: marking a reminder as completed marks the card as done.
- Installable PWA (Add to Home Screen), Russian and English UI.

## Stack

| Layer | Technology |
|---|---|
| Backend | Go, standard library `net/http`, SQLite |
| CalDAV | Small purpose-built implementation (`backend/internal/caldav`) |
| Frontend | Vite, React, TypeScript, Mantine |
| Production | nginx (TLS, static files), systemd, no Docker |

## Development

Requirements: Go 1.27 or newer, Node.js 22.12 or newer.

```bash
./dev.sh init      # once: data directory and .env from .env.example
./dev.sh up        # backend on http://localhost:8620, app on http://localhost:3000
./dev.sh down
./dev.sh caldav-check   # the requests of a calendar application, step by step
./check.sh         # everything CI runs
```

In development mode the server creates a dev admin (`admin@cards.local` /
`Changeme123!`) and sample data. Never run development mode on a public host.

## iPhone

The Calendar and the Reminders of an iPhone read the board over CalDAV. The
profile page of the app shows the address of the calendars together with the
steps of the setup, which end with the name and the password of the account.
Set `CARDS_PUBLIC_URL` in production: the address comes from it, and every
object carries a link to its event or card.

Events and open cards with dates appear in Calendar, cards with a due date in
Reminders. The phone changes one thing: a reminder ticked there marks the card
done, and unticking it opens the card back. Anything else the phone sends is
answered, but the board keeps its own version. A phone picks up changes on its
own schedule and whenever Calendar or Reminders is opened.

## Production

See `docs/deploy.md` (Russian). In short: copy the binary, the static build and
`infra/prod/` to a Debian host, run `infra/prod/install.sh`, point a domain with
a valid TLS certificate at nginx and create the first admin through the setup
page.

## Configuration

Every setting is an environment variable:

| Variable | Default | Meaning |
|---|---|---|
| `CARDS_ENV` | `development` | `production` turns off dev seeds and secures cookies |
| `CARDS_ADDR` | `127.0.0.1:8620` | Listen address |
| `CARDS_DATA_DIR` | `./data` | SQLite database and uploaded files |
| `CARDS_PUBLIC_URL` | empty | Public address, e.g. `https://cards.example.com`; it gives the CalDAV address and the links inside the objects |
| `CARDS_SESSION_TTL` | `336h` | Session lifetime without activity |
| `CARDS_ALLDAY_REMINDER` | `09:00` | Reminder time for cards that have a date but no time |
| `CARDS_MAX_ATTACHMENT_MB` | `25` | Upload limit per file |
| `CARDS_BACKUP_KEEP` | `14` | Copies of the database kept in `CARDS_DATA_DIR/backup`, one a day; `0` turns them off |
| `CARDS_SEED_LANG` | `ru` | Language of the sample board and events in development: `ru` or `en` |

## License

[MIT](LICENSE) © Lex Modyanov
