-- A text that was read aloud, sentence by sentence.
CREATE TABLE reading (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL, -- the first words or the name of the file; names what is saved
  voice TEXT NOT NULL,
  speed REAL NOT NULL, -- 1 is as spoken
  gap INTEGER NOT NULL, -- milliseconds between paragraphs
  state TEXT NOT NULL CHECK (state IN ('running', 'done', 'stopped', 'failed')),
  error_code TEXT NOT NULL DEFAULT '',
  saved INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE reading_line (
  reading TEXT NOT NULL REFERENCES reading (id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  opens INTEGER NOT NULL, -- 1: the first of a paragraph
  text TEXT NOT NULL,
  say TEXT NOT NULL DEFAULT '', -- what to say in place of text, when the person wrote that down
  state TEXT NOT NULL CHECK (state IN ('waiting', 'read', 'heard', 'failed')), -- heard: listened to once more
  doubt INTEGER NOT NULL DEFAULT 0, -- 1: it sounded like something else
  take INTEGER NOT NULL DEFAULT 0, -- counts the times it was read, and names the file
  ms INTEGER NOT NULL DEFAULT 0, -- as spoken, whatever the speed
  PRIMARY KEY (reading, seq)
) STRICT;
