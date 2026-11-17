package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ListChats devolve as conversas ativas, fixadas primeiro e mais recentes depois.
func (d *DB) ListChats(limit int) ([]Chat, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := d.sql.Query(`
		SELECT c.jid,
		       (SELECT COALESCE(NULLIF(full_name, ''), NULLIF(push_name, ''))
		        FROM contacts WHERE jid = c.jid OR lid = c.jid OR phone = c.jid LIMIT 1),
		       c.name,
		       c.kind, COALESCE(c.last_message_id, ''), c.last_message_at,
		       c.preview, c.preview_sender, c.preview_thumb, c.preview_from_me, c.preview_status,
		       c.unread_count, c.archived, c.pinned,
		       c.muted_until, c.draft, c.avatar_id, c.avatar_path
		FROM chats c
		WHERE c.archived = 0 AND c.last_message_at > 0
		ORDER BY c.pinned DESC, c.last_message_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("listar conversas: %w", err)
	}
	defer rows.Close()

	var chats []Chat
	for rows.Next() {
		var c Chat
		var archived, pinned int
		var contactName sql.NullString
		if err := rows.Scan(
			&c.JID, &contactName, &c.Name, &c.Kind, &c.LastMessageID, &c.LastMessageAt,
			&c.Preview, &c.PreviewSender, &c.PreviewThumb, &c.PreviewFromMe, &c.PreviewStatus,
			&c.UnreadCount, &archived, &pinned,
			&c.MutedUntil, &c.Draft, &c.AvatarID, &c.AvatarPath,
		); err != nil {
			return nil, fmt.Errorf("ler conversa: %w", err)
		}
		c.Archived = archived != 0
		c.Pinned = pinned != 0
		if c.Kind != "group" {
			c.Name = PreferName(contactName.String, c.Name)
		}
		chats = append(chats, c)
	}
	return chats, rows.Err()
}

// GetChat carrega uma conversa pelo JID.
func (d *DB) GetChat(jid string) (Chat, error) {
	var c Chat
	var archived, pinned int
	var contactName sql.NullString
	err := d.sql.QueryRow(`
		SELECT c.jid,
		       (SELECT COALESCE(NULLIF(full_name, ''), NULLIF(push_name, ''))
		        FROM contacts WHERE jid = c.jid OR lid = c.jid OR phone = c.jid LIMIT 1),
		       c.name,
		       c.kind, COALESCE(c.last_message_id, ''), c.last_message_at,
		       c.preview, c.preview_sender, c.preview_thumb, c.preview_from_me, c.preview_status,
		       c.unread_count, c.archived, c.pinned,
		       c.muted_until, c.draft, c.avatar_id, c.avatar_path
		FROM chats c
		WHERE c.jid = ?`, jid,
	).Scan(
		&c.JID, &contactName, &c.Name, &c.Kind, &c.LastMessageID, &c.LastMessageAt,
		&c.Preview, &c.PreviewSender, &c.PreviewThumb, &c.PreviewFromMe, &c.PreviewStatus,
		&c.UnreadCount, &archived, &pinned,
		&c.MutedUntil, &c.Draft, &c.AvatarID, &c.AvatarPath,
	)
	if err != nil {
		return Chat{}, err
	}
	c.Archived = archived != 0
	c.Pinned = pinned != 0
	if c.Kind != "group" {
		c.Name = PreferName(contactName.String, c.Name)
	}
	return c, nil
}

// UpsertChatHistory grava os metadados vindos do HistorySync. O unread_count
// do histórico é autoritativo.
func (d *DB) UpsertChatHistory(c Chat) error {
	pinned, archived := 0, 0
	if c.Pinned {
		pinned = 1
	}
	if c.Archived {
		archived = 1
	}
	_, err := d.sql.Exec(`
		INSERT INTO chats (
			jid, name, kind, last_message_at, unread_count, archived, pinned,
			muted_until, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE chats.name END,
			kind = excluded.kind,
			last_message_at = MAX(chats.last_message_at, excluded.last_message_at),
			unread_count = excluded.unread_count,
			archived = excluded.archived,
			pinned = excluded.pinned,
			muted_until = excluded.muted_until,
			updated_at = excluded.updated_at`,
		c.JID, c.Name, c.Kind, c.LastMessageAt, c.UnreadCount, archived, pinned,
		c.MutedUntil, time.Now().UnixMilli(),
	)
	if err != nil {
		return fmt.Errorf("gravar conversa %s: %w", c.JID, err)
	}
	return nil
}

// TouchChat atualiza a conversa a partir de uma mensagem.
// incrementUnread só deve ser true para mensagens recebidas fora da conversa aberta.
func (d *DB) TouchChat(m Message, incrementUnread bool, name string) error {
	inc := 0
	if incrementUnread {
		inc = 1
	}
	kind := "dm"
	if len(m.ChatJID) > 6 && m.ChatJID[len(m.ChatJID)-5:] == "@g.us" {
		kind = "group"
	}

	thumb := ""
	switch m.Kind {
	case "image", "video", "sticker", "document", "audio", "voice":
		_ = d.sql.QueryRow(
			`SELECT COALESCE(NULLIF(thumb_path, ''), NULLIF(path, ''), '')
			 FROM message_media WHERE message_id = ?`, m.ID,
		).Scan(&thumb)
	}

	sender := ""
	if kind == "group" && !m.FromMe {
		sender = m.SenderName
		if resolved, resolveErr := d.ContactDisplayName(m.SenderJID); resolveErr == nil && resolved != "" {
			sender = resolved
		}
		if !MeaningfulName(sender) {
			user := m.SenderJID
			if i := strings.IndexByte(user, '@'); i > 0 {
				user = user[:i]
			}
			if user != "" {
				sender = "~" + user
			}
		}
	}

	_, err := d.sql.Exec(`
		INSERT INTO chats (
			jid, name, kind, last_message_id, last_message_at, preview, preview_sender,
			preview_thumb, preview_from_me, preview_status, unread_count, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE chats.name END,
			last_message_id = CASE
				WHEN excluded.last_message_at >= chats.last_message_at
				THEN excluded.last_message_id ELSE chats.last_message_id END,
			last_message_at = MAX(chats.last_message_at, excluded.last_message_at),
			preview = CASE
				WHEN excluded.last_message_at >= chats.last_message_at
				THEN excluded.preview ELSE chats.preview END,
			preview_sender = CASE
				WHEN excluded.last_message_at >= chats.last_message_at
				THEN excluded.preview_sender ELSE chats.preview_sender END,
			preview_thumb = CASE
				WHEN excluded.last_message_at >= chats.last_message_at
				THEN excluded.preview_thumb ELSE chats.preview_thumb END,
			preview_from_me = CASE
				WHEN excluded.last_message_at >= chats.last_message_at
				THEN excluded.preview_from_me ELSE chats.preview_from_me END,
			preview_status = CASE
				WHEN excluded.last_message_at >= chats.last_message_at
				THEN excluded.preview_status ELSE chats.preview_status END,
			unread_count = chats.unread_count + excluded.unread_count,
			updated_at = excluded.updated_at`,
		m.ChatJID, name, kind, m.ID, m.Timestamp, m.Content(), sender, thumb,
		boolInt(m.FromMe), m.Status, inc, time.Now().UnixMilli(),
	)
	if err != nil {
		return fmt.Errorf("atualizar conversa %s: %w", m.ChatJID, err)
	}
	return nil
}

// SetChatRead zera o contador de não lidas.
func (d *DB) SetChatRead(jid string) error {
	_, err := d.sql.Exec(`UPDATE chats SET unread_count = 0 WHERE jid = ?`, jid)
	return err
}

// SetChatDraft guarda o rascunho de uma conversa.
func (d *DB) SetChatDraft(jid, draft string) error {
	_, err := d.sql.Exec(`UPDATE chats SET draft = ? WHERE jid = ?`, draft, jid)
	return err
}

// SetChatName atualiza o nome de uma conversa (ex.: assunto de grupo).
func (d *DB) SetChatName(jid, name string) error {
	if name == "" {
		return nil
	}
	_, err := d.sql.Exec(`UPDATE chats SET name = ? WHERE jid = ?`, name, jid)
	return err
}

// HasChat informa se a conversa já existe.
func (d *DB) HasChat(jid string) (bool, error) {
	var n int
	err := d.sql.QueryRow(`SELECT COUNT(1) FROM chats WHERE jid = ?`, jid).Scan(&n)
	return n > 0, err
}

// scanChat é usado por consultas pontuais no futuro.
func scanChat(row *sql.Row) (Chat, error) {
	var c Chat
	var archived, pinned int
	err := row.Scan(
		&c.JID, &c.Name, &c.Kind, &c.LastMessageID, &c.LastMessageAt,
		&c.Preview, &c.UnreadCount, &archived, &pinned, &c.MutedUntil, &c.Draft,
		&c.AvatarID, &c.AvatarPath,
	)
	c.Archived = archived != 0
	c.Pinned = pinned != 0
	return c, err
}

// SetChatPinned fixa/desfixa uma conversa.
func (d *DB) SetChatPinned(jid string, pinned bool) error {
	_, err := d.sql.Exec(`UPDATE chats SET pinned = ? WHERE jid = ?`, boolInt(pinned), jid)
	return err
}

// SetChatMuted agenda o silêncio até o timestamp (0 = desmutar).
func (d *DB) SetChatMuted(jid string, until int64) error {
	_, err := d.sql.Exec(`UPDATE chats SET muted_until = ? WHERE jid = ?`, until, jid)
	return err
}

// SetChatArchived arquiva/desarquiva uma conversa.
func (d *DB) SetChatArchived(jid string, archived bool) error {
	_, err := d.sql.Exec(`UPDATE chats SET archived = ? WHERE jid = ?`, boolInt(archived), jid)
	return err
}

// SetChatAvatar registra a foto de perfil da conversa.
func (d *DB) SetChatAvatar(jid, avatarID, path string) error {
	_, err := d.sql.Exec(`
		UPDATE chats SET avatar_id = ?, avatar_path = ?, avatar_updated_at = strftime('%s','now') * 1000
		WHERE jid = ?`, avatarID, path, jid)
	return err
}

// ContactAliasPairs devolve pares LID↔telefone conhecidos.
func (d *DB) ContactAliasPairs() ([][2]string, error) {
	rows, err := d.sql.Query(`
		SELECT DISTINCT lid, phone FROM contacts
		WHERE lid <> '' AND phone <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out [][2]string
	for rows.Next() {
		var lid, phone string
		if err := rows.Scan(&lid, &phone); err != nil {
			return nil, err
		}
		if lid != "" && phone != "" && lid != phone {
			out = append(out, [2]string{lid, phone})
		}
	}
	return out, rows.Err()
}

// MergeChats move mensagens de chats duplicados (mesma pessoa via LID/telefone)
// para o chat alvo e apaga as linhas extras.
func (d *DB) MergeChats(target string, others []string) error {
	if target == "" || len(others) == 0 {
		return nil
	}

	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var lastAt, mutedUntil int64
	var lastID, preview, previewSender, previewThumb, previewStatus, draft, name string
	var previewFromMe int
	var unread, pinned, archived int

	all := append([]string{target}, others...)
	args := make([]any, len(all))
	for i, jid := range all {
		args[i] = jid
	}
	rows, err := tx.Query(`
		SELECT jid, name, COALESCE(last_message_id, ''), last_message_at, preview, preview_sender,
		       preview_thumb, preview_from_me, preview_status, unread_count, archived, pinned, muted_until, draft
		FROM chats WHERE jid IN (`+placeholders(len(all))+`)`, args...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var jid, rowName, rowLastID, rowPreview, rowPreviewSender, rowPreviewThumb, rowPreviewStatus, rowDraft string
		var rowFromMe int
		var rowLastAt, rowMuted int64
		var rowUnread, rowArchived, rowPinned int
		if err := rows.Scan(&jid, &rowName, &rowLastID, &rowLastAt, &rowPreview,
			&rowPreviewSender, &rowPreviewThumb, &rowFromMe, &rowPreviewStatus, &rowUnread, &rowArchived, &rowPinned, &rowMuted, &rowDraft); err != nil {
			rows.Close()
			return err
		}
		if rowLastAt >= lastAt {
			lastAt = rowLastAt
			lastID = rowLastID
			preview = rowPreview
			previewSender = rowPreviewSender
			previewThumb = rowPreviewThumb
			previewFromMe = rowFromMe
			previewStatus = rowPreviewStatus
			if strings.TrimSpace(rowName) != "" {
				name = rowName
			}
		}
		unread += rowUnread
		if rowPinned != 0 {
			pinned = 1
		}
		if rowArchived != 0 {
			archived = 1
		}
		if rowMuted > mutedUntil {
			mutedUntil = rowMuted
		}
		if strings.TrimSpace(draft) == "" && strings.TrimSpace(rowDraft) != "" {
			draft = rowDraft
		}
	}
	rows.Close()

	for _, other := range others {
		if _, err := tx.Exec(`UPDATE OR IGNORE messages SET chat_jid = ? WHERE chat_jid = ?`, target, other); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM messages WHERE chat_jid = ?`, other); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM chats WHERE jid = ?`, other); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`
		UPDATE chats SET
			name = CASE WHEN name = '' THEN ? ELSE name END,
			last_message_id = ?,
			last_message_at = ?,
			preview = ?,
			preview_sender = ?,
			preview_thumb = ?,
			preview_from_me = ?,
			preview_status = ?,
			unread_count = ?,
			archived = ?,
			pinned = ?,
			muted_until = ?,
			draft = ?,
			updated_at = ?
		WHERE jid = ?`,
		name, lastID, lastAt, preview, previewSender, previewThumb, previewFromMe, previewStatus,
		unread, archived, pinned, mutedUntil, draft,
		time.Now().UnixMilli(), target,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// RenameChat move a conversa (e suas mensagens) para outro JID, quando não há
// conversa no destino. Mantém o vínculo LID→telefone unificado.
func (d *DB) RenameChat(oldJID, newJID string) error {
	if oldJID == "" || newJID == "" || oldJID == newJID {
		return nil
	}

	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`UPDATE OR IGNORE messages SET chat_jid = ? WHERE chat_jid = ?`, newJID, oldJID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM messages WHERE chat_jid = ?`, oldJID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE chats SET jid = ? WHERE jid = ?`, newJID, oldJID); err != nil {
		return err
	}
	return tx.Commit()
}
