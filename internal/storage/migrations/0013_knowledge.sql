-- Sets of documents that the person asks questions about.
CREATE TABLE knowledge_set (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  about TEXT NOT NULL DEFAULT '', -- what it is for, in the words of the person
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;

-- A document in a set. The original is only read; what was read of it is kept in pieces.
CREATE TABLE knowledge_source (
  id TEXT PRIMARY KEY,
  set_id TEXT NOT NULL REFERENCES knowledge_set (id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  path TEXT NOT NULL DEFAULT '', -- where the person chose it, for opening it again
  size INTEGER NOT NULL,
  sum TEXT NOT NULL CHECK (length(sum) = 64),
  error_code TEXT NOT NULL DEFAULT '', -- why it could not be read
  created_at INTEGER NOT NULL,
  UNIQUE (set_id, sum)
) STRICT;

CREATE TABLE knowledge_piece (
  id INTEGER PRIMARY KEY,
  source_id TEXT NOT NULL REFERENCES knowledge_source (id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  place TEXT NOT NULL DEFAULT '', -- the page and the heading where it stands
  text TEXT NOT NULL,
  UNIQUE (source_id, seq)
) STRICT;

-- The words of the pieces without accents. It only holds the index: rowid is the id of the piece.
CREATE VIRTUAL TABLE knowledge_words USING fts5 (words, content = '', contentless_delete = 1, tokenize = 'unicode61');

CREATE TRIGGER knowledge_piece_gone AFTER DELETE ON knowledge_piece BEGIN
  DELETE FROM knowledge_words WHERE rowid = old.id;
END;
