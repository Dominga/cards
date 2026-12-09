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
