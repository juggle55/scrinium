# Encrypted mail

Scrinium reads and writes mail with OpenPGP, as Thunderbird and GnuPG do. Then only the people you write to can read the text and the attachments,
and not the mail providers on the way.

- [Your key](#your-key)
- [Reading](#reading)
- [Writing](#writing)
- [Keys of others](#keys-of-others)
- [What it protects, and what not](#what-it-protects-and-what-not)

## Your key

Make one in the settings under "Encryption", or bring one from another program. It needs a passphrase of at least 12 characters, which should not be
your password for Scrinium. The server needs a [secret key](install.md), too.

**Download a backup right away.** Nobody can reset the passphrase, and without the key, encrypted mail can never be read again. The backup is a file that
the passphrase protects; Thunderbird and GnuPG can read it. A [backup of Scrinium](backup.md) has the key as well.

If GnuPG says "Bad passphrase" after you have imported the key, although the passphrase is right, look at the last line of `gpg --version | head -2`. With libgcrypt 1.12.0, which
Ubuntu 26.04 has, GnuPG [often cannot use imported keys](https://dev.gnupg.org/T8094), whichever program has made them. Version 1.12.1 can.

You enter the passphrase once for each login. The key stays open until you log out or lock it in the settings, and after a restart of Scrinium you enter
it again.

One key can have several of your addresses. Everyone who gets it sees all of them, so make separate ones if your work should not know your private address.

## Reading

An encrypted message shows a line with "Unlock". Attachments, answers and forwards work as usual then. Remote images are never loaded without asking.

The line also says what is known about the signature:

| | |
|-|-|
| Valid, and compared | You have compared the key with this person |
| Valid | The key is the one you have for this address, but you have not compared it |
| Unknown | You do not have the key that has signed it |
| By someone else, or wrong | Be careful: ask the person in another way |

## Writing

Once you have a key, the form has "Encrypt" and "Sign". Answers to encrypted mail start with both. Everybody needs a key: the form says for whom one is missing.
Your public key goes with each such message, so that others can answer encrypted.

Messages that go out later are encrypted when you send them, so you do not have to be there. If you choose another time, Scrinium may ask for the passphrase again.

## Keys of others

- **From their mail:** if a message has the key of its sender, Scrinium offers to take it.
- **From their domain:** "Search" asks the domain of the address, and no other service. Some providers publish the keys of their users there.
- **From a file or text.**

If someone already has another key, Scrinium asks before it is replaced: people get new keys, but someone else could have sent it, too. To be sure, compare
the fingerprint on the phone or when you meet, and tick "Fingerprint compared".

## What it protects, and what not

- **Your mail provider and a stolen backup** do not get to the text, as long as the passphrase is good.
- **Whoever controls the running server** can: the key is there while it is open. If that is not you, use a program on your own computer instead.
- **The subject, the addresses and the time** are never encrypted.
- **Drafts** are encrypted on the mail server, if "Encrypt" is on. If a draft was stored there before that, the server has had it. In the database of
  Scrinium, drafts can be read, as always.
  Once a message is sent, its draft is deleted, but its text can stay in an unused part of the database file for a while. It is in no backup that
  Scrinium makes.
- **The search and the previews** do not know what is in encrypted mail, because Scrinium never stores that.
- **Blind copies** do not work with encrypted mail: the message would show how many there are.
- **What others share with you** can only be read if it was encrypted to your key, too.
- **S/MIME** is not supported. Neither are signatures inside of the text, which some old programs make; they show as text.
