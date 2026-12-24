-- 0017: answering invitations.

-- An invitation names its event by UID, wherever the event is.
CREATE INDEX dav_objects_by_uid ON dav_objects (uid);

-- Where the user has put the last invitation.
ALTER TABLE users ADD COLUMN invitation_calendar INTEGER REFERENCES dav_collections (id) ON DELETE SET NULL;
