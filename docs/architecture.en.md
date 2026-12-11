# Architecture

[По-русски](architecture.md)

## What it is made of

```
Browser / PWA ────────────┐
Calendar and Reminders ───┤ HTTPS
iPhone (CalDAV)           │
                         ▼
            nginx: TLS, the static files of the app
              /            the page of the app
              /api/                        → Go server
              /caldav/                     → Go server
              DAV methods on any address   → Go server
                         ▼
            cards: one Go binary (systemd)
              SQLite   /opt/cards/data/cards.db
              files    /opt/cards/data/files/
              copies   /opt/cards/data/backup/
```

One Go process does everything but the static files, with no other services
behind it. nginx ends TLS and serves the built app; everything else goes to
Go.

## Folders of the repository

| Folder | What is in it |
|---|---|
| `backend/cmd/cards` | the command: `serve`, `adduser`, `passwd`, `setup-token`, `backup`, `caldav-check` |
| `backend/internal/app` | the server put together, the first run, the sample data |
| `backend/internal/api` | the JSON API under `/api/v1` |
| `backend/internal/auth` | Argon2id passwords, sessions, Basic auth, the limiter of sign-in |
| `backend/internal/store` | SQLite: migrations and queries |
| `backend/internal/caldav`, `ics` | CalDAV for the phone and the making of iCalendar |
| `backend/internal/calcheck` | a walk through the requests of a calendar application |
| `backend/internal/backup` | the daily copies of the database |
| `backend/internal/files`, `recur`, `web`, `config`, `zone` | the files of attachments, the rules of repeating, the answers of HTTP, the settings, the time zone of an account |
| `backend/migrations` | the numbered SQL files of the schema |
| `frontend/src` | `app` (the shell), `features` (the board, the calendar, the card, the profile…), `shared` (the API, the libraries), `locales` |
| `infra/prod` | the unit of systemd, the site of nginx, `install.sh`, a sample of the environment file |
| `docs` | this folder |

## Backend

- The standard library `net/http`, no web framework. The routes are in
  `api.Server.Mount` and `caldav.Server.Mount`; every answer passes through
  `web.Log` and `web.Recover`.
- **One connection to the database.** The whole app is one process with a
  handful of users, and one connection keeps every request one after another,
  without “database is locked” errors. So the queries never read rows inside
  an open cursor: they read them into a slice first.
- **The schema.** A change to the schema is a new numbered file in
  `backend/migrations/`; they are built into the binary and applied at
  startup. A migration that was released is never edited.
- **The counter of changes** (`sync_seq`). Every write that changes what a
  calendar client sees increases it in the same transaction: it is the
  `getctag` of the collections of CalDAV.
- **A request whose client went away** gets 499 and is not counted as an
  error.
- **The first run.** As long as there is no administrator, the server prints a
  one-time token to its log; with it the first administrator is created on
  the page `/setup`. There is no open registration.
- **The time zone.** An account has a `time_zone`, a name of a zone from the
  tz database (`Europe/Moscow`); it is an empty string until one is chosen.
  Only a name of the database is taken: not a file on the server and not the
  clock of the server (`internal/zone`); the database itself is built into the
  binary. In this zone the server counts the days of a user — which day is
  “today” for a repeating card — and tells the phone the times of cards
  ([caldav.en.md](caldav.en.md)). Without a zone, by the clock of the server.

## Frontend

- Vite, React, TypeScript, Mantine. The board is `@hello-pangea/dnd`, the
  calendar is `@mantine/schedule`.
- **The session.** The server sets an HttpOnly cookie; the client keeps
  nothing between the loads of a page. `GET /api/v1/meta` gives the user and
  the CSRF token; every request that changes something carries the header
  `X-CSRF-Token`. An answer 401 means the session is gone: the client forgets
  it and goes to the sign-in page.
- **Being up to date.** TanStack Query asks for the data again every 30
  seconds while the tab is visible and when the focus comes back. A drag is
  shown at once and told to the server afterwards; the neighbours to insert
  between are read from the picture on the screen.
- **The languages.** Russian is the dictionary the keys are typed by; a
  missing English key and a misspelled Russian one are errors of the build.
  The messages of errors are chosen by a typed key, not as arbitrary text.
- **The time zone.** The app shows and takes time in the zone of the account,
  not of the browser: the calendar, the window of an event, the badge of the
  due day and which day counts as today. `shared/lib/zone` turns a moment of
  the server into the hands of the zone (`inZone`) and the hands of the zone
  back into a moment (`instantOf`); the library of the calendar works on the
  clock of the browser and is given the time already translated. As long as
  the account has no zone, everything goes by the clock of the browser. The
  line of the current time in the views of the week and the day goes by the
  zone of the account, and the month marks “today” by the clock of the
  device: the library decides that itself.
- **The theme.** The app is light or dark and follows the scheme of the
  system until the profile chooses one of them for that browser: the choice
  belongs to the browser, not to the account. The script of the page sets the
  scheme before the first paint. The surfaces have names (`--app-canvas`,
  `--app-panel`, `--app-lane`, `--app-card`, `--app-line`) with a value for
  each scheme (`app/theme.css`); a color taken by the number of its shade is
  the same in both schemes, and it is not used. The colors of Mantine that do
  not read well as they come are changed in the same place, on the root that
  names the scheme: small words keep a contrast of four and a half to one. In
  the calendar the days of the neighbouring months come in the dimmed color
  of the scheme, and the line of the current time in a red on which white
  reads in both schemes. On a computer and a tablet the number of a day
  stands in the top left corner of its cell; it and its room from the line on
  the left grow with the width of the week: the number from 14 to 18 px, what
  the circle of “today” holds, and the room from 8 to 12 px. The 4 px of the
  library stay above the number: the events of the day begin under it, and
  the rows keep the height the library gives them.
- **The frames of the screen.** Three frames: a phone (under 48em) has its
  tabs at the bottom; a tablet (48em–75em) a narrow rail of icons; a computer
  the full bar. The width is asked before the first paint, and the CSS has
  the same boundaries. Where a finger points (a phone and anything that
  cannot hover), every control is at least 44 px (`--app-touch`), the fields
  are written in a 16 px font so that Safari does not zoom into the page, and
  the action of a window (“Save”, “Done”) stays at the bottom, in sight.
- **The windows on a phone.** A window of the app is
  `shared/components/Window`, not the `Modal` of Mantine. On a phone a window
  comes up from the bottom, from the edge where the thumb is; a window that
  is not the whole screen stands there as a sheet: from edge to edge, with
  round upper corners, and a strip of what is under it stays above it
  (`app/theme.css`). If the system asks that nothing move, the windows do not
  travel: `respectReducedMotion` is on in the theme. The window of a card is
  named after its card by a title that is heard and not seen, and opens with
  the focus on it.
- **Loading.** While something is on its way, gray shapes stand in its place,
  never a spinner: `shared/components/Skeletons` (`Block`, `Loading`,
  `FieldSkeleton`) and a skeleton of each page next to it, made of the classes
  of the page itself. `Loading` is one `role="status"` with the word
  “Loading…” for whoever does not see the shapes. `PageSkeleton` picks the
  skeleton by the address: for a page that comes in a piece of its own, and
  inside `FrameSkeleton`, the frame for the time the session is on its way.
  The skeleton stands where what will come stands and is of its size: the
  frame does not move when the real pages and the ways around appear.
- **The start page.** The list of boards (`GET /api/v1/boards`) carries each
  board with its lists and the number of their cards that are open for
  whoever asks: the cards of the family, and their own among the others. The
  start page shows each board as a card: its name, its description, its lists
  with their number and its members; on a phone three lists are named and the
  rest are counted.
- **The build.** The board and the calendar load in pieces of their own, by
  their address; the libraries lie in pieces apart from the code of the app
  and stay in the cache of a phone. Everything of Mantine is one piece, the
  calendar together with the library of its rules. Inside a piece the styles
  stand in the order of the imports, and the pieces in the built page in an
  order of their own: the calendar as a piece of its own came before the core
  of Mantine, the reset of a button that the core makes stood over the rules
  of the calendar, and in the built app the month had no lines, and “Today”,
  “Agenda” and the names of the views stood as plain words. The dev server
  imports the styles in order and drew everything right. The build reads its
  own page (`src/build/stylesheetOrder.ts`) and stops when the libraries
  stand in another order than `main.tsx` imports them. How the app really
  comes out is looked at in the built app (`npm run build`, `vite preview`),
  after taking away the service worker of that address: it keeps the first
  build it saw.
- **The PWA.** The service worker caches only the shell of the app
  (`precache`); `/api/` and `/caldav/` always go to the network and are never
  answered with the page. When a new version is out, the app offers to
  update.

## The data model

| Table | What it holds |
|---|---|
| `users` | the accounts: name, hash of the password, role, language, time zone, the scope of reminders |
| `boards`, `board_members` | the boards and their members |
| `lists` | the columns of a board, in order |
| `cards` | title, description, position, dates, the rule of repeating, the flag “in Reminders” (`in_reminders`), `done_at`, `source_id`, version |
| `card_labels`, `card_members`, `checklist_items`, `attachments` | the labels, the members, the checklist and the files of a card |
| `labels` | the labels of a board |
| `events`, `event_members` | the events of the calendar |
| `sessions` | the sessions of signing in |
| `kv` | service keys, `sync_seq` among them |
| `calendar_settings` | what a calendar application has set for the calendar of a user: the place of the list among the other lists; the app does not read it |

- “Done” is a flag on the card (`done_at` plus the list it came from), not a
  column of the board.
- The rows that have an order carry a `position`; a move names its neighbours
  (`before_id`, `after_id`), and the database puts the row between them,
  without trusting the idea the client has of the positions.
- Time is stored as RFC 3339 strings in UTC, dates as `YYYY-MM-DD`, the time
  of a card as `HH:MM` with no zone.
- A change to a card or an event may send the `version` it is based on; the
  server answers 409 `stale` when the object has changed meanwhile.

## Repeating cards

A card keeps a rule: `FREQ=DAILY|WEEKLY|MONTHLY|YEARLY`, an optional
`INTERVAL` and `BYDAY` for a weekly one (see `internal/recur`; nothing else is
taken). Marking it “Done” makes a copy for the first day of the rule after
both the due day and today — in the zone of whoever marked it — with the same
texts, labels and members and an unticked checklist; `source_id` points from
the copy to its origin. Reopening the origin takes the copy away unless it
was completed meanwhile. Every card of a series is its own task: no RRULE
leaves the server.

## CalDAV, access, copies

- CalDAV: [caldav.en.md](caldav.en.md).
- Access: [access.en.md](access.en.md).
- Installation and updates: [deploy.en.md](deploy.en.md).

While the server runs, the database is copied once a day (`VACUUM INTO`) into
`backup/` inside the data directory; the last `CARDS_BACKUP_KEEP` copies are
kept, 14 by default. The uploaded files are separate files and are not part
of the copy of the database.
