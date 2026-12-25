-- Recordings that are written down. "ready" is a chosen recording that was not started yet.
CREATE TABLE transcript (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('ready', 'queued', 'running', 'paused', 'interrupted', 'done', 'failed')),
  error_code TEXT NOT NULL DEFAULT '',
  language TEXT NOT NULL DEFAULT '', -- empty: the model finds out
  words_json TEXT NOT NULL DEFAULT '[]',
  model_id TEXT NOT NULL DEFAULT '',
  length_ms INTEGER NOT NULL,
  done_ms INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE transcript_line (
  transcript_id TEXT NOT NULL REFERENCES transcript (id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  start_ms INTEGER NOT NULL,
  end_ms INTEGER NOT NULL,
  heard TEXT NOT NULL,  -- what the model wrote
  edited TEXT,          -- what the person made of it
  doubt TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (transcript_id, seq)
) STRICT;
