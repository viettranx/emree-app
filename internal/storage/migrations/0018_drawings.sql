-- Pictures made from words, or from other pictures and words.
CREATE TABLE drawing (
  id TEXT PRIMARY KEY, -- also the name of the picture once it is done
  batch TEXT NOT NULL, -- the same for pictures that were asked for together
  kind TEXT NOT NULL CHECK (kind IN ('make', 'edit')),
  words TEXT NOT NULL,   -- as the person wrote them
  english TEXT NOT NULL, -- as the model gets them
  width INTEGER NOT NULL,
  height INTEGER NOT NULL,
  inputs INTEGER NOT NULL DEFAULT 0, -- how many pictures it is made of; each is kept with it
  state TEXT NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed')),
  error_code TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
) STRICT;

-- The photos chosen for the next edit.
CREATE TABLE drawing_photo (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  made INTEGER NOT NULL, -- 1: this app made it
  created_at INTEGER NOT NULL
) STRICT;
