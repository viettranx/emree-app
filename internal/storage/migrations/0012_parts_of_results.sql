-- Finished parts of a result that is still being made, such as the lines of a long recording. They outlive the app being closed, and go away with the finished result or with the run.
CREATE TABLE node_work (
  input_hash TEXT NOT NULL CHECK (length(input_hash) = 64),
  try INTEGER NOT NULL CHECK (try > 0), -- the number that the result will get
  run_id TEXT NOT NULL REFERENCES run (id) ON DELETE CASCADE, -- the run that worked on it last
  PRIMARY KEY (input_hash, try)
) STRICT;
CREATE INDEX node_work_run ON node_work (run_id);

CREATE TABLE node_part (
  input_hash TEXT NOT NULL,
  try INTEGER NOT NULL,
  seq INTEGER NOT NULL,
  part_json TEXT NOT NULL,
  PRIMARY KEY (input_hash, try, seq),
  FOREIGN KEY (input_hash, try) REFERENCES node_work (input_hash, try) ON DELETE CASCADE
) STRICT;

-- The files that a stored result names, so that it is quick to see which ones are still needed.
CREATE TABLE result_file (
  file TEXT NOT NULL CHECK (length(file) = 64),
  input_hash TEXT NOT NULL,
  try INTEGER NOT NULL,
  PRIMARY KEY (file, input_hash, try),
  FOREIGN KEY (input_hash, try) REFERENCES node_result (input_hash, try) ON DELETE CASCADE
) STRICT;
CREATE INDEX result_file_result ON result_file (input_hash, try);

INSERT OR IGNORE INTO result_file (file, input_hash, try)
SELECT id, input_hash, try FROM (
  SELECT json_extract(n.outputs_json, t.path || '.data.id') AS id, n.input_hash, n.try
  FROM node_result n, json_tree(n.outputs_json) t
  WHERE n.outputs_json IS NOT NULL AND t.key = 'kind' AND t.atom = 'file'
) WHERE typeof(id) = 'text' AND length(id) = 64 AND id NOT GLOB '*[^0-9a-f]*';
