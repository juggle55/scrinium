# One account for mail, calendars and contacts

Planned for task 62 (M15). Until then an account is a mail account, and each user has one more login for
calendars, contacts and tasks (`dav_accounts`), on the server the administrator sets.

- **An account is one login at a provider.** It can have mail (IMAP and SMTP), calendars, contacts and tasks
  (CalDAV and CardDAV), or both. The user has one list of accounts, each with one name, one colour and its
  round button, and every part groups by it: the mail by its folders, the calendar, the tasks and the contacts
  by their collections. Many providers offer all of it with one login. Accounts at Google and Microsoft stay
  mail only.
- **The built-in server is an account of its own** for each user who connects to it, without mail, named
  "Scrinium" until the user renames it. Its address comes from `SCRINIUM_DAV_URL` at every start and cannot be
  changed by the user. Without that setting there is no built-in account, and users can still add others.
- **Users may add any calendar and contacts server,** as they may add any mail server (see Security):
  logged-in users are trusted. A login only goes to the hosts it was entered for; changing an address needs
  the password again. Certificates are always checked; plain `http` has to be chosen explicitly.
- **Finding the server:** for an account with mail, its domain is tried first (SRV records `_caldavs._tcp`
  and `_carddavs._tcp`, RFC 6764, then `/.well-known/caldav` and `/.well-known/carddav`); otherwise the address
  the user enters.
- **One login or two:** the calendar can use the login of the mail, or a user name and password of its own.
- **In the database** the account is cut from its servers: `accounts` (name, colour, owner, read-only),
  `logins` (user name and sealed secret), `mail_settings` and `dav_settings` (one row each where the account
  has that part). Collections hang from the account. Calendars from an address have no account and hang from
  their user.
- **Everything that assumed one calendar server per user** works across accounts: the calendar for
  invitations and the list for new tasks are any writable ones of any account; search, suggestions,
  reminders, birthdays, import, export and backup cover all accounts.
- **A read-only account** is read-only for all it has; single collections can still be read-only.
- Deleting an account deletes what Scrinium keeps of it, nothing on the servers.
