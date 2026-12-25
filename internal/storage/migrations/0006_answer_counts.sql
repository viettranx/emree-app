-- What the engine measured for an answer. 0 means unknown, as for answers from before or ones that were stopped.
ALTER TABLE message ADD COLUMN tokens_in INTEGER NOT NULL DEFAULT 0;
ALTER TABLE message ADD COLUMN tokens_out INTEGER NOT NULL DEFAULT 0;
ALTER TABLE message ADD COLUMN tokens_per_s REAL NOT NULL DEFAULT 0;
