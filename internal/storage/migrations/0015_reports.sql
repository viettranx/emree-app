-- Report templates of the person: copies of one that comes with the app, and those from a file.
CREATE TABLE report_template (
  id TEXT PRIMARY KEY,
  source TEXT NOT NULL CHECK (source IN ('mine', 'imported')),
  name TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  base TEXT NOT NULL DEFAULT '',      -- the id of the template it was made from
  base_body TEXT NOT NULL DEFAULT '', -- how that one was then, to see when the app brings a newer one
  body TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
) STRICT;

-- What the columns of a file mean, as the person said. Only the names of roles and columns, never the cells.
CREATE TABLE report_columns (
  table_id TEXT NOT NULL, -- the table of a template
  headers TEXT NOT NULL,  -- a key made of the names of all columns
  roles_json TEXT NOT NULL,
  used_at INTEGER NOT NULL,
  PRIMARY KEY (table_id, headers)
) STRICT;
