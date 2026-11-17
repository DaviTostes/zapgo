-- Metadados de mídia (M2).

ALTER TABLE message_media ADD COLUMN media_type TEXT NOT NULL DEFAULT '';
ALTER TABLE message_media ADD COLUMN waveform BLOB;
ALTER TABLE message_media ADD COLUMN title TEXT NOT NULL DEFAULT '';
ALTER TABLE message_media ADD COLUMN is_animated INTEGER NOT NULL DEFAULT 0;
