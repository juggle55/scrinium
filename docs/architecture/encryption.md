# Encrypted mail (OpenPGP)

How to use it, and what it does not protect, is in [encryption.md](../encryption.md).

- **The library** is `github.com/ProtonMail/go-crypto`, a fork of the one that Go has given up. Only `internal/mail/pgp` knows it.
- **On the server,** not in the browser: messages are parsed, sanitized, quoted and built there. In the browser, all of that would exist twice, next to a large
  library, and the server would still deliver the code that has the key. This is written where users make a key.
- **The private key** is stored with its own passphrase (the slowest derivation that the format knows), and sealed with the secret key on top (`pgp_keys.key_enc`).
  An open one is only in memory, for one session. It goes with the session, `sweep` finds those that ended on the command line, and a user can lock it. After a wrong
  passphrase, the next try waits a second, one after the other.
- **A backup** of the key needs a confirmation, like a new passkey: whoever has the file can try passphrases for as long as they want. So does deleting it.
- **New keys** are of version 4 with Curve25519, which GnuPG and Thunderbird read. Tests exchange keys and messages with GnuPG in both directions, if it is installed.

## Reading

- **`mime.Envelope`** says what is around a message. It counts only if it is around all of it. Otherwise someone could put an encrypted text of others between parts of their
  own, and get it back with an answer or a remote image (EFAIL). The one exception is what Exchange makes of such messages, with an empty text in front.
- **Nothing is used before the end:** whether something was changed is only known then. Messages without protection against changes are refused; the library does that.
- **`Service.Reveal`** returns a new message. The one in the memory of `internal/mail/sync` stays encrypted, since other sessions get the same one. Each session remembers
  the last message that it has opened, because the page asks for its images and attachments one by one.
- **Never stored:** previews of encrypted messages are empty, and the search asks the mail server, which finds nothing in them.
- **A signature is valid** only if its key is the one for the address in `From`. A right signature of someone else is said loudly, as is a wrong one.
- **The keys are those of who reads,** also in folders that others share.

## Writing

- **`mime.Seal`** puts a finished message into an envelope. Encrypting also signs, in one step, as RFC 3156 allows. The user's public key is attached, and the message is encrypted
  to the user as well, for the Sent folder.
- **When:** `Queue` builds the message, also if it goes out later, with the date of that time. `sealAgain` builds it anew for another time. The worker never builds one: if the
  message were missing, it fails instead of going out in another way than the user wanted. A draft that was changed in between is refused, too.
- **Keys are looked up before the transaction** in which the message is built, because there is only one connection to the database.
- **Copies of drafts** on the mail server are encrypted to the user alone, which needs no passphrase. Without a key, there is no copy, and the draft says so.
- **An answer** to something encrypted is encrypted. If the subject was, too, it has the one that everybody could see (`answerSubject`). Turning encryption off warns
  if the text quotes what was encrypted (`drafts.quotes_secret`).

## The keys of others

- **One for each address** (`pgp_others`), from a file, a message or the domain. Another key for a known address is a 409 with the code `keyChanged`, until the user wants to replace it.
  The key from a message is only taken for its sender, whatever else it claims.
- **The lookup** (`lookup.go`) is a Web Key Directory: `openpgpkey.<domain>`, then the domain itself. Only when the user asks for it, only to public addresses, and without redirects. Key servers
  are not asked: they would learn who writes to whom, and anyone can put anything there.
