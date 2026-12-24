# Plan for the new interface (M11)

The interface is planned anew before task 35. This page collects the questions
the plan has to answer, and the answers so far. Open questions are marked
**open**; answer them below each one, in English or German, short is fine.

The designs are on a design canvas of the project's owner (private, ask them for
access): <https://claude.ai/artifact/X4zFp4jDQdpn1wvGaR3RS7>. Coding agents cannot
open it, so everything they need is written here, in "The interface" in
`docs/architecture.md` and in tasks 35 and 36.

What is already decided stays: one app for mail, calendar and contacts, the
unified inbox, keyboard shortcuts, the installable app, conversations (task 25),
languages from files (task 31), themes as files with light and dark (task 35).

## 1. What is wrong today

**Open.** The three things that bother you most, on a computer and on a phone.

## 2. Who uses it, and where

**Open:** mostly phone, computer, or both?

- One person, a family, a few friends. Sharing (M12) shows in the rail, like an
  account of its own.

## 3. The shape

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

**Open:** the form for writing (task 26), on a computer and on a phone.

## 5. Calendar and contacts

**Open.** Which view of the calendar first? Events next to the mail? What do you
look for first in a contact?

## 6. Look

**Decided:**

- The colours of the icon: ink `#1F3A5F`, parchment `#F4ECD8`, terracotta,
  ochre and sky, as accents on warm light surfaces, or on ink-blue surfaces in
  dark mode. Each part and each kind of folder has a colour of its own. Task 35
  has the values.
- Inter for everything. Corners of 8 to 16 px, no shadows except for what floats
  (drawer, floating button).
- Icons are lines, 1.8 px at 20 px, drawn for Scrinium.

**Open:** a quieter variant (colours only for icons), and a theme for poor sight.

## 7. What must stay

**Open.** Things that work well today and must not get lost. Keyboard shortcuts
stay in any case.

## 8. Access

**Open.** Keyboard only, large text, high contrast, screen readers: what matters
most? Whatever the answer: touch targets of 44 px, text at 4.5:1.

## 9. How far

**Decided:** a new shape, area by area. Mail first (task 36); calendar, contacts
and settings when their part of this plan is answered.
