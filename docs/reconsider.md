# To reconsider

What works, but may be more than Scrinium needs: rare cases with a lot of code. Each entry says what a simpler way would cost, and when to
look at it again. The numbers of lines are estimates, without tests.

## Recognising folders of other programs

**Since:** v0.22.0, task [77](tasks/77-outlive-the-cache.md). How it works is in [Mail](architecture/mail.md), "Folders of other programs".

**What it is:** if another program renames a folder, or the server gives it new UIDs, Scrinium compares some messages to find out
whether it still is the same one. If it is, shares and what was read here stay. That is about 200 lines
(`internal/mail/sync/same.go`), and more in tests.

**The simpler way:** compare nothing. If a shared folder is missing or has another `UIDVALIDITY`, its shares end, and the
settings say so. That note exists already (`ended_shares`), and it is just as safe: nobody sees mail that was not shared with them.

**What would be lost:**

- After renaming a shared folder in another program, its owner has to share it again, and its messages are loaded again. Renaming it
  in Scrinium is not affected.
- After the mail server has given new identifiers, such as after moving to another one, all shares of single folders end. Shares of whole accounts stay.
- The folder for later, if another program renames it: messages that were put away would not come back. It had a search of its own for that, which
  was taken out because this does the same.
- What was read only here, in accounts that are only read and in what others share, is unread again in a folder that was
  renamed elsewhere. For a folder with the same name it could stay, because that needs no proof.

**Look at it again** if it ever takes a folder for the wrong one, if a mail server needs an exception in it, or if the sync is rebuilt anyway.

## Drafts that another program changes

**What it is:** Scrinium keeps a copy of each draft in the Drafts folder. If another program goes on with that copy, the draft here is exchanged for the new version,
and if both have changed, there are two. That is about 150 lines of `internal/mail/send/copies.go`, and columns of `drafts`. How it works is in
[Writing and sending](architecture/writing.md#drafts-on-the-mail-server-m9).

**The simpler way:** Scrinium only writes its copy, and never looks at what has become of it. A version of another program stands next to the draft, and "Go on writing" works with it as with
every other message in that folder.

**What would be lost:** what you go on writing on your phone no longer takes the place of the draft by itself. There are two, and you choose.

**Look at it again** if storing drafts is rebuilt anyway. Not before: it works, and a draft is the only copy of a text.

## Mail servers that cannot delete single messages

**What it is:** without `UIDPLUS`, a server only removes everything at once that is marked as deleted. Scrinium then asks before others go along, tries again later for copies of drafts, and finds moved messages by their
`Message-ID`. That is about 150 lines in some ten files, among them `actions.go`, `folders.go` and `drafts.go` in `internal/mail/sync`, and two dialogs.

**The simpler way:** on such servers, messages are only marked as deleted, and another program or the server removes them.

**What would be lost:** emptying the trash for good there. Moving without `MOVE` would have to leave the old message marked, too.

**Look at it again** once it is known which providers still lack `UIDPLUS`. Nobody has looked that up yet.

## Taking back that contacts were merged

**What it is:** "Undo" after merging brings back both contacts and their places in groups. That is about 100 lines in `internal/contacts/duplicates.go`.

**The simpler way:** none. There is a preview before, which shows what the contact will be.

**What would be lost:** whoever has overlooked something in the preview has to write the second contact again.

**Look at it again** if groups or the undoing of changes to contacts are rebuilt.

## Tables of contacts from Google

**What it is:** the import reads tables (CSV) from Google and from Outlook. Those of Google have numbered columns of their own, which take about 100 lines in `internal/transfer/csv.go`.

**The simpler way:** only vCard from Google, which it should offer as well. Look that up first. The tables of Outlook stay.

**What would be lost:** a second way for something that people do once.

**Look at it again** if Google changes its columns.
