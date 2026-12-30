# 71 · A form that helps with adding an account

Whoever adds an account has to know the provider, its servers, and what it wants first: an app password, IMAP
switched on, or signing in on its own page. The form says some of that in one sentence, without a link. It should
lead there instead.

Read [Gmail and Outlook.com](../architecture/providers.md) and `web/src/presets.ts` first.

## The address comes first

- The form begins with the address. From its domain, Scrinium chooses the provider, also for Gmail and
  Outlook.com, where today it only knows Outlook.com and asks the user to change the provider. The choice can still be changed, and
  what someone has chosen by hand stays.
- **One's own domain:** a new route asks the name server, without a password, as the one for calendar servers does
  (`internal/dav/find.go`): `MX` for providers that Scrinium knows, such as Google Workspace, Microsoft 365, mailbox.org and
  Fastmail, and `SRV` (RFC 6186) for the names of the servers. Only names with encryption count. What was found is a suggestion that shows in the form, and
  the password goes nowhere before the user has saved or tested. No service of others is asked, such as the list of Thunderbird.
- Without a result, the form is as today.

## Steps for each provider

Where a provider wants something first, the form shows short numbered steps, each with a button to the page where it is done.
It opens in a new tab.

- **Gmail:** 2-Step Verification, then an app password, then paste it here. The field for the password is called "App password".
- **Fastmail:** an app password. **GMX and Web.de:** switch on IMAP.
- **Outlook.com** with a client ID: IMAP in its settings, then the code (`SignInCode.tsx`). Without one: who can set it up,
  and for administrators a link to how.
- **Google Workspace,** where app passwords can be switched off: signing in, if Scrinium is set up for it, otherwise what to ask the administrator.

The addresses belong to the presets, and only those from the provider's own documentation, with a link to it in a
comment, as for `dav`. The steps are texts in the language files.

## The app password

- Spaces that Google shows in an app password are taken out, but only for Gmail and only from 16 letters in groups of four.
- **A better error:** if the login is refused and what was entered cannot be an app password, or Google asks for one, Scrinium says that the normal password
  does not work here, and shows the steps again. The password itself is never in a message or the log.

## Out of scope

Signing in without any registration (tasks 72 and 73), calendars and contacts at Google and Microsoft.

## New dependencies allowed

None.

## Tests

- The provider from the address, also with capital letters and spaces; a provider chosen by hand stays; one's own domain with
  `MX` and `SRV`, without them, with a name server that does not answer, and with an answer without encryption.
- The new route has its entry in `routes_test.go`, and takes only domains.
- The steps of each provider with their links, in English and German, on a phone and a computer, and with the keyboard alone.
- The spaces of an app password; other passwords stay as they are, spaces included.
- Not possible here: Google's own pages. Try them by hand with a real account.
