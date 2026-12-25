CREATE TABLE workflow (
  id TEXT PRIMARY KEY,
  source TEXT NOT NULL CHECK (source IN ('builtin', 'mine', 'imported')),
  name TEXT NOT NULL,
  head_rev INTEGER NOT NULL CHECK (head_rev > 0),
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;

CREATE TABLE workflow_rev (
  workflow_id TEXT NOT NULL REFERENCES workflow (id) ON DELETE CASCADE,
  rev INTEGER NOT NULL,
  graph_json TEXT NOT NULL,
  sha256 TEXT NOT NULL,
  saved_at INTEGER NOT NULL,
  PRIMARY KEY (workflow_id, rev)
) STRICT;

-- Only runs of a workflow have these. What the person filled in is in options_json.
ALTER TABLE run ADD COLUMN workflow_id TEXT REFERENCES workflow (id);
ALTER TABLE run ADD COLUMN workflow_rev INTEGER;
CREATE INDEX run_workflow ON run (workflow_id) WHERE workflow_id IS NOT NULL;

-- items is empty for a node that ran once, and the length of the list for one that ran for each thing in it.
CREATE TABLE run_node (
  run_id TEXT NOT NULL REFERENCES run (id) ON DELETE CASCADE,
  node_id TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('waiting', 'running', 'asking', 'done', 'cached', 'pinned', 'failed', 'skipped', 'off', 'bypassed')),
  reason TEXT NOT NULL DEFAULT '',
  items INTEGER,
  done INTEGER NOT NULL DEFAULT 0,
  failed INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (run_id, node_id)
) STRICT;

CREATE TABLE run_item (
  run_id TEXT NOT NULL,
  node_id TEXT NOT NULL,
  item INTEGER NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('asking', 'done', 'failed', 'skipped')),
  input_hash TEXT NOT NULL DEFAULT '',
  try INTEGER NOT NULL DEFAULT 0,
  attempts INTEGER NOT NULL DEFAULT 0,
  error_json TEXT NOT NULL DEFAULT '', -- why it failed, or the reason why it was skipped
  duration_ms INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (run_id, node_id, item),
  FOREIGN KEY (run_id, node_id) REFERENCES run_node (run_id, node_id) ON DELETE CASCADE
) STRICT;
CREATE INDEX run_item_hash ON run_item (input_hash, try);

-- Questions to the person. They outlive the app being closed.
CREATE TABLE run_ask (
  run_id TEXT NOT NULL REFERENCES run (id) ON DELETE CASCADE,
  node_id TEXT NOT NULL,
  item INTEGER NOT NULL,
  input_hash TEXT NOT NULL,
  ask_json TEXT NOT NULL,
  answer_json TEXT,
  asked_at INTEGER NOT NULL,
  due_at INTEGER,
  PRIMARY KEY (run_id, node_id, item)
) STRICT;

-- Results that any later run can use again. input_hash covers the kind of node, its version, its settings and what went in. A higher try is a later result for the same input.
-- Large results are files, named by their content.
CREATE TABLE node_result (
  input_hash TEXT NOT NULL CHECK (length(input_hash) = 64),
  try INTEGER NOT NULL CHECK (try > 0),
  kept INTEGER NOT NULL DEFAULT 0 CHECK (kept IN (0, 1)), -- 1: a decision of the person, never removed to make room
  bytes INTEGER NOT NULL,
  created_at INTEGER NOT NULL,
  last_used_at INTEGER NOT NULL,
  file TEXT CHECK (length(file) = 64),
  outputs_json TEXT,
  PRIMARY KEY (input_hash, try),
  CHECK ((file IS NULL) <> (outputs_json IS NULL))
) STRICT;
CREATE INDEX node_result_use ON node_result (last_used_at, bytes);
CREATE INDEX node_result_file ON node_result (file) WHERE file IS NOT NULL;

CREATE TABLE node_pin (
  workflow_id TEXT NOT NULL REFERENCES workflow (id) ON DELETE CASCADE,
  node_id TEXT NOT NULL,
  node_type TEXT NOT NULL,
  pinned_at INTEGER NOT NULL,
  file TEXT CHECK (length(file) = 64),
  outputs_json TEXT,
  PRIMARY KEY (workflow_id, node_id),
  CHECK ((file IS NULL) <> (outputs_json IS NULL))
) STRICT;
