# 39 · Users in the settings

The pages for what task 35 built: users for administrators, the invitation, and
each user's own password. Part of the new interface (M11): it uses the
components of task 37 and the areas of task 45. Needs tasks 35, 37 and 45.

Read "Users and administrators" in `docs/architecture.md` first.

## For administrators

- An area "Users" in the settings, only for administrators: the list of task 35, and
  each action from there. Deleting, making an administrator and resetting
  someone else's password ask for the administrator's password, once in five
  minutes.
- **An invitation is shown once,** with a button to copy it and the date on
  which it ends. Scrinium does not send it. Without `SCRINIUM_PUBLIC_URL` the
  page says why there are no invitations.
- Deleting says, before and after, what stays on the mail and calendar servers.
- The last administrator cannot be demoted, locked or deleted: the page does not
  offer it and says why.

## The invitation

- `/invite#<token>`: the name of the user, the password twice, then the app.
  The page reads the token from the fragment and sends it in the body. Right
  after, it offers to add a passkey (task 30).
- A link that has expired, was used or replaced says so, and to ask the
  administrator for a new one. It does not say which of the three.

## One's own password

In the area "Security", with the old one. Afterwards the page says that other devices
were logged out.

## Out of scope

Everything that is not a page: task 35 did it.

## New dependencies allowed

None.

## Tests

- Users who are not administrators do not see the page, and the server refuses
  them anyway (task 35).
- The flows of the page with a fake server: create, invite, reset, lock, delete,
  with and without the password again.
- The invitation page: valid, expired, used, a broken fragment.
- Manual test in English and German, on a phone and a computer.
