# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- The four documents of `docs/` in English (`architecture.en.md`,
  `access.en.md`, `caldav.en.md`, `deploy.en.md`) beside the Russian ones.
  Every document names its other language at the top, and each README links
  to the documents in its own language.

## [0.2.1] - 2026-12-12

### Changed

- The project is published on GitHub, and the Go module carries the address of
  its repository there, `github.com/Dominga/cards`.
- The screenshots of both READMEs show the app as it looks since 0.2.0.

### Fixed

- On a tablet and a computer the window of a card keeps the description, the
  files and the checklist in the column beside the properties, one under
  another. They stood in rows under all the properties, and the column beside
  them was empty below the description.

### Known issues

- The time zone of an account has not been tried on a real iPhone at the
  time of this release.
- A window of a phone that comes up from the bottom edge is tried in a
  browser at the width of a phone, not on a real iPhone at the time of this
  release.
- In a window less than about 830 px high, as on many laptops, the bottom of
  a month is cut off and the wheel does not reach it: the month does not fit
  in the place it has and does not scroll inside itself. At about 730 px and
  less the last week is not seen at all. A taller window shows the whole
  month.

## [0.2.0] - 2026-12-12

### Added

- A dark theme. The app follows the color scheme of the system, and the
  profile lets a browser choose the light or the dark one; the choice belongs
  to the browser, so a phone may be dark while a computer is light.
- Three frames for three screens: a phone has its ways around as tabs at the
  bottom, a tablet as a narrow rail of icons, a computer as the full bar.
- What stands while something is on its way, instead of a spinner: the frame
  with its ways around and the page the address names while the session is
  asked for, the lanes of a board, the rows of the boards, the cards of the
  users, the form of a card and of an event, each in gray places where the
  real things will stand. The places do not stir where the system asks that
  nothing move.
- The start page says what each board holds: its lists, and how many of their
  cards are open for whoever looks. A board stands as a card with its name,
  its description, its lists and who is on it; on a phone three lists are
  named and the rest is counted.

### Changed

- The lists of a board reach the floor of the board and each scrolls inside
  itself; on a phone a list takes the screen with the next one looking in at
  its edge. The bar that scrolls the board sideways is thin.
- The calendar names the days of the week with two letters on a phone and a
  tablet, and with the whole word on a computer; its month scrolls inside
  itself instead of taking the page down, and its layers are pills.
- Windows on a phone: the fields write at 16 px, so that Safari does not zoom
  into them; the buttons of an event and the action of a card stand in a bar
  that sticks to the bottom of the window; the window of a card reads the
  description first. On a tablet and a computer the two columns stand as they
  did.
- The colors of both schemes read better: the words a step back, the blue of
  buttons and of the active tab, the green of “done”, the words on the light
  ground of a warm color and the title of an event on the calendar now have
  four and a half to one against what they lie on.
- Where a finger points, on a phone and on a tablet, every control is 44 px:
  the menus of lists and of the account, the way to add a card, the eye of a
  password, the fields and the pills of the calendar.
- A window on a phone comes up from the bottom edge, where the thumb is, and
  a window that is not the whole screen stands there as a sheet, with its
  upper corners round. Where the system asks that nothing move, windows,
  menus and switches do not travel.
- The page of the sign-in and the page of the first run name the app above
  their form, and grow instead of cutting the form on a small screen.
- On a computer and a tablet the number of a day, in the top left corner of
  its cell, and its room from the line on the left grow with the width of the
  screen: the number by a third on a large one, the room from 8 px to 12.
  The rows keep their height.

### Fixed

- The window of a card is named after its card and opens with the focus on
  that name. It opened with a ring of focus on its first control, and had no
  name to tell whoever hears the page which card had opened.
- In the calendar the days of the neighbouring months and the bubble that
  names the current time have four and a half to one against what they lie
  on, as every small word of the app has.
- The calendar as the built app drew it, and the dev server did not: its
  month had no lines, and "Today", "Agenda" and the names of the views stood
  as plain words, with nothing to say which view was chosen. The pieces of
  the bundle came to the page in an order of their own, and the reset of a
  button that Mantine core makes stood over the rules of the calendar.
  Everything of Mantine is one piece now, and a build stops when its page
  lists the libraries in another order than `main.tsx` imports them.

### Known issues

- The time zone of an account has not been tried on a real iPhone at the
  time of this release.
- A window of a phone that comes up from the bottom edge is tried in a
  browser at the width of a phone, not on a real iPhone at the time of this
  release.
- In a window less than about 830 px high, as on many laptops, the bottom of
  a month is cut off and the wheel does not reach it: the month does not fit
  in the place it has and does not scroll inside itself. At about 730 px and
  less the last week is not seen at all. A taller window shows the whole
  month.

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
