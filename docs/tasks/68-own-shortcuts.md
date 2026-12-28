# 68 · Shortcuts of one's own

Every user can change the keys of the shortcuts, for example to those of the mail program they are used to.
Needs task 67, which adds the last new shortcut.

Read "Keyboard" in [The interface](../architecture/interface.md) first.

## The table

- `web/src/shortcuts.ts` becomes the one list of all **commands**: an id (`archive`, `reply`, `newEvent`, …),
  where it works (everywhere, mail, calendar, contacts, tasks), its default keys, and its text in the language
  files. The overview (`?`), the hints on buttons and in menus, and `useShortcuts` all read the keys from it, so
  that a changed key shows everywhere.
- What is not a command stays fixed: Escape, Tab, the arrow keys, Enter, and the keys of forms and dialogs.

## Choosing

- **A new area of the settings, "Keyboard":** the commands by where they work, each with its keys. Click, press
  the new key, done. Escape cancels; "Default" puts one back, "All to default" all of them.
- **Keys:** one character, or one with Shift; `/`, `?`, `#` and `!` as today. Sequences (`g i`) and keys with
  Ctrl, Alt or Meta are not offered, because browsers and systems use them.
- **Conflicts:** a key that another command uses in the same place is shown at once, with the offer to swap
  them. Keys that the browser needs while typing are never taken.
- **Presets:** "Scrinium" (today's keys) and "Gmail", where they differ, as a starting point.
- "No shortcuts": one switch turns all of them off, for those who type by speech or with one key at a time.

## Storing

- A table `shortcuts (user_id, command, place, keys)` with only what differs from the default, and
  `UNIQUE (user_id, place, keys)`, so that two commands of one place cannot share a key. A command the browser does not know is ignored. The preferences carry it to the browser, and it
  is there on every device of the user.

## Out of scope

Shortcuts with Ctrl, Alt or Meta, sequences of keys, shortcuts for single folders.

## New dependencies allowed

None.

## Tests

- The list of commands: every shortcut of today is in it, with its default; the overview shows the user's keys.
- Changing, swapping on a conflict, default, all to default, the preset, turning all off; it survives a reload
  and shows on another device.
- A changed key works and the old one does not; while typing in a field nothing happens.
- Manual test with a German and an English keyboard, in English and German.
