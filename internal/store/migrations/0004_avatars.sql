-- Fotos de contato/grupo na lista de conversas (M6).

ALTER TABLE chats ADD COLUMN avatar_id TEXT NOT NULL DEFAULT '';
ALTER TABLE chats ADD COLUMN avatar_path TEXT NOT NULL DEFAULT '';
ALTER TABLE chats ADD COLUMN avatar_updated_at INTEGER NOT NULL DEFAULT 0;
