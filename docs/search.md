# Searching

Press `/` and type. Subjects, people and the first lines of messages you have
opened are searched at once, and parts of words are enough. The empty search page
lists the filters.

Press Enter to search message texts, too. Scrinium does not store them, so each
mail server searches its own messages, by its own rules:

| | Dovecot 2.4.5 | GreenMail 2.1.18 |
|---|---|---|
| "nummer" finds "Versicherungsnummer" | no, only beginnings of words | yes |
| "muller" finds "Müller" | no | no |
| Matches inside HTML tags | no | yes |
| Finds a word split by a tag (`Rech<b>nung</b>`) | no | no |

The first search on a server can take long, because some build an index then. If
a server does not answer in time, try again later.
