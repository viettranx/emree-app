CREATE TABLE settings (
  key TEXT PRIMARY KEY,
  value_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE folder_grant (
  id TEXT PRIMARY KEY,
  path TEXT NOT NULL,
  bookmark BLOB,
  volume_id TEXT NOT NULL,
  folder_id TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('read', 'read_write')),
  state TEXT NOT NULL CHECK (state IN ('ok', 'unavailable', 'revoked')),
  granted_at INTEGER NOT NULL,
  revoked_at INTEGER
) STRICT;
CREATE UNIQUE INDEX folder_grant_active_path ON folder_grant (path) WHERE state <> 'revoked';

CREATE TABLE net_ledger (
  id INTEGER PRIMARY KEY,
  at INTEGER NOT NULL,
  purpose TEXT NOT NULL,
  host TEXT NOT NULL,
  bytes_out INTEGER NOT NULL DEFAULT 0,
  bytes_in INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL
) STRICT;
CREATE INDEX net_ledger_at ON net_ledger (at);

CREATE TABLE run (
  id TEXT PRIMARY KEY,
  job_id TEXT NOT NULL,
  origin TEXT NOT NULL CHECK (origin IN ('ui', 'lan', 'agent')),
  lan_app_id TEXT,
  state TEXT NOT NULL CHECK (state IN ('queued', 'running', 'paused', 'interrupted', 'waiting_confirm', 'done', 'failed', 'cancelled')),
  options_json TEXT NOT NULL DEFAULT '{}',
  input_refs_json TEXT NOT NULL DEFAULT '[]',
  progress REAL NOT NULL DEFAULT 0,
  estimate_s INTEGER,
  error_code TEXT,
  created_at INTEGER NOT NULL,
  started_at INTEGER,
  finished_at INTEGER
) STRICT;

CREATE TABLE run_step (
  run_id TEXT NOT NULL REFERENCES run (id) ON DELETE CASCADE,
  seq INTEGER NOT NULL,
  kind TEXT NOT NULL,
  input_hash TEXT NOT NULL,
  state TEXT NOT NULL,
  output_ref TEXT,
  attempts INTEGER NOT NULL DEFAULT 0,
  model_id TEXT,
  duration_ms INTEGER,
  PRIMARY KEY (run_id, seq)
) STRICT;

CREATE TABLE artifact (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES run (id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  path TEXT NOT NULL,
  size INTEGER NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;
