# Users

- [The first user](#the-first-user)
- [Everyone else](#everyone-else)
- [Login in two steps](#login-in-two-steps)
- [Passkeys](#passkeys)

Users of Radicale, the calendar server, are others, with passwords of their own. See [calendar.md](calendar.md#creating-users).

## The first user

Open Scrinium in a browser, at `http://localhost:8080` on the same computer, and enter the setup code, a name and a password. The code is
in the log, so that nobody else can do that before you, and there is a new one with every start:

```sh
podman logs scrinium 2>&1 | grep setup_code | tail -1
```

Or do it on the command line, without the browser:

```sh
podman exec -it scrinium /scrinium user add me
```

## Everyone else

**The first user is an administrator.** After an update from a version without administrators, it is
the oldest user. Administrators add, invite, lock and delete the others in the settings, under "Users". These
commands do the same, also while Scrinium runs:

| `scrinium user …` | |
|-------------------|---|
| `add [--admin] <name>` | Creates a user, and asks for the password |
| `invite <name>` | Prints a link with which the user chooses a password. It works once, for seven days, and needs `SCRINIUM_PUBLIC_URL`. |
| `passwd <name>` | Changes a password and logs that user out everywhere. A code from an app is still needed. Passkeys stay; the user can delete them in the settings, under "Security" |
| `list` | Shows all users: administrators, who is locked, when they were last here, open invitations |
| `admin <name> on` or `off` | Makes someone an administrator, or takes it back |
| `factor <name> off` | Turns off the [login in two steps](#login-in-two-steps) of someone who has lost the app and the recovery codes |
| `lock <name>`, `unlock <name>` | A locked user is logged out everywhere and cannot log in. Nothing is deleted, and their mail is still loaded |
| `delete <name>` | Deletes a user and everything Scrinium has of them, also drafts and messages that are not sent yet. It asks for the name again. Mail stays on the mail servers, calendars and contacts on the calendar server; remove their user there, too |

`add` and `passwd` ask for the password on a terminal, or read it from stdin. One administrator
who can log in always has to be left. Administrators manage users, but they do not see anyone's mail,
calendars or contacts. What a command changes reaches open pages within half a minute.

Everyone changes their own password in the settings, under "Security".

What one user can share with another is in [calendar.md](calendar.md#sharing) for calendars and address books. Mail folders and accounts are
shared from their menu.

## Login in two steps

Everyone can turn this on in the settings, under "Security": after the password, Scrinium asks for a code from an app on the phone, such as
Aegis, 2FAS, Google Authenticator or a password manager. Then nobody gets in who only knows the password. It works at every address, and
passkeys need no code.

- **It needs a secret key,** see [installing](install.md): the key that the app has is stored encrypted. If the secret key is lost, only recovery
  codes work.
- **Ten recovery codes** are shown when it is turned on, and never again. Each works once, in place of a code. New ones replace the old ones.
- **If a code is always wrong,** look at the clocks of the server and the phone. They may differ by 30 seconds.
- **After several wrong codes** Scrinium lets people wait, up to 15 minutes, and tells the devices with notifications: whoever gets that far knows
  the password. Recovery codes and passkeys still work then.
- **Without the app and the recovery codes,** an administrator turns it off while resetting the password, or `scrinium user factor <name> off`
  does on the command line.

## Passkeys

Everyone can add passkeys in the settings, under "Security", and then log in with a fingerprint, a face, a
PIN or a security key. The password keeps working. Passkeys need HTTPS and a domain; IP addresses do not work.

**They belong to the domain for good.** If you move Scrinium to another one, everyone has to log in
with the password and add new ones. If Scrinium can be reached at several addresses, set
`SCRINIUM_PUBLIC_URL` to the one where passkeys should work.
