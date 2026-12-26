# 57 · Fewer clicks

Three small things: mark a whole folder as read, create an event by pulling over free time, and act
right in a notification.

Read "Flags, moving and deleting", "Moving events with a pointer" and "Notifications" in
`docs/architecture.md` first. The three parts have nothing to do with each other, so each is a
commit of its own, or a pull request.

## Mark all as read

- In the menu of a folder and of the inbox of all accounts. It says how many, and it means what was
  there when the user clicked: what arrives meanwhile stays unread (`UIDNEXT`, as for emptying in
  task 48).
- **All of the folder,** and not only what the browser has loaded, or the cache has.
- In parts of some thousand messages, without a dialog that waits. If a part fails, it says how many
  are left.
- **Undo** marks exactly those as unread again that were unread before.
- Whoever has a folder to read only marks it for themselves (`seen_here`), without a word to the
  mail server. The same for accounts that are connected read-only.

## Creating events by pulling

- In the day and the week: pull over free time, and the form opens with this start and end. In the
  month: over several days, for a whole-day event. In steps of 15 minutes.
- It extends `usePull.ts`: the same edges, scrolling along, `Escape`, and label with the time.
- **A finger** has to stay for 0.4 seconds first, as for moving events. Moving at once scrolls and
  swipes as before.
- A click still creates an event of the usual length. Giving up in the form leaves nothing behind.
- Only if there is a calendar to write into.

## Acting in a notification

- New mail: "Archive" and "Mark as read". Several messages in one notification have only "Mark as
  read". Reminders: "In 10 minutes".
- The service worker calls the API with the session of the browser. It gets only what it needs: ids,
  as today for opening. **Nothing that logs in goes into a push message or into the cache of the
  worker.**
- The texts of the buttons come from the server in the language of the user, as the notification
  does.
- Logged out, without a network, or refused: it opens the message instead, and says there what did
  not work. Never silently nothing.
- A notification that was acted on elsewhere does not archive twice.
- Browsers show at most two buttons, and iPhones and Firefox perhaps none. Then everything is as
  before. Look at what is true today, and write it into `docs/architecture.md`.
- `sw.js` replaces itself at once. A page or a notification of the version before has to go on
  working.

## Out of scope

Answering in a notification, changing the length of an event by touch, marking conversations as read
by themselves, sounds.

## New dependencies allowed

None.

## Tests

- 20,000 unread messages on GreenMail and Dovecot; messages that arrive meanwhile; undo; a
  connection that breaks halfway; a shared folder to read.
- Pulling up and down, over midnight, over events, across the change of the clocks, with a finger,
  and in a shared calendar to read.
- The service worker with its buttons: logged in, logged out, without a network, twice, after
  another browser has archived the message.
- `web/scripts/screens` for all pages, both themes, and phones.
- Manual test in English and German. A real phone goes under "Not verified".
