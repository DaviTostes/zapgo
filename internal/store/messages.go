package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const insertMessageSQL = `
	INSERT INTO messages (
		id, chat_jid, sender_jid, sender_name, from_me, ts, kind, text,
		caption, quoted_id, status, revoked, view_once, read_local, forwarded,
		edited_at, link_url, link_title, link_desc, link_thumb,
		poll_name, poll_options, poll_selectable, poll_votes, ephemeral_expires_at,
		quoted_text, quoted_kind, quoted_sender, quoted_from_me
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO NOTHING`

func insertMessageArgs(m Message) []any {
	pollOptions, pollVotes := "", ""
	if len(m.PollOptions) > 0 {
		if data, err := json.Marshal(m.PollOptions); err == nil {
			pollOptions = string(data)
		}
	}
	if len(m.PollVotes) > 0 {
		if data, err := json.Marshal(m.PollVotes); err == nil {
			pollVotes = string(data)
		}
	}
	return []any{
		m.ID, m.ChatJID, m.SenderJID, m.SenderName, boolInt(m.FromMe), m.Timestamp,
		m.Kind, m.Text, m.Caption, m.QuotedID, m.Status, boolInt(m.Revoked),
		boolInt(m.ViewOnce), boolInt(m.ReadLocal), m.Forwarded,
		m.EditedAt, m.LinkURL, m.LinkTitle, m.LinkDesc, m.LinkThumb,
		m.PollName, pollOptions, m.PollSelectable, pollVotes, m.EphemeralExpiresAt,
		m.QuotedText, m.QuotedKind, m.QuotedSender, boolInt(m.QuotedFromMe),
	}
}

const messageColumns = `
	m.id, m.chat_jid, m.sender_jid,
	CASE WHEN m.sender_jid <> '' THEN COALESCE((
		SELECT ` + contactDisplaySelect + `
		FROM contacts
		WHERE (jid = m.sender_jid OR lid = m.sender_jid OR phone = m.sender_jid)
		  AND ` + contactDisplayFilter + `
		` + contactDisplayOrder + `
		LIMIT 1
	), '') ELSE '' END,
	m.sender_name,
	m.from_me, m.ts, m.kind,
	m.text, m.caption, COALESCE(m.quoted_id, ''), m.status, m.revoked,
	CASE
		WHEN q.id IS NOT NULL AND q.revoked = 1 THEN 'Mensagem apagada'
		WHEN q.id IS NOT NULL AND q.ephemeral_expires_at > 0
		     AND q.ephemeral_expires_at <= CAST(strftime('%s','now') AS INTEGER) * 1000 THEN ''
		ELSE COALESCE(NULLIF(q.text, ''), NULLIF(q.caption, ''), NULLIF(m.quoted_text, ''), '')
	END,
	CASE WHEN COALESCE(q.sender_jid, '') <> '' THEN COALESCE((
		SELECT ` + contactDisplaySelect + `
		FROM contacts
		WHERE (jid = q.sender_jid OR lid = q.sender_jid OR phone = q.sender_jid)
		  AND ` + contactDisplayFilter + `
		` + contactDisplayOrder + `
		LIMIT 1
	), '') ELSE '' END,
	COALESCE(NULLIF(q.sender_name, ''), NULLIF(m.quoted_sender, ''), ''),
	COALESCE(NULLIF(q.kind, ''), NULLIF(m.quoted_kind, ''), ''),
	COALESCE(q.from_me, m.quoted_from_me, 0),
	COALESCE(c.name, ''),
	CASE WHEN s.message_id IS NULL THEN 0 ELSE 1 END,
	COALESCE(m.forwarded, 0),
	COALESCE(m.edited_at, 0),
	COALESCE(m.link_url, ''), COALESCE(m.link_title, ''), COALESCE(m.link_desc, ''), COALESCE(m.link_thumb, ''),
	COALESCE(m.poll_name, ''), COALESCE(m.poll_options, ''), COALESCE(m.poll_selectable, 0), COALESCE(m.poll_votes, ''),
	COALESCE(m.ephemeral_expires_at, 0)`

const messageJoins = `
	FROM messages m
	LEFT JOIN messages q ON q.id = m.quoted_id
	LEFT JOIN chats c ON c.jid = m.chat_jid
	LEFT JOIN stars s ON s.message_id = m.id`

const sqlChunkSize = 400

// Reaction é uma reação a uma mensagem.
type Reaction struct {
	MessageID string
	SenderJID string
	Emoji     string
	Timestamp int64
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanMessage(row rowScanner) (Message, error) {
	var m Message
	var fromMe, revoked, starred int
	var contactName, storedName, quotedContact, quotedStored string
	var quotedFromMe int
	var pollOptions, pollVotes string
	err := row.Scan(
		&m.ID, &m.ChatJID, &m.SenderJID, &contactName, &storedName,
		&fromMe, &m.Timestamp, &m.Kind, &m.Text, &m.Caption, &m.QuotedID,
		&m.Status, &revoked, &m.QuotedText, &quotedContact, &quotedStored,
		&m.QuotedKind, &quotedFromMe, &m.ChatName, &starred, &m.Forwarded, &m.EditedAt,
		&m.LinkURL, &m.LinkTitle, &m.LinkDesc, &m.LinkThumb,
		&m.PollName, &pollOptions, &m.PollSelectable, &pollVotes,
		&m.EphemeralExpiresAt,
	)
	if err != nil {
		return Message{}, err
	}
	m.FromMe = fromMe != 0
	m.Revoked = revoked != 0
	m.Starred = starred != 0
	if MeaningfulName(contactName) {
		m.SenderName = strings.TrimSpace(contactName)
	} else {
		m.SenderName = FormatUnsavedName(storedName)
	}
	if MeaningfulName(quotedContact) {
		m.QuotedSender = strings.TrimSpace(quotedContact)
	} else if !m.QuotedFromMe {
		m.QuotedSender = FormatUnsavedName(quotedStored)
	} else {
		m.QuotedSender = ""
	}
	m.QuotedFromMe = quotedFromMe != 0
	if pollOptions != "" {
		_ = json.Unmarshal([]byte(pollOptions), &m.PollOptions)
	}
	if pollVotes != "" {
		_ = json.Unmarshal([]byte(pollVotes), &m.PollVotes)
	}
	return m, nil
}

// IsDuplicateRecent informa se já existe uma mensagem equivalente (reenvio)
// nos últimos 1,5 segundos.
func (d *DB) IsDuplicateRecent(m Message) bool {
	content := strings.TrimSpace(m.Text)
	if content == "" {
		content = strings.TrimSpace(m.Caption)
	}
	if len([]rune(content)) < 6 {
		return false
	}
	var id string
	err := d.sql.QueryRow(`
		SELECT id FROM messages
		WHERE chat_jid = ? AND sender_jid = ? AND kind = ?
		  AND text = ? AND caption = ? AND id <> ?
		  AND ts BETWEEN ? AND ?
		LIMIT 1`,
		m.ChatJID, m.SenderJID, m.Kind, m.Text, m.Caption, m.ID,
		m.Timestamp-1500, m.Timestamp+1500,
	).Scan(&id)
	return err == nil && id != ""
}

// InsertMessage grava uma mensagem. Retorna false se o ID já existia ou é duplicata recente.
func (d *DB) InsertMessage(m Message) (bool, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	content := strings.TrimSpace(m.Text)
	if content == "" {
		content = strings.TrimSpace(m.Caption)
	}
	if len([]rune(content)) >= 6 {
		var existing string
		if err := tx.QueryRow(`
			SELECT id FROM messages
			WHERE chat_jid = ? AND sender_jid = ? AND kind = ?
			  AND text = ? AND caption = ? AND id <> ?
			  AND ts BETWEEN ? AND ?
			LIMIT 1`,
			m.ChatJID, m.SenderJID, m.Kind, m.Text, m.Caption, m.ID,
			m.Timestamp-1500, m.Timestamp+1500,
		).Scan(&existing); err == nil && existing != "" {
			return false, nil
		}
	}

	res, err := tx.Exec(insertMessageSQL, insertMessageArgs(m)...)
	if err != nil {
		return false, fmt.Errorf("gravar mensagem %s: %w", m.ID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, nil
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return affected > 0, nil
}

// GetMessage carrega uma mensagem pelo ID.
func (d *DB) GetMessage(id string) (Message, error) {
	nowMS := time.Now().UnixMilli()
	row := d.sql.QueryRow(`SELECT `+messageColumns+messageJoins+`
		WHERE m.id = ?
		  AND (m.ephemeral_expires_at = 0 OR m.ephemeral_expires_at > ?)`, id, nowMS)
	return scanMessage(row)
}

// UpdateMessageContent aplica uma edição e sincroniza o preview da conversa.
func (d *DB) UpdateMessageContent(id, text, caption string, editedAt int64) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`UPDATE messages SET text = ?, caption = ?, edited_at = ? WHERE id = ?`,
		text, caption, editedAt, id,
	); err != nil {
		return err
	}
	preview := strings.TrimSpace(text)
	if preview == "" {
		preview = strings.TrimSpace(caption)
	}
	if preview != "" {
		if _, err := tx.Exec(
			`UPDATE chats SET preview = ? WHERE last_message_id = ?`, preview, id,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateMessageText aplica uma edição de texto sem apagar legendas de mídia.
func (d *DB) UpdateMessageText(id, text string, editedAt int64) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`UPDATE messages SET text = ?, edited_at = ? WHERE id = ?`,
		text, editedAt, id,
	); err != nil {
		return err
	}
	if preview := strings.TrimSpace(text); preview != "" {
		if _, err := tx.Exec(
			`UPDATE chats SET preview = ? WHERE last_message_id = ?`, preview, id,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RevokeMessage marca a mensagem como apagada e limpa o preview da conversa.
func (d *DB) RevokeMessage(id string) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`UPDATE messages SET revoked = 1, text = '', caption = '' WHERE id = ?`, id,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`UPDATE chats SET preview = 'Mensagem apagada', preview_thumb = '' WHERE last_message_id = ?`, id,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// ListMessages devolve mensagens em ordem cronológica ascendente.
func (d *DB) ListMessages(chatJID string, beforeTS int64, beforeID string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 80
	}
	nowMS := time.Now().UnixMilli()
	var (
		rows *sql.Rows
		err  error
	)
	if beforeTS == 0 {
		rows, err = d.sql.Query(
			`SELECT `+messageColumns+messageJoins+`
			WHERE m.chat_jid = ? AND m.deleted_local = 0
			  AND (m.ephemeral_expires_at = 0 OR m.ephemeral_expires_at > ?)
			ORDER BY m.ts DESC, m.id DESC
			LIMIT ?`,
			chatJID, nowMS, limit,
		)
	} else {
		// m.ts <= ? permite que o SQLite faça seek direto no índice idx_messages_chat_ts.
		rows, err = d.sql.Query(
			`SELECT `+messageColumns+messageJoins+`
			WHERE m.chat_jid = ? AND m.deleted_local = 0
			  AND (m.ephemeral_expires_at = 0 OR m.ephemeral_expires_at > ?)
			  AND m.ts <= ?
			  AND (m.ts < ? OR (m.ts = ? AND m.id < ?))
			ORDER BY m.ts DESC, m.id DESC
			LIMIT ?`,
			chatJID, nowMS, beforeTS, beforeTS, beforeTS, beforeID, limit,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("listar mensagens: %w", err)
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("ler mensagem: %w", err)
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
	return messages, nil
}

// SearchMessages busca no índice FTS5.
func (d *DB) SearchMessages(query, chatJID string, limit int) ([]Message, error) {
	match := ftsQuery(query)
	if match == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 60
	}
	nowMS := time.Now().UnixMilli()

	var (
		rows *sql.Rows
		err  error
	)
	if chatJID == "" {
		rows, err = d.sql.Query(
			`SELECT `+messageColumns+messageJoins+`
			JOIN messages_fts f ON f.rowid = m.rowid
			WHERE messages_fts MATCH ? AND m.deleted_local = 0 AND m.revoked = 0
			  AND (m.ephemeral_expires_at = 0 OR m.ephemeral_expires_at > ?)
			ORDER BY m.ts DESC
			LIMIT ?`,
			match, nowMS, limit,
		)
	} else {
		rows, err = d.sql.Query(
			`SELECT `+messageColumns+messageJoins+`
			JOIN messages_fts f ON f.rowid = m.rowid
			WHERE messages_fts MATCH ? AND m.chat_jid = ? AND m.deleted_local = 0 AND m.revoked = 0
			  AND (m.ephemeral_expires_at = 0 OR m.ephemeral_expires_at > ?)
			ORDER BY m.ts DESC
			LIMIT ?`,
			match, chatJID, nowMS, limit,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("buscar mensagens: %w", err)
	}
	defer rows.Close()

	var results []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, m)
	}
	return results, rows.Err()
}

// CountMessages conta as mensagens locais de uma conversa.
func (d *DB) CountMessages(chatJID string) (int, error) {
	var n int
	err := d.sql.QueryRow(
		`SELECT COUNT(1) FROM messages WHERE chat_jid = ? AND deleted_local = 0`,
		chatJID,
	).Scan(&n)
	return n, err
}

// UnreadRef identifica uma mensagem recebida que ainda não foi lida.
type UnreadRef struct {
	ID        string
	SenderJID string
}

// MarkAllRead zera o contador de não lidas de todas as conversas e marca as
// mensagens recebidas como lidas localmente. Devolve até 200 mensagens por
// conversa para o envio dos recibos de leitura.
func (d *DB) MarkAllRead() (map[string][]UnreadRef, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`
		SELECT chat_jid, id, sender_jid FROM messages
		WHERE from_me = 0 AND read_local = 0
		ORDER BY chat_jid, ts ASC`)
	if err != nil {
		return nil, fmt.Errorf("listar não lidas: %w", err)
	}

	targets := map[string][]UnreadRef{}
	for rows.Next() {
		var chatJID string
		var ref UnreadRef
		if err := rows.Scan(&chatJID, &ref.ID, &ref.SenderJID); err != nil {
			rows.Close()
			return nil, err
		}
		if len(targets[chatJID]) >= 200 {
			continue
		}
		targets[chatJID] = append(targets[chatJID], ref)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if _, err := tx.Exec(`UPDATE chats SET unread_count = 0 WHERE unread_count > 0`); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE messages SET read_local = 1 WHERE from_me = 0 AND read_local = 0`); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return targets, nil
}

// UnreadIncomingIDs devolve IDs recebidos ainda não lidos localmente.
func (d *DB) UnreadIncomingIDs(chatJID string) ([]string, error) {
	rows, err := d.sql.Query(`
		SELECT id FROM messages
		WHERE chat_jid = ? AND from_me = 0 AND read_local = 0
		ORDER BY ts ASC
		LIMIT 200`, chatJID)
	if err != nil {
		return nil, fmt.Errorf("listar não lidas: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// SetMessagesReadLocal marca mensagens como lidas localmente.
func (d *DB) SetMessagesReadLocal(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	for start := 0; start < len(ids); start += sqlChunkSize {
		chunk := ids[start:min(start+sqlChunkSize, len(ids))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		if _, err := d.sql.Exec(
			`UPDATE messages SET read_local = 1 WHERE id IN (`+placeholders(len(chunk))+`)`,
			args...,
		); err != nil {
			return err
		}
	}
	return nil
}

// UpdateMessageStatus aplica um recibo a mensagens enviadas por mim e atualiza
// o status exibido na lista de conversas.
func (d *DB) UpdateMessageStatus(ids []string, status string) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for start := 0; start < len(ids); start += sqlChunkSize {
		chunk := ids[start:min(start+sqlChunkSize, len(ids))]
		args := make([]any, 0, len(chunk)+2)
		args = append(args, status)
		for _, id := range chunk {
			args = append(args, id)
		}
		args = append(args, status)

		if _, err := tx.Exec(`
			UPDATE messages SET status = ?
			WHERE id IN (`+placeholders(len(chunk))+`)
			  AND from_me = 1
			  AND `+statusRank("?")+` > `+statusRank("status"),
			args...,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(`
			UPDATE chats SET preview_status = ?
			WHERE last_message_id IN (`+placeholders(len(chunk))+`)
			  AND preview_from_me = 1
			  AND `+statusRank("?")+` > `+statusRank("preview_status"),
			args...,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Receipt é uma confirmação de entrega/leitura de uma mensagem.
type Receipt struct {
	MessageID string
	JID       string
	Type      string
	Timestamp int64
}

// ReceiptsFor lista as confirmações individuais de uma mensagem.
func (d *DB) ReceiptsFor(messageID string) ([]Receipt, error) {
	rows, err := d.sql.Query(`
		SELECT message_id, jid, type, ts FROM receipts
		WHERE message_id = ? ORDER BY ts ASC`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Receipt
	for rows.Next() {
		var r Receipt
		if err := rows.Scan(&r.MessageID, &r.JID, &r.Type, &r.Timestamp); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetMentions grava os JIDs mencionados em uma mensagem em uma única transação.
func (d *DB) SetMentions(messageID string, jids []string) error {
	if messageID == "" || len(jids) == 0 {
		return nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`INSERT INTO mentions (message_id, jid) VALUES (?, ?) ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, jid := range jids {
		if jid == "" {
			continue
		}
		if _, err := stmt.Exec(messageID, jid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MentionsForMessages carrega os JIDs mencionados de várias mensagens.
func (d *DB) MentionsForMessages(ids []string) (map[string][]string, error) {
	result := map[string][]string{}
	if len(ids) == 0 {
		return result, nil
	}
	for start := 0; start < len(ids); start += sqlChunkSize {
		chunk := ids[start:min(start+sqlChunkSize, len(ids))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := d.sql.Query(
			`SELECT message_id, jid FROM mentions WHERE message_id IN (`+placeholders(len(chunk))+`)`,
			args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var messageID, jid string
			if err := rows.Scan(&messageID, &jid); err != nil {
				rows.Close()
				return nil, err
			}
			result[messageID] = append(result[messageID], jid)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return result, nil
}

// StoreReceipt registra um recibo recebido.
func (d *DB) StoreReceipt(messageID, jid, kind string, ts int64) error {
	_, err := d.sql.Exec(`
		INSERT INTO receipts (message_id, jid, type, ts) VALUES (?, ?, ?, ?)
		ON CONFLICT(message_id, jid, type) DO UPDATE SET ts = excluded.ts`,
		messageID, jid, kind, ts,
	)
	return err
}

// SetReaction grava/atualiza a reação de um usuário (emoji vazio remove).
func (d *DB) SetReaction(messageID, senderJID, emoji string) error {
	if emoji == "" {
		_, err := d.sql.Exec(
			`DELETE FROM reactions WHERE message_id = ? AND sender_jid = ?`,
			messageID, senderJID,
		)
		return err
	}
	_, err := d.sql.Exec(`
		INSERT INTO reactions (message_id, sender_jid, emoji, ts)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(message_id, sender_jid) DO UPDATE SET
			emoji = excluded.emoji,
			ts = excluded.ts`,
		messageID, senderJID, emoji, time.Now().UnixMilli(),
	)
	return err
}

// Reactions lista as reações de uma mensagem.
func (d *DB) Reactions(messageID string) ([]Reaction, error) {
	rows, err := d.sql.Query(`
		SELECT message_id, sender_jid, emoji, ts
		FROM reactions WHERE message_id = ?
		ORDER BY ts ASC`, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var reactions []Reaction
	for rows.Next() {
		var r Reaction
		if err := rows.Scan(&r.MessageID, &r.SenderJID, &r.Emoji, &r.Timestamp); err != nil {
			return nil, err
		}
		reactions = append(reactions, r)
	}
	return reactions, rows.Err()
}

// SetStar favorita/desfavorita uma mensagem localmente.
func (d *DB) SetStar(messageID string, starred bool) error {
	if !starred {
		_, err := d.sql.Exec(`DELETE FROM stars WHERE message_id = ?`, messageID)
		return err
	}
	_, err := d.sql.Exec(`
		INSERT INTO stars (message_id, ts) VALUES (?, ?)
		ON CONFLICT(message_id) DO NOTHING`, messageID, time.Now().UnixMilli())
	return err
}

// IsStarred informa se a mensagem está favoritada.
func (d *DB) IsStarred(messageID string) (bool, error) {
	var n int
	err := d.sql.QueryRow(
		`SELECT COUNT(1) FROM stars WHERE message_id = ?`, messageID,
	).Scan(&n)
	return n > 0, err
}

// ListStarredMessages lista as mensagens favoritadas (de todas as conversas ou de um chat).
func (d *DB) ListStarredMessages(chatJID string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 100
	}
	nowMS := time.Now().UnixMilli()
	var (
		rows *sql.Rows
		err  error
	)
	if chatJID == "" {
		rows, err = d.sql.Query(
			`SELECT `+messageColumns+messageJoins+`
			WHERE s.message_id IS NOT NULL AND m.deleted_local = 0 AND m.revoked = 0
			  AND (m.ephemeral_expires_at = 0 OR m.ephemeral_expires_at > ?)
			ORDER BY s.ts DESC, m.ts DESC
			LIMIT ?`,
			nowMS, limit,
		)
	} else {
		rows, err = d.sql.Query(
			`SELECT `+messageColumns+messageJoins+`
			WHERE s.message_id IS NOT NULL AND m.chat_jid = ? AND m.deleted_local = 0 AND m.revoked = 0
			  AND (m.ephemeral_expires_at = 0 OR m.ephemeral_expires_at > ?)
			ORDER BY s.ts DESC, m.ts DESC
			LIMIT ?`,
			chatJID, nowMS, limit,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("listar favoritas: %w", err)
	}
	defer rows.Close()

	var results []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		results = append(results, m)
	}
	return results, rows.Err()
}

// DeleteMessageLocal oculta a mensagem localmente ("Apagar para mim") e atualiza o preview da conversa.
func (d *DB) DeleteMessageLocal(chatJID, messageID string) error {
	if messageID == "" {
		return nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`UPDATE messages SET deleted_local = 1 WHERE id = ?`, messageID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM stars WHERE message_id = ?`, messageID); err != nil {
		return err
	}
	if chatJID == "" {
		_ = tx.QueryRow(`SELECT chat_jid FROM messages WHERE id = ?`, messageID).Scan(&chatJID)
	}
	if chatJID != "" {
		if err := refreshChatPreviewTx(tx, chatJID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func refreshChatPreviewTx(tx *sql.Tx, chatJID string) error {
	var lastID, kind, text, caption, senderName, status, pollName, thumb string
	var ts int64
	var fromMe, revoked int
	err := tx.QueryRow(`
		SELECT m.id, m.kind, m.text, m.caption, m.sender_name, m.status, COALESCE(m.poll_name, ''),
		       m.ts, m.from_me, m.revoked,
		       COALESCE(NULLIF(mm.thumb_path, ''), NULLIF(mm.path, ''), '')
		FROM messages m
		LEFT JOIN message_media mm ON mm.message_id = m.id
		WHERE m.chat_jid = ? AND m.deleted_local = 0
		ORDER BY m.ts DESC, m.id DESC
		LIMIT 1`, chatJID,
	).Scan(&lastID, &kind, &text, &caption, &senderName, &status, &pollName, &ts, &fromMe, &revoked, &thumb)
	if err == sql.ErrNoRows {
		_, err = tx.Exec(`
			UPDATE chats SET last_message_id = NULL, preview = '', preview_sender = '',
				preview_thumb = '', preview_from_me = 0, preview_status = ''
			WHERE jid = ?`, chatJID)
		return err
	}
	if err != nil {
		return err
	}
	m := Message{
		Kind: kind, Text: text, Caption: caption, PollName: pollName,
		Revoked: revoked != 0,
	}
	previewSender := ""
	if strings.HasSuffix(chatJID, "@g.us") && fromMe == 0 {
		previewSender = senderName
	}
	_, err = tx.Exec(`
		UPDATE chats SET last_message_id = ?, last_message_at = ?, preview = ?,
			preview_sender = ?, preview_thumb = ?, preview_from_me = ?, preview_status = ?
		WHERE jid = ?`,
		lastID, ts, m.Content(), previewSender, thumb, fromMe, status, chatJID,
	)
	return err
}

func ftsQuery(query string) string {
	fields := strings.Fields(query)
	if len(fields) == 0 {
		return ""
	}
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.ReplaceAll(field, `"`, `""`)
		if field == "" {
			continue
		}
		parts = append(parts, `"`+field+`"*`)
	}
	return strings.Join(parts, " ")
}

func statusRank(expr string) string {
	return `CASE ` + expr + `
		WHEN 'played' THEN 4
		WHEN 'read' THEN 3
		WHEN 'delivered' THEN 2
		WHEN 'sent' THEN 1
		ELSE 0 END`
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ReactionsForMessages carrega reações de várias mensagens de uma vez.
func (d *DB) ReactionsForMessages(ids []string) (map[string][]Reaction, error) {
	result := map[string][]Reaction{}
	if len(ids) == 0 {
		return result, nil
	}
	for start := 0; start < len(ids); start += sqlChunkSize {
		chunk := ids[start:min(start+sqlChunkSize, len(ids))]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, err := d.sql.Query(`
			SELECT message_id, sender_jid, emoji, ts
			FROM reactions WHERE message_id IN (`+placeholders(len(chunk))+`)
			ORDER BY ts ASC`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var r Reaction
			if err := rows.Scan(&r.MessageID, &r.SenderJID, &r.Emoji, &r.Timestamp); err != nil {
				rows.Close()
				return nil, err
			}
			result[r.MessageID] = append(result[r.MessageID], r)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return result, nil
}

// UpdateMessageLink guarda a prévia de link de uma mensagem.
func (d *DB) UpdateMessageLink(id, url, title, desc, thumb string) error {
	_, err := d.sql.Exec(
		`UPDATE messages SET link_url = ?, link_title = ?, link_desc = ?, link_thumb = ? WHERE id = ?`,
		url, title, desc, thumb, id,
	)
	return err
}

// UnreadIncomingIDsFor expõe as mensagens não lidas (para o divisor da conversa).
func (d *DB) UnreadIncomingIDsFor(chatJID string) ([]string, error) {
	return d.UnreadIncomingIDs(chatJID)
}

// DeleteExpiredMessages remove mensagens temporárias já expiradas, limpa tabelas
// associadas e atualiza os previews das conversas afetadas.
func (d *DB) DeleteExpiredMessages(nowMS int64) (int64, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`
		SELECT id, chat_jid FROM messages
		WHERE ephemeral_expires_at > 0 AND ephemeral_expires_at <= ?`, nowMS)
	if err != nil {
		return 0, err
	}
	var expiredIDs []string
	affectedChats := map[string]bool{}
	for rows.Next() {
		var id, chatJID string
		if err := rows.Scan(&id, &chatJID); err != nil {
			rows.Close()
			return 0, err
		}
		expiredIDs = append(expiredIDs, id)
		affectedChats[chatJID] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	if len(expiredIDs) == 0 {
		return 0, nil
	}

	for start := 0; start < len(expiredIDs); start += sqlChunkSize {
		chunk := expiredIDs[start:min(start+sqlChunkSize, len(expiredIDs))]
		ph := placeholders(len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		for _, tbl := range []string{"message_media", "reactions", "receipts", "mentions", "stars"} {
			if _, err := tx.Exec(`DELETE FROM `+tbl+` WHERE message_id IN (`+ph+`)`, args...); err != nil {
				return 0, err
			}
		}
		if _, err := tx.Exec(`DELETE FROM messages WHERE id IN (`+ph+`)`, args...); err != nil {
			return 0, err
		}
	}

	// Atualiza o preview de conversas cuja última mensagem expirou.
	for chatJID := range affectedChats {
		if err := refreshChatPreviewTx(tx, chatJID); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int64(len(expiredIDs)), nil
}

// SetMessageLinkThumb atualiza só a miniatura da prévia de link.
func (d *DB) SetMessageLinkThumb(id, thumb string) error {
	_, err := d.sql.Exec(`UPDATE messages SET link_thumb = ? WHERE id = ?`, thumb, id)
	return err
}
