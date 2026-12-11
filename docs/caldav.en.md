# CalDAV: Calendar and Reminders on the iPhone

[По-русски](caldav.md)

Cards gives the board over CalDAV. The phone reads the events and the cards
and changes exactly one thing, the mark of completion. Everything else is
managed in the web app.

## The address and signing in

The address is `/caldav/` under the public address of the app, for example
`https://cards.example.com/caldav/`. It can be copied on the profile page,
which also lists the steps of the setup.

The sign-in is the same user name and password as in the app: the phone sends
them with every request (Basic auth). There are no separate passwords for
external clients. A change of the password in the app means the account has
to be updated on the phone.

A password is checked at a cost (Argon2id), so a user name and a password
that passed are remembered for one minute. Failed attempts are counted by the
address of the client; after ten in a row within ten minutes even the right
password is not taken until the end of that interval.

HTTPS is needed with a certificate the phone trusts: with a self-signed one
Reminders does not connect.

## What the phone sees

| Collection | What it holds | Rights |
|---|---|---|
| `/caldav/events/` | Events and open cards with dates (VEVENT) | reading |
| `/caldav/tasks/` | Cards with a due date and those switched on for Reminders on the board (VTODO) | reading and the mark of completion |

Every account sees only what is visible to it on the board and in the
calendar. For cards with a due date the setting of the profile “Show in
Reminders” holds: every visible card with a date, or only those where the
user is a member.

A card without a due date can be sent to Reminders too: its window has the
switch “In Reminders on the iPhone”, and on the board such a card carries a
bell. It comes as a task without a due date and without an alarm to everybody
who sees it, however “Show in Reminders” is set: the one who turned the
switch on gets it for sure. Such a card never comes to Calendar.

The names of the calendars on the phone, “Cards: Calendar” and “Cards:
Reminders”, come in the language of the account.

The address `/caldav/` is the record of the user (the principal) and the home
of the calendars at once. Asked about itself, it names the addresses of the
user (`calendar-user-address-set`; an account has no mail address, so the
account itself serves as its address) and the home of the calendars
(`calendar-home-set`). Without the address of the user an iPhone asks about
the record again and again and never reaches its calendars.

A client may ask to be told only about what is there, without a list of what
is missing: `Prefer: return=minimal` or `Brief: t` (an iPhone sends both
headers). Such an answer carries `Preference-Applied: return=minimal`.

Times:

- an event with a time is a moment in UTC, an all-day one only a date;
- the due time of a card is on the clock of the zone of the account
  (`DUE;TZID=Europe/Moscow:…`) when a zone is chosen in the profile; as long
  as there is no zone it is a local time with no zone, and the iPhone reads
  it by its own clock;
- a card with a date only rings at `CARDS_ALLDAY_REMINDER` (09:00 by default)
  on the clock of the zone of the account; a completed card gives no alarm;
- a card without a due date that is switched on for Reminders comes without
  `DUE` and without an alarm;
- the reminder of an all-day event is the morning of its first day on the
  same clock.

An object that names a zone carries its definition too (`VTIMEZONE`). It is
read from the tz database on the server and written the same way for every
object of a zone:

- a zone where the clocks change the same from year to year (the last Sunday
  of March and of October in Europe, the second Sunday of March and the first
  of November in the USA) is described by a rule for each change (`RRULE`),
  about 330 bytes;
- a zone without changes by one entry from its last change;
- a zone where the dates of the changes move (Ramadan in Morocco, Palestine,
  Jerusalem) by a list of the changes around the current year, up to a
  thousand and a half bytes; before and after them the client goes on with
  the last zone it read.

The offset that is greater is called the summer time to the client. The tz
database marks Dublin (where its summer is the standard time) and Morocco
(where the flag of summer is on the time of Ramadan, with the smaller
offset) otherwise; a client that expects the summer to come ahead would read
them an hour wrong.

The calendar gives `calendar-timezone` too, the same definition of the zone
in the namespace of CalDAV, as an iPhone asks for it. When the account has no
zone, the property is not there. In the namespace of Apple, where the value
would be one name, the server says nothing.

## What the phone may change

- A tick in Reminders (`STATUS:COMPLETED`) does what “Done” on the board
  does: the card is completed, and a repeating one gets its next card. The
  tick taken off (`STATUS:NEEDS-ACTION`) brings the card back to the board
  and takes the next repeating card away.
- Renaming, moving the due date and other changes from the phone are **not
  taken**: the server answers with a success and gives the card in its own
  version, and the phone reads it again.
- A task cannot be created or deleted from the phone, the calendar cannot be
  changed (MKCALENDAR) and nothing can be written to Calendar: the answer is
  403.
- The one thing a phone may set on a calendar is the place of the list among
  the other lists (`calendar-order`). An iPhone sets it as soon as it sees
  the list and repeats the request until the place is kept; the server keeps
  it for each user apart. The other properties of a calendar (name, color,
  description) do not change: to a `PROPPATCH` the server answers `207`,
  where every property has `403 cannot-modify-protected-property`.

A completed card stays in Reminders for 30 days with the status “completed”,
then disappears from the phone (on the board it stays in the history).

## Synchronization

There is no push. An iPhone checks for changes on a schedule (“Fetch” in the
settings of the account: every 15, 30 or 60 minutes) and whenever Calendar
or Reminders is opened. `sync-collection` is not supported: the client goes
by `getctag` and `calendar-query`.

Every object is given with an ETag, the hash of its body, and the
collections with `getctag`, the counter of changes of the server. Everything
that changes the content (labels and the settings of reminders among them)
increases the counter.

The rule of safety: **a write over CalDAV never gets an answer 5xx**. iOS
would show the change as saved. On a failure a read gets 503 and a write 403.

## The check

```bash
./dev.sh caldav-check      # against the app running locally
```

The command repeats the requests of a calendar application step by step —
discovery, listings, reports, reading, the tick “completed” and taking it
off, the requests that are refused, signing in without a password and with a
wrong one — and prints the answer to each. For the check it creates a board
and an event of its own and takes them away at the end, however the check
ends.

Against the production server:

```bash
cards caldav-check -url https://cards.example.com -name NAME -password-stdin
```

The unit tests are `go test ./internal/caldav ./internal/calcheck` in
`backend/`.

## What a proxy has to pass

- The WebDAV methods on the root of the site (`OPTIONS`, `PROPFIND`,
  `REPORT`, `PUT`, `PROPPATCH`, `MKCALENDAR`, `MKCOL`, `MOVE`, `COPY`, `LOCK`,
  `UNLOCK`) have to reach the backend, not the static files of the app: iOS
  starts its discovery with `PROPFIND /` and `OPTIONS /`. If the page of the
  app is served there, the account on the phone does not connect, without a
  word.
- `/.well-known/caldav` answers 308 to `/caldav/` (or is proxied to the
  backend).
- `/caldav/` is proxied to the backend without caching and without
  compression: compression changes the body and breaks the comparison of
  ETags.

The configuration of nginx is in `infra/prod/`.
