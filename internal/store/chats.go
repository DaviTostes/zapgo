package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

func chatKindForJID(jid string) string {
	switch {
	case strings.HasSuffix(jid, "@g.us"):
		return "group"
	case strings.HasSuffix(jid, "@newsletter"):
		return "newsletter"
	default:
		return "dm"
	}
}

const chatSelectColumns = `
		SELECT c.jid,
		       CASE WHEN c.kind <> 'group' THEN (
		           SELECT ` + contactDisplaySelect + `
		           FROM contacts
		           WHERE (jid = c.jid OR lid = c.jid OR phone = c.jid)
		             AND ` + contactDisplayFilter + `
		           ` + contactDisplayOrder + `
		           LIMIT 1
		       ) ELSE NULL END,
		       c.name,
		       c.kind, COALESCE(c.last_message_id, ''), c.last_message_at,
		       c.preview,
		       CASE WHEN c.kind = 'group' AND c.preview_from_me = 0 AND COALESCE(lm.sender_jid, '') <> '' THEN COALESCE((
		           SELECT ` + contactDisplaySelect + `
		           FROM contacts
		           WHERE (jid = lm.sender_jid OR lid = lm.sender_jid OR phone = lm.sender_jid)
		             AND ` + contactDisplayFilter + `
		           ` + contactDisplayOrder + `
		           LIMIT 1
		       ), '') ELSE '' END,
		       c.preview_sender, c.preview_thumb, c.preview_from_me, c.preview_status,
		       c.unread_count, c.archived, c.pinned,
		       c.muted_until, c.draft, c.avatar_id, c.avatar_path
		FROM chats c
		LEFT JOIN messages lm ON lm.id = c.last_message_id`

func scanChatRow(row rowScanner) (Chat, error) {
	var c Chat
	var archived, pinned int
	var contactName sql.NullString
	var resolvedPreviewSender string
	if err := row.Scan(
		&c.JID, &contactName, &c.Name, &c.Kind, &c.LastMessageID, &c.LastMessageAt,
		&c.Preview, &resolvedPreviewSender, &c.PreviewSender, &c.PreviewThumb, &c.PreviewFromMe, &c.PreviewStatus,
		&c.UnreadCount, &archived, &pinned,
		&c.MutedUntil, &c.Draft, &c.AvatarID, &c.AvatarPath,
	); err != nil {
		return Chat{}, err
	}
	c.Archived = archived != 0
	c.Pinned = pinned != 0
	if c.Kind != "group" {
		if MeaningfulName(contactName.String) {
			c.Name = strings.TrimSpace(contactName.String)
		} else if c.Kind == "dm" && MeaningfulName(c.Name) {
			// Conversa direta sem contato salvo na agenda: exibe como "~Nome".
			c.Name = FormatUnsavedName(c.Name)
		} else {
			c.Name = PreferName(contactName.String, c.Name)
		}
	} else if !c.PreviewFromMe {
		if MeaningfulName(resolvedPreviewSender) {
			c.PreviewSender = strings.TrimSpace(resolvedPreviewSender)
		} else if MeaningfulName(c.PreviewSender) {
			c.PreviewSender = FormatUnsavedName(c.PreviewSender)
		}
	}
	return c, nil
}

// ListChats devolve as conversas ativas, fixadas primeiro e mais recentes depois.
func (d *DB) ListChats(limit int) ([]Chat, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := d.sql.Query(chatSelectColumns+`
		WHERE c.archived = 0 AND c.last_message_at > 0
		ORDER BY c.pinned DESC, c.last_message_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("listar conversas: %w", err)
	}
	defer rows.Close()

	var chats []Chat
	for rows.Next() {
		c, err := scanChatRow(rows)
		if err != nil {
			return nil, fmt.Errorf("ler conversa: %w", err)
		}
		chats = append(chats, c)
	}
	return chats, rows.Err()
}

// ListAllChats devolve todas as conversas, incluindo arquivadas.
func (d *DB) ListAllChats(limit int) ([]Chat, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := d.sql.Query(chatSelectColumns+`
		WHERE c.last_message_at > 0
		ORDER BY c.pinned DESC, c.last_message_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("listar conversas: %w", err)
	}
	defer rows.Close()

	var chats []Chat
	for rows.Next() {
		c, err := scanChatRow(rows)
		if err != nil {
			return nil, fmt.Errorf("ler conversa: %w", err)
		}
		chats = append(chats, c)
	}
	return chats, rows.Err()
}

// GetChat carrega uma conversa pelo JID.
func (d *DB) GetChat(jid string) (Chat, error) {
	row := d.sql.QueryRow(chatSelectColumns+` WHERE c.jid = ?`, jid)
	return scanChatRow(row)
}

// UpsertChatHistory grava os metadados vindos do HistorySync. O unread_count
// do histórico é autoritativo.
func (d *DB) UpsertChatHistory(c Chat) error {
	if c.Kind == "" {
		c.Kind = chatKindForJID(c.JID)
	}
	pinned, archived := boolInt(c.Pinned), boolInt(c.Archived)
	_, err := d.sql.Exec(`
		INSERT INTO chats (
			jid, name, kind, last_message_at, preview, unread_count, archived, pinned,
			muted_until, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(jid) DO UPDATE SET
			name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE chats.name END,
			kind = excluded.kind,
			last_message_at = MAX(chats.last_message_at, excluded.last_message_at),
			preview = CASE WHEN chats.preview = '' AND excluded.preview <> '' THEN excluded.preview ELSE chats.preview END,
			unread_count = excluded.unread_count,
			archived = excluded.archived,
			pinned = excluded.pinned,
			muted_until = excluded.muted_until,
			updated_at = excluded.updated_at`,
		c.JID, c.Name, c.Kind, c.LastMessageAt, c.Preview, c.UnreadCount, archived, pinned,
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
	inc := boolInt(incrementUnread)
	kind := chatKindForJID(m.ChatJID)

	thumb := ""
	switch m.Kind {
	case "image", "video", "sticker", "document", "audio", "voice":
		_ = d.sql.QueryRow(
			`SELECT COALESCE(NULLIF(thumb_path, ''), NULLIF(path, ''), '')
			 FROM message_media WHERE message_id = ?`, m.ID,
		).Scan(&thumb)
	}

	sender := ""
	if kind == "group" && !m.FromMe && m.Kind != "system" {
		if resolved, resolveErr := d.ContactDisplayName(m.SenderJID); resolveErr == nil && MeaningfulName(resolved) {
			sender = strings.TrimSpace(resolved)
		} else if MeaningfulName(m.SenderName) {
			sender = FormatUnsavedName(m.SenderName)
		}
		if sender == "" {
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

// SetChatPinned fixa/desfixa uma conversa.
func (d *DB) SetChatPinned(jid string, pinned bool) error {
	_, err := d.sql.Exec(`UPDATE chats SET pinned = ? WHERE jid = ?`, boolInt(pinned), jid)
	return err
}

// SetChatMuted agenda o silêncio até o timestamp (0 = reativar notificações).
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
		UPDATE chats SET avatar_id = ?, avatar_path = ?, avatar_updated_at = ?
		WHERE jid = ?`, avatarID, path, time.Now().UnixMilli(), jid)
	return err
}

// ContactAliasPairs devolve pares LID↔telefone conhecidos.
func (d *DB) ContactAliasPairs() ([][2]string, error) {
	rows, err := d.sql.Query(`
		SELECT DISTINCT lid, phone FROM contacts
		WHERE lid IS NOT NULL AND lid <> '' AND phone IS NOT NULL AND phone <> ''`)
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
	filtered := make([]string, 0, len(others))
	seen := map[string]bool{target: true}
	for _, o := range others {
		if o != "" && !seen[o] {
			seen[o] = true
			filtered = append(filtered, o)
		}
	}
	if len(filtered) == 0 {
		return nil
	}

	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var lastAt, mutedUntil int64
	var lastID, preview, previewSender, previewThumb, previewStatus, draft, name, avatarID, avatarPath string
	var previewFromMe int
	var unread, pinned int
	allArchived := true
	targetExists := false
	rowCount := 0

	all := append([]string{target}, filtered...)
	args := make([]any, len(all))
	for i, jid := range all {
		args[i] = jid
	}
	rows, err := tx.Query(`
		SELECT jid, name, COALESCE(last_message_id, ''), last_message_at, preview, preview_sender,
		       preview_thumb, preview_from_me, preview_status, unread_count, archived, pinned, muted_until, draft,
		       avatar_id, avatar_path
		FROM chats WHERE jid IN (`+placeholders(len(all))+`)`, args...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var jid, rowName, rowLastID, rowPreview, rowPreviewSender, rowPreviewThumb, rowPreviewStatus, rowDraft, rowAvatarID, rowAvatarPath string
		var rowFromMe int
		var rowLastAt, rowMuted int64
		var rowUnread, rowArchived, rowPinned int
		if err := rows.Scan(&jid, &rowName, &rowLastID, &rowLastAt, &rowPreview,
			&rowPreviewSender, &rowPreviewThumb, &rowFromMe, &rowPreviewStatus, &rowUnread, &rowArchived, &rowPinned, &rowMuted, &rowDraft,
			&rowAvatarID, &rowAvatarPath); err != nil {
			rows.Close()
			return err
		}
		rowCount++
		if jid == target {
			targetExists = true
		}
		if rowLastAt >= lastAt {
			lastAt = rowLastAt
			lastID = rowLastID
			preview = rowPreview
			previewSender = rowPreviewSender
			previewThumb = rowPreviewThumb
			previewFromMe = rowFromMe
			previewStatus = rowPreviewStatus
		}
		if strings.TrimSpace(rowName) != "" && (strings.TrimSpace(name) == "" || jid == target) {
			name = rowName
		}
		if rowAvatarPath != "" && (avatarPath == "" || jid == target) {
			avatarID = rowAvatarID
			avatarPath = rowAvatarPath
		}
		unread += rowUnread
		if rowPinned != 0 {
			pinned = 1
		}
		if rowArchived == 0 {
			allArchived = false
		}
		if rowMuted > mutedUntil {
			mutedUntil = rowMuted
		}
		if strings.TrimSpace(draft) == "" && strings.TrimSpace(rowDraft) != "" {
			draft = rowDraft
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	if rowCount == 0 || !targetExists {
		return nil
	}
	archived := boolInt(allArchived)

	for _, other := range filtered {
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
			avatar_id = CASE WHEN avatar_path = '' THEN ? ELSE avatar_id END,
			avatar_path = CASE WHEN avatar_path = '' THEN ? ELSE avatar_path END,
			updated_at = ?
		WHERE jid = ?`,
		name, lastID, lastAt, preview, previewSender, previewThumb, previewFromMe, previewStatus,
		unread, archived, pinned, mutedUntil, draft, avatarID, avatarPath,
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

// SetChatUnread define o contador de não lidas de uma conversa.
func (d *DB) SetChatUnread(jid string, count int) error {
	if count < 0 {
		count = 0
	}
	_, err := d.sql.Exec(`UPDATE chats SET unread_count = ? WHERE jid = ?`, count, jid)
	return err
}

// ClearChat apaga o histórico local de uma conversa e remove mídias órfãs em disco.
func (d *DB) ClearChat(jid string) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Coleta caminhos exclusivos desta conversa para limpeza após o commit.
	var pathsToRemove []string
	rows, err := tx.Query(`
		SELECT mm.path, mm.thumb_path
		FROM message_media mm
		JOIN messages m ON m.id = mm.message_id
		WHERE m.chat_jid = ?`, jid)
	if err == nil {
		for rows.Next() {
			var p, th sql.NullString
			if rows.Scan(&p, &th) == nil {
				if p.String != "" {
					pathsToRemove = append(pathsToRemove, p.String)
				}
				if th.String != "" {
					pathsToRemove = append(pathsToRemove, th.String)
				}
			}
		}
		rows.Close()
	}

	for _, query := range []string{
		`DELETE FROM message_media WHERE message_id IN (SELECT id FROM messages WHERE chat_jid = ?)`,
		`DELETE FROM reactions WHERE message_id IN (SELECT id FROM messages WHERE chat_jid = ?)`,
		`DELETE FROM receipts WHERE message_id IN (SELECT id FROM messages WHERE chat_jid = ?)`,
		`DELETE FROM mentions WHERE message_id IN (SELECT id FROM messages WHERE chat_jid = ?)`,
		`DELETE FROM stars WHERE message_id IN (SELECT id FROM messages WHERE chat_jid = ?)`,
		`DELETE FROM messages WHERE chat_jid = ?`,
	} {
		if _, err := tx.Exec(query, jid); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		UPDATE chats SET last_message_id = NULL, last_message_at = 0, preview = '',
			preview_sender = '', preview_thumb = '', preview_from_me = 0,
			preview_status = '', unread_count = 0, draft = '', updated_at = ?
		WHERE jid = ?`, time.Now().UnixMilli(), jid); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	for _, p := range pathsToRemove {
		var refs int
		_ = d.sql.QueryRow(`
			SELECT (SELECT COUNT(1) FROM message_media WHERE path = ? OR thumb_path = ?)
			     + (SELECT COUNT(1) FROM sticker_favorites WHERE path = ?)`,
			p, p, p,
		).Scan(&refs)
		if refs == 0 {
			_ = os.Remove(p)
		}
	}
	return nil
}

// DeleteChat remove a conversa e todo o seu histórico local.
func (d *DB) DeleteChat(jid string) error {
	if jid == "" {
		return nil
	}
	if err := d.ClearChat(jid); err != nil {
		return err
	}
	_, err := d.sql.Exec(`DELETE FROM chats WHERE jid = ?`, jid)
	return err
}

// ClearChatAvatar remove o caminho de avatar salvo para forçar recarga ou fallback.
func (d *DB) ClearChatAvatar(jid string) error {
	if jid == "" {
		return nil
	}
	_, err := d.sql.Exec(`UPDATE chats SET avatar_id = '', avatar_path = '' WHERE jid = ?`, jid)
	return err
}

// SetPollVotes grava a apuração de uma enquete.
func (d *DB) SetPollVotes(messageID string, votes map[int][]string) error {
	data, err := json.Marshal(votes)
	if err != nil {
		return err
	}
	_, err = d.sql.Exec(`UPDATE messages SET poll_votes = ? WHERE id = ?`, string(data), messageID)
	return err
}

// Participant é um integrante conhecido de uma conversa.
type Participant struct {
	JID  string
	Name string
}

// ChatParticipants devolve os remetentes únicos conhecidos de uma conversa.
func (d *DB) ChatParticipants(chatJID string) ([]Participant, error) {
	rows, err := d.sql.Query(`
		SELECT s.sender_jid,
		       COALESCE((
		           SELECT `+contactDisplaySelect+`
		           FROM contacts
		           WHERE (jid = s.sender_jid OR lid = s.sender_jid OR phone = s.sender_jid)
		             AND `+contactDisplayFilter+`
		           `+contactDisplayOrder+`
		           LIMIT 1
		       ), ''),
		       COALESCE(s.sender_name, '')
		FROM (
			SELECT sender_jid, MAX(NULLIF(sender_name, '')) AS sender_name
			FROM messages
			WHERE chat_jid = ? AND sender_jid <> '' AND deleted_local = 0
			GROUP BY sender_jid
		) s`, chatJID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Participant
	for rows.Next() {
		var p Participant
		var stored string
		if err := rows.Scan(&p.JID, &p.Name, &stored); err != nil {
			return nil, err
		}
		if !MeaningfulName(p.Name) {
			p.Name = FormatUnsavedName(stored)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
