CREATE TABLE chat_session (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;
CREATE INDEX chat_session_updated ON chat_session (updated_at);

CREATE TABLE message (
  session_id TEXT NOT NULL REFERENCES chat_session (id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
  state TEXT NOT NULL CHECK (state IN ('writing', 'done', 'stopped', 'cut', 'failed')),
  text TEXT NOT NULL,
  thinking TEXT NOT NULL DEFAULT '',
  error_code TEXT NOT NULL DEFAULT '',
  model_id TEXT NOT NULL DEFAULT '',
  -- The first message that the model still saw for this answer. Older ones stay on screen only.
  seen_from INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  PRIMARY KEY (session_id, seq)
) STRICT;
