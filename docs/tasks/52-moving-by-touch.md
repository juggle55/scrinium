# 52 · Calendar: moving events by touch

Move events on phones and tablets: hold an event for a moment, then pull it.

Read "Moving events with a pointer" in `docs/architecture.md` first, then `usePull.ts` and `useSwipe.ts` in
`web/src/calendar`. Everything after letting go is as in task 51.

- **Holding:** after 0.4 seconds without moving, the event is lifted. It shows that, and phones that can vibrate do.
- **Moving at once scrolls or swipes,** as before. A tap opens the event, also a slow one.
- **In the day, the week and the month,** in steps of 15 minutes, with scrolling along near the edge.
- **A label at the top** says where the event would go, because the finger covers it.
- **Giving up:** pull it back to where it was, or put down a second finger.
- **What cannot be moved is not lifted.**

## Out of scope

Changing the end by touch, because the lower edge is too small for a finger, and turning to other days while pulling: the
month and the form do that.

## New dependencies allowed

None.

## Tests

- In a real browser, with the fingers of the DevTools protocol: another day and time, a series, undo, the month, a
  tablet, scrolling, swiping and tapping as before, giving up, what cannot be moved.
- By hand on an iPhone and an Android phone. Safari has gestures of its own for long presses.

## After this task

Update `docs/architecture.md` and the entry for `v0.13.0` in `CHANGELOG.md`.
