# Task briefs

Each file here is one unit of work for a coding agent (or a human): one
session, one branch, one pull request. Do them in order; each builds on the
previous one.

| # | Brief | Milestone |
|---|-------|-----------|
| 00 | [Bootstrap: make the skeleton build and run](00-bootstrap.md) | M0 |
| 01 | [Login and sessions](01-auth.md) | M1 |
| 02 | [Accounts and encrypted credentials](02-accounts.md) | M1 |
| 03 | [IMAP sync: folders and message list](03-imap-sync.md) | M1 |
| 04 | [Reading a message](04-read-message.md) | M1 |
| 05 | [Writing and sending](05-compose-send.md) | M1 |
| 06 | [Flags, move, delete](06-flags-move-delete.md) | M1 |
| 07 | [Instant search](07-search.md) | M2 |
| 08 | [Searching message texts](08-search-texts.md) | M2 |
| 09 | [Sign in with Google](09-oauth-google.md) | M3 |
| 10 | [Sign in with Microsoft](10-oauth-microsoft.md) | M3 |
| 11 | [Connect the calendar server](11-calendar-server.md) | M4 |
| 12 | [Calendar sync](12-calendar-sync.md) | M4 |
| 13 | [Calendar view](13-calendar-view.md) | M4 |
| 14 | [Edit events](14-edit-events.md) | M4 |
| 15 | [Contact sync and suggestions](15-contacts-sync.md) | M5 |
| 16 | [Contacts pages and editing](16-contacts.md) | M5 |
| 17 | [Search everything](17-search-everything.md) | M5 |
| 18 | [Sender addresses and signatures](18-senders.md) | M6 |
| 19 | [Answering invitations](19-invitations.md) | M6 |
| 20 | [Inviting others](20-inviting.md) | M6 |
| 21 | [Reading comfortably](21-reading.md) | M6 |
| 22 | [Installable app](22-app.md) | M7 |
| 23 | [Notifications for new mail](23-notifications.md) | M7 |
| 24 | [Reminders and invitations](24-reminders.md) | M7 |
| 25 | [Conversations](25-conversations.md) | M8 |
| 26 | [Formatted mail](26-formatted-mail.md) | M8 |
| 27 | [Changing a series from one event on](27-this-and-following.md) | M8 |
| 28 | [Import and export](28-import-export.md) | M9 |
| 29 | [Drafts everywhere, and sending later](29-drafts-sending.md) | M9 |
| 30 | [Passkeys and devices](30-passkeys.md) | M9 |
| 31 | [One file per language](31-languages.md) | M10 |
| 32 | [Typed routes](32-routes.md) | M10 |
| 33 | [Access checks in one place](33-access.md) | M10 |
| 34 | [Typed SQL with sqlc](34-sqlc.md) | M10 |
| 35 | [Users and administrators on the server](35-users.md) | M10 |
| 36 | [Read-only connections](36-read-only.md) | M10 |
| 37 | [Themes, tokens and building blocks](37-themes.md) | M11 |
| 38 | [The mail screens](38-mail-screens.md) | M11 |
| – | ⏸ Calendar, contacts and settings in the new shape: written from the plan | M11 |
| 39 | ⏸ [Users in the settings](39-users-page.md) | M11 |
| 40 | ⏸ [Sharing: tables and managing shares](40-sharing.md) | M12 |
| 41 | ⏸ [Shared mail](41-shared-mail.md) | M12 |
| 42 | ⏸ [Shared calendars and address books](42-shared-calendars.md) | M12 |

⏸ **waits for the rest of the plan** in [`docs/ui-plan.md`](../ui-plan.md): calendar,
contacts and settings in the new shape. Do not start these until their part of the plan is
answered and the briefs are written or updated from it. Tasks 31 to 38 can be done in order:
the plan has what 37 and 38 need, and `docs/ui/` has the designs.

## How to run a task

Start a new Claude Code session on this repository, in **Plan** mode for
all briefs from 01 on, and send:

```text
Read CLAUDE.md, docs/architecture.md and docs/tasks/NN-name.md, then carry out
that task. Show me your plan first. Finish with a summary of what you changed,
what you tested and what you could not test.
```

## Rules that apply to every task

- Follow `CLAUDE.md`. Ask before adding a dependency that the brief does not
  name.
- Small commits with English messages; one topic per commit.
- Every new behaviour gets a test. `make test` must pass before the PR.
- Anything you could not verify goes into the PR description under
  "Not verified".
- If the brief and the code disagree, or a decision is not covered, stop and
  ask instead of guessing.
- Update `docs/architecture.md` when a decision changes, with a line in its
  decision log.
