# 45 · The settings screens

The settings as separate areas instead of one long page. Needs task 38. Task 39 adds the users.

Read "The interface" in `docs/architecture.md` and sections 3, 6 and 10 of `docs/ui-plan.md` first,
then `web/src/Settings.tsx` and the files that it puts together. **There are no pictures of these
screens.** The pictures in `docs/ui/` show how the parts look; use the building blocks of
`web/src/ui/` and the tokens, and put screenshots into the PR.

## Facts

- `/settings` is one page with everything below each other. The forms for an account and for its
  sender addresses replace the page without an address of their own: a reload or the back button
  leaves them.
- These lead to `/settings` from outside:
  - the server, after signing in at Google or Microsoft (`/settings?signin`, see `oauth.go` and
    `signIn.ts`),
  - notifications about a new login and the one for trying it out (`internal/push`). Those already
    on a device keep their address after an update.
- In the browser, eight places lead there, for example when a login stopped working.

## The areas

Each has an address, a symbol and a title. Nothing is lost: every setting of today is in exactly
one of them.

| Area | Address | What is in it |
|---|---|---|
| Mail accounts | `/settings/accounts` | accounts with their state, adding, pausing, deleting, read-only (task 36), sender addresses and signatures |
| Reading and writing | `/settings/mail` | marking as read, conversations, formatting, taking back, images and trusted senders |
| Calendar and contacts | `/settings/calendar` | the login to the server, import and export |
| Appearance | `/settings/appearance` | theme, light and dark (task 37), language |
| Notifications | `/settings/notifications` | this device, accounts, how much they show, reminders, the number on the icon |
| Security | `/settings/security` | passkeys, where the user is logged in. Task 39 adds the password |
| App | `/settings/app` | installing, version |

Task 39 adds "Users" for administrators, and task 40 "Shared with you". Make the list of areas a
table in the code, so that each is one more entry, with a condition for who sees it.

- **An account and its addresses** get addresses, too: `/settings/accounts/new`,
  `/settings/accounts/3` and `/settings/accounts/3/senders`. Back leads to the list. An account
  that does not exist says so.
- **Leaving a form with changes asks first,** also with the back button.

## On a computer (768 px and wider)

The rail with the settings as the chosen part, then the areas in the column (272 px), then the
chosen area with at most 720 px of width. `/settings` alone shows the first area. Below 1200 px,
the column stays, because there is no third part.

## On phones (below 768 px)

`/settings` is the list of the areas, each with a line that says what is in it. An area fills the
screen, with "back" to the list. The settings are reached from the foot of the drawer, as task 38
has it. Logging out is at the end of the list.

## Links from elsewhere

- Every link leads to the area where the problem can be solved: a stopped mail account to its entry,
  a calendar login to "Calendar and contacts", an account without a name to its addresses.
- Signing in at a provider comes back to "Mail accounts", with the result shown there. Notifications
  about a login lead to "Security".
- **`/settings` and `/settings?signin` keep working,** for notifications that are already on a device
  and for sign-ins that were started before the update.

## Within an area

- Sections with a heading, one short sentence where it is needed, and the controls. What belongs to
  one account is in that account's entry, not in a second list.
- Changes are stored at once, as today, and say when they could not be. Forms with several fields
  have a button.
- What needs attention (a stopped account, a missing password) shows as a dot at the area in the
  column and in the list on phones, with a text for screen readers.

## Access

`nav` for the areas, `aria-current` for the chosen one, `main` for the area, one `h1`. After choosing an
area, the focus is on its heading. Every control has a label, and notes belong to their control
(`aria-describedby`). Targets as in task 38.

## Out of scope

New settings, a search in the settings, users and one's own password (task 39), sharing (task 40).

## New dependencies allowed

None.

## Tests

- Every setting of today is in exactly one area: a list in the test, compared with the preferences
  that the API knows. The order of the contacts is the exception: it is on the contacts page.
- The addresses: each area, an account, its addresses, an unknown one, `/settings`, `/settings?signin`
  with success and with an error.
- Leaving a form with and without changes: with a link, the back button and a reload.
- The links from elsewhere lead to the right area.
- What shows where at 390, 768, 1024 and 1280 px.
- All existing tests pass.
- Manual test on a phone and a computer, in English and German, light and dark, with
  screenshots in the PR.

## After this task

Mark section 10 of `docs/ui-plan.md` as built. Update "The interface" in `docs/architecture.md`.
