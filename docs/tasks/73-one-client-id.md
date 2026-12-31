# 73 · One Microsoft client ID for everyone, or one's own

Thunderbird and others are registered at Microsoft once, for all who use them. If Scrinium had a client ID of its own in the program, Outlook.com would
work right after installing, with a code and nothing to set up. Whoever does not want to depend on it chooses their own, in the form.

**The ID for everyone needs the owner of the project first,** and is not built before that:

1. Scrinium is registered at Microsoft, for **personal accounts only**, with **public client flows** and without a secret.
2. Signing in with a code has worked with this ID and a real Outlook.com account: reading, sending, after a restart, and still after some
   days.
3. The owner has looked at everything that Microsoft shows while signing in and in the list of permissions, and has agreed that it says so little about them.
4. The owner has agreed to be responsible to Microsoft for it, see its
   [terms](https://learn.microsoft.com/en-us/legal/microsoft-identity-platform/terms-of-use), which also want a privacy statement.

**The choice of one's own ID needs none of this.** It can be built first, and the form then has only that.

Read [Gmail and Outlook.com](../architecture/providers.md) first, and Microsoft's rules again: they may have changed.

## The choice

When adding an Outlook.com account, and when signing in to one again, the form asks which client ID to use:

- **"The one of Scrinium"** is chosen at first. Nothing else has to be entered. It is for private accounts only, and the form says so.
- **"My own"** has a field for the client ID, and who can sign in with it, as it was chosen at Microsoft: private accounts, accounts of companies and schools, both, or
  only those of one directory, with a field for its ID. Next to it are the steps for registering one, with links, from `docs/oauth.md`.
- One sentence says what the difference is: with the ID of Scrinium there is nothing to do, but Microsoft can block it for everyone at once. With one's own,
  nobody else has a part in it.
- If the address belongs to a company or a school, "My own" is chosen, and the form says why.
- Whoever has used their own ID before finds it filled in for the next account.
- The page "Accounts" says which one an account uses. Changing it means signing in again, and the form says so before. The mail that is loaded stays.

## What to build

- **The ID is in the code,** in one place, with a comment that it is no secret. It is for personal accounts (`consumers`).
- **Each account remembers its ID** and who can sign in with it, next to its login, because a permission belongs to the ID it was given to. So a change of
  the default never ends the permission of an account. Accounts from before get the ID that is set when the new version starts for the first time.
- **What is entered is checked:** the form of the ID and of the directory, on the server too. It only ever goes to the fixed addresses of Microsoft. Whether it
  works shows the first request for a code, with the messages that are there already: unknown ID, or codes are not allowed.
- **For whoever runs Scrinium:** `SCRINIUM_MICROSOFT_CLIENT_ID` takes the place of the ID of Scrinium for all users, as today, also with a secret and for work accounts. The
  form then calls it "The one of this server". `SCRINIUM_MICROSOFT_CLIENT_ID=off` takes the ID of Scrinium away, and leaves "My own".
- **One's own ID works only with a code,** never with a secret. A secret stays in a file.
- **If Microsoft blocks the ID,** the message says that it is not the user's mistake, and offers to sign in again with one's own. Mail that is there stays.
- **A privacy statement** as a page in `docs/`, linked from "About Scrinium" and from the dialog with the code: what Scrinium gets access to, that mail and permissions
  stay on the server of whoever runs it, that nothing goes to the project, and how to end the permission. Questions go to the issues on GitHub. No names.
- `docs/oauth.md` then begins with "nothing to do" for personal accounts.

## What it changes

The decision of 2026-12-30 says that Scrinium brings no client ID of its own, because whoever registers it answers for all who use it. A line in the decision log
says why that has changed, and that the user has the choice. Task 72 is then only for those who want to give all their users one ID without editing a file.

## Out of scope

Google: codes do not work for mail there, and one ID for all would need Google's review and an assessment every year. The ID of Scrinium for work accounts, where Microsoft
advises companies to block codes. Verifying the publisher, which would show a name.

## New dependencies allowed

None.

## Tests

- Without any setting, Outlook.com can be chosen and shows a code, with the simulated Microsoft. The variable replaces the ID, and `off` leaves only one's own.
- Two accounts of one user with different IDs: both are renewed with their own, also after a restart, and after the variable has changed.
- One's own ID: each choice of who can sign in asks at the right address. Nonsense in either field is refused by the server.
- Changing the ID of an account, and giving up halfway: the old permission stays until the new one works.
- No test and no development server ever asks the real Microsoft.
- An account from before keeps working after the update, with its own ID, with a code and with a secret. A backup brings the IDs back.
- A blocked ID has its own message.
- By hand, with a real account: a new installation, from nothing to the first mail, once with each ID.
