-- 0056: what is new gets into the search index once for each batch of messages, and not each message by itself.
--
-- The triggers did one after the other, and with a large index, SQLite has to put its parts together again each time: 728 MB were written
-- for a first sync of 20,000 messages. Now the code that adds messages and previews does it at the end of its transaction, see IndexAgain in
-- internal/mail/cache/queries, which makes it 110 MB. What goes still leaves the index by a trigger.
DROP TRIGGER message_search_insert;
DROP TRIGGER message_search_update;
