# 25 · Conversations

Messages that belong together are one entry in the list, and are read below each other,
with the user's own answers.

Read "Mail: data model and sync" and "Flags, moving and deleting" in
`docs/architecture.md` first, then `internal/mail/cache/cache.go` and
`web/src/{MessageList,MessageView}.tsx`.

## Facts

- `messages.thread_key` is filled for every message since M1: the first id in `References`,
  otherwise `In-Reply-To`, otherwise the message's own id. There is an index on it. Nothing
  uses it yet.
- The key is not always the same within a conversation: some programs shorten `References`
  or leave it out, so an answer to an answer can have another key than the first message.

## What belongs together

- **Only what the messages say about each other** (`Message-ID`, `In-Reply-To`, `References`).
  Never the subject: "Invoice" from two companies would end up together.
- Within one account. The same mailing list in two accounts is two conversations.
- Join keys if a message proves that two belong together: its `In-Reply-To` names a message
  that has another key. Find a way that works for a sync in any order (newest first), for
  messages that arrive between others, and for a cache that was dropped. If keys are stored
  again, no `References` have to be loaded anew: what is in the cache has to do. Say in the
  plan what this cannot find.
- Anyone can write any `References`. So a stranger can put a message into a conversation. It
  must be plain who has written each message, and nothing else may depend on belonging to a
  conversation: no trusted images, no sender check, no notifications left out.

## The list

- One entry per conversation, at the place of its newest message **in this folder**. It shows
  the people (own messages as "me"), the number of messages, and whether one is unread or
  flagged.
- In the unified inbox, folders and the search. In the search, an entry is there if one
  message matches, and says which.
- What counts for the number: this folder, and the user's own messages in Sent. Not junk, trash
  and drafts, unless this is the folder.
- **Paging** has to stay fast and must neither skip nor repeat an entry if mail arrives
  meanwhile. The cursor is that of the newest message. Goal: 100,000 messages, 50 ms for a
  page, measured in a test.

## Reading

- All messages below each other, oldest first. Read ones are folded to one line with sender,
  date and beginning. Unread ones and the last one are open.
- Bodies are only loaded for those that are open, with the limits of today for each account's
  connection. Nobody waits for 80 messages.
- Everything that exists for a message works for each one: answering, images, attachments,
  invitations, printing, the original.
- Marking as read concerns messages that were open, not the whole conversation.
- The address of a message still works (`/m/7`), since notifications and bookmarks use it. It
  opens its conversation at this message.
- On phones and with the keyboard: `j` and `k` go through the list as before, `n` and `p`
  through the messages.

## Actions

- Archive, delete, move and mark as unread for an entry concern its messages **in this
  folder**, never the ones in Sent. The number is in the notice, and undo brings all of them
  back.
- What has arrived since the list was loaded is not touched. The browser sends ids, not the
  conversation.
- Deleting for good asks with the number of messages.

## Setting

- "Group messages into conversations" in the settings, on by default. Without it, everything
  is as it was.

## Out of scope

Grouping by subject, joining and splitting by hand, muting a conversation, conversations across
accounts, asking the server for threads (`THREAD`), showing conversations in notifications.

## New dependencies allowed

None.

## Tests

- Which messages belong together: complete and missing headers, wrong order, loops, a message
  that names itself, the same id twice, 1000 answers.
- Lists: paging while mail arrives, unread and flagged, own messages, search.
- Actions leave Sent alone, also with undo and with a message that arrived meanwhile.
- 100,000 messages for the lists. Migrating a cache of that size takes seconds, not minutes.
- GreenMail and Dovecot.
- Manual test in the browser in English and German, also at phone width. Mail from Gmail,
  Outlook and Apple Mail goes under "Not verified", if no real account is there.
