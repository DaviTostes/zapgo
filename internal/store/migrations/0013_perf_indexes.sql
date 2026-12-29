-- Normaliza aliases vazios gravados por versões anteriores para NULL.
UPDATE contacts SET lid = NULL WHERE lid = '';
UPDATE contacts SET phone = NULL WHERE phone = '';

-- Substitui índices de aliases por índices parciais (ignora NULL/vazio).
DROP INDEX IF EXISTS idx_contacts_lid;
DROP INDEX IF EXISTS idx_contacts_phone;
CREATE INDEX IF NOT EXISTS idx_contacts_lid ON contacts (lid) WHERE lid IS NOT NULL AND lid <> '';
CREATE INDEX IF NOT EXISTS idx_contacts_phone ON contacts (phone) WHERE phone IS NOT NULL AND phone <> '';

-- Evita reindexação FTS5 em atualizações que não mudam o texto (recibos, read_local, enquetes, links).
DROP TRIGGER IF EXISTS messages_fts_au;
CREATE TRIGGER IF NOT EXISTS messages_fts_au AFTER UPDATE OF text, caption, chat_jid ON messages BEGIN
    DELETE FROM messages_fts WHERE rowid = old.rowid;
    INSERT INTO messages_fts (rowid, text, caption, chat_jid, message_id)
    VALUES (new.rowid, new.text, new.caption, new.chat_jid, new.id);
END;

-- Índices para eliminar varreduras completas em mensagens temporárias, figurinhas e previews.
CREATE INDEX IF NOT EXISTS idx_messages_ephemeral
    ON messages (ephemeral_expires_at)
    WHERE ephemeral_expires_at > 0;

CREATE INDEX IF NOT EXISTS idx_messages_stickers
    ON messages (ts DESC)
    WHERE kind = 'sticker' AND revoked = 0;

CREATE INDEX IF NOT EXISTS idx_chats_last_message
    ON chats (last_message_id)
    WHERE last_message_id IS NOT NULL AND last_message_id <> '';

CREATE INDEX IF NOT EXISTS idx_sticker_favorites_list
    ON sticker_favorites (favorite, updated_at DESC)
    WHERE favorite = 1;
