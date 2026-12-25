CREATE TABLE catalogue_state (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  serial INTEGER NOT NULL CHECK (serial > 0),
  list BLOB NOT NULL,
  signature BLOB NOT NULL,
  accepted_at INTEGER NOT NULL
) STRICT;

-- One row per file. path is relative to the models folder, so that the folder can move. Two models may share a path.
CREATE TABLE installed_model (
  model_id TEXT NOT NULL,
  file TEXT NOT NULL,
  path TEXT NOT NULL,
  sha256 TEXT NOT NULL CHECK (length(sha256) = 64),
  size INTEGER NOT NULL CHECK (size > 0),
  installed_at INTEGER NOT NULL,
  source TEXT NOT NULL CHECK (source IN ('download', 'import')),
  PRIMARY KEY (model_id, file)
) STRICT;
CREATE INDEX installed_model_sha256 ON installed_model (sha256);

-- Files that are not complete yet. target is the model. A finished file moves to installed_model.
CREATE TABLE download (
  id INTEGER PRIMARY KEY,
  target TEXT NOT NULL,
  file TEXT NOT NULL,
  sha256 TEXT NOT NULL CHECK (length(sha256) = 64),
  url TEXT NOT NULL DEFAULT '',
  validator TEXT NOT NULL DEFAULT '',
  bad_url TEXT NOT NULL DEFAULT '',
  bytes_done INTEGER NOT NULL DEFAULT 0,
  bytes_total INTEGER NOT NULL CHECK (bytes_total > 0),
  state TEXT NOT NULL CHECK (state IN ('queued', 'running', 'waiting', 'checking', 'paused', 'failed')),
  error TEXT NOT NULL DEFAULT '',
  attempts INTEGER NOT NULL DEFAULT 0,
  UNIQUE (target, file)
) STRICT;

-- What was seen when a model really ran on this machine. device and engine tell whether a row still holds after a new driver or app version.
CREATE TABLE model_run (
  model_id TEXT NOT NULL,
  place TEXT NOT NULL CHECK (place IN ('gpu', 'cpu')),
  device TEXT NOT NULL,
  engine TEXT NOT NULL,
  window INTEGER NOT NULL CHECK (window > 0),
  read_tps REAL NOT NULL DEFAULT 0,
  output_tps REAL NOT NULL DEFAULT 0,
  -- The last time this window did not fit in memory; 0 when it did.
  failed_at INTEGER NOT NULL DEFAULT 0,
  measured_at INTEGER NOT NULL,
  PRIMARY KEY (model_id, place, device, engine, window)
) STRICT;
