# 73 · One Microsoft client ID for everyone

Thunderbird and others are registered at Microsoft once, for all who use them. If Scrinium had a client ID of its own in the program, Outlook.com would
work right after installing, with a code and nothing to set up.

**This needs the owner of the project first,** and nothing of it is built before that:

1. Scrinium is registered at Microsoft, for **personal accounts only**, with **public client flows** and without a secret.
2. Signing in with a code has worked with this ID and a real Outlook.com account: reading, sending, after a restart, and still after some
   days.
3. The owner has looked at everything that Microsoft shows while signing in and in the list of permissions, and has agreed that it says so little about them.
4. The owner has agreed to be responsible to Microsoft for it, see its
   [terms](https://learn.microsoft.com/en-us/legal/microsoft-identity-platform/terms-of-use), which also want a privacy statement.

Read [Gmail and Outlook.com](../architecture/providers.md) first, and Microsoft's rules again: they may have changed.

## What to build

- **The ID is in the code,** in one place, with a comment that it is no secret. The provider is then there without any setting, for personal accounts
  (`consumers`).
- **One's own ID replaces it:** `SCRINIUM_MICROSOFT_CLIENT_ID`, as today, also for work accounts. `SCRINIUM_MICROSOFT_CLIENT_ID=off` switches Microsoft off.
- **Accounts that signed in with another ID** go on with that one, because a permission belongs to the ID it was given to. If it is gone, they ask to sign in again,
  and say why.
- **If Microsoft blocks the ID,** the message says that it is not the user's mistake, and where to find what to do: one's own ID. Mail that is there stays.
- **A privacy statement** as a page in `docs/`, linked from "About Scrinium" and from the dialog with the code: what Scrinium gets access to, that mail and permissions
  stay on the server of whoever runs it, that nothing goes to the project, and how to end the permission. Questions go to the issues on GitHub. No names.
- `docs/oauth.md` then begins with "nothing to do" for personal accounts.

## What it changes

The decision of 2026-12-30 says that Scrinium brings no client ID of its own, because whoever registers it answers for all who use it. A line in the decision log
says why that has changed. Task 72 is then only for those who want their own ID.

## Out of scope

Google: codes do not work for mail there, and one ID for all would need Google's review and an assessment every year. Work accounts, where Microsoft
advises companies to block codes. Verifying the publisher, which would show a name.

## New dependencies allowed

None.

## Tests

- Without any setting, Outlook.com can be chosen and shows a code, with the simulated Microsoft; one's own ID replaces it; `off` switches it off.
- No test and no development server ever asks the real Microsoft.
- An account from before keeps working after the update, with its own ID.
- A blocked ID has its own message.
- By hand, with a real account: a new installation, from nothing to the first mail.
