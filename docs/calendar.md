# Setting up calendar and contacts

Scrinium does not store calendars and contacts itself. They live on a CalDAV and
CardDAV server, which your phone can use directly, too. The files in `deploy/` run
[Radicale](https://radicale.org/) for this, next to Scrinium.

**Where a command begins with `podman`, write `docker` if you use Docker.**

- [Creating users](#creating-users)
- [Connecting Scrinium](#connecting-scrinium)
- [Changing events and calendars](#changing-events-and-calendars)
- [Contacts](#contacts)
- [Phones and desktop programs](#phones-and-desktop-programs)
- [Moving from the single container](#moving-from-the-single-container)
- [Backup](#backup)
- [Calendars at your mail provider, or anywhere else](#calendars-at-your-mail-provider-or-anywhere-else)
- [Another server in place of Radicale](#another-server-in-place-of-radicale)

## Creating users

Radicale has its own users and passwords. It does not start without the first
one, so create it before the first start. The command asks for a password. With Docker:

```sh
docker compose run --rm --entrypoint htpasswd radicale -B -c /var/lib/radicale/users me
```

With Podman:

```sh
podman run --rm -it -v radicale-data:/var/lib/radicale --entrypoint htpasswd \
  ghcr.io/kozea/radicale:3.9.4 -B -c /var/lib/radicale/users me
```

`-c` creates a new file and **deletes all existing users**, so only use it once.
Add more users, or change a password, while Radicale runs and without `-c`. A
restart is not needed:

```sh
podman exec -it radicale htpasswd -B /var/lib/radicale/users someone
```

`htpasswd -D` in place of `-B` removes a user. Their calendars and contacts stay in the volume.

Choose a long password: with the setup for phones below, the login can be reached
from the internet.

## Connecting Scrinium

The files in `deploy/` already contain the address, `SCRINIUM_DAV_URL`: `http://radicale:5232` in `compose.yaml`, where each container has a
name in their network, and `http://localhost:5232` in `scrinium.container`, because containers in a pod share `localhost`.

It is the address as Scrinium reaches the server, not the one your phone uses.
Only you as the administrator can set it. Then each user opens **Accounts** in the settings of
Scrinium, adds an account with **Calendar and contacts**, and enters their Radicale user name and password.
The server is "Built-in server". Scrinium stores the password encrypted, with the same key as mail passwords.

From then on Scrinium asks the server every two minutes for changes, or as often as you choose in the settings under "Advanced". The list of accounts
shows when that worked last and what went wrong. **Calendar and contacts** in the settings shows what each
account has, and how many events and contacts could not be read.

**Contacts** from all address books are suggested while you write a message, see
[Contacts](#contacts).

## Changing events and calendars

Click on a free time, press `c` or use **New event**. The sidebar lists the
calendars by account: the plus next to an account creates one there, the box in front of
a calendar shows or hides it, and the pencil next to it changes its name and colour, or
deletes it. All changes go to the calendar server at once, so your phone gets them,
too.

- **Series:** Scrinium asks whether you mean only this event, this and all following, or all
  of them. For "this and all following", the series is divided into two. Other programs show
  them as two events.
- **Deleting an event** can be undone for about two minutes. **Deleting a calendar**
  cannot: only a [backup](#backup) brings it back.
- **Participants:** add them in the form. Before a message goes out, Scrinium shows who
  gets an invitation, a change or a cancellation. If you save without sending, or change
  the event on your phone, the event says who does not know the current version.
- **Answers and invitations** arrive as mail. Open the message: a box above the text enters
  the answer in your calendar, or lets you accept or decline. Nothing happens by itself.
- **Events that someone else organises** can only be changed where it concerns nobody
  else: reminder, calendar and your answer.
- Calendars that you may only read offer none of this. You can make others read-only, too: with the
  pencil next to their name. Only Scrinium cares about that; your phone can still change them.

## Tasks

A list of tasks is a calendar on the server that holds only tasks. Create the first one in the settings,
under **Calendar and contacts**. From then on, there is a page for tasks next to the calendar. Lists that
another program has created show without that.

- **On the phone,** a CalDAV program for tasks shows the same lists, such as Tasks.org or jtx Board with DAVx⁵ on Android.
- **A repeating task** moves to its next date when you tick it off. Dates that have gone by are skipped.
- **Due tasks show in the calendar,** above the hours. The settings can turn that off.
- **"Make a task of it"** in the menu of a message takes its subject, and a link that finds the message again after it was moved.
  The link has the address of your Scrinium and the `Message-ID`, and is stored on the calendar server with the task.
- **Some servers store less.** Open-Xchange, for example, keeps no repetitions in some versions. Scrinium says so when it happens.

## Contacts

Press `c` or use **New contact**. In a message, a click on the sender or a recipient
opens the contact, or a form for a new one. Address books are created and renamed in the
sidebar, like calendars. Choose one there to see only its contacts; a new contact then goes
into it. **All contacts** shows everything again.

- **Nothing gets lost:** fields that Scrinium does not know, groups and photos stay when you
  change a contact. Photos can only be changed in other programs for now.
- **Deleting a contact** can be undone for about two minutes. **Deleting an address book**
  cannot: only a [backup](#backup) brings it back.
- **Search:** the field on the page filters the list. A link below it searches
  everywhere: contacts, events and messages.
- **Photos that are only links** are not shown, because loading them would tell their server
  when you look at someone.
- **Hidden address books** (in the menu of each: **Leave out of “All contacts”**) are left out of the list and of the
  birthdays, but still suggested while you write.

## Sharing

- **Calendars and address books can be shared** with other users of the same Scrinium, to read or to write: open the
  dialog of the calendar or address book and choose "Share".
- **Shares appear only in Scrinium.** Scrinium works with the login of whoever shares, and Radicale knows nothing of it. So a
  shared calendar is not in the calendar app of the other person's phone. Reminders are possible there all the same, as
  notifications of Scrinium.
- **What the owner's phone changes** arrives with the next sync of the owner, and then at once for everyone else.
- **Private events** (in most programs a setting of the event) show others only that you are busy.
- **Whoever only gets something shared** needs no user on Radicale.

## Import and export

In the settings, under **Calendar and contacts**, is **Import and export**. Choose one or more files: `.ics`, `.vcf`, `.csv`
tables of contacts from Google or Outlook, or `.zip` files with these, up to 50 MB and 20,000
entries. Scrinium first shows what is new, what exists already and what it cannot read. You
choose where it goes, and whether entries that differ are replaced.

- **Nobody gets mail** because of an import, even if events have participants.
- **Large calendars take time** with Radicale: it stores one event after the other, and gets
  slower the more a calendar has. 1000 events took about 20 seconds in a test, several
  thousand can take many minutes. You can leave the page meanwhile.
- **If it breaks off,** what was stored stays. Go on, or choose the same file again.
- **Undo** is possible for an hour, unless Scrinium restarts. What has changed since stays.
- **Tasks** in a file go into a list of tasks, apart from its events.
- **Not imported:** columns of a table that Scrinium does not know. It names them.
- **Birthdays like 3/4/1990** in a table can mean March or April. If no other row makes it clear,
  the date goes into the note.

**Saving:** next to each calendar and address book on that page, and in the window behind
the pencil in the calendar and the contacts, is "Save as a file". "Save everything as a file" makes one `.zip` file. It has what
Scrinium has loaded last, except entries that are damaged so badly that they would spoil the
file. This does not replace a [backup](#backup) of the server.

## Phones and desktop programs

These talk to Radicale directly, through your reverse proxy under `/radicale/`.
The proxy has to **remove `/radicale` from the path** and name it in the header
`X-Script-Name`. Otherwise Radicale refuses the requests or answers with wrong
addresses.

With `compose.caddy.yaml`, remove the `#` in front of these lines in the `Caddyfile`, and restart Caddy.

A Caddy of your own:

```
mail.example.org {
	redir /.well-known/caldav /radicale/ 301
	redir /.well-known/carddav /radicale/ 301
	handle_path /radicale/* {
		reverse_proxy 127.0.0.1:5232 {
			header_up X-Script-Name /radicale
		}
	}
	reverse_proxy 127.0.0.1:8080
}
```

nginx, in addition to the settings for [a proxy of your own](reverse-proxy.md#with-a-proxy-of-your-own):

```nginx
location = /.well-known/caldav  { return 301 /radicale/; }
location = /.well-known/carddav { return 301 /radicale/; }
location /radicale/ {
    proxy_pass http://127.0.0.1:5232/;  # the slash at the end removes /radicale
    proxy_set_header X-Script-Name /radicale;
    proxy_set_header Host $http_host;
}
```

On the phone, add a CalDAV account (and a CardDAV account for contacts) with the server `mail.example.org` and the
Radicale user name and password. If the program asks for a complete address, use
`https://mail.example.org/radicale/`. Android needs an app for this, such as DAVx⁵.

If you use calendar and contacts only in Scrinium, leave this out and remove the line with
port 5232 from `scrinium.pod`, or that with `RADICALE_PORT` from `compose.yaml`.

## Moving from the single container

This is optional: the single container keeps working, without calendar and contacts. The
move keeps the volume `scrinium-data` and the secret `scrinium-key`, so accounts,
drafts and logins stay as they are.

1. [Back up](#backup) the volume `scrinium-data`, and the key.
2. Stop Scrinium: `systemctl --user stop scrinium`
3. Keep your old unit:
   `mv ~/.config/containers/systemd/scrinium.container ~/scrinium.container.old`
4. Create the first [Radicale user](#creating-users).
5. Copy the three new units:
   `cp deploy/scrinium.pod deploy/*.container ~/.config/containers/systemd/`
6. Transfer your own changes from the old unit, such as `SCRINIUM_TRUSTED_PROXIES`
   or the sign-in with Google. If you changed `PublishPort`, that line now belongs
   in `scrinium.pod`.
7. Start the pod: `systemctl --user daemon-reload`, then
   `systemctl --user start scrinium-pod`
8. If you use `SCRINIUM_TRUSTED_PROXIES`, check it: the address of the proxy may
   look different from inside the pod. [Reverse proxy](reverse-proxy.md#with-a-proxy-of-your-own) explains how to find it.

To go back, stop `scrinium-pod`, remove the three units, put the old one back and
run `systemctl --user daemon-reload`.

## Backup

Radicale's volume `radicale-data` holds the only complete copy of your calendars and contacts besides
your phone, and Radicale's users. [backup.md](backup.md) explains how to save it together with
Scrinium's database, and how to go back.

## Calendars at your mail provider, or anywhere else

Every user can add the calendars and contacts of other servers, next to the built-in one or without it. This needs nothing from the administrator.

- **At your mail provider:** open the account in the settings and choose **Mail, calendar and contacts**. "Find" asks the
  provider for the address. Most providers accept the login of the mail; some want an app password.
- **Anywhere else:** add an account with **Calendar and contacts** and enter the address of the server, or only its domain and press "Find".
- **If nothing is found,** look for "CalDAV" in the help pages of the provider and enter that address. Some have another one for contacts (CardDAV).
- **If Scrinium names another host** and asks whether to allow it, the provider keeps your data there. Your password goes there only after you
  have allowed it. Compare the name with the help pages first.
- **Google and Microsoft** do not work here: Google's calendars need another kind of sign-in, and Microsoft has no CalDAV.
- Events, tasks and contacts can be moved between the calendars and address books of one account, not between accounts.

## Another server in place of Radicale

Any CalDAV server can take Radicale's place: set `SCRINIUM_DAV_URL` to its address
and leave out `radicale.container`, or use `compose.mail.yaml` with the address in it. Scrinium is tested with Radicale and with
[RustiCal](https://github.com/lennart-k/rustical), which needs an app token instead
of the password.

- Not every server stores all of a task. Open-Xchange has no repeating ones, for example. Scrinium says so when
  the server leaves something out.
- If the server is on another machine, use `https://`. With `http://`, passwords
  cross the network without encryption, and Scrinium warns about it in the log.
- Scrinium only sends passwords to this address. If the server points to another
  host or port, connecting fails with a message that names it.
