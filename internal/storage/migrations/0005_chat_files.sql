-- Files the person gave with a message. The text is a copy, so an old conversation still works when the file is gone.
CREATE TABLE message_file (
  session_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  n INTEGER NOT NULL,
  name TEXT NOT NULL,
  path TEXT NOT NULL,
  size INTEGER NOT NULL,
  text TEXT NOT NULL,
  PRIMARY KEY (session_id, seq, n),
  FOREIGN KEY (session_id, seq) REFERENCES message (session_id, seq) ON DELETE CASCADE
) STRICT;
