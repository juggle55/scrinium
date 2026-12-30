# Adding a mail provider

The form for a new account knows some providers: it chooses them by the address, fills in the servers, and shows
what has to be done there first. All of that is one list, `presets` in
[`web/src/presets.ts`](../web/src/presets.ts). Another provider is another entry.

- [Does it need one?](#does-it-need-one)
- [The entry](#the-entry)
- [Finding the values](#finding-the-values)
- [Steps](#steps)
- [App passwords](#app-passwords)
- [Trying it](#trying-it)
- [What is more work](#what-is-more-work)

## Does it need one?

Often not. If the domain of the address names its servers itself (`SRV` records), Scrinium finds them without an entry:

```sh
dig +short SRV _imaps._tcp.example.org
dig +short SRV _submissions._tcp.example.org
```

An entry helps if there is no answer, if the provider wants something first, such as an app password, or if many people use it.

## The entry

A provider that wants nothing special is one line:

```ts
{ name: "Example", domains: /^example\.org$/, exchangers: /\.example\.org$/, servers: servers("imap.example.org", "smtp.example.org") },
```

One that wants an app password (made up, too):

```ts
{
  name: "Example",
  domains: /^example\.(org|net)$/,
  exchangers: /\.mx\.example\.org$/,
  appPassword: { example: "abcd-efgh-ijkl", pattern: /^[a-z]{4}(-[a-z]{4}){2}$/ },
  steps: [{ text: "exampleAppPassword", link: { to: "https://help.example.org/app-passwords", label: "how" } }, paste],
  servers: servers("imap.example.org", "smtp.example.org", "starttls"),
},
```

| Field | |
|---|---|
| `name` | What people call it. The list in the form shows it |
| `servers` | `servers(imap, smtp)`: IMAP with TLS on port 993, and SMTP with TLS on port 465. A third value `"starttls"` stands for SMTP on port 587. A fourth one, `false`, says that the provider stores sent mail by itself; otherwise it would be there twice |
| `domains` | The domains of its addresses, in small letters, from `^` to `$` |
| `exchangers` | The hosts that receive its mail, up to `$`. With it, Scrinium also recognises people who have a domain of their own there |
| `steps` | What to do before a password works, see [below](#steps) |
| `appPassword` | The normal password does not work, see [below](#app-passwords) |
| `dav` | The addresses for calendars and contacts, if its documentation names them. Otherwise Scrinium looks for them |

Only `name` and `servers` are needed. The first entry, without a name, is for everyone else and has to stay the first one.

## Finding the values

- **Take them from the provider's own documentation,** and leave a link to it in a comment. Lists on other pages are often old.
- **Who receives the mail** is what this says. Use the part that is the same for all:

  ```sh
  dig +short MX example.org
  ```

- **Only domains that belong to it.** If some have other servers, as `gmx.com` does, leave them out.
- **Only servers with encryption.** The tests refuse others.

## Steps

Each step is a text, and perhaps a button to a page:

- `text` is a name below `account.steps` in the [language files](translating.md). `imapOn`, `maybeAppPassword` and
  `pasteAppPassword` (`paste`) are for any provider, and `{name}` in a text becomes its name. Write a new one in `en.json` and `de.json` if none fits, then run `make types`.
- `link.to` goes to the provider's own page, with `https`, and without a language in the address if it works without one.
- `link.label` is a name below `account.stepLinks`, mostly `how`.

Keep it short: what to do, not why.

## App passwords

- `appPassword: true` calls the field "App password". There have to be steps that say how to get one.
- **If the documentation says what they look like,** say so with an `example` and a `pattern`. Scrinium then notices a normal password before it is sent anywhere.
  With `spaces: true`, spaces are only there for reading: they are taken out, and the pattern is for what is left.
- Do not guess the pattern. A wrong one tells people that the right password is wrong.

## Trying it

```sh
cd web && node --test src/presets.test.ts   # is the entry complete, and in nobody's way?
make dev-api                                # terminal 1
make dev-web                                # terminal 2, then add an account in the settings
```

Add a line with an address to "the provider of an address" in `web/src/presets.test.ts`, and one with a host to "who runs the mail of
a domain". Then try it with a real account, reading and sending, and run `make test`. Say in the pull request what you have tried.

## What is more work

- **An icon for accounts** (Settings, "Icon") is optional. It is a drawing in `web/src/ui/icons.ts`, a name in `web/src/ui/symbols.ts` and in the language files, and a
  migration, because the database checks the names. Draw it for Scrinium: logos are trademarks.
- **Signing in on the provider's page** instead of a password, as for Google and Microsoft, is code on the server. See `internal/oauth` and
  [Gmail and Outlook.com](architecture/providers.md).
