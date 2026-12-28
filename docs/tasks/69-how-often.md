# 69 · How often Scrinium looks

Scrinium waits for new mail in the inbox with IDLE, looks into the other folders every five minutes, and asks the
calendar servers every two minutes. Some want it faster, some slower to spare a small server or a phone's battery
at the other end. An area "Advanced" lets each user choose. Needs task 62, because the calendar workers then work
per account.

Read "Sync engine" in [Mail](../architecture/mail.md) and "Sync" in [Calendar and contacts](../architecture/calendar.md)
first.

## What can be chosen

In a new area of the settings, "Advanced", at its end:

- **Other folders:** every 1, 2, 5 (default), 15, 30 or 60 minutes. The inbox always waits with IDLE; on servers
  without IDLE this is also how often the inbox is asked.
- **Calendars, contacts and tasks:** every 1, 2 (default), 5, 15, 30 or 60 minutes.
- **Calendars from an address:** as the file says (default), or every hour, six hours or day, within the limits
  they have today.
- Per account, the first two can differ from the user's choice ("as for all accounts" by default), for an account
  on a slow server.
- One sentence under each says what it costs: more often means more requests to the servers.

## The limits

- **The administrator sets the floor:** `SCRINIUM_MIN_SYNC_MINUTES` (default 1). Shorter choices are not offered,
  and the server refuses them. It goes into the table of variables in `docs/configuration.md` and the test that compares them.
- Refresh in the rail still looks at once, whatever is chosen.
- After errors the waiting is as today, whatever is chosen.

## Storing and the workers

- `users.sync_folders_minutes`, `users.sync_dav_minutes`, `users.sync_feeds` and the same two columns on
  `accounts` (empty for "as for all"), each with a `CHECK` of the allowed values.
- The workers read the interval when they go to sleep, so a change takes effect at the next round without a
  restart; refresh in the rail wakes them as today.

## Out of scope

Push from the servers other than IDLE, a different interval per folder, settings for the whole server other than
the floor.

## New dependencies allowed

None.

## Tests

- The workers with a fake clock: each interval, the account's own over the user's, the floor, a change while
  sleeping, refresh, waiting after an error.
- The API refuses values below the floor and outside the list.
- The area "Advanced" shows only what the floor allows.
- Manual test, in English and German.
