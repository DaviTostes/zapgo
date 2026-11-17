-- Campos extras usados a partir do M1.

ALTER TABLE messages ADD COLUMN sender_name TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN read_local INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_messages_unread
    ON messages (chat_jid, read_local, ts DESC);
