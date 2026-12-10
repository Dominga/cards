# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.1] - 2026-12-11

### Added

- Cards can stand behind a reverse proxy that ends TLS somewhere else
  (`install.sh --behind-proxy`): the site speaks plain HTTP on port 80 of its
  host, hands the name of the client on as the proxy gave it, and sends its
  redirects relative to the address the client opened.
  `infra/prod/nginx-front-example.conf` shows what the proxy in front has to
  pass. What the site answers is one file, `snippets/cards.conf`, in both
  shapes.
- A time zone in the profile. The server counts the days of a user in it: the
  next copy of a repeating card is due from the first day after today where the
  user is. The app shows and takes time in the zone of the account — the
  calendar, the window of an event, the due badge — whatever the clock of the
  browser is. Without a zone the server goes by its own clock and the app by
  the clock of the browser, as before.
- A phone is told the time zone of a user. In a zone the due time of a card
  and the morning its day rings at travel with a `TZID`, and the object defines
  the zone in a `VTIMEZONE`: a yearly rule per change where every year changes
  its clocks the same way, the changes near now where they do not. A calendar
  tells its zone in `calendar-timezone`, as an iPhone asks for it. Without a
  zone everything travels as before, a local time that names no zone.
- Any card can stand in Reminders of the iPhone, with a due date or without:
  a switch in the window of the card, “In Reminders on the iPhone”, and a
  badge on the card of the board. Such a card reaches everybody who sees it,
  whatever the scope of their reminders says, so that the one who turned the
  switch on gets it for sure; without a due date it is a task with no date and
  no alarm. A card with a due date goes to Reminders by the scope as before,
  and the switch of such a card says so while it is off.

### Fixed

- The certificate of the site no longer needs nginx to be stopped. The site
  has a part over plain HTTP that is on from the first run of `install.sh` and
  answers the challenge of Let's Encrypt from `/var/www/letsencrypt`: certbot
  asks for the certificate through it (`--webroot`) and renews it the same way,
  and a hook of certbot reloads nginx after a renewal. Before, the certificate
  was asked for with nginx stopped, and a renewal needed port 80 free: it
  failed as long as nginx ran, and the certificate would have run out after
  its ninety days.
- `caldav-check` left its test event on the calendar of the account it ran
  with. It takes the event away with its board, however the check ends.
- The Calendar and the Reminders of an iPhone could not get past the record of
  the account. The home of the calendars now tells the phone the address of
  the user and says that it is the principal, names its reports in the
  namespace of RFC 3253, and leaves out the missing properties when the phone
  asks for a brief answer. A change to the properties of a calendar is
  answered property by property, and the place a phone gives to a list of
  reminders is kept for that user. Before, the phone asked about the account
  again and again and never reached its calendars.

### Known issues

- The time zone of an account has not been tried on a real iPhone at the
  time of this release.

## [0.1.0] - 2026-12-10

### Added

- Project skeleton: Go backend with SQLite schema migrations, React + Mantine
  frontend skeleton, developer scripts (`dev.sh`, `check.sh`, `Makefile`).
- Sign-in and accounts: one account per family member, passwords hashed with
  Argon2id, cookie sessions with CSRF protection, throttled sign-in.
- First run: the first administrator is created on a setup page with a
  one-time token that the server prints to its log. No open registration.
- User administration for administrators: create, rename, set a new password,
  grant or revoke the administrator role, disable, delete.
- Profile: display name, interface language (Russian or English), which cards
  go to Reminders, password change.
- Command line: `cards adduser`, `cards passwd`, `cards setup-token`.
- Boards, lists and cards: dragged into place with the mouse or by keyboard;
  a card carries a description, start and due dates, labels, members and a
  checklist, and a board has labels of its own. Boards, lists and cards change
  their order by naming their neighbours.
- A page that fails to show is replaced by a message in the language of the
  family, with a way back to the boards.
- Privacy per board and per card: a family board or card is there for
  everybody, a private one only for its members, and a private board or card
  always keeps at least one member.
- Completing a card takes it off the board; reopening puts it back where it
  was.
- Calendar: month, week and day with an agenda, and the month of a phone. An
  event has a title, a place, a note, a color, a reminder and members of its
  own; a tap on a day or a time slot starts one.
- Two layers on the calendar, switched off separately: events and the open
  cards with dates. A card is there from the day it starts to the day it is
  due, and opens from the calendar in the window of its board.
- Recurring cards: a card repeats every so many days, weeks, months or years,
  a weekly one on the days of the week chosen. Completing a repeating card
  makes the card for the next time with the days moved on, at the end of the
  same list; the completed one stays as history, and reopening it takes the
  copy away again. A card completed late jumps over the times that were
  missed.
- Attachments: files on a card, up to 25 MB each (configurable). Pictures show
  in the card, anything else is a download. An image with a side longer than
  2048 px is scaled down in the browser before it goes up, which also turns a
  HEIC photo from an iPhone into a JPEG on the phones that can read it.
- iPhone over CalDAV: events and open cards with dates appear in Calendar, and
  cards with a due date in Reminders, each account seeing what it may. A
  reminder ticked on the phone marks the card done, and unticking it opens the
  card back; anything else the phone sends is answered but not taken. The
  profile page shows the address of the calendars and the steps of the setup.
- `cards caldav-check` and `./dev.sh caldav-check`: the requests of a calendar
  application one after the other, each with the answer it needs.
- A development server starts with a sample board and sample events.
- Daily copies of the database: while the server runs, it copies the database
  once a day into `backup/` inside its data directory and keeps the last
  `CARDS_BACKUP_KEEP` copies, 14 by default. `cards backup` makes a copy by
  hand. The files attached to cards are not part of these copies.
- `infra/prod/install.sh` prepares a Debian host for Cards and brings it to
  the same state when it runs again; `deploy.sh` builds for the architecture of
  the server, puts the app and the binary in place in one step, restarts the
  service and waits until it answers.
- A server reads `cards.env` next to its binary for the settings its
  environment does not carry, so `cards backup` and `cards passwd` run by hand
  on the server find the database of the service.
- Documents in Russian: the architecture, access and permissions, CalDAV, and
  installation with updates.
- Screenshots in both READMEs, in the language of each.
- A workflow that runs `./check.sh` on GitHub on every push and pull request.

### Changed

- The board and the calendar load in pieces of their own, and the libraries
  lie apart from the code of the app: the first load is smaller, and the piece
  of a library stays in the cache of a phone between releases.

### Known issues

- The CalDAV feed is tried with the requests a calendar application sends
  (`caldav-check`), but not on a real iPhone at the time of this release.
