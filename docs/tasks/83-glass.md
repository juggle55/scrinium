# 83 · A theme of glass

A fourth theme, after the look of the newest macOS ("Liquid Glass"): bars, menus and buttons of glass, through which the page behind them shows. It comes last, when nothing else is open. Read
["Themes"](../architecture/interface.md#themes-m11) first.

## Where there is glass

Apple says that glass is for what floats above the content and is used to get around, and not for the content itself. Scrinium does the same:

- **Glass:** the rail and the bar at the bottom of phones, toolbars, menus, dialogs, the drawer, notices, the floating button for writing, the date next to the list, and the **buttons** in all of
  these.
- **Never glass:** the text of a message, lists, forms and their fields, and the calendar. Something may shimmer behind a button, but not behind what somebody reads.
- **The main button stays filled** with the accent colour, one in each bar. The others are clear, and a little lighter under the mouse.

It consists of blur, a little colour of its own, a light edge at the top, a fine darker edge around it, and a soft shadow. The darker edge came with macOS 27, because buttons were hard to tell from
what was behind them: begin with it. In macOS 27, the sidebar goes to the edge of the window and does not float. So do the folders here.

**No bending of light at the edges.** As of January 2027, that works only in Chrome and its relatives (an SVG filter in `backdrop-filter`), and neither in Safari nor in Firefox. It must look
complete without it.

## Look first, and show pictures in the plan

- How it looks in the newest macOS by then, in light and dark. Nothing of Apple's is copied: no icons, no wallpapers, no fonts.
- **Pictures of Scrinium with it** before it is finished: the inbox with an open message, a menu, a dialog and the phone, each in light and dark. The owner chooses how clear the glass is.
- **What is behind it?** Glass over one flat colour looks like plastic. The plan shows a quiet background, such as a soft gradient from the accent colour, that is seen behind the folders and the rail.

## How it fits into the themes

- Until now, a theme only has colours. This one also needs to say how a surface is made. That becomes **a few new tokens that every theme has,** such as the blur, the edge and the corners, and the
  other three look exactly as before. No component asks which theme it is.
- The building blocks of `web/src/ui` use them, so that no page needs anything of its own. `/dev/ui` shows all of them.

## What must not suffer

- **Reading.** `themes.test.ts` checks the contrast of text on its surface. On glass, the surface is not one colour: the test takes the worst that can be behind it, the lightest and the darkest.
- **Speed.** Blur costs the most where much moves behind it. Scrolling through a list of 5,000 messages on a phone drops no more pictures than with the other themes. Measure it, also with
  `LIBGL_ALWAYS_SOFTWARE`. No glass on glass: a button in a bar of glass has no blur of its own.
- **People who want less of it.** With `prefers-reduced-transparency` and `prefers-contrast: more`, all surfaces are solid, and so they are where `backdrop-filter` is missing. Look up which browsers
  know the first one. If Safari or Firefox do not, the settings have a switch for it.
- Forced colours of Windows, printing, and the picture of the theme in the settings.

## Out of scope

A slider for the transparency, as macOS 27 has one. Glass in the other themes. Another look for the icons. Changing it as the default.

## New dependencies allowed

None.

## Tests

- The contrast as above, for every pair of text and surface, in light and dark.
- Pictures before and after: the other three themes have not changed by a single pixel.
- All pages in Chrome, Firefox and WebKit with this theme, and the drawer and a menu on a phone.

## After this task

"Themes" in `docs/architecture/interface.md` says what the new tokens are for, so that someone else can write such a theme. `make pictures`, and a picture of it in the README.
