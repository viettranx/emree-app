-- An assistant the person can talk to. The one that comes with the app has the id 'assistant'.
CREATE TABLE bot (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  avatar TEXT NOT NULL,
  about TEXT NOT NULL,
  -- How it calls itself and the person. Empty means that it follows the person.
  calls_self TEXT NOT NULL,
  calls_you TEXT NOT NULL,
  soul TEXT NOT NULL,
  template_id TEXT NOT NULL,
  model_id TEXT NOT NULL, -- empty means the model of the chat
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;

-- Templates the person wrote, and their changes to those that come with the app.
CREATE TABLE bot_template (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  purpose TEXT NOT NULL,
  avatar TEXT NOT NULL,
  about TEXT NOT NULL,
  calls_self TEXT NOT NULL,
  calls_you TEXT NOT NULL,
  soul TEXT NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;

ALTER TABLE chat_session ADD COLUMN bot_id TEXT NOT NULL DEFAULT 'assistant';
CREATE INDEX chat_session_bot ON chat_session (bot_id);
