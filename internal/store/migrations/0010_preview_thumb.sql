ALTER TABLE chats ADD COLUMN preview_thumb TEXT NOT NULL DEFAULT '';

UPDATE chats
SET preview_thumb = COALESCE(
        (SELECT COALESCE(NULLIF(mm.thumb_path, ''), NULLIF(mm.path, ''))
         FROM message_media mm WHERE mm.message_id = chats.last_message_id),
        '')
WHERE last_message_id IS NOT NULL;
