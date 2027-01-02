# Search (M2)

**Subject, people and snippet** are searched in SQLite while the user types:

- The FTS5 table `message_search` indexes the message cache. It uses trigrams,
  so that parts of words match, which matters for German compounds. It takes
  about 50 MB for 100,000 messages (22 MB with whole words) and holds no copy of
  the texts.
- **What is new gets there once for each batch:** `Store.Save`, `Store.Move`, `Store.AddPreviews` and `Store.SetSnippet` tell
  the index at the end of their transaction (`IndexAfter`, `IndexAgain`). Until 0056, triggers did it for each message.
  With a large index, SQLite then puts its parts together all the time: a first sync of 20,000 messages
  wrote 728 MB, and writes 109 MB now. `TestWhoTellsTheIndex` finds code that forgets it.
- **What is deleted** leaves it by a trigger. `INSERT OR REPLACE` only tells it which rows it removed with
  `recursive_triggers`, which is on for every connection. Flags are not part of
  the index and changing them does not touch it. The index adds about 0.4
  seconds to storing 20,000 messages.
- **One query:** collect the ids the index finds, then walk through the messages
  by date until the page is full. Asking the index about each message instead
  took 20 seconds for rare words.
- **Speed** with 100,000 messages: up to 45 ms for words of three or more
  characters. Shorter ones are not in the index and use `LIKE`, which takes
  about 120 ms if nothing matches and only ignores accents in longer words.
  Filters alone take about 90 ms if nothing matches. Measure again with
  `go test ./internal/mail/cache -run '^$' -bench Search -benchtime 10x`.
- **Filters above a list** (unread, starred, with attachments) are searches in that folder or
  view (`view`, `accountId`), at most 29 ms with 100,000 messages.
- **API:** `POST /api/v1/search`. `keep` names messages that stay in the
  results although they do not match: reading a message must not remove it from
  a search for unread ones, and hits in message texts come in this way.
- **Search terms** are neither logged nor part of any URL. The browser keeps
  them in its history state, for going back and reloading.

**The latest messages with a contact** (M11, `cache/exchanged.go`, `GET /api/v1/contacts/{id}/messages`) are
the five newest from one of the contact's addresses, or to one (To and Cc), in all folders of the enabled
accounts except junk, trash and drafts.

- **The index finds candidates, the comparison decides.** `message_search` also finds `joanna@example.org` for
  `anna@example.org`, so the whole address is compared with `from_addr`, `to_json` and `cc_json`, regardless
  of case. As in the search, SQLite walks through the messages by date until there are enough.
- **Copies count once,** by their `Message-ID`, also in two accounts. The one in an inbox opens.
- **Sent** means that it lies in a Sent folder, or is from an address of the user.
- **Whose:** `internal/access` is asked about the contact, and the mail is always that of the user who asks.
  That stays so when contacts are shared (M12).
- **Speed** with 100,000 messages: 7 ms for an address that never occurs, 42 ms for one in every fifth message,
  83 ms for one in every message, and 103 ms if 20,000 others only look similar. Measure again with
  `go test ./internal/mail/cache -run '^$' -bench Exchanged -benchtime 20x`.

**Contacts and events** (M5) are searched on the same page, with requests of their own
(`POST /api/v1/search/contacts` and `/calendar`), so that a slow one holds up no other.
Hidden calendars and address books are left out.

- **Index:** `contact_search` and `event_search` use trigrams, too, but keep their texts,
  because words of one and two characters need `LIKE`. Go fills them in the transaction
  that stores an object, and triggers clean up. Objects from before the index are brought
  in at startup by a goroutine, one per transaction (`davstore/index.go`).
- **The language** is that of mail (`internal/search`). With a filter that only makes
  sense for messages, or without a word to look for, contacts and events are left out.
  `before:` and `after:` also apply to events.
- **Phone numbers:** neighbouring words of digits and signs are compared as one number,
  without zeros at the start. `0170 1` finds `+49 170 1…`.
- **A series is one result** with its next date, or its last one if it is over. If only an
  occurrence that was changed on its own has the words, the result is this one.
- **Order:** contacts with the words in their name come first. Events from today on come
  first, the nearest first, then what is over, the latest first. Only events that may get
  into the 200 results are read and calculated.
- **Speed:** at most 9 ms with 5000 contacts and 30 ms with 10,000 events, 1000 of them
  series without an end. Measure again with
  `go test ./internal/contacts ./internal/calendar -run '^$' -bench Search -benchtime 10x`.

**Message texts** are searched by the mail servers with `UID SEARCH`, only when
the user asks for it. They are not indexed in SQLite: that would mean
downloading all mail once and keeping an index of nearly half the size of the
texts. Even without the texts themselves, it would hold the words of every
message.

- **One command per word**, only for the text. A message matches if each word is
  in its text (says the server) or in its subject, people or snippet (says the
  cache). In a single command, a word in the subject would have to match by the
  rules of the server, and "nummer invoice" would miss an invoice with the
  subject "Versicherungsnummer". Servers without an index of their own read the
  mail once per word.
- **Filters** are checked in the cache. Dates are sent along, a day or two
  wider, because IMAP ignores time zones.
- **Connections:** one per account for the duration of the search, so there are
  up to four per account. Accounts are searched in parallel, folders one after
  another, inboxes first. A folder may take 60 seconds, then the search of this
  account ends with an error.
- **One search per user:** a new one ends the old one and waits until its
  connections are closed. Closing the request, changing the account and shutting
  down end a search, too.
- **API:** `POST /api/v1/search/texts` streams one JSON object per line: first
  the accounts, then ids of hits and the end of each account. The browser passes
  the ids to `POST /api/v1/search` as `keep`. So hits are sorted, paged, updated
  and handled like all other results. The limit is 1000 hits.
- **Dovecot** builds its index during the first search and refuses the search if
  that takes too long. It goes on building, so trying again later helps.
