-- 0012: languages.

-- Empty means the language of the browser.
ALTER TABLE users ADD COLUMN language TEXT NOT NULL DEFAULT '' CHECK (language IN ('', 'en', 'de'));

-- What went wrong as a phrase.Text in JSON, so that it can be translated. The
-- old column is only read where this one is empty: in messages from before.
ALTER TABLE outbox ADD COLUMN error_text TEXT NOT NULL DEFAULT '';
