-- A picture that belongs to a message, already made small. NULL for a document.
ALTER TABLE message_file ADD COLUMN picture BLOB;
