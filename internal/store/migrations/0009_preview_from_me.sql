ALTER TABLE chats ADD COLUMN preview_from_me INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chats ADD COLUMN preview_status TEXT NOT NULL DEFAULT '';

UPDATE chats
SET preview_from_me = COALESCE(
        (SELECT m.from_me FROM messages m WHERE m.id = chats.last_message_id), 0),
    preview_status = COALESCE(
        (SELECT m.status FROM messages m WHERE m.id = chats.last_message_id), '')
WHERE last_message_id IS NOT NULL;

UPDATE chats
SET preview_sender = COALESCE(
        (SELECT COALESCE(NULLIF(c.full_name, ''), NULLIF(c.push_name, ''))
         FROM messages m
         JOIN contacts c ON c.jid = m.sender_jid OR c.lid = m.sender_jid OR c.phone = m.sender_jid
         WHERE m.id = chats.last_message_id AND m.from_me = 0
         LIMIT 1),
        '')
WHERE kind = 'group' AND preview_sender = '' AND last_message_id IS NOT NULL;
