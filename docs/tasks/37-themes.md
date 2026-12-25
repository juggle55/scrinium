# 37 · Themes, tokens and building blocks

The first task of the new interface (M11): the colours of the designs as tokens, three
themes with light and dark, each user's choice, and the building blocks that the screens
of task 38 and later are made of. The screens keep their layout in this task; they only
change colour. Needs task 31 for the names of the themes.

Read "Themes" and "The interface" in `docs/architecture.md`, and `docs/ui-plan.md`, first.
Look at the pictures in `docs/ui/`: they are the designs, light and dark.

## Tokens

The values of the default theme, **Scrinium**, from the designs. Check each pair in the
contrast test (below) and correct a shade that fails, keeping its hue.

| Token | For | Light | Dark |
|---|---|---|---|
| `surface-rail` | the narrow bar, the bar at the bottom on phones | `#ECE3CE` | `#0F1B2B` |
| `surface-side` | folders, headers, toolbars | `#F7F2E7` | `#17263A` |
| `surface-list` | the message list | `#FCFAF5` | `#1A2B41` |
| `surface-read` | an open message, forms | `#FFFDF8` | `#1D2F46` |
| `surface-raised` | fields, attachments, menus, dialogs | `#FFFFFF` | `#22364F` |
| `selected` | the chosen folder or message | `#E4D8BC` | `#2B4366` |
| `line` | lines between parts | `#E0D6C0` | `#2A3D57` |
| `line-strong` | borders of fields and filters | `#D9CFB8` | `#3A4F6D` |
| `text` | text | `#1E2430` | `#ECE6D8` |
| `text-muted` | times, previews, counts | `#5B6170` | `#A9B2C2` |
| `icon` | icons without a colour of their own | `#3D4250` | `#C9C2B2` |
| `accent` | the main button, the chosen filter, the marker in the rail | `#1F3A5F` | `#8FB3D9` |
| `on-accent` | text and icons on `accent` | `#F7F2E7` | `#0F1B2B` |
| `accent-text` | text of the chosen folder | `#1F3A5F` | `#DCE6F2` |
| `unread` | the dot for unread messages | `#1F3A5F` | `#DCE6F2` |
| `count`, `on-count` | numbers of unread messages | `#B5473A`, `#FFFFFF` | the same |
| `danger` | delete | `#B5473A` | `#E8836F` |
| `focus` | focus rings | `#1F3A5F` | `#8FB3D9` |
| `mail`, `calendar`, `contacts` | the three parts | `#B5473A`, `#8A5F0E`, `#3F6E9E` | `#E8836F`, `#E0A93B`, `#8FB3D9` |
| `folder-inbox` | | `#3F6E9E` | `#8FB3D9` |
| `folder-starred` | also a set star | `#A87410` | `#E8B84A` |
| `folder-sent` | | `#4E7A4A` | `#8CC08A` |
| `folder-drafts` | | `#7A4E86` | `#C39BD0` |
| `folder-archive` | | `#8A6A4A` | `#C9A27C` |
| `folder-trash`, `folder-other` | trash and the user's own folders | `#5B6170` | `#A9B2C2` |
| `folder-junk` | | `icon` | `icon` |
| `shared` | the mark for shares (M12) | `#2E7470` | `#6CC2BC` |

- **Accounts have their own colour** (`accounts.color`). New accounts take the next one of
  terracotta `#B5473A`, sky `#3F6E9E`, ochre `#8A5F0E`, plum `#7A4E86`, sage `#4E7A4A`, teal
  `#2E7470`. Round buttons use it as their background with white initials. Dots, and text in
  it, use a shade that has at least 3:1 (dots) or 4.5:1 (text) on the surface; in dark mode
  that is a lighter one. Compute it, do not store it. The tag of an account (`Personal` above
  a message) has the colour at about 15 % as its background.
- List the tokens once, with a comment for each, in `web/src/themes/tokens.ts`. The tests
  and `index.css` follow that list. `@theme inline` maps them to Tailwind, so that
  `bg-surface-side` and `text-muted` work.
- `dark:` follows `data-mode="dark"` on `<html>` (`@custom-variant`). Where a `dark:` remains
  after this task, a comment says why. `--color-brand` and `--color-brand-accent` go away.

## Type, sizes and icons

- **Inter**, served by Scrinium as woff2 (Latin and Latin Extended, variable weight) from
  its release on GitHub, `rsms/inter`, with its licence (SIL OFL 1.1) next to it. Add a
  line to "Licensing notes". `system-ui` as the fallback. Ask if the file cannot be
  fetched.
- Sizes: 11 (labels of sections, capitals, letter spacing 0.06 em), 12, 13, 14 (text on
  computers), 15 (text on phones), 16 with a line of 26 (reading), 18, 20 (the title of a
  list), 22 and 26 (the subject of a message, phone and computer).
- Corners: 8 (rows), 10 (buttons, fields), 12 (buttons in the rail), 16 (cards, panels),
  round for filters, counts and avatars. No shadows except for what floats: the drawer,
  the floating button, menus.
- Targets: 40 to 44 px on computers, 48 px on phones.
- **Icons:** `docs/ui/icons.json` has the paths of every icon in the designs. Make them one
  component (`web/src/ui/Icon.tsx`) that takes a name. Line icons, 20 px (18 in lists, 16
  for arrows), drawn with `currentColor`. No icon package.

## Building blocks

In `web/src/ui/`, each with its states (hover, focus, chosen, disabled) and both modes,
taken from the pictures:

- `IconButton`, `Button` (main and plain), `SplitButton` ("New message" with its menu),
  `Chip` (filters, pressed or not), `Count`, `Dot` (unread, account), `Avatar` (account,
  person, with the mark for shared), `Tag` (account).
- `RailItem` (with the marker on the left), `FolderRow` (icon, name, count, arrow, depth),
  `MessageRow` (unread, chosen, conversation, attachment, star), `Toolbar` (groups, lines
  between them, "more"), `SearchField` (with `/`), `Attachment`.
- For phones: `BottomBar`, `Drawer`, `FloatingButton`.
- In development, `/dev/ui` shows every block in each theme and mode, for screenshots in
  the PR. It does not exist in a release build.

## The three themes

- `web/src/themes/scrinium.css`, the default: the table above.
- `neutral.css`: the grey look of today, for those who prefer it.
- `contrast.css`: for poor sight, at least 7:1 for text and 4.5:1 for lines and icons.
- Each file sets `[data-theme="<id>"]` and `[data-theme="<id>"][data-mode="dark"]`.

## Choosing

- Settings, "Appearance": the theme, each with a small preview of surface, text and accent,
  and the mode: as the system, light or dark. Stored with the other preferences
  (`users.theme`, `users.color_mode`, a new migration), and on the device in `localStorage`
  for the next start.
- **`web/public/theme.js`**, loaded in `<head>` before the styles: sets `data-theme` and
  `data-mode` from `localStorage`, resolves "as the system" with `matchMedia`, and follows a
  change of the system without a reload. It works without storage (private windows) and
  never throws.
- After login the server's choice wins and is written to the device. Logging out removes it
  from the device, as everything else.
- `<meta name="theme-color">` follows `surface-side` of theme and mode, for the browser's bar
  and the installed app.
- A theme that no longer exists counts as the default.

## Checks

- A test reads every theme: all tokens in both modes; text tokens on the surfaces they are
  used on at least 4.5:1 (7:1 in `contrast`); `line-strong`, `focus`, `accent`, the part
  and folder colours on their surfaces at least 3:1; `on-accent` on `accent` and `on-count`
  on `count` at least 4.5:1. The pairs are a list in the test, with a reason for each.
- A test fails on palette classes (`zinc-500`, `bg-red-600`, …) and on colour values (`#…`,
  `rgb(`, `hsl(`) in `web/src`, outside `web/src/themes`. Colours of accounts, calendars and
  address books come from the server and are data.

## Out of scope

The new layout of the screens (task 38 and later), the frame of a message, colours chosen
by the user beyond the themes and the accounts, themes loaded at runtime.

## New dependencies allowed

None. Inter is a font file, not a package.

## Tests

- As in "Checks", plus `theme.js`: no storage, a theme that is gone, a change of the system's
  mode.
- The preference is saved, sent to other open windows of the user (live update), and reset
  on logout.
- Account colours: the computed shades pass 3:1 and 4.5:1 on every surface, for all six
  defaults and for a few colours that users may pick (yellow, light grey, black).
- Manual test in each theme and mode, on a phone and a computer. Put screenshots of `/dev/ui`
  and of today's screens in the PR.

## After this task

Add to `CLAUDE.md`: no colours in components, only the tokens of `web/src/themes`, and the
building blocks of `web/src/ui` before new markup.
