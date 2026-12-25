-- What an assistant may do in the folders the person allowed. Every change of a file is still confirmed one by one.
ALTER TABLE bot ADD COLUMN access TEXT NOT NULL DEFAULT 'write' CHECK (access IN ('none', 'read', 'write'));
-- The folders it may use, as a list of grants. An empty list means all of them.
ALTER TABLE bot ADD COLUMN folders_json TEXT NOT NULL DEFAULT '[]';
-- What was done with tools for an answer, in order.
ALTER TABLE message ADD COLUMN steps_json TEXT NOT NULL DEFAULT '[]';
