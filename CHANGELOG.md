# Changelog

## v0.22.0

- **Fixed: a shared folder that another program had deleted and made again with the same name** was still shared, so others could see mail that you never shared. Now Scrinium recognises a folder by its messages, and ends the share if it is another one.
- **A folder that you rename in another program** keeps its shares, and is not loaded again. What was read only in Scrinium also stays if the mail server gives all messages of a folder new numbers.
- **If a share ends because of another program,** the settings tell you which folder it was, and with whom you shared it.
- **Far fewer requests:** opening Scrinium asked the server for many things two to four times, each sync for some once per account, and coming back to the window for everything on the page. Now it asks once, and again only
  when the server says that something has changed. So it also shows at once in other windows if you change an account or a template.
- **Before this update, make a backup,** as always: there is no way back to an older version. The database has all times in one form now, and is tidier: your settings are no longer next to your password, and the text of a draft no longer next to what the sync notes about it. That takes some seconds, and with very much mail it needs up to two thirds more room meanwhile.
- **Adding an account with much mail is faster,** and writes only a sixth as much to the disk. That helps above all with a memory card, as in a Raspberry Pi.
- **The date next to the scroll bar** is also shown if you scroll further than one screen with the wheel or a finger, and not only while you pull the bar.
- **Fixed: a message could disappear for a moment** if you moved it into a folder that Scrinium was just comparing with the mail server. What was read only in Scrinium was unread again.
- **Fixed: a copy of a draft could stay on the mail server for ever,** also of one that you had discarded, if another program gave the folder for drafts another name in that moment.
- **The mouse turns into a finger** over everything that can be clicked, and not only over some of it.
- **Fixed: the notice that something was taken back** could come late and replace a newer one, so that you could not take that back any more.
- **Fixed: Shift and Enter in formatted mail** began a new paragraph in Safari on a Mac, and not only a new line.

## v0.21.0

- **Scrinium loads faster,** above all on phones: the first time, a browser gets less than half as much as before. It also gets pages such as the calendar and the settings only after the inbox is there.
- **Long lists of messages have their full length from the beginning.** The scroll bar no longer jumps away from the mouse while you pull it, and leads anywhere at once, with the date next to it. Only what is on the
  screen is loaded, also when new mail comes, so long lists are faster. Choosing all messages between two of them works for those in between that were not loaded yet.
- **The line that changes the width of the list** no longer lies over its scroll bar.
- **If a page cannot be loaded,** because the connection is gone or Scrinium was just updated, it says so. What you were writing is stored.
- **Fixed: a picture in formatted mail could disappear** when you went on writing right after adding it, with the keyboard of an Android phone or with an input method such as that for Japanese. In Chrome, the line above it was lost, too.
- **Fixed: deleting whole lines** of formatted mail in Firefox also took the end of the line below along. And taking something back after an input method no longer needs a second try.
- **Fixed: a photo of a contact or the picture of an account** could be left out if you saved in the moment it appeared.
- **Fixed: a text could be missing in the form** if you opened it again right after leaving it, or chose "Undo" right after sending. The form had what was there before you wrote, above all on slow computers.
- **What you write is stored as soon as the server can be reached again,** and not sometimes only a few seconds later.
- **Fixed: a calendar that you hide and show again at once** could stay hidden, or be back for a moment. The same is true for other settings that are changed twice in a row.
- **Scrinium is tested in Firefox and in the engine of Safari,** too, and no longer only in Chrome. When something is missing while adding an account, Safari now always goes to that field.

## v0.20.0

- **Encrypted mail with OpenPGP,** as in Thunderbird and GnuPG. Make a key in the new settings under "Encryption", or bring yours. It is on your server, and only your passphrase opens it, once for each login.
  Download a backup of it: without the key, encrypted mail can never be read again.
- **Reading it:** encrypted messages open after the passphrase, with their attachments. Below the sender it says whether the signature is right, and whether you have compared the key.
- **Writing it:** "Encrypt" and "Sign" in the form, once you have a key. Answers to encrypted mail are encrypted, and so are copies of such drafts on the mail server.
- **Keys of others** come with their mail, from their domain, or from a file. If someone has another key than before, Scrinium asks first.
- **Good to know about it:** the subject and the addresses are not encrypted, the search does not look into encrypted mail, and whoever controls the running server could read along. More is in
  [Encrypted mail](docs/encryption.md).
- **Login in two steps:** after the password, Scrinium asks for a code from an app on your phone, such as Aegis, Google Authenticator or your password manager. Turn it on in the settings under "Security": scan
  a QR code and enter the first code. Passkeys need no code.
- **Ten recovery codes** get you in if you lose the app. Each works once.
- **If someone has your password** and enters several wrong codes, they have to wait, and your devices with notifications say so.
- **For administrators:** the list of users shows who logs in in two steps. Resetting a password can turn it off for someone who has lost everything, and so does the new command `scrinium user factor <name> off`.
  It needs a secret key (`SCRINIUM_SECRET_KEY_FILE`). After restoring a backup, everyone has to make new recovery codes.
- **A message that you are writing is stored after you log in again,** also if its form is not open any more. If your login ended while you were writing, the text could be left only in the window until you opened the
  draft. If you were just going back at that moment, the form was sometimes not there either.

## v0.19.0

Messages can have tags, and adding accounts is easier (milestone M18).

- **Tags for messages,** with names and colours of your own, for all accounts together. Give a message some in its menu, with the key `t`, or for several selected ones at once, and drag messages onto a tag in the
  menu. Each tag lists its messages from all accounts.
- **They are kept on your mail server,** so they are still there after a new installation. The five standard tags of Thunderbird show in both, and so do your own if a tag has the same name there. Some
  mail servers do not keep tags, and then Scrinium says so.
- **In the settings** under "Reading and writing" you create, rename, sort and delete them, and add marks that other mail programs have made.
- **The search** knows `tag:`, and a **rule** can give new mail a tag.
- **"Bring back now" on the page "Later"** always works. Right after the page was opened, a click could do nothing.
- **Enter your address, and Scrinium knows the provider:** Gmail, Outlook.com, Posteo, mailbox.org, Fastmail, GMX, Web.de and, new, iCloud. For a domain of your own, it asks the name server who runs its mail.
  Servers and ports only show where you have to enter them.
- **What your provider wants first** is in the form, step by step and with links: an app password for Gmail, Fastmail and iCloud, or switching on IMAP at GMX, Web.de and Outlook.com.
- **App passwords from Google and Fastmail** can be pasted with their spaces. If you enter your normal password, Scrinium says so before it sends it anywhere.
- **A new account is tested before it is saved.** If the login does not work, the form stays open. "Save anyway" is there if a server is only down for a moment.
- **For developers:** one entry in a list is enough for [another provider](docs/adding-a-provider.md).

## v0.18.0

- **Mail fits the screen** of phones and tablets: tables, columns and images with a fixed width wrap, and the text stays as large as it is. What cannot wrap gets smaller. "Original size" above the message
  shows it as it came.
- **Swipe to the left to close the menu** on phones and tablets.

## v0.17.0

There is no v0.16.3: its new icon is in here.

- **Your own picture for an account:** choose an SVG, PNG, JPEG, WebP or GIF below the icons in the settings of the account. It shows on the round button everywhere, also for those with whom you share the
  whole account. Your browser makes a small picture of the file, and only that is stored.
- **Icons for mail providers,** next to the others: Gmail, Outlook.com, Posteo, mailbox.org, Fastmail, GMX and Web.de. They are drawn for Scrinium and are not the logos.
- **Sort your accounts** in the settings under "Accounts": drag one by its handle, or click on the handle for "Move up" and "Move down". Mail, calendars, tasks and contacts follow the order,
  on all your devices. New messages come from the first account that can send, unless you are in a folder of another one.
- **Swipe messages** on phones and tablets: to the left for "Archive" and "Delete", to the right for "Read" and "Star". Swipe further, and the outermost one happens at once. What leaves the
  list can be undone.
- **Hold and drag with a finger:** hold a message until it lifts, and the folders open as soon as you move it. Drop it on one of them, as with a mouse. Contacts go onto address books and groups
  in the same way. A message that you only hold is selected.
- **The button that deletes an account** is red, and next to the others.
- **Sign in to Outlook.com with a code:** Scrinium shows a code, you enter it on Microsoft's page, and the account is there. This needs no `https://` address and no client secret that expires.
  Whoever runs Scrinium registers it at Microsoft once and sets `SCRINIUM_MICROSOFT_CLIENT_ID`, see [Signing in without a password](docs/oauth.md#personal-accounts-with-a-code).
  With a client secret, everything stays as it was.
- **Deleting an event, a task or a contact** that is already gone, for example because you have deleted it on your phone, no longer says that it was changed elsewhere.
- **A new icon:** an envelope with three strips, for mail, calendar and contacts. It is in the browser tab, on the login and in "About Scrinium". Where Scrinium is installed as an app,
  the device may show the old one for a while.
- **"About Scrinium"** has only this icon now. The picture of the first one is gone, and the text still says where the name comes from.

## v0.16.2

- **Calendar servers that answer some requests with an error 500,** as seen with mailbox.org: Scrinium asks in another way then, and loads the rest if the server fails with a single event.
  The log names the request that went wrong.

## v0.16.1

The menu of the mix, and settings of one's own (milestones M16 and M17). There is no v0.15.0, and v0.16.0 was never published.

- **A new menu.** The bar on the left has the parts now: mail, calendar, tasks and contacts, with a button on top that creates what the open part is for. An arrow, a
  right click or a long press on it offers other senders and templates. At the foot are the settings and your own menu.
- **The mail beside it** shows all accounts together, then each account with its folders below, then what others share with you. An arrow opens an account, and your device
  remembers which ones are open. Junk and trash are in the folders of each account.
- **In lists of several accounts,** each message has the round button of its account instead of a dot.
- **Icons for accounts:** in place of its letter, the round button of an account can show one of sixteen icons, such as a house, a bag or a heart. Choose it below the colour in the settings of the
  account. Others see it if you share the whole account.
- **Calendars, lists of tasks and address books by account,** each with a button to add another one there. Calendars have a box in their colour, and those from an address and the birthdays
  are "Other calendars".
- **Choose an address book** to see only its contacts. A new contact goes there. What used to be the tick is in the menu of each address book now: "Leave out of “All contacts”".
- **A contact says in its tag** which account and address book it is in, and the list shows it where there are several.
- **New pages in front of Scrinium:** the login, an invitation and the first user have the new icon and say in a few words what Scrinium is. On a computer
  that is a half of its own.
- **The login shows the password** if you want to see what you have typed. What went wrong is in a box above the button.
- **A new README** with pictures and the shortest way to install. The details have pages of their own in [`docs/`](docs/README.md): installing, settings, reverse proxy, users, searching and developing.
- **"About Scrinium"** at the end of the settings: the version, the licence, where the name comes from, and what Scrinium is built with, with all licences.
- **Drag messages onto folders** with a mouse or a pen: one message, or all that are selected. Folders that take them light up. A closed account opens when you rest on it, and the list of
  folders scrolls near its top and bottom. In smaller windows, rest on the title of the list to open the folders.
- **Messages of several accounts** can go onto "Inboxes", "Archive" and "Starred" under "All accounts". Each one stays in its own account, and one click takes all of it back.
- **Dropping on "Later"** asks until when.
- **Drag contacts** onto another address book of the same account, or onto a group. Both can be undone.
- **`v` moves messages** without a mouse: it opens the list of folders.
- **Choose how often Scrinium looks** for changes in the settings under "Advanced": in the other mail folders, in calendars, contacts and tasks, and in calendars from an address. An account
  can differ, for example one on a slow server. The refresh button still looks at once.
- **For administrators:** `SCRINIUM_MIN_SYNC_MINUTES` sets how often users can choose at most, see [Settings](docs/configuration.md).
- **With RustiCal, nothing is missing any more** that another program stores while Scrinium is looking for changes. Such an event or contact could stay invisible for up to a day.
- **Large calendars on slow servers:** an account can be added at once, also while Radicale is still reading thousands of new events. Before, that could end with "did not answer in time".

## v0.14.0

Less to do by hand (milestone M14).

- **Tasks** as a part of their own, next to the calendar: what is due today, soon, all of it, each list, and what is done. Type a line and
  press `Enter` to add one, and tick it off with one click, which can be undone. Create the first list in the settings, under "Calendar and contacts".
- **On the calendar server,** so programs for tasks on phones have the same lists. They can be shared, exported, imported and only read, like calendars.
- **Due dates, reminders, repetition, priorities, notes and tasks that belong to another one.** A repeating task moves to its next date.
- **In the calendar,** due tasks show above the hours, with a box to tick. That can be turned off.
- **"Make a task of it"** in the menu of a message keeps its subject and a link back, which works after the message was moved.
- **The search** finds tasks, too.
- **Put mail away until later** with a button, the menu or the key `z`: until this evening, tomorrow, the weekend, next week, or any time. It moves to a folder
  "Later" on the mail server, so it is away on your phone, too. When it is due, it comes back to where it was, unread and at the top of the list, with a
  notification. An answer brings it back at once.
- **"Remind me if nobody answers"** while writing, or later in the menu of a message that you have sent. "Follow up" writes to the same people again.
- **"Later" in the menu** lists what is put away and what waits for an answer, and changes the time of each.
- **Rules on the mail server:** sort new mail by sender, recipient, subject, mailing list, size or attachment. It moves to a folder or the trash, is marked as read or gets a
  star, also while Scrinium is off. In the settings, under "Rules and holiday reply" of each account, or with **"Make a rule of it"** in the menu of a message. Your mail server
  needs ManageSieve (Dovecot and others). Gmail and Outlook.com do not have it.
- **Holiday replies** with a beginning and an end. Nobody gets one twice within some days, and mailing lists get none. While one goes out, the list of folders says so.
- **What other programs have set up stays:** Scrinium asks before its rules take the place of theirs, and can use both. Renaming a folder changes the rules that use it.
- A folder with `&` in its name no longer keeps an account on Dovecot 2.4 from syncing. One that Scrinium has created there is really called
  `&-`, and shows like that now: give it its name again.
- **Photos of contacts** can be chosen, taken with the camera of a phone, or removed in the form of the contact. They are cut to a small square,
  and where a photo was taken is removed.
- **Groups of contacts** below the address books: those that iPhones, DAVx5 and Nextcloud have made, and new ones. Add and remove members there or in the contact.
  Deleting a group never deletes a contact.
- **Write to a group** from its list, or type its name as a recipient or as a participant of an event. From 20 people on, Scrinium asks whether they may see each other.
- **Duplicate contacts:** Scrinium lists those with the same address, number or name, and makes one of two. You choose where they differ, see the result first, and can
  undo it. All addresses, numbers and notes are kept. "Not the same" is remembered.
- Changes of the same event or contact that arrive together no longer get lost on RustiCal.
- Photos of contacts in vCard 4.0 on Radicale show now.
- "Write" in a contact no longer says that there is no account when the page has only just opened, and a file can be removed while it is
  uploaded with a tap anywhere on its button.
- Several new tasks can be typed one after the other without waiting. If one could not be added, the message names it.
- **Mark all as read** in the menu of a folder, and of the inboxes of all accounts together. It means all that is there, also what is not loaded yet, but nothing that
  arrives meanwhile, and can be undone.
- **Pull over free time in the calendar** to create an event with this start and end: in the day and the week in steps of 15 minutes, in the month over several days. A finger
  has to stay there for a moment first. A click still makes an event of one hour.
- **Buttons in notifications:** archive a new message or mark it as read, and be reminded again in 10 minutes, without opening Scrinium. In Chrome, Edge and Firefox;
  Safari and iPhones have no such buttons.
- **Create the first user in the browser.** A new installation shows a page for it, and asks for the code in the log of the container, so that nobody else can be faster.
  `scrinium user add` still works.
- **The search field keeps the focus** when the first results appear. What was typed after a short pause was lost, or was taken for keyboard shortcuts.
- **After travelling to another time zone,** the search, invitations and mail go by the new one without loading the page again.
- **Pull the line between the list and the open mail** to make the list wider or narrower, also in the search and next to contacts. A double click brings the usual width back.
  With the keyboard, `Tab` leads to the line and the arrow keys move it. Each device remembers its own width.
- **A new message that arrives at the moment when Scrinium opens the inbox** shows at once, also with servers that contradict themselves then. It could take up to five minutes.
- A message that was moved away no longer shows in its old folder for some minutes if Scrinium was just looking there.
- **Calendars and contacts from any server.** Each user can add those of their mail provider, or of any other CalDAV and CardDAV server, as many as they like. "Find" asks the
  provider for the address. Google and Microsoft do not offer this.
- **One account for all of it:** an account has mail, calendars and contacts, or both, with one name, one colour and, if you want, one login. The list is in the settings, under
  "Accounts". Your login to the built-in calendar server is there now, too, as the account "Scrinium", with everything that was loaded.
- **Trouble with one server** no longer holds up the others, and each account says for itself what is wrong.
- **For administrators:** this update needs the secret key if there are stored passwords. Without it, Scrinium does not start, says so and changes nothing. There is no way back to an
  older version without a backup, so make one first.
- **Scrinium starts on slow disks, too.** It gave up if opening the database took more than five seconds, for example after a crash.
- **The container image `latest` is always the last release now.** What is being worked on is in `edge`.
- **With Docker, too:** `deploy/compose.yaml` runs Scrinium and Radicale with one file, and there are two more for mail only and for HTTPS with Caddy. The README shows Docker and
  Podman next to each other, and `docs/backup.md` how to move between them.
- **For a Raspberry Pi or a NAS:** the image is there for arm64, too.
- **The backup script** works with Podman and Docker.
- **Moving a message while Scrinium creates a folder** no longer fails now and then, such as when several are put away for the first time.
- **Clearer messages at the start:** if the key is missing or cannot be read, or if another program uses the port, the log says what to do.

## v0.13.0

Keeping order (milestone M13).

- **Backups while Scrinium runs:** `scrinium backup` copies the database and checks the copy. With
  `SCRINIUM_BACKUP_DIR`, that happens every night, and administrators see it in the settings, under
  "Users". A timer for the host saves Radicale's volume, too. See `docs/backup.md`.
- **Going back:** `scrinium restore` says what is in a backup and what it would undo. Logins and unsent
  messages do not come back to life, and who was locked since stays locked.
- **Calendars and contacts from a backup:** `scrinium export` writes them to a file, for when the
  calendar server has lost them.
- **Mail folders:** create, rename, move and delete them, from a menu at each folder of an account. A renamed folder
  keeps its shares. The messages of a deleted one go to the trash; on Gmail, they stay in "All Mail".
- **Empty the trash and the junk folder** at once, of one account or of all. What arrives meanwhile stays.
- **"Not junk"** moves a message from the junk folder to the inbox, with the same key `!`, and tells the filter of the
  mail server if it listens to that. Images of junk are never loaded without asking.
- **Unsubscribe from newsletters** with a button next to the sender: with one click if the message is certainly from its
  sender, otherwise by mail or on a page. Scrinium always asks first, and says afterwards when that was.
- **Images in the text** of a message: with a button, by pasting or by dropping them where they belong, with a description
  and in three sizes. They are made smaller before, which also removes the place where a photo was taken.
- **Templates** for texts that you need again and again: write them in the settings or keep a message as one, and
  insert them where the cursor is, or start a new message with one.
- **Move events with the mouse or a pen:** in the week and the day to another time, or by the lower edge to another end; in
  the month to another day. It asks the same as the form, and can be undone. On phones and tablets, hold an event for a moment first,
  then pull it.
- **Birthdays** of your contacts in the calendar, with the age, and a reminder on the day or the day before. Turn them on in the
  settings, under "Calendar and contacts".
- **Calendars from an address,** such as school holidays: enter the address of a calendar file, and Scrinium keeps it current. It needs no
  calendar server, only shows them in Scrinium, and never loads addresses of your own network.
- **Fixed:** an account on Dovecot 2.4 with a folder outside ASCII, such as "Büro", did not sync.
- **Fixed:** deleting the first message of an account without a trash could fail once, and in very large accounts on slow
  servers, older messages might never have been loaded.

## v0.12.0

Sharing with others (milestone M12).

- **Share mail** with other users of your Scrinium: a whole account or a single folder, to read or to write.
  You see what others have changed, and can stop at any time.
- **Shared mail next to your own:** each share has a button in the bar on the left, with the folders beside
  it. What you only read stays unread for the owner. What you delete goes to the owner's trash, and you
  can take it back. You always answer from your own address.
- **Share calendars and address books,** to read or to write. They appear in Scrinium, but not on a phone
  that syncs with Radicale. Whoever gets them needs no login to a calendar server.
- **The lists of calendars and address books** can be closed, yours and that of each owner.
- **Private events** show others only that you are busy. Nobody else can change events with participants,
  because these would get messages in your name.
- Shared contacts are found by the search and suggested while writing.
- **"Shared with you" in the settings** decides whether a share is shown, whether its inbox is among all
  inboxes, whether it notifies you of new mail, and whether a calendar reminds you.

## v0.11.0

The new interface (milestone M11).

- **A new shape for mail:** a narrow bar on the left has all your accounts, the calendar, the contacts
  and the settings. Beside it are the folders of all accounts together: inboxes, starred, sent, drafts,
  archive, junk and trash. The arrow next to each shows it per account. Click an account in the bar to
  see only its own folders. Then come the list and the message, whose actions are icons now; the rest is
  behind the three dots.
- **On the phone,** mail, calendar and contacts are at the bottom, and so are the actions for a message.
  The folders slide in from the left, and the back gesture closes them again.
- **Starred messages** of all folders in one list, and **filters** above every list: unread, starred,
  with attachments.
- **Junk:** a button and the key `!` move a message to the junk folder.
- **Refresh:** the button at the top of the bar looks for new mail at once.
- **Lists show the start of each text,** also of messages that you have not opened. It appears a moment
  after the message, without what is quoted, and nothing is marked as read. Older messages get it when
  you scroll to them.
- Dates say "Yesterday" and the day of the week.
- A new message can start from any of your addresses, with the arrow next to "New message".
- To select several messages, move the mouse over a row, or press `x`. On the phone, tap "Select" after
  the filters.
- **The calendar in the new shape:** a small month next to the view shows which days have events, and
  a click leads there. Month, week, day and list are above the view, and an event or its form opens
  next to it. On the phone, "New event" is a button in reach of the thumb, an event fills the screen,
  and a finger leads sideways through the days.
- **Today's events next to an open message,** on very wide screens (from 1600 pixels on), with the first
  one of tomorrow when nothing is left today. You can hide them; the three dots of the message bring
  them back.
- **Contacts in the new shape:** the address books are in the column on the left, the list and the
  contact next to each other. Mail addresses and phone numbers come first, each with a button that copies
  it. On the phone, two large buttons write and call.
- **The latest messages with a person** are in their contact: the five newest from them or to them, from
  all your accounts. A click opens one, and closing it leads back to the contact. "All messages with …"
  searches for the rest.
- On the phone, going back to a list right after scrolling no longer shows it empty.
- **Settings in the new shape:** seven areas, and "Users" for administrators, instead of one long page, each with an address of its own: mail accounts,
  reading and writing, calendar and contacts, appearance, notifications, security, and the app. On the computer they are
  in the column on the left; on the phone they are a list, and logging out is at its end. A dot marks the area where
  something needs you, such as an account that has stopped, and messages about it lead right there.
- An account and its addresses open on pages of their own, so a reload or the back button no longer loses the
  place. Forms in the settings ask before you leave them with changes.
- A notification about a new login opens "Security".
- **Users in the settings:** administrators see everyone who can use this Scrinium, add someone, reset a password,
  lock and unlock, make others administrators, and delete them. Before what lets someone else in or cannot be undone,
  Scrinium asks for your password or a passkey, at most once in five minutes. The last administrator who can log in stays one.
- **Invitations:** instead of thinking up a password for someone, give them a link. It opens a page on which they choose
  one that nobody else knows, and can add a passkey right away. It works once, for seven days, and is shown only when it is
  made. Scrinium does not send it. Whoever runs Scrinium has to set `SCRINIUM_PUBLIC_URL` for this. Links of
  `scrinium user invite` lead to the same page.
- **Change your own password** in the settings, under "Security". Your other devices are logged out.
- **Writing next to your mail:** on the computer, a new message or an answer takes the place of the open message, and
  the folders and the list stay. Afterwards, the message you have answered is open again. On the phone, the form fills the
  screen, with the buttons for files and formatting right above the keyboard.
- **You can leave a message at any time,** with the back button, a click on another message or by logging out: it is stored
  first, and "Go on writing" leads back to the same place in the text. If your server cannot be reached, the message
  stays open and says so. The text also survives a reload then, and does not stay in the browser when you are logged out.
- Loading Scrinium several times in a row no longer makes it hang without HTTPS.
- If someone else changes a series at the same moment as you change "this and all following", the events no longer
  show twice until the next sync.
- Drop files anywhere on the message to attach them. Each one shows how far it is, and can be stopped.
- While you write, keys such as `e`, `#` or `j` no longer change the messages in the list, wherever the focus is.
- If you send or discard a draft in another window, the open one says so and offers to keep what you have added.
- **New colours, light and dark:** Scrinium now has the colours of its icon, ink and parchment. In the
  settings, under "Appearance", you can choose between three themes: Scrinium, Neutral, which is grey
  as before, and High contrast for poor sight. Each of them is light, dark, or as your device.
  Your choice counts on all your devices.
- Text is set in Inter, which comes from Scrinium itself. Nothing is loaded from elsewhere.
- New accounts and calendars get one of six new colours. Those you have keep theirs. In dark mode, the
  colour of an account is shown a little lighter where it would be hard to see.

## v0.10.0

Groundwork (milestone M10).

- **Accounts that are only read:** for a mailbox that you only want to watch, such as an old one or one
  that belongs to others, too. Turn on "Only read this account" when you add an account, or later in its
  settings. Scrinium then changes nothing in the mailbox, creates no folders there and sends nothing from
  it, so it asks for no SMTP server. What you have read, Scrinium remembers itself. Answers come from
  another account. Other programs can still change the mailbox.
- **Calendars and address books that are only read:** the same switch is in their dialogs, which now also
  open for those that the server does not let you change. Answers to invitations are not stored there,
  and contacts from them are still suggested while writing. Your phone can still change them.
- If you turn a switch off again, nothing has to be entered again. Messages that were waiting to be sent
  go out only when you say so, except those that you have scheduled for later.
- **Administrators:** the oldest user becomes one with this update. New commands list, lock,
  unlock and delete users, make administrators, and print a link with which someone chooses their own
  password: `scrinium user list`, `lock`, `unlock`, `delete`, `admin` and `invite`, and `user add --admin`.
  Administrators do not see anyone's mail, calendars or contacts. The pages for all this, also for
  changing your own password and for the link itself, are in v0.11.0.
- **Languages are files:** whoever runs Scrinium can add a language, or change single texts, with
  a file in the data volume and a restart. [docs/translating.md](docs/translating.md) tells how.

## v0.9.0

Settling in (milestone M9).

- **Passkeys:** log in with a fingerprint, your face, the PIN of your device or a security key. Add
  them in the settings. Your password keeps working. They need HTTPS and a domain, and belong
  to it: with another address, they have to be added again.
- **Where you are logged in:** the settings list all browsers. You can log out each of them, or all
  others at once; what is open there closes immediately. A login with a new browser is
  announced on your devices with notifications.
- **Drafts on the mail server:** Scrinium puts copies of your drafts into the Drafts folder, so you
  can go on in another program, and the other way round. If a draft was changed in both places, you
  keep both versions. You can turn it off for each account; this deletes the copies.
- **Sending later:** tomorrow morning, Monday morning, or when you want. The computer that runs
  Scrinium has to be on then. After more than a day, Scrinium asks before it sends.
- **Taking back:** for 10 seconds after sending, you can undo it. You can choose another time or turn
  it off in the settings.
- **Import and export:** bring in calendars and contacts from files (`.ics`, `.vcf`, `.csv`
  tables of Google and Outlook, and `.zip` files with these). You see first what is new, what
  exists already and what cannot be read. Nobody gets mail because of it, and you can undo an
  import for an hour. Save single calendars and address books as files, or everything at once.
- With RustiCal, an event can be moved back into a calendar that it was in before.
- `SCRINIUM_PUBLIC_URL` can be set without Google or Microsoft.
- After this update, the first login with each browser counts as new.

## v0.8.0

Daily use (milestone M8).

- **Conversations:** a message and all answers to it are one line in the lists, and you read them
  below each other, with your own. Archiving, deleting and moving concern the messages in the
  folder you are in, never the ones you have sent. You can turn it off in the settings.
- **Formatted mail:** bold, italics, strikethrough, headings, lists, links, quotations and code.
  Turn it on with "Formatting" while writing, or for all new messages in the settings. A plain
  text version always goes along, and without any formatting, only that is sent.
- **Repeating events** can be changed or deleted from one event on: "This and all following
  events". Participants get the end of the old series and an invitation to the new one.
- The keys `n` and `p` go through the messages of a conversation.

## v0.7.0

Scrinium on the phone (milestone M7).

- **Scrinium as an app:** add it to the home screen of your phone or install it on your
  computer. The settings explain how it works on your device. It needs HTTPS.
- **Notifications for new mail**, also while Scrinium is closed. Turn them on in the settings
  of each device; on an iPhone, Scrinium has to be installed first. You choose the accounts and
  how much is shown. They go through the push service of your browser's maker, encrypted.
  Logging out ends them.
- **Reminders for events**, if you turn them on. They use the reminders in your events, whichever
  program has made them.
- **Invitations** say in the notification what they are about, and so do changes, cancellations
  and answers. If the sender is in doubt, you see the subject as usual.
- The app's icon can show the number of unread messages, where the device supports it.
- A new icon.
- If the server cannot be reached, Scrinium says so instead of the browser. Mail is not
  stored on the device.
- After an update, Scrinium offers to load the new version. Nothing unsaved is lost.
- Missing files are answered with "not found" instead of the start page.

## v0.6.0

Everyday mail and invitations (milestone M6).

- **Names and several addresses:** mail now goes out with your name, once you have entered
  it in the settings. Each account can have more addresses to send from, and answers come
  from the one the message was sent to. Your provider has to allow the addresses.
- **Signatures**, one for each address, in plain text. Quoting a message leaves out the
  signature of the other person.
- If the server does not accept the address you send from, the outbox says so.
- **Answering invitations:** a message with an invitation shows the event, what else is on
  at that time and, for changes, what is different. Accept, decline or answer with maybe,
  with a comment; the event goes into your calendar and the answer to the organiser. You
  can change your mind in the message or in the calendar. Changes and cancellations that
  do not come from the organiser are marked.
- **Inviting others:** add participants to an event. Before anything goes out, you see who
  gets an invitation, a change or a cancellation, and you can also save without sending. The
  event shows who has answered what, and who does not know the current version. Answers are
  entered with a click in the message.
- **Earlier messages** at the end of a message are folded. If someone has answered between
  the lines, or if it is not clear, everything stays open.
- **Images from trusted senders** can be loaded without asking, if your mail server confirms
  that a message is really from them. Set this up once for each account in the settings.
- **Original:** see where a message comes from, look at its source or save it as `.eml`.
- **Printing:** the link in a message or `Ctrl+P` prints all of it, without the rest of the
  page.
- Events of someone else can no longer be changed, apart from your reminder, the calendar and
  your answer.
- Fixed: after you had changed something in an event of someone else, such as its
  reminder, the next change by its organiser could look outdated to other programs.

Known limits:

- Not tested with other addresses at Gmail and Microsoft. Gmail is said to replace those
  that are not set up there without an error.
- Invitations and answers were not tested with Google Calendar, Outlook and Apple yet.
- Participants belong to a whole series, not to a single event of it. Proposals for another
  time are only shown.
- Images from trusted senders were not tested with real providers, and printing not in
  Firefox and Safari. The print command in the menu of the browser can cut off long
  messages; `Ctrl+P` does not.

## v0.5.0

Contacts and one search for everything (milestone M5).

- **Contacts:** see, create, change, move and delete the contacts on your calendar
  server, and create, rename, hide and delete address books. Only what you changed is
  written, and details from other programs stay. If someone else changed the contact
  meanwhile, you see both versions. Deleting a contact can be undone. An existing login
  loads the contacts by itself after the update.
- **Suggestions:** your contacts are suggested while you write, by name, nickname,
  organisation or address.
- **From a message:** a click on the sender or a recipient opens the contact, or the form
  for a new one.
- **One search:** `/` now finds contacts and events, too, above the messages. Spaces and signs
  in phone numbers do not matter, and `0170` also finds `+49 170`. A series shows its next
  date. After the update, existing events and contacts are brought into the search in the
  background, which can take a moment.
- The calendar is faster with many repeating events.
- Building Scrinium yourself now needs Go 1.27.
- Fixed: changing one event of a series that has no identifier (`UID`) created a second,
  independent event. Scrinium now refuses to change such events one by one.
- Fixed: built with Go 1.26, Scrinium never finished creating or changing events with
  a time zone. The container image was not affected.
- Fixed: a calendar that you deleted or renamed, or an event that you created, could for
  a moment go back to how it was before if a sync was running.
- Fixed: if something changed while a page was loading, the page could show the old
  state until the next change.

Known limits:

- Photos of contacts can only be changed in other programs, and groups are not shown.
- Words of one or two letters are only found with the exact accents.
- Tested with Radicale and RustiCal, not yet with real phones.

## v0.4.0

Calendar (milestone M4).

- **Calendar:** month, week, day and list, with your calendars from Radicale or
  another CalDAV server. The units in `deploy/` now run Scrinium and Radicale in
  one pod. [docs/calendar.md](docs/calendar.md) explains the setup, phones, and the
  optional move from the single container.
- **Changing events:** create, change, move and delete them, also single events of a
  series. Only what you changed is written, and details from other programs stay.
  If someone else changed the event meanwhile, you see both versions. Deleting can
  be undone.
- **Changing calendars:** create, rename, recolour and delete them in the sidebar.
- **Phones:** in narrow windows, the sidebar is a drawer that opens with the
  menu button, and all pages fit the screen.
- **German:** Scrinium speaks German. It follows the language of the browser, or
  your choice in the settings. Replies and forwards follow it, too.
- Fixed: in new browsers, the page could go blank after leaving a list of messages.
- **Security:** a mail server can no longer crash Scrinium with an invalid
  answer, blocked clients can no longer get around the login limiter, and
  requests that never finish are ended. Only the owner of the database can read
  it. Everyone has to log in once after the update.

Known limits:

- Scrinium sends no invitations and does not remind you of events. Reminders work on
  your phone.
- No "this and all following" for series, and no search in the calendar yet.
- Tested with Radicale and RustiCal, not yet with real phones.

## v0.3.0

Signing in without a password (milestone M3).

- **Sign in with Google:** connect Gmail and Google Workspace accounts without an
  app password. It needs an OAuth client of your own, see
  [docs/oauth.md](docs/oauth.md). Existing Gmail accounts can switch.
- **Sign in with Microsoft:** connect Outlook.com and Microsoft 365 accounts,
  which accept no passwords. This needs an OAuth client, too.

Known limits:

- Tested with simulated providers, not yet with real accounts.
- Outlook.com sometimes refuses to open the mailbox after a successful sign-in.
  Scrinium says so and keeps trying.
- Only mail: calendars and contacts at Google and Microsoft are not connected.

## v0.2.0

Search (milestone M2).

- **Instant search:** press `/` to find messages by subject, people or preview
  while typing, in all accounts or one folder. Parts of words are enough, and
  filters like `from:`, `in:`, `is:unread` or `after:2026-01-31` narrow it down.
- **Message texts:** press Enter to let the mail servers search the texts, too.
  Results arrive account by account.
- The first start after the update builds the search index, which takes a few
  seconds with 100,000 messages.

Known limits:

- What is found in message texts depends on the mail server. Some only find
  whole words or their beginnings, see the README.
- A text search finds up to 1000 messages, and uses one more connection per
  account while it runs.

## v0.1.0

The first release: a mail client for daily use (milestone M1).

- **Accounts:** log in, and connect several IMAP/SMTP accounts. Passwords are
  stored encrypted.
- **Inbox:** all accounts in one unified inbox or folder by folder, updated live.
- **Reading:** HTML mail is sanitized and isolated. Remote images are blocked
  until you ask for them.
- **Writing:** reply, forward and attach files. Drafts save themselves, and the
  outbox retries after network problems, even after a restart.
- **Organising:** mark, flag, move, archive and delete single messages or many
  at once, with undo and keyboard shortcuts (press `?`).

Known limits:

- Only tested with GreenMail and Dovecot. Gmail needs an app password; OAuth
  follows with M3.
- There is no search and no layout for phones yet.
- Drafts stay in Scrinium and do not appear in other mail programs.
- Only plain text can be written, and recipient addresses must be ASCII.
