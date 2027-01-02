# The interface and its themes

## The interface (M11, M16)

Planned in `docs/ui-plan.md`, with designs in `docs/ui/`, light and dark. M11 built all of it, and M16 the menu
of the mix (section 11 of the plan).

- **A narrow bar on the left** (the rail): on top the button that creates what the open part is for, then refresh, then
  the parts (mail with the count of unread messages, calendar, tasks where there are some, contacts), at the foot the settings
  and the user with a menu (shortcuts, settings, "About Scrinium", log out).
- **Beside it the column.** For the mail, it has three sections: all accounts together (inbox, starred, drafts, sent,
  archive), each account with its round button and its folders below, and what others share. Junk and trash are only in the
  folders of an account.
- **Then the list and the message.** The list has a search field and filters,
  and two lines and a preview for each message: a dot for unread, the sender,
  the round button of the account at 20 px where there are several, the time, the subject, attachment and star. The
  message has a bar of icons on top: reply, reply to all, forward, star,
  archive, junk, delete, more.
- **On phones** the parts (mail, calendar, contacts) move to a bar at the
  bottom, the column into a drawer with the user on top and the settings at its foot,
  writing into a floating button, and the bar of a message to the bottom, in
  reach of the thumb. Junk is under "more" there.
- **Colours:** each part and each kind of folder has its own, from the icon
  (task 37 has the values). Unread counts are terracotta; the dot for unread is
  ink, so that it cannot be mistaken for an account.

**How it is built**

- **`web/src/place.ts` decides,** without React: which part, list and message an address shows,
  and what has its place where at which width. `layoutOf` is the one place for that; the
  components only ask it. Phones end at 768 px, and from 1200 px on the folders have a column.
  Both are in `rem`, so with larger text the page changes earlier.
- **Addresses:** `/` is all inboxes, `/all/sent` another kind, `/mailbox/5` a folder, and each with `/m/7` for an open
  message. What is chosen in the column follows from it. `/all/sent/3` is a kind in one account: nothing leads there any more, but old links work.
  `/account/3` waits for the inbox of a new account. Filters are in the state of the
  history, as the search is.
- **`web/src/frame/`** is around every page: `Rail`, `Column` with the `Folders`, and for phones
  the parts at the bottom and the drawer. A page brings its `main`. What the column shows
  depends on the part (`ColumnContent`). `MenuButton` belongs at the
  start of the bar on top of a page and shows only where there is a drawer. While searching, the folders stay as they were.
- **What creates something** is only in the rail (`Create`), and on phones the floating button of the page. Where there is nothing to create, such as in
  the settings, its place stays empty, so that nothing moves. `CreateButton` opens its menu with a small arrow, a right click and a long press: not
  every phone and tablet says `contextmenu`, so it also counts the time.
- **Which accounts are open** is kept on the device until the user logs out (`openAccounts.ts`). At the beginning it is the first one. The arrow
  opens and closes, and the name leads to the inbox. While the folders do not show, the account itself is marked for the folder in it that is open.
- **Trouble** shows at the account, with the reason below it. The rail has a mark at the mail for it, because the column is not there at every width and in every part.
- **The open part** has a marker at the edge besides its field, which the designs do not have: the field alone has a contrast of 1.1 to 1.8 to the rail.
- **The drawer is an entry in the history** (`web/src/router.ts`), so the back button and the
  back gesture close it. What is chosen in it takes the place of that entry. The arrow of an account
  only opens its folders, so the drawer stays.
- **Leaving a page that would lose something** asks first: `useAskFirst` in `unsaved.ts`, over
  `holdPage` and `leave` in the router. Nothing can stop the back button, so the router goes to the page
  again and then asks. For that, every entry of the history has a number (`at` in its state), which
  says how far someone went. `usePageState` and `pageState` leave it out. The forms for events and contacts
  do it the other way round: they can be left, and a notice brings the input back.
- **`Reader.tsx`** has the bars of a message. What only the open message knows, such as whether it
  has plain text, reaches them through `CommandsContext`. In a conversation that is the active
  message, and every message has the same as a menu.
- **"Drafts" opens the page with all drafts,** not the view of the Drafts folders: what was
  written here may not be in any folder, or be older there.
- **The preview** comes a moment after the message, see [Previews](mail.md#previews-m11).
- **Keyboard:** Tab leads to one entry of the rail and one row of the list, and the arrow keys
  move there. The heading of the page (`h1`) is the subject of the open message, otherwise the
  name of the list. The list is a region beside `main`, except on phones, where it is `main`.

**The calendar**

- **The column** has a small month to jump with, and the calendars, see [below](#the-columns-by-account). The month marks
  today, the days in view and those with events of calendars that are shown; its own arrows leave
  the view alone. Between 768 and 1199 px all of it is in the drawer, which the title opens.
  Phones have a field for the date instead of the month.
- **An event and its form** (`Panel` in `web/src/frame`) are next to the view from 1024 px on (400 px), in its place
  below that, and fill the screen of a phone. The bar on top belongs to the whole page, so nothing
  moves up or down when an event opens. `layoutOf` has `beside` for it.
- **The column and the page** share what they know through hooks in `web/src/calendar/shown.ts`: the
  period follows from the address, and the events come from the same queries.
- **Swiping** goes to the next and previous period in the day and the three days of phones
  (`swipe.ts`, `useSwipe.ts`). Some browsers go back when a finger moves to the right anywhere on
  the page, so between the edges the calendar keeps the movement for itself. A finger that starts
  within 32 px of an edge belongs to the phone.
- **The forms for events, tasks and contacts** share `PanelForm.tsx`: the panel, the keys, the buttons that stay in
  view, and what the user can do if something was not saved.
- **The width of the list** next to a message or a contact can be pulled (`ListDivider.tsx`, `ui/Divider.tsx`). `listWidth` in
  `place.ts` has the limits: the list has at least 18 rem, and what is next to it what its bar of buttons needs. The width that the
  user wants is kept when there is less room for it. It is in `localStorage`, in rem, one for all lists and only on this device, also after
  logging out. The divider sets the width of the list itself, so that the messages are not drawn again while it moves.
- **The keyboard of a phone** lies over the page. `useKeyboard` says how much of it is covered, and
  the form ends above that, so its buttons stay in reach.
- **Today's events next to the mail** (`TodayColumn`): from 1600 px on, next to an open message.
  `today.ts` decides what is over and what comes next, with a clock that also turns at midnight and
  when someone comes back to the page. Whole days last until midnight; cancelled and declined events
  show, but nobody waits for them. The device remembers when it is hidden, until the user logs out.
- **Smaller than other targets** are the days of the small month (35 by 36 px, because seven share the
  column), events between the hours, which are as high as they are long, and what is in a day of
  the month. The arrow keys, the list and the view of a day lead to the same.

**The contacts**

- **The column** has "All contacts", the address books and the groups, see [below](#the-columns-by-account). Between 768 and 1199 px it is in the drawer,
  which the title opens.
- **The list** is as wide as that of the mail, with the filter and the order above it. `useRowFocus` has
  what both lists share: Tab leads to one row and the arrow keys to the others, and closing something leads
  back to its row. A list that was hidden behind what is open finds its place again there.
- **A contact and its form** are a `Panel`, too, but the `main` of the page: next to the list from 1024 px
  on, in its place below that, and on all of a phone. There, two large buttons write to the first address
  and call the first number.
- **The order in a contact:** name and position, addresses and numbers, the latest messages, then the rest.
- **The latest messages** open in their folder, with `fromContact` in the state of the history, so
  that closing them leads back to the contact. "All messages with …" opens the search with the first address.
  The search also finds longer addresses that contain it; the list does not.
- **Copying** (`copy.ts`) also works without HTTPS, where browsers have no clipboard.
- The avatar has the same colour as in a message, because both take it from the address.

### The columns by account

`AccountSections.tsx` is what the calendar, the tasks and the contacts have in common: "Accounts" with a row for each, then what belongs to
none, then "Shared" by person. The mail has rows of the same kind (`AccountRow`), but its names lead to the inbox. Here, all of a row opens and closes it.

- **An account also shows without any calendars, lists or address books,** as long as it can get one. The button for that is in its row, so
  the dialog has no account to ask for. In the settings, it still asks.
- **Calendars** have a box in their colour (`ColorCheck`), filled while they show and only a border while they are hidden. Users and servers choose the
  colours, so the box takes the shade of it that can be seen on every surface (`shades`), as dots do.
- **"Other calendars"** are those from an address, and the birthdays. They have no account.
- **Address books are chosen, not ticked,** like lists of tasks. The list then shows only this one, and a new contact goes into it. This is kept
  until the page is loaded again, as for a group. Hiding is in the menu of each: it leaves an address book out of "All contacts", and
  its birthdays out of the calendar.
- **The round button of an account** has its first letter, or the icon that the user has chosen (`accounts.icon`). `buttonOf` in `accounts.ts` has what every place
  passes on, `ui/symbols.ts` the drawing for each name, and `SymbolPicker` the choice. A name that the page does not know, because the server is newer, shows the letter.
  Whoever gets a whole account sees its icon, and otherwise the initials of the owner. Screen readers only get the name of the account.
- **Whose a contact is** (`contacts/origin.ts`) shows as the small round button in lists with contacts of several accounts, and in the tag of the open one.
- **What is closed** (`closedLists.ts`) is kept on the device until the user logs out, for each part by itself.

**Pictures of one's own on the round button**

- **The browser makes a PNG of 160 pixels of any file** (`accountPicture` in `images.ts`), and only that goes to the server, as `newPicture` with the account. An SVG can have scripts: in an image,
  browsers run none and load nothing that it names, and after drawing it on a canvas, nothing of the file is left. `internal/accounts/picture.go` takes no other size or type, and writes the PNG anew.
- **`pictureFit.ts` decides** how it fits into the circle: nothing of a logo is cut off, a ground of its own goes on around it, and a photo fills the button with its middle. Where one can see through, the colour of the
  account shows.
- **`account_pictures`** has them, and `picture` of an account is the version, for an address that changes with it (`pictureOf` in `accounts.ts`). It goes before the icon. Whoever shares the whole account sees it, too.
- **For mail providers** there are icons of our own at the end of the same list (`ui/symbols.ts`), in the colour of the account like all of them. The logos are trademarks, so none is in the source; a user can upload one.

**Dragging** (M17)

Messages can be dragged from the list onto folders, and a contact onto an address book or a group.

- **`drop.ts` decides.** Given what is dragged, the target and what the browser knows of the accounts, `outcomeOf` says what happens or why nothing does. It needs no
  browser, and `drop.test.ts` has every kind of target. Everything after that is the action behind the buttons, with its questions, notice and undo.
- **What is dragged:** a row that is selected takes the selection with it. Any other goes alone, and the selection stays. A conversation is its messages in the open folder.
- **Several accounts:** only the kinds under "All accounts" take messages of more than one. `moveEach` moves them into the folder of each account as one action, so there is one
  notice, and undo takes all of it back.
- **Trash and junk** are the actions with these names. **Later** asks until when, because nothing would come back from there without a time. **Starred** says what it did, because the
  star may be out of sight.
- **`dragging.ts` has the browser's side.** Pages may only read what is dragged after the drop, so it is kept in memory, and `dataTransfer` has a type of our own with ids. Nothing
  comes from other programs or windows, and nothing goes to them. `DropRow` is a row of the column that takes something, `OpeningRow` an account that opens after 0.6 s.
- **Without a column,** resting on the title of the list opens the drawer. It closes after the drop, and only then something happens, because the drawer is an entry in the history.
- **A finger holds first.** Browsers drag nothing with a finger, or each in its own way. So after 0.4 seconds in the same place `hold` lifts the row, and tells what is below the finger the same as
  browsers do with a mouse: `DropRow` and the others do not know the difference. Where the folders have no column, the drawer opens as soon as the finger moves. A message that is
  only held is selected, and a contact opens. A second finger gives up. `holding.ts` has what this shares with the calendar and the swiping: `useHoldable` belongs to whatever scrolls around such rows.
- **Without a pointer,** moving is in the menu, and `v` opens the same dialog.
- **A contact that has moved** is another one for the server, with another id. If it is open, the page goes on with that. Undo moves it back. While it is in the form, it cannot be dragged.
- **Tests** use the mouse of the browser, which starts a real drag. During one, keys go to the system, so Escape is a command to the browser (`cancelDrag`).

**Mail that is too wide** (`fitMessage.ts`)

- **Only on phones and tablets,** where nobody can make the window wider. There, the frame of a message always has our origin and is as high as the message, because we have to look inside. It still runs no scripts.
- **First it wraps:** tables, columns and boxes with a fixed width get no wider than the room there is, and images give way with their shape. The text stays as large as it is. **Then it shrinks,** if something
  cannot wrap, down to 40 percent. Older browsers without `zoom` scroll sideways instead.
- **"Original size"** takes all of it back. A phone that is turned begins anew. Printing uses a frame of its own, where nothing is changed.

**Swiping messages** (`ui/SwipeRow.tsx`)

- **To the left** are archive and delete, **to the right** read and star, as `aside` in `MessageList.tsx` decides from what is possible there. They are the actions behind the buttons, with
  their questions and undo. While messages are selected, no row moves.
- **`swiping.ts` decides** where a row stays: closed, open from half of its actions on, or far enough for the outermost one at once.
- **Anything else that is touched only closes it.** The click after that is swallowed within the list, so that nothing opens by mistake.
- **From the left edge** a finger goes back, as everywhere on phones.
- **The drawer** (`ui/Drawer.tsx`) follows a finger to the left, from anywhere on the page, and closes after a third of its width or a short and fast way (`closes` in `swiping.ts`). Scrolling, tapping and dragging
  messages onto folders stay as they are.

**The order of the accounts** (`ui/useSorting.ts`)

- The list in the settings can be sorted by a handle, with a mouse or a finger, or with the menu that a click on it opens. `accounts.position` has the order, and `GET /accounts` returns it, so every
  list that goes through the accounts has it, too. `defaultSender` takes the first account that can send.
- The page shows the new order before the server has it. Accounts that are missing in the request come last.

**The form for writing**

- **It takes the place of what is open** (`Compose.tsx`): of the message, the contact or the event, next to the same
  list, and on all of a phone. Pages without a list, such as the drafts, have it in their place. There is one form at a time.
- **Its address is that of the page** with `/compose/7` at the end (`draftPath`, `besideForm` in `place.ts`): `/mailbox/5/compose/7`,
  `/search/compose/7`, `/contacts/3/compose/7`. `/compose/7` alone has the inbox beside it. What was open before is in the
  state of the history (`writing`), next to the state of the page, so filters and a search stay.
- **Closing goes back to the entry it was opened from** and gives it the state as it is now. So there is one step back for
  each page that was seen. Another message from the list takes the place of the form and of the message below it (`over` of
  `navigate`), as one message does with another.
- **Nothing that is written is lost.** `storing.ts` keeps every change until the server has it, apart from any page and
  without React, and `drafts.ts` connects it with the API. It stores two seconds after the last change and tries again after an
  error, also when the form is closed. `useStoreFirst` holds the page (`holdPage` in the router) while something is not
  stored: whatever leads away first stores the text and then goes on. That never asks. If it does not work, the form stays
  and says why. Whoever leaves all the same keeps the text in the window.

  | What leads away | With the server | Without it |
  |---|---|---|
  | Another message, folder, part, search or new message; closing; back and forward | stored, then it goes on; a notice leads back | the form stays and says why |
  | Logging out, loading a new version | stored first | the user stays logged in, the page stays |
  | A reload | the browser asks; the text is there afterwards | the same, once the server is back |
  | Closing the window | the browser asks; the request outlives the page (`keepalive`, up to 60 KB) | the browser asks |
  | Being logged out elsewhere | the text waits in memory for the same user, and is stored as soon as they log in again | |
  | Switching to another app on a phone | stored | kept over a reload |

  What could not be stored is in `sessionStorage`, only until it is stored, and only while someone is logged in:
  the login page moves it into memory. It is read
  and stored before the draft is loaded, because an older text would be shown otherwise, and overwrite it.
- **Files on their way** go on when the form is left. The browser asks before the window is closed, and nobody can log out before they have arrived.
- **Sent or discarded in another window** while it is open here: the draft is gone from the list, and a question to the
  server confirms it. The form says so. What was written since then can be kept as a new draft, without its files and
  without the reference to the answered message.
- **Shortcuts** for messages, contacts and the calendar do nothing while the form is open. `/`, `c` and `?` still work: they store the text.
- **The text grows and all of the form scrolls.** The buttons for formatting are in a bar outside of that: below the one on top,
  and on phones above the keyboard. `caret.ts` keeps the line with the cursor in view; for plain text a hidden copy of
  the text says where that is.
- **Today's events** stay next to the form from 1600 px on, as next to a message, so that nothing moves when an answer begins.
- **The state** ("saved") is announced the first time, when storing fails, and when it works again.

**The pages in front** (M16)

- **`Front.tsx`** frames the login, the invitation and the first user. It knows no part and no place, so it is not in
  `layoutOf`: from 1024 px on, the left half says what Scrinium is, and below that a few words above the card do. Both
  are in the page, and the styles show one.
- **The heading is the title of the card.** On phones, that of the login is only for screen readers, because the button says the same.
- **Errors** are in one box (`Problem`) above the button. `Fields` is around the fields of a form and makes each of them point
  to that box, next to its own note (`ProblemId` in `web/src/ui/Field.tsx`).
- **`PasswordField`** has the button that shows a password. The login hides it again before it sends the form, so that browsers know
  what they store. The button is outside of the label, or it would be part of the name of the field.
- **`compartments`** in `web/src/themes/data.ts` has the colours of the three parts, in the order of the strips in the icon. They are
  darker than there and the same in every theme, because white icons are on them.

**About Scrinium** (`AboutArea.tsx`) has the version from `/api/v1/status` and the licences from `web/src/licenses.json`. Their texts are in
`/licenses.txt`, which only loads when someone opens it. `make licenses` writes both, see
[Licensing notes](../architecture.md#licensing-notes).

**The settings**

- **The areas** are the table in `web/src/settings/areas.ts`: address, icon, and who sees it. A new one
  is an entry there, its page in `SettingsPage.tsx`, and its title and line under `areas` in the
  language files; the compiler asks for what is missing. An area that the user does not see is like one that does
  not exist: the settings begin at their start.
- **Addresses:** `/settings/<area>`, `/settings/accounts/new`, `/settings/accounts/3` and
  `/settings/accounts/3/senders`. `/settings` alone is the list on a phone and the first area on a computer,
  without another address, so the width of the window can change. Links from elsewhere lead to the area
  where something can be solved, those about a mail account to its form.
- **On a computer** the areas have the column at every width, because nothing is beside the open one, and there
  is no drawer. **On a phone** the list is a page with the parts at the bottom, and an area fills the
  screen. The drawer still has the folders of the mail there.
- **One level up** (`useUp`) is a step back in the history if the page was opened from there, and otherwise takes the
  place of the entry. So neither a form that was saved nor an area opened from elsewhere comes up again.
- **The focus** goes to the heading of an area, and on the way back to the entry that was open (`data-entry`).
- **What needs the user** (`attention.ts`) has a dot at its area: an account that has stopped, or without a
  password that can be read, a sign-in or a name for others, also if only its calendars or contacts have stopped, and a passkey that
  may have a copy. An account that is tried again by itself has none.
- **Each preference is stored at once** and shows at once (`usePreferences`). If that fails, it goes back and says why.
- **"Advanced"** has how often Scrinium looks, also for each account. What the administrator does not allow (`minSyncMinutes` in the
  status) is not offered, and a shorter choice from before shows as what counts now. An account has a route of its own for it
  (`PUT …/pace`), because saving its form makes it connect again.
- **Pausing an account is not part of its form,** so saving does not undo what another window did.

**The users and the invitation**

- **"Users"** (`Users.tsx`, `UserPage.tsx`) is an area that only administrators see. The list has the states, `/settings/users/3`
  everything that can be done with someone, and `/settings/users/new` the form. It leaves out what the server would refuse, and says
  why: for the last administrator, and without an address for invitations. The server checks all of it again.
- **One's own page there** leads to "Security" for the password, instead of resetting it: that would end the session that shows
  the link. Giving back one's own role and locking oneself ask first, because only someone else can undo that. Before
  administrators lock or delete themselves, what they have written is stored, as before logging out.
- **The list stays current** without events: it is loaded again every half a minute while the window is in view, when someone comes
  back to the window, after each action and after a new connection. Who has lost the role learns it from the
  next answer (`onlyAdministrators`), and the area goes away. Who has got it sees the area when they open the settings or come back to the window.
- **`useConfirmed`** (`confirmed.ts`) asks who is there if the server wants to know, and tries again.
- **A new link** is in the memory of its page and nowhere else. It is text and not a field, because some browsers keep what is
  in fields. The notice after copying does not show it.
- **The page of an invitation** (`Invite.tsx`) is at `/invite`, whoever is logged in. It takes the token from the fragment and sends it in the
  body of two requests. It stays in the address until it was used, so that a reload still works. Then the entry of the history gets
  another address, and a mark in its state for what happened. A link that is not complete asks the server nothing, because
  wrong ones count as failed logins.
- **If someone else is logged in** in this browser, the page says who, and offers to log them out, which stores their drafts first. It
  looks again right before the password is sent. Otherwise their windows would go on with the session of another user.

**Tests in a real browser:** `web/scripts/screens.test.mjs` opens the pages in a Chrome or
Chromium that is installed, over its DevTools protocol, so there is no package for it. Vite
serves them, and `web/src/dev/fakeApi.ts` plays the server with made-up data, with the parts for users, contacts,
calendars, tasks and others next to it. Nothing in it waits
for a time, only for something to happen; the only exception is `quiet`, which waits until a page asks for nothing more. The tests of each part are in
`screens/`, and run in the same process, with the same browser. Without a browser it is skipped, unless
`SCRINIUM_TEST_BROWSER` is set, as in CI.

The pages show a change before the server has heard of it, and CI is several times slower than most computers. So what a test
wants to see in the made-up server goes into `happens`, not right into an `assert`. To find tests that look too early, set
`SCRINIUM_TEST_SLOW` to a number: pages run six times slower, and each answer is late by a time that depends on its address and
on that number. Another number gives another order, and the same one the same order again. For a new page, run its file with two or three numbers:
`cd web && SCRINIUM_TEST_SLOW=1 node --test scripts/screens/later.test.mjs`.

**The same tests in Firefox and in WebKit,** the engine of Safari: `make browsers` gets both once, and `make test-browsers` runs the tests in them. In CI, the workflow `browsers` does it.
Playwright brings them, with a fixed version in the `Makefile`. It is none of the packages, like sqlc. For one file: `cd web && SCRINIUM_TEST_ENGINE=webkit node --test scripts/screens/later.test.mjs`.

- **`otherBrowsers.mjs` has the same functions as `chrome.mjs`,** so a test does not know where it runs. What a browser cannot do throws `Unable`, and the test is skipped with that reason.
- **Fingers are made by a script on the page** (`fingers.mjs`), because Playwright only taps. It shows whether Scrinium does the right thing with the events of a finger, not whether a phone sends them.
- **Three things are evened out for WebKit:** after dragging, it takes the button of the mouse for still being pressed; it says nothing of a mouse that rests; and on Linux it has no passkeys.
- **It is not Safari.** On a Mac it is close, so CI has it there, too, once something is on `main`, or with "Run workflow". `safari.mjs` drives the real one over Apple's `safaridriver`, for some of the files (`make test-safari`): it has only one window
  at a time, and neither fingers nor an input method. The keyboard of a phone, installing, notifications and scrolling need a real phone.
- **When writing a test:** `innerText` puts a line between a number and its hidden words in Chrome, and nothing in WebKit ("1212 ungelesen"). No mouse leaves the window, because Firefox does not tell. Nobody can make a
  `Touch` in WebKit.

## What is loaded when (M20)

- **Five pages have files of their own:** the form for writing, calendar, contacts, tasks and settings (`loadedLater` in `App.tsx`). They are loaded in this order as soon as the inbox
  is there and the browser has nothing to do, so whoever opens one hardly ever waits. Everything else is in the first script. Most of that is React and what all pages
  share, so more files would save little.
- **Such a file must not read the address or anything else that changes while it is loaded.** By then, `startApp` has cleaned up the address. What is needed of it is remembered there, as `returned` for signing in at a provider.
- **A file can be gone,** because an update brings other ones. `loadedLater.tsx` tries twice, then asks `checkVersion`, and says in the place of the page that there is a new version, or that there is no
  connection. Its button loads everything anew, through `leave`, so what was written is stored first. It does not try only the file again: some browsers remember that it was missing.
- **Compressed copies** (`.br` and `.gz`) are made by `web/scripts/compress.mjs` after `vite build`. `internal/server/compressed.go` picks one by `Accept-Encoding`. Languages can also
  come from the data directory, so Go compresses them itself, once. **Answers of the API are never compressed,** and a test looks for that.
- **Measure again** with `make web`: Vite prints the size of each file.

## Themes (M11)

- **Components name roles, never colours:** `bg-surface-side`, `text-muted`, `border-line`,
  `bg-accent`, and the colours of the three parts, `mail`, `calendar` and `contacts`.
  `web/src/themes/tokens.ts` lists all of them with what they are for, and Tailwind's
  `@theme inline` in `index.css` makes classes of them. Tailwind's own colours, sizes,
  corners and shadows are switched off. A test fails on palette classes such as `zinc-500`,
  and on colour values, in `web/src` outside of `web/src/themes`.
- **A theme is one CSS file**, `web/src/themes/<id>.css`, that sets every token
  for light and for dark. The app finds them with `import.meta.glob`; adding one
  needs no other change. Its name comes from `themes.<id>` in the language
  files, otherwise it is the id.
- Three come with Scrinium: **Scrinium** with the colours of the icon (ink,
  parchment, terracotta, ochre, sky), the default; **Neutral**, the grey look of
  before; **Contrast**, for poor sight. The default also counts for a theme that is
  gone: its rules match without any theme, and with no weight, so that all others win.
- **Light, dark or as the system,** per user, in `user_settings.theme` and
  `user_settings.color_mode`. The server does not know which themes there are. The `dark:` variant
  follows `data-mode` on `<html>`, not the media query; nothing needs it so far. A change
  reaches the other windows of the user as `preferences.changed`.
- **Before the first paint** `web/public/theme.js` sets `data-theme` and
  `data-mode` from what was chosen last on this device (`localStorage`). It is a
  file because the CSP allows no inline scripts, and the only place that reads and writes
  that entry. The app calls it when the server's choice is known (`web/src/look.ts`) and
  after logging out, which removes the entry. The login page uses the default theme and the
  system's mode. The colour of the browser's bar is `surface-side`.
- **The page for being offline** has the colours of the theme written into it, and no
  script: it is saved again whenever the theme, the mode or the language changes. The font
  comes from what the browser still has.
- **Accounts have a colour of their own,** which no theme can know. `web/src/themes/data.ts`
  calculates what is shown: the colour itself behind white initials and icons, and for dots, tags and
  text the closest shade of it that can be seen on every surface of the theme. Nothing
  calculated is stored. New accounts and calendars take the next one of six colours; those
  that exist keep theirs.
- `themes.test.ts` has the list of what is shown on what, with a reason for each pair, and
  checks every theme: all tokens in both modes, text at least 4.5:1, borders, icons and focus
  rings at least 3:1 (WCAG 2.2), and 7:1 and 4.5:1 in Contrast. Only the borders of fields in
  Scrinium are fainter, by choice (`chosen` in the test). A new use of a colour
  belongs into that list. `line`, `line-soft` and `line-short` are not in it, because
  they are decoration: they never show alone where something is.
- **Messages are not themed.** The frame of a message looks as before (`themes/paper.ts`);
  themes change the app around it. Colours of calendars and address books come from
  the server, and the text on them is black or white, whichever reads better.
- **Type:** Inter for everything, from Scrinium itself (`web/src/fonts`), without optical
  sizing, as in the designs. Sizes are named by their pixels (`text-14`), in `rem`, so that
  they follow the settings of the browser.

### Building blocks

`web/src/ui/` has what screens are made of: buttons, chips, counts, dots, avatars, tags,
entries of the rail, rows for folders and messages, the toolbar, menus, fields, the search
field, a small month, attachments, and for phones entries that lead to a page of their own, the bar at the bottom, the drawer and the floating button. They were
measured from `docs/ui/`. They know neither the API nor the router: what they show and do is
passed to them.

- Targets are at least 44 px on computers and 48 px on phones. What looks smaller, such as the
  chips, takes the space around it. A test in a browser measures them.
- The arrow keys move within a toolbar and a menu, with `moveFocus` in `ui/focus.ts`.
- Icons are drawn with lines and have names (`ui/icons.ts`); the first ones are those of
  `docs/ui/icons.json`, and a test compares them. There is no icon package.
- `ui/classes.ts` has the boxes for errors and warnings, which most pages share.
- What a field or a box says below itself (`note`) belongs to the control for screen readers, too.
- **`/dev/ui`** shows every block with its states in each theme and mode, and with
  `?scene=desktop` (or `phone-list`, `phone-menu`, `phone-message`) a picture of `docs/ui/` put
  together from them. It exists only with `make dev-web`, needs neither the server nor a login,
  and is not in a release; a test looks for that.
