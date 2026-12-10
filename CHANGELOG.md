# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
- A development server starts with a sample board.
