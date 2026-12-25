-- Figures and days of an answer that stand in nothing the model was given, as a list of texts.
ALTER TABLE message ADD COLUMN doubts_json TEXT NOT NULL DEFAULT '[]';
