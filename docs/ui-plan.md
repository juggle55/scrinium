# Plan for the new interface (M11)

The interface is planned anew before task 37. This page collects the questions
the plan has to answer, and the answers so far. Open questions are marked
**open**; answer them below each one, in English or German, short is fine.

The designs are on a design canvas of the project's owner (private, ask them for
access): <https://claude.ai/artifact/X4zFp4jDQdpn1wvGaR3RS7>. Coding agents cannot
open it, so everything they need is written here, in `docs/architecture/interface.md` and in tasks 37 and 38.

What is already decided stays: one app for mail, calendar and contacts, the
unified inbox, keyboard shortcuts, the installable app, conversations (task 25),
languages from files (task 31), themes as files with light and dark (task 37).

## 1. What is wrong today

**Open.** The three things that bother you most, on a computer and on a phone.

## 2. Who uses it, and where

**Open:** mostly phone, computer, or both?

- One person, a family, a few friends. Sharing (M12) shows in the rail, like an
  account of its own; from task 64 on in the column, under the user's own accounts.

## 3. The shape

**Built for the mail** (tasks 38 and 46), the calendar (task 43), the contacts (task 44) and the settings (task 45).

**Replaced (27 December) by the menu of the mix, see section 11,** which task 64 has built. What follows is what was
built in M11.

**Decided (24 December), after comparing Hylki and Bulwark:** the menu as in
Hylki.

- A narrow bar on the left (the rail): refresh, "All accounts", one round button
  per account in its colour, below a line one per share with the owner's
  initials and a mark for shared; calendar, contacts and settings at its foot.
- Beside it the folders of all accounts together, each with an arrow that opens
  it per account, and "New message" above them, with a menu for other kinds.
- The first page after login is the unified inbox.
- On phones: the parts at the bottom (mail, calendar, contacts), the rail and the
  folders in a drawer with the accounts in a row on top, a floating button to
  write.

Bulwark's way (parts in the rail, one account at a time) was not taken: it hides
the unified inbox behind a switch. A mix (parts in the rail, all accounts in the
folder column) was close second.

## 4. Mail

**Built** (task 38), with the form for writing (task 46). `docs/architecture/interface.md` says how.

**Decided:**

- Large screens: rail, folders, list and message side by side.
- The list: a dot for unread, sender, a small dot in the account's colour, time;
  the subject; a line of preview, with symbols for attachment and star.
  Conversations as task 25 shows them.
- Filters above the list: all, unread, starred, with attachments. One search
  field for mail, events and contacts, with `/`.
- The message: a bar of icons only, in groups (reply, reply to all, forward |
  star | archive, junk, delete), names on hover, "more" at the end. On phones the
  same bar at the bottom, junk under "more".
- The account of a message shows as a small tag in its colour.

**Decided (25 December), built: the form for writing** (task 46). On a computer it takes the place
of the open message, so the folders and the list stay in view. On a phone it fills the
whole screen. Today's events stay next to it on very wide screens.

## 5. Calendar and contacts

**Built:** the calendar (task 43), with today's events next to the mail, and the contacts (task 44), with
the latest messages of a person. `docs/architecture/interface.md` says how.

**Decided (25 December), tasks 43 and 44:**

- **Calendar:** the week first on a computer, the list on a phone, as today. Month, week,
  day and list all stay.
- **Events next to the mail:** today's events, on wide screens only.
- **A contact:** mail addresses and phone numbers on top, then the latest messages with
  this person, then everything else.

## 6. Look

**Decided:**

- The colours of the icon: ink `#1F3A5F`, parchment `#F4ECD8`, terracotta,
  ochre and sky, as accents on warm light surfaces, or on ink-blue surfaces in
  dark mode. The new icon (section 11) uses the colours of the three parts as the
  app shows them. Each part and each kind of folder has a colour of its own. Task 37
  has the values.
- Inter for everything. Corners of 8 to 16 px, no shadows except for what floats
  (drawer, floating button).
- Icons are lines, 1.8 px at 20 px, drawn for Scrinium.
- No quieter variant of its own: the theme `neutral` (task 37) is for those who want fewer
  colours. The theme `contrast` (task 37) is for poor sight.

## 7. What must stay

**Open.** Things that work well today and must not get lost. Keyboard shortcuts
stay in any case.

## 8. Access

**Open.** Keyboard only, large text, high contrast, screen readers: what matters
most? Whatever the answer: touch targets of 44 px, text at 4.5:1.

## 9. How far

**Decided:** a new shape, area by area: mail (task 38), calendar (43), contacts (44),
settings (45), the form for writing (46), then the users in the settings (39).

## 10. Settings

**Built** (task 45). `docs/architecture/interface.md` says how. The users (task 39) are built, too, and with them all of M11.

**Decided (25 December):** separate areas instead of one long page, such as accounts,
appearance, notifications, and users for administrators (task 39). Task 45 has the list.

## 11. The menu of the mix, the pages in front, and settings of one's own

**Decided (27 December).** The designs are in `docs/ui/`, in English, light and dark:
`desktop.png`, `phone-list.png`, `phone-menu.png` for the mail, `calendar.png` and `contacts.png`,
`login.png` and `phone-login.png`. Tasks 62 to 69 build it, in the order of the table.

- **The rail holds the parts** (task 64): on top the button that creates what the open part is for
  (with the menu of other senders and templates from today's split button), then refresh, a line,
  mail with its count, calendar, tasks where there are some, contacts; at the foot settings and the
  user's button with its menu (shortcuts, "About Scrinium", log out).
- **The column** (task 64): "All accounts" with inbox, starred, drafts, sent and archive together;
  then "Accounts", one row per account with an arrow, a round button of 28 px in its colour with its
  first letter, the name and the count, and its folders below when opened; then "Shared". The list
  shows the account as a round button of 20 px instead of a dot, only where several accounts are
  shown. On phones the drawer has the same sections under the user's name, the buttons at 32 px.
- **Calendar, tasks and contacts group by account** (task 65), after one account can have all of it
  (task 62). A calendar has a box in its colour that shows or hides it, only its border when hidden.
  Calendars from an address and the birthdays are "Other calendars". Shares are grouped by owner.
- **Icons instead of letters** (task 66): the round button of an account can show one of about
  sixteen line icons instead of its letter.
- **The pages in front** (task 63): on a computer the icon and the three parts on ink on the left, the
  form on a card on the right; on a phone the icon above the card. A button shows the password; errors
  are in a box above the button. "No access yet? The person who runs Scrinium here sets it up for you."
- **The icon** (in `web/public/` already): a cabinet with three compartments, mail on top, in the
  colours and line icons of the parts. Below 48 px only the three colours. The capsa of the first icon
  is the illustration on the page about Scrinium, where it tells where the name comes from, and nowhere
  else, so that nobody wonders whether they are in the right place.
- **Settings of one's own** (tasks 67 and 69): dragging messages onto folders and contacts onto address
  books, with the key `v` for the move dialog; how often Scrinium looks, in an area "Advanced".
  Shortcuts that each user can change were planned, too, and dropped on 29 December.

Hylki's way was dropped because its rail serves only mail: calendar, tasks and contacts sat at its foot
and had no column grouped like the mail.
