-- 0028: the theme of the interface, and light or dark.

-- The id of a file in web/src/themes. Empty is the default, and so is one that
-- no longer exists. Only the browser knows which there are.
ALTER TABLE users ADD COLUMN theme TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN color_mode TEXT NOT NULL DEFAULT 'system'; -- or light, dark
