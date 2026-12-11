# Access and permissions

[По-русски](access.md)

## Accounts

- Every family member has an account of their own. The first administrator is
  created on the page of the first run with a one-time token from the log of
  the server; the others are created by an administrator. There is no open
  registration.
- The user name: 3 to 64 characters, lower-case Latin letters, digits, a
  dot, a hyphen, an underscore, an at sign; it begins with a letter or a
  digit. The password: 8 to 128 characters, stored as an Argon2id hash.
- A forgotten password is not sent back by mail: an administrator sets a new
  one (“Users”) or the command `cards passwd` does — on the server:
  `sudo -u cards /opt/cards/cards passwd -name NAME`.
- A password can be changed by its owner too, in the profile; the other
  devices have to sign in again after that.

## Sessions

- The session lives in an HttpOnly cookie (`SameSite=Lax`; in production only
  over HTTPS) and holds for 14 days without activity.
- Every request that changes something carries the header `X-CSRF-Token`;
  without it the server answers 403. The token is given with the data of the
  session in `GET /api/v1/meta`.
- Signing in is guarded against guessing: after ten failures in ten minutes,
  by name and by the address of the client, even the right password is not
  taken until the end of the interval.

## What is visible

One rule for boards, cards and events:

- an object with the visibility “the whole family” is there for everybody;
- a private object is there only for the members listed on it;
- a card is visible only together with its board: a private board hides its
  family cards as well.

Over CalDAV every user sees the same as in the app. Cards with a due date go
to Reminders by the setting of the profile “Show in Reminders”: every visible
card with a date, or only those where the user is a member. A card that is
switched on for Reminders by the switch in its window comes there for
everybody who sees it, with a due date or without one.

## What may be changed

- Everything that is visible may be changed by any user: cards, lists,
  boards, events, labels. There are no “read only” rights inside the family:
  privacy is decided by the list of members.
- Only an administrator creates, renames, disables and deletes users. A
  disabled account loses its sign-in at once, in the app and in CalDAV.

## A private object without members

- A private board, card or event cannot be left without its last member: the
  server answers 409 `last_member`.
- When a user is deleted, private objects lose them from their members. An
  object that would be left with no member at all becomes visible to the
  whole family instead of disappearing for everybody.

## CalDAV

- Calendar and Reminders on the phone sign in with the same user name and
  password as the app: there are no separate passwords for external clients.
- The phone changes one thing only, the completion of a task. The other
  changes from the phone are not taken; creating and deleting tasks and any
  change to the calendar are refused (403). The details are in
  [caldav.en.md](caldav.en.md).
- Signing in over CalDAV is guarded the same way as signing in to the app,
  but the failures are counted by the address of the phone, without the name:
  after ten failures even the right password is not taken until the ten
  minutes are over.

## What is not here

- Two-factor authentication and sign-in through external providers.
- Rights on the level of a single field, or “read only” for a part of the
  family.
- Encryption of the data at rest: the database lies on the disk of the server
  as it is, and the rights on the file and the server itself keep it. The
  passwords are the only thing stored as a hash.

The server is made for one family on one small host behind nginx with a real
certificate.
