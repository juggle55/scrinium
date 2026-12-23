-- 0012: languages.

-- Empty means the language of the browser. Go checks the value, so that a new
-- language needs no migration.
ALTER TABLE users ADD COLUMN language TEXT NOT NULL DEFAULT '';

-- What went wrong as a phrase.Text in JSON, so that it can be translated. The
-- old column is only read where this one is empty: in messages from before.
ALTER TABLE outbox ADD COLUMN error_text TEXT NOT NULL DEFAULT '';
