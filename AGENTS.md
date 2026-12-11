# AGENTS.md

Guidance for AI coding agents and contributors working in this repository.

## Project

**Cards** is a self-hosted family kanban board with a calendar and a read-only
CalDAV feed for iPhone (Calendar and Reminders). One Go binary, SQLite, a
React single-page app installed as a PWA. It runs on a small VPS behind nginx;
there is no Docker in production.

- Backend: `backend/` — Go, standard library `net/http`, no web framework.
- Frontend: `frontend/` — Vite, React, TypeScript, Mantine.
- Production configs: `infra/prod/` — systemd unit, the files of the nginx
  site, install script.
  `deploy.sh` in the root of the repository puts a build on the server.
- Design docs: `docs/`, each in Russian (`name.md`) and in English
  (`name.en.md`).

The Go module path is `github.com/Dominga/cards`: the repository is published
on GitHub under that address, and its `main` branch and its tags go there.

## Language policy

- Talk to the maintainer in Russian.
- Code comments, identifiers and commit messages are **English**.
- UI: Russian is the default locale and English is complete as well. Every
  user-facing string goes through i18n (`frontend/src/locales/ru.json` and
  `en.json`); never hard-code UI text in a component.
- Each document of `docs/` comes in Russian (`name.md`) and in English
  (`name.en.md`), and both say the same: a change to one is made in the
  other. `README.ru.md` is Russian, `README.md` is English.

## Publication rule

The repository must stay ready to be published as open source (MIT, Lex
Modyanov). Keep it free of private facts:

- No real domains, IP addresses, hostnames, names of the maintainer's other
  systems, credentials or tokens in any tracked file. Use placeholders such as
  `cards.example.com`.
- Local values live only in ignored files (`.env`, `.env.*`).
- Comments explain the code, never the circumstances of a private installation.

## Commands

```bash
./dev.sh init && ./dev.sh up      # backend on localhost:8620, Vite dev server on localhost:3000
./dev.sh down | restart | status | logs
./check.sh                        # everything CI runs: backend, frontend, secrets
./check.sh backend|frontend|secrets
./dev.sh caldav-check            # the requests of a calendar application, step by step
make build test lint              # the same steps one by one
```

Backend, from `backend/`:

```bash
go build -o bin/cards ./cmd/cards   # CGO_ENABLED=0 gives a static binary
go test ./...
go vet ./...
go run ./cmd/cards serve
```

Frontend, from `frontend/`:

```bash
npm ci
npm run dev          # proxies /api and /caldav to the backend
npm run lint         # ESLint, zero warnings
npm run typecheck
npm test             # vitest
npm run build
```

## Architecture essentials

- nginx terminates TLS and serves the SPA. `/api/` and `/caldav/` are proxied
  to the Go server on `127.0.0.1:8620`.
- **The site is one file of answers and two shapes.** `snippets/cards.conf` is
  what the site answers; `nginx-cards.conf` ends TLS on the host, and
  `nginx-cards-behind-proxy.conf` (`install.sh --behind-proxy`) speaks plain
  HTTP on port 80 behind a proxy that ends TLS elsewhere. Behind a proxy the
  site hands `X-Real-IP` on as it came (the server trusts it in production, so
  the host has to take port 80 from the proxy alone) and sends redirects
  relative (`absolute_redirect off`): made absolute, they would carry plain
  HTTP and a port of the inner network. `nginx-front-example.conf` is what the
  proxy in front has to pass: every method and the body, `X-Real-IP`, 26 MB,
  and no compression of `/caldav/`.
- **The certificate never stops nginx.** The site is two files.
  `nginx-cards-http.conf` is on from the first run of `install.sh`: it answers
  the challenge of Let's Encrypt from `/var/www/letsencrypt` and sends the rest
  to HTTPS. `nginx-cards.conf` carries TLS and is on once the certificate
  exists. certbot asks for the certificate and renews it through that
  challenge (`--webroot`); with `--standalone` a renewal needs port 80 free,
  fails as long as nginx runs, and the certificate runs out. A hook that
  `install.sh` puts into `/etc/letsencrypt/renewal-hooks/deploy/` reloads nginx
  after a renewal, or nginx goes on with the old files.
- **iOS starts CalDAV discovery with `PROPFIND /` and `OPTIONS /`.** The site
  of nginx hands every request that does not read to the backend
  (`limit_except` in `location /`); serving the SPA there breaks the account
  setup silently. The settings of the proxy stand at the level of the site: a
  `limit_except` block may hold a `proxy_pass` and nothing else of the proxy.
  The Vite proxy plugin does the same in development.
- Data lives in one SQLite file (`CARDS_DATA_DIR/cards.db`); uploaded files in
  `CARDS_DATA_DIR/files/`.
- Access: a board, card or event is visible when its `visibility` is `all`
  (the whole family) or the user is in its member list, and a card also needs
  its board to be visible. Everything visible is editable by every user; only
  admins manage users. Something private always keeps at least one member, and
  what only a deleted user could see becomes visible to the whole family.
- "Done" is a flag on the card (`done_at` plus the list it came from), not a
  column of the board.
- A repeating card keeps an RRULE without DTSTART (`FREQ=DAILY`, `WEEKLY`,
  `MONTHLY` or `YEARLY`, an `INTERVAL`, and `BYDAY` for a weekly one); nothing
  else is accepted (`internal/recur`), and a repeating card needs a date.
  Completing it makes a copy for the next time: the first day of the rule after
  both the due day and today, with the same texts, labels, members, the switch
  for Reminders and an unticked checklist, at the end of the list.
  `cards.source_id` points from the copy to its origin, so that reopening the
  origin takes the copy away unless it was completed meanwhile. Every card of
  a series is its own task: no RRULE leaves the server. Today is counted in
  the zone of the user who completes the card.
- Uploaded files live in `CARDS_DATA_DIR/files/` under a random name and are
  served by the Go server alone, after the visibility check of their card.
  Only JPEG, PNG, GIF and WebP are shown inline; everything else is sent as a
  download, never rendered on the origin of the app. The address of a file
  carries the random part of its name (`?v=`): the answer is immutable for the
  browser, and the id of a removed file can be given to the next one. Whoever
  deletes cards asks the store for their stored names first and removes the
  files afterwards.
- CalDAV (`internal/caldav` on top of `internal/ics`): a calendar application
  starts at the root. `PROPFIND /` names the principal, and
  `/.well-known/caldav` leads to `/caldav/` with 308. `/caldav/events/` is
  read-only (VEVENT: events and open dated cards). `/caldav/tasks/` (VTODO:
  cards with a due day by the reminder scope of the user, and the cards
  switched on for Reminders in the window of the card, `cards.in_reminders`,
  for everybody who sees them whatever that scope says; the open ones and
  those finished within the last 30 days) takes exactly one kind of write, a
  PUT whose VTODO changes the completion state. A card without a due day is a
  task without `DUE` and without an alarm, and never on the calendar. Any
  other change is refused with 403, a PROPPATCH property by property (below).
- A PUT that changes the completion is answered 204 with the ETag of the object
  the server made. A PUT that changes nothing, or something the server does not
  take (another name, another day), is answered 200 with the object as the
  server keeps it and no ETag: the client reads the object again. A body that
  says nothing about the completion says nothing: it never opens a card back.
- Never answer a CalDAV write with a 5xx: a phone would show the change as
  saved. `web.Unavailable` answers a failed request with 503 for a read and
  403 for a change, on every path, Basic auth included, and `notBroken` turns
  a panic in a handler into the same answer.
- The root patterns of the mux are `OPTIONS /{$}` and `PROPFIND /{$}`: a
  pattern for the whole subtree clashes with the well-known address, which
  takes every method.
- A property is answered in the namespace the client asked it in (`getctag` of
  CalendarServer, `calendar-color` of Apple), and a property the client asks
  for that is not there is named as missing in the same namespace, in a
  propstat of its own. With `Prefer: return=minimal` or `Brief: t` (an iPhone
  sends both) the answer leaves the missing ones out and carries
  `Preference-Applied: return=minimal`. No `sync-token` is advertised: a client
  that saw one would ask with `sync-collection`, which is refused.
- `/caldav/` is the principal and the home of the calendars at once. Asked
  about itself, it tells `calendar-user-address-set` (the principal is the
  address of the user, who has no address of the server), `calendar-home-set`,
  `current-user-principal` and `principal-URL`, says `principal` in
  `resourcetype`, and names its reports as RFC 3253 does, `DAV:supported-report`
  around `DAV:report`. An iPhone that is not told the address of its user asks
  about the account again and again and never reaches its calendars. The root
  `/` is only a collection that points at the principal.
- A PROPPATCH is answered property by property in a 207: `calendar-order`, the
  place a phone gives to a list as soon as it sees it, is kept per user in
  `calendar_settings`, and every other property comes back as 403 with
  `DAV:cannot-modify-protected-property`. A bare 403 makes the phone start the
  discovery of the account again and again, and its calendar of events is not
  read until the list of reminders has its place. None of this moves the ctag.
- Card due times travel as floating local time in VTODO; UTC makes iOS label
  them "(GMT)". Events use UTC instants, all-day items use `VALUE=DATE`. In the
  zone of an account a card time and the morning of a day travel with its `TZID`,
  and the object carries the `VTIMEZONE` (`internal/ics/zone.go`): a yearly rule
  per change where every year changes its clocks the same way, the changes near
  now where it does not, and the greater offset is told as the summer one.
  Never name a zone without defining it.
- Calendar: `GET /api/v1/calendar` answers what a span of days holds. An
  all-day event stores dates and its last day; an event with a time stores UTC
  instants. A card is on the calendar for every day from its start to its due
  day, or on the one it has.
- The list of boards (`GET /api/v1/boards`) carries each board with the lists
  it holds, each with the number of its cards that are open for whoever asks
  (`store.ListCounts`: the cards of the family, and their own among the cards
  of members). The start page shows them; the page of a board is
  `GET /api/v1/boards/{id}` as before.
- ETag is the hash of the resource body, `getctag` is the global change
  counter; both must change whenever the content changes.

## Conventions

- API: JSON under `/api/v1`, errors as `{"error": "<code>", "message": "..."}`.
  The session lives in an HttpOnly cookie; mutating requests send the
  `X-CSRF-Token` header. `GET /api/v1/meta` returns the signed-in user together
  with that token: the client keeps nothing of the session between page loads.
- A request whose client went away is answered with 499 and is not an error.
- Ordered rows (boards, lists, cards, checklist items) carry a `position`.
  A move names its neighbours (`before_id`, `after_id`); the store places the
  row between them and never trusts a client's idea of positions.
- A change to a card may send the `version` it is based on; the server answers
  409 `stale` when the card has moved on. `last_member` (409) refuses to leave
  a private board or card without a member.
- Timestamps are stored as RFC 3339 UTC strings, dates as `YYYY-MM-DD`,
  card times as `HH:MM` (wall-clock, no zone).
- An account may carry a time zone (`users.time_zone`, a name of the tz database; empty is
  none). Only a name of the database is taken (`internal/zone`), and the database travels
  inside the binary. Without a zone the server goes by its own clock, the app by the clock
  of the browser, and a phone reads a local time by its own.
- `infra/prod/install.sh` prepares a Debian host once and again: it brings the
  host to the same state and leaves the environment file and the data alone.
  `./deploy.sh user@host` builds for the architecture of the server and swaps
  the files in one step, then waits for `/health`; `--dry-run` prints the steps
  of the server.
- Both can be tried without a server, on a Debian machine. `install.sh` runs as
  root in a user namespace (`unshare -rmn`) with temporary filesystems on
  `/etc`, `/opt` and `/var` and stand-ins for `systemctl`, `adduser` and
  `install` in the path. The site of nginx is read
  from the nginx of Debian unpacked into a directory with `dpkg -x`, without
  root; its relative `include`s resolve against the directory of the
  configuration, and `nginx -t` binds the ports it listens on.
- The settings of a server live in `cards.env` next to its binary. systemd
  reads the file for the service; a command run by hand (`cards backup`,
  `cards passwd`) reads it for what its environment does not carry, and so
  finds the data directory of the service.
- The daily copies of the database are made by `internal/backup` with
  `VACUUM INTO` from a read-only connection and are read back before they
  count; the files attached to cards are not part of them.
- Schema changes are new numbered SQL files in `backend/migrations/`; they are
  embedded and applied at startup. Never edit a migration that was released,
  and mind local databases created from the files already on disk.
- The i18n namespace is typed as the Russian dictionary: a misspelled key and a
  missing English key are compile errors. Texts chosen at runtime (error
  messages) are typed as `ErrorKey`, not `string`.
- Signing out reloads the page (`leaveFor`); the client does not drop the
  session by itself, because the redirect of a protected page remembers the
  address for the next sign-in.
- The page of the sign-in and the page of the first run stand in `AuthFrame`
  (`features/auth`): the name of the app and what it is, above the form.
- Tests: Go unit and `httptest` tests next to the code; vitest for the
  frontend. `./check.sh` must be green before every commit. Frontend tests
  that send mutations take the session from `/meta`, as a page load does.
  jsdom runs no transitions: an opened Mantine dropdown stays hidden to role
  queries (look it up with `hidden: true`) and a `Select` is driven by keys.
  A field of time has no role there: look it up by its label.
  `src/test/api.ts` stands in for the server (`stubApi`) and
  `src/test/boards.ts` holds a board to render.
- Drag and drop (`@hello-pangea/dnd`): the page shows a move at once and tells
  the server afterwards. The neighbours are read from that picture with
  `neighboursOf`, which leaves the moved row out: the server counts the id of
  the row itself as "no neighbour" and would append it to the end. The library
  does not start a drag from a `button` or another interactive element, so a
  handle is a plain element or a link: Space drags it by keyboard, Enter or a
  click does what it says.
- The app speaks in the zone of the account (`useZone`): `inZone` turns a moment of the
  server into hands, `instantOf` turns hands back into a moment. An instant of the API is
  never formatted by dayjs alone. The calendar library works on the clock of the browser:
  it is given translated hands and `getCurrentTime`. Its month views mark today by the
  clock of the device on their own.
- Calendar (`@mantine/schedule`): the view and its day live in the address
  (`?view=week&date=YYYY-MM-DD`); a window opened from it is a step in the
  history, so the back button of a phone closes it. The library reports a day
  as `YYYY-MM-DD 00:00:00`: keep the first ten characters. Its views spread
  what they do not know onto their root and warn, so a handler goes only to the
  views that have the part and is `undefined` for the others. Both layouts are
  always mounted and a container query picks one; a test looks inside the
  `.desktop` or `.mobile` root (module class names are not scoped under vitest).
- An event is saved as a whole from its window. A `stale` answer keeps what was
  typed and asks for the event again, so that the next save is based on the new
  version.
- The window of a card has a title that is told and not shown (a
  `VisuallyHidden` with `data-autofocus`): it names the window after its card
  and takes the focus when the window opens, so that the first control is not
  run into. Mantine gives the focus to the first tabbable of a window
  otherwise, and leaves the top padding of the body to the header:
  `CardModal.module.css` names both.
- Mantine ships its own strings untranslated: a modal or a drawer gets a named
  `closeButtonProps`, a password field a named `visibilityToggleButtonProps`.
  The remove button of a chosen pill is hidden from assistive technology by
  design; Backspace in the field takes the last value off.
- A window of the app is `Window` from `@/shared/components/Window`, never the
  `Modal` of Mantine. On a phone it comes up from the bottom edge, and a
  window that is not the whole screen stands there as a sheet, which is style
  in `theme.css`. Where the system asks that nothing move nothing travels:
  the theme has `respectReducedMotion`, and a `Block` does not stir.
- A control of Mantine can come without a name: the day field is a button that
  says only what day it holds (it gets `aria-label` and a named
  `clearButtonProps`), and the arrows of a `NumberInput` are hidden where they
  are not needed. A test lists the buttons of a window to see what a screen
  reader would be told.
- The styles of the libraries are imported in `main.tsx` before the app, so
  that a style module is the later word wherever both set the same property of
  one element. A module rule of a single class does not beat a Mantine rule on
  its own.
- That order is the order inside a piece of the bundle, not between pieces:
  the page that was built lists the pieces in an order of their own. So
  everything of Mantine is one piece (`codeSplitting` in `vite.config.ts`). As
  a piece of its own the calendar came before Mantine core, the reset of a
  button that core makes stood over its rules, and the built app drew its
  month without lines and its toolbar as plain words, where the dev server
  drew both right. `src/build/stylesheetOrder.ts` stops a build whose page
  lists the libraries in another order than `main.tsx` imports them. How the
  app comes out is seen in the app that was built (`npm run build` and
  `vite preview`), not on the dev server alone; that address keeps the build
  it saw first in a service worker, which has to be taken away before the
  next build is seen.
- The app has two color schemes and follows the system until the profile
  chooses one for the browser: the script of `index.html` sets the scheme
  before the first paint, and `ThemeColor` tells the browser the color of the
  header. The surfaces are names with a value per scheme (`--app-canvas`,
  `--app-panel`, `--app-lane`, `--app-card`, `--app-line`; `src/app/theme.css`);
  a shade picked by number is the same in both and is not used. A color of
  Mantine that does not read as it comes is changed on the root that names its
  scheme (`:root[data-mantine-color-scheme='light']`), which has the weight of
  the rules of Mantine; a `@mixin light-root` has less. A small word wants four
  and a half to one against what it lies on.
- Three frames: a phone (under 48em) has its ways around as tabs at the
  bottom, a tablet (48em to 74.99em) as a rail of icons, a computer as the full
  bar. `AppShell` asks the width before the first paint, and the styles use the
  same boundaries.
- While something is on its way its places stand in gray, never a spinner:
  `Block`, `Loading` and `FieldSkeleton` from `@/shared/components/Skeletons`,
  and one skeleton per page next to it (`BoardSkeleton`, `HomeSkeleton`, ...),
  made of the classes of the page it stands for. `Loading` is one
  `role="status"` that says "Loading..." and keeps the shapes from assistive
  technology. `PageSkeleton` picks the page by the address, for a page that
  comes in a piece of its own and inside `FrameSkeleton`, the frame while the
  session is on its way; its bars and ways take the place and the size of the
  real ones, so that nothing moves when they arrive. A skeleton is sized from
  what it stands for, measured in the browser, and a control of it is
  `var(--app-touch, ...)` where a finger points.
- A control of Mantine reads its size from a variable it names on itself. To
  change it, name its static class in `theme.css`, after the styles of Mantine.
  Where a finger points (`@media (max-width: 47.99em), (hover: none)`) every
  control is `--app-touch`, 44 px, and a module asks for it under the same
  condition.
- A style module that reaches into the calendar writes the class of the
  calendar whole (`:global(.mantine-Schedule-root)`), or the module makes a
  name of its own of it. The calendar writes the title of an event in the
  color of the event on a tenth of it: `CalendarPage.module.css` takes the
  title toward black, or toward white, so that it reads. The same module makes
  a day of a neighbouring month the dimmed color of the scheme, where the
  calendar writes it at two fifths of the text, and gives the line of the
  current time red-9 through the variables the calendar reads on its root
  (`--resources-*-view-indicator-color`). On a computer and a tablet the
  number of a day grows with the width of the week (`classes.week` is the
  container, `classes.day` names the cell), and so does its room from the
  line on the left, as the circle of today holds and no further: above the
  number the events of the day begin where the library puts them, and the
  rows keep their height.
- A CalDAV test sends the bodies a phone sends and reads the answers by the
  local names of the elements, whatever prefixes the client chose
  (`internal/caldav`). `askOwn`, `askListing` and `askOrder` are what an
  iPhone on iOS 27 sent to the home, byte for byte: when a phone sends
  something new, its body goes next to them the same way. `internal/calcheck`
  walks through the whole path against
  `api.New` in one process; `./dev.sh caldav-check` does the same against the
  running app through its address, with a board of its own that it removes.
- The dev server of Vite answers every OPTIONS in its CORS middleware, before
  any plugin. `cors.preflightContinue` makes it pass them on, and the DAV proxy
  plugin answers them as it would, except the OPTIONS of a calendar application
  at the CalDAV addresses, which go to the backend.
- An image is made ready for the upload in the browser (`prepareImage`): scaled
  down to 2048 px on its longest side, and turned into JPEG where the format is
  not one every browser shows. What cannot be read there goes up as it is.
- Commits reference one change each and are written in English.
