# 66 · Icons for accounts instead of letters

An account's round button shows its first letter. Two accounts that begin with the same letter look the same,
and a letter says little. The user can choose an icon instead.

Read [The interface](../architecture/interface.md) first. Needs task 64.

## Choosing

- In the account form, next to the colour: "Letter" (as today, the default) or one of the icons.
- **The icons** are drawn for Scrinium as lines like the others (`web/src/ui/icons.ts`, 24 px grid, 1.8 px),
  about sixteen for what accounts are: home, work (a bag), people (a group or a club), family (a heart),
  school, shop, travel, money, health, sport, music, a star, a globe, a letter, a tool and a leaf. No icon
  package. Each has a name in the language files for screen readers and the tooltip.
- Stored as `accounts.icon`, the name or empty, with a `CHECK` of the known names in the migration. A name the
  browser does not know shows the letter.

## Where it shows

Everywhere the round button of an account shows: the column (28 px), the drawer (32 px), the list (20 px),
and the settings. The icon is white on the account's colour, at about 60 % of the button, so that it still
reads at 20 px; where white has less than 4.5:1 on the colour it is black, as the letter is.

Shares show the owner's initials as today, and the icon of the shared account once the owner chose one.

## Out of scope

Pictures of one's own, icons for calendars and address books, emoji.

## New dependencies allowed

None.

## Tests

- Choosing, storing and showing; a name the browser does not know; the `CHECK`.
- Each icon at 20, 28 and 32 px on each colour of the palette, light and dark, in the browser tests: readable,
  with enough contrast.
- Screen readers read the account's name, not the icon's.
- Manual test in English and German.
