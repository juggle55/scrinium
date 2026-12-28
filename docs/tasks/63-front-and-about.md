# 63 · The new icon, the pages in front, and "About Scrinium"

The icon files are already in `web/public/`: a cabinet with three compartments, mail on top, calendar and
contacts below, in the colours and line icons of the app. This task puts the icon where the logo shows,
gives the pages in front of Scrinium a new look, and adds a page about Scrinium.

Read [The interface](../architecture/interface.md) and section 11 of [`docs/ui-plan.md`](../ui-plan.md),
and look at `docs/ui/login.png`, `phone-login.png` and their `-dark` versions. They are the designs: follow
them, and say in the PR where you did not and why.

## The logo

- Wherever the logo shows (the pages in front, the column, the page about Scrinium), use `icon.svg`.
  `favicon.svg` has no signs, because it is made for the tab, and stays there.
- The theme colour of the manifest and of `<meta name="theme-color">` stays as it is.

## The pages in front

`Front.tsx` frames the login, the invitation (`Invite.tsx`) and the first user (`Setup.tsx`). All three get
the new look:

- **On a computer** two halves: on the left, on ink (`surface-brand`, dark `#0F1B2B`), the icon with the name,
  the line "Mail, calendar and contacts in one place", a sentence that the user's accounts come together on a
  server of their own, and the three parts with their icons and colours. On the right, on `surface-side`, the
  form on a card. Below 1024 px the left half goes, and the page looks as on a phone.
- **On a phone** the icon and the name on top, the line below, then the card.
- **The login:** the heading "Log in", user name, password with a button that shows it (it changes the field
  to `text` and back, and its label says what it does), "Log in", a line with "or", and "Log in with a
  passkey" with a key icon. Below the card: "No access yet? The person who runs Scrinium here sets it up for
  you."
- **Errors** in a box above the button, in the colours of `danger`, with an icon, and `role="alert"`; the
  fields point to it (`aria-describedby`). What `Login.tsx` explains today stays: wrong name or password, a
  passkey that does not fit, too many tries with the seconds, no server.
- Tokens: `surface-brand`, `on-brand` (`#F7F2E7`) and `on-brand-muted` (`#B9C6D8`), the same in both modes, in
  `web/src/themes` and the contrast test.

## "About Scrinium"

- **Where:** the last area of the settings ("About"), for everyone; and from task 64 on also in the menu of
  the user's button at the foot of the rail.
- **What:** the icon at 96 px, the name, the version and the version of the database from `/api/v1/status`,
  one line on what Scrinium is, the licence (MIT) with its text, the address of the source code, and the
  licences of what Scrinium ships, from "Licensing notes" in `docs/architecture.md`.
- **Where the name comes from:** below, the capsa of the first icon (`web/public/capsa.svg`) at about 200 px,
  as an illustration and not as a logo, with a sentence: a scrinium was the case in which the Romans kept
  their scrolls; here mail, calendar and contacts are kept together.

## Out of scope

The menu (task 64), new things to log in with, a page about the server for administrators.

## New dependencies allowed

None.

## Tests

- The pages in front at 390, 768, 1024 and 1440 px, light and dark, in the browser tests (`screens/`): each
  error, the password shown and hidden, the passkey, the invitation and the first user.
- The contrast test knows the new tokens.
- "About": the version from the server, the licences, the illustration; reachable from the settings.
- Manual test on a phone and a computer, in English and German.
