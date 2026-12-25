-- What a conversation may do on the web. Both go back to 0 when the person switches the globe off.
ALTER TABLE chat_session ADD COLUMN web_on INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chat_session ADD COLUMN web_after_files INTEGER NOT NULL DEFAULT 0; -- searching goes on without asking after files were read

-- Websites the person allowed in one conversation, exactly these names.
CREATE TABLE chat_site (
  session_id TEXT NOT NULL REFERENCES chat_session (id) ON DELETE CASCADE,
  host TEXT NOT NULL,
  PRIMARY KEY (session_id, host)
) STRICT;

-- Addresses that came from a search or from a page that was read. The model did not make them up.
CREATE TABLE chat_address (
  session_id TEXT NOT NULL REFERENCES chat_session (id) ON DELETE CASCADE,
  key TEXT NOT NULL, -- the same for all ways to write the address
  url TEXT NOT NULL,
  PRIMARY KEY (session_id, key)
) STRICT;

-- The pages that were read for an answer, as a list.
ALTER TABLE message ADD COLUMN sources_json TEXT NOT NULL DEFAULT '[]';

-- Changes of the person to the list of websites that comes with the app.
CREATE TABLE web_site (
  host TEXT PRIMARY KEY,
  subdomains INTEGER NOT NULL DEFAULT 0, -- 1: also the names below it
  state TEXT NOT NULL CHECK (state IN ('allowed', 'blocked', 'removed')), -- removed: it was on the list of the app
  added_at INTEGER NOT NULL
) STRICT;
