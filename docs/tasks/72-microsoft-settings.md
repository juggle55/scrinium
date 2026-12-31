# 72 · Setting up Microsoft in the settings

Whoever runs Scrinium sets up signing in with Microsoft in a file, restarts, and only learns from a failed sign-in what is
missing. A page for administrators should do it, with a check.

**Decide about [task 73](73-one-client-id.md) first.** After it, each user can choose between the ID of Scrinium and their own in the form. This page is then only for
those who want to give all their users one ID without editing a file, and may not be worth it.

Read [Gmail and Outlook.com](../architecture/providers.md) and [Signing in without a password](../oauth.md) first. Needs task 71.

## The page

- In the settings, for administrators only, below "Users" or in an area of its own: "Signing in with Microsoft".
- The steps for personal accounts from `docs/oauth.md`, with links to Microsoft's pages, and a field for the client ID and the choice of
  who can sign in (`consumers`, `common`, `organizations` or a directory).
- **"Check"** asks Microsoft for a code with this ID, and throws it away. It says that the ID works, or what is wrong: unknown ID, the wrong kind of
  accounts, or "Allow public client flows" is off. Some of it Microsoft only says after someone has signed in; the page says so.
- **Without a restart:** the provider is there for all users once it is stored. Removing the ID says how many accounts need to sign in at
  Microsoft again.

## Rules

- **What the file says takes precedence** (`SCRINIUM_MICROSOFT_...`). The page then shows it, and cannot change it.
- Only the client ID, without a secret: it is not one, so it needs no encryption. Work accounts with a secret stay in the file.
- Stored in `settings`, and so in a backup. Routes under `/api/v1/admin/`.
- `accounts.Store` and the server have a fixed list of providers today. It has to change while they run, with a lock, and without interrupting
  accounts that are being synced.

## Out of scope

Google, which needs a secret and an address, and SMTP or IMAP servers for all users.

## New dependencies allowed

None.

## Tests

- Storing, checking and removing, with the simulated Microsoft; what is wrong has its own message.
- Someone who is no administrator gets nothing, neither the page nor the routes.
- The file takes precedence. Without it, a user can sign in right after the ID was stored, and an account goes on after a restart.
- A backup has the ID, and restoring brings it back.
