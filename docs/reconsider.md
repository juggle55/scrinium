# To reconsider

What works, but may be more than Scrinium needs. Each entry says what a simpler way would cost, and when to look at it again.

## Recognising folders of other programs

**Since:** v0.21.0, task [77](tasks/77-outlive-the-cache.md). How it works is in [Mail](architecture/mail.md), "Folders of other programs".

**What it is:** if another program renames a folder, or the server gives it new UIDs, Scrinium compares some messages to find out
whether it still is the same one. If it is, shares and what was read here stay. That is about 200 lines
(`internal/mail/sync/same.go`), and more in tests.

**The simpler way:** compare nothing. If a shared folder is missing or has another `UIDVALIDITY`, its shares end, and the
settings say so. That note exists already (`ended_shares`), and it is just as safe: nobody sees mail that was not shared with them.

**What would be lost:**

- After renaming a shared folder in another program, its owner has to share it again, and its messages are loaded again. Renaming it
  in Scrinium is not affected.
- After the mail server has given new identifiers, such as after moving to another one, all shares of single folders end. Shares of whole accounts stay.
- What was read only here, in accounts that are only read and in what others share, is unread again in a folder that was
  renamed elsewhere. For a folder with the same name it could stay, because that needs no proof.

**Look at it again** if it ever takes a folder for the wrong one, if a mail server needs an exception in it, or if the sync is rebuilt anyway.
