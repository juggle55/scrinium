# 42 · Shared calendars and address books

Calendars and address books that others share appear in the grantee's calendar
and contacts, to read or to write. Needs task 40, and tasks 43 and 44 for the
pages of the calendar and of contacts in the new interface.

Read "Calendar and contacts", "Invitations" and "Sharing" in
`docs/architecture.md` first.

## Calendars

- Shared calendars are listed under the owner's name, in the owner's colour.
  Hidden shares are not shown.
- **Events come from the owner's cache.** There is no second sync: the owner's
  worker keeps it current, and live updates reach the grantee's browsers.
- **Private events** (`CLASS:PRIVATE` or `CONFIDENTIAL`) show others only start,
  end and busy: no title, place, description or participants, also not in the
  API and not in the search. The server leaves them out, not the browser.
- **Write:** creating, changing, moving and deleting events without
  participants, through the owner's calendar login, with the ETag preconditions
  of today, and into `share_log`. Undo works as for own events.
- **Events with participants** can only be read, with a sentence why: changing
  them sends messages in the owner's name. The form offers no participants in a
  shared calendar.
- **Reminders** come only if the grantee turned them on for the share, in the
  grantee's time zone.
- A shared calendar cannot be the calendar for invitations.

## Address books

- Listed under the owner's name. Their contacts are found by the search and
  suggested while writing.
- **Write:** creating, changing and deleting contacts, photos included, into
  `share_log`.
- Photos that are only links are still never loaded.

## Out of scope

Sharing on the calendar server, so that phones see it. Free and busy times of
others, inviting in someone's name, a colour of one's own for a shared calendar.

## New dependencies allowed

None.

## Tests

- Read: a week, a series, the search. Private events show only busy, also in the
  answers of the API and the search.
- Write: create, change, move, delete, undo, and a conflict (412). Events with
  participants are refused by the server.
- Against Radicale and RustiCal: writes use the owner's login (record it with the
  proxy in `internal/dav/davtest`).
- Reminders only with the switch. A shared calendar cannot be chosen for
  invitations.
- Suggestions include shared address books, and leave them out at once when the
  share ends.
- Manual test with two users, in English and German.

End the summary with a checklist for real devices: the owner's phone changes an
event in a shared calendar, and the grantee sees it.

## After this task

M12 is complete. `docs/calendar.md` says that shares appear only in Scrinium.
Update the roadmap and status in the README, and add `v0.12.0` to
`CHANGELOG.md`. The user merges and tags the release.
