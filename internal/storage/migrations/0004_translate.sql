-- Finished translations of single paragraphs. input_hash covers the text, the languages, the glossary terms sent with it, the model and the prompt version.
CREATE TABLE step_cache (
  input_hash TEXT PRIMARY KEY CHECK (length(input_hash) = 64),
  output_json TEXT NOT NULL,
  plain INTEGER NOT NULL DEFAULT 0 CHECK (plain IN (0, 1)), -- 1: the formatting inside the paragraph was lost
  model_id TEXT NOT NULL,
  created_at INTEGER NOT NULL
) STRICT;

-- An empty source_lang means any language.
CREATE TABLE glossary_term (
  id INTEGER PRIMARY KEY,
  source_lang TEXT NOT NULL DEFAULT '',
  target_lang TEXT NOT NULL,
  source TEXT NOT NULL CHECK (source <> ''),
  target TEXT NOT NULL,
  do_not_translate INTEGER NOT NULL DEFAULT 0 CHECK (do_not_translate IN (0, 1)),
  updated_at INTEGER NOT NULL,
  CHECK (do_not_translate = 1 OR target <> ''),
  UNIQUE (source_lang, target_lang, source)
) STRICT;

-- Why a step has no result, as codes separated by commas.
ALTER TABLE run_step ADD COLUMN error_code TEXT NOT NULL DEFAULT '';
