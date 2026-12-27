-- Radicale writes photos of vCard 4.0 in another way, which Scrinium did not read. Without a
-- birthday, a contact is brought into the index again at the next start.
UPDATE contacts SET birthday = NULL
WHERE has_photo = 0 AND object_id IN (SELECT id FROM dav_objects WHERE instr(data, '\;base64\,') > 0);
