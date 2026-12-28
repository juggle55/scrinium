# 70 · The width of the list

Someone with a large screen wants a wide list with long subjects, and someone with a small one as
much room as possible for the mail. Until now, only the size of the window decides.

## What to build

- **The line between the list and what is open next to it can be pulled,** with a mouse, a pen or a
  finger. The line stays thin, the place to take it is wider. `Escape` gives up.
- **A double click** brings the usual width back, which is that of today.
- **With the keyboard:** the line can be reached with `Tab`. The arrow keys move it, `Home` and
  `End` lead to its limits, and `Enter` brings the usual width back.
- **Limits:** the list has at least 18 rem, and what is next to it what its buttons
  need: 28 rem where the folders have a column, and 25.5 rem below that. Where there is less room, the
  list gives way, and has its width again as soon as there is enough.
- **One width for the mail, the search and the contacts,** so that nothing moves from one to the other.
- **Only this device remembers it.** A laptop and a large screen need different ones. It says nothing
  about the user, so it stays after logging out.
- Phones show one of the two, so nothing changes there.

Folders, calendar, events and forms keep their widths. No change of the server, no new package.

## Tests

The limits for every size of the window. In the browser: mouse, finger, keyboard, double click, `Escape`,
loading the page again, a window that becomes smaller and larger, and writing next to the list.
