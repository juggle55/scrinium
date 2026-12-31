# 76 · Safari and Firefox

Scrinium is meant for phones, and on an iPhone every browser is Safari inside. But all tests of the pages run in Chrome, and the editor for formatted text was only
ever tried in Chromium. Nobody knows what is broken elsewhere. This task finds out, repairs it, and decides about the editor with facts.

Read [The interface](../architecture/interface.md), and "Formatted text" in [Writing and sending](../architecture/writing.md) first. Comes before
[task 74](74-free-times.md), which adds more to do with a finger.

## First: how to get there

Show a comparison of these before building, with a small trial of each in CI, not only from their documentation:

| | What it is | What speaks against it |
|---|---|---|
| **Playwright** | one package for development, with Firefox and WebKit | WebKit on Linux is not Safari: keyboard, scrolling and installed apps differ. A large package, which was turned down on 2026-12-25 |
| **WebDriver, by ourselves** | `safaridriver` on a Mac of GitHub, and `geckodriver`, over HTTP and without a package | real Safari, but one test at a time, and more code of our own |

- **The tests stay the same.** They use the few functions of `page` in `web/scripts/chrome.mjs`. A second browser gets the same ones, and what it cannot do
  makes a test say so and skip, never pass.
- **Chrome stays the one for every day:** `make test` needs nothing new. The others run in CI, and by hand with a variable.
- **CI must not take twice as long.** If it does, the others run for `main` and for releases.

## Then: what is broken

- Run all page tests in both, and write down what fails: what, in which browser, and whether it is the test or Scrinium. Show that list before changing much.
- Repair what a user would notice, each in a commit of its own, with a test. The rest goes into the list "Not verified", with the reason.
- **By hand, on real phones,** because no test can: a page `docs/trying-on-phones.md` with at most twenty steps that take a quarter of an hour. Installing, a notification, swiping
  and holding a message, the keyboard over the form, writing with suggestions and in Japanese, dictating, a photo as an attachment, going back with a finger. The owner tries them
  on an iPhone and on Android, if they have them, before the task is closed.

## The editor

At the end there is a recommendation with the list as its reason, and the owner decides. **Replacing it is not part of this task.**

- **It stays,** if what was wrong could be repaired in a few places.
- **ProseMirror takes its place,** if typing, suggestions or input methods go wrong in ways that need an exception for each browser. Then this task ends with a brief for it. `rich.Doc` on the
  server and in drafts stays as it is in any case: only what draws and reads it would change.

## Out of scope

Another editor. Old versions: what counts are the last two of each browser. The look of the menus that belong to the system.

## New dependencies allowed

Playwright, only for development, and only if the owner agrees after the comparison. Nothing for the program itself.

## Tests

- All page tests in three browsers. For each one that skips there is a reason in the list.
- For the editor in each: typing, deleting across lines, undo, pasting, a list, a link, an image, a quotation, and an input method. Compare the structure, not the HTML.
- A mistake that is put in on purpose, such as a function that Safari does not have, fails in CI.
