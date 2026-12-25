-- Outfits of a shop and the pictures of a made-up model who wears them.
CREATE TABLE fashion_place (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  file TEXT NOT NULL, -- in the data folder
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE fashion_look (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  outfit TEXT NOT NULL, -- the photo of the shop, in the data folder
  place TEXT NOT NULL,  -- one that comes with the app, or the id of a fashion_place
  state TEXT NOT NULL CHECK (state IN ('ready', 'queued', 'running', 'done', 'failed')),
  error_code TEXT NOT NULL DEFAULT '',
  picture TEXT NOT NULL DEFAULT '', -- the picture in use
  newer TEXT NOT NULL DEFAULT '',   -- one made again, until the person chooses
  approved INTEGER NOT NULL DEFAULT 0,
  wish_json TEXT NOT NULL DEFAULT '{}', -- what to do better in the next picture
  created_at INTEGER NOT NULL
) STRICT;

-- One silent clip of an approved picture. A clip made again is another row, so nothing is replaced.
CREATE TABLE fashion_clip (
  id TEXT PRIMARY KEY,
  look TEXT NOT NULL REFERENCES fashion_look (id) ON DELETE CASCADE,
  picture TEXT NOT NULL, -- the first frame: what fashion_look.picture was then
  motion TEXT NOT NULL,
  words TEXT NOT NULL DEFAULT '', -- the motion as the person described it, in English
  state TEXT NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed')),
  error_code TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL
) STRICT;
