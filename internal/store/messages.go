package store

import (
	"fmt"
	"strings"
)

const messageColumns = `
	m.id, m.chat_jid, m.sender_jid,
	COALESCE((SELECT COALESCE(NULLIF(full_name, ''), NULLIF(push_name, ''))
	          FROM contacts WHERE jid = m.sender_jid OR lid = m.sender_jid OR phone = m.sender_jid LIMIT 1), ''),
	m.sender_name,
	m.from_me, m.ts, m.kind,
	m.text, m.caption, COALESCE(m.quoted_id, ''), m.status, m.revoked,
	COALESCE(NULLIF(q.text, ''), NULLIF(q.caption, ''), ''),
	COALESCE((SELECT COALESCE(NULLIF(full_name, ''), NULLIF(push_name, ''))
	          FROM contacts WHERE jid = q.sender_jid OR lid = q.sender_jid OR phone = q.sender_jid LIMIT 1), ''),
	COALESCE(q.sender_name, ''),
	COALESCE(q.kind, ''),
	COALESCE(c.name, ''),
	CASE WHEN s.message_id IS NULL THEN 0 ELSE 1 END,
	COALESCE(m.forwarded, 0)`

const messageJoins = `
	FROM messages m
	LEFT JOIN messages q ON q.id = m.quoted_id
	LEFT JOIN chats c ON c.jid = m.chat_jid
	LEFT JOIN stars s ON s.message_id = m.id`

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
	err := row.Scan(
		&m.ID, &m.ChatJID, &m.SenderJID, &contactName, &storedName,
		&fromMe, &m.Timestamp, &m.Kind, &m.Text, &m.Caption, &m.QuotedID,
		&m.Status, &revoked, &m.QuotedText, &quotedContact, &quotedStored,
		&m.QuotedKind, &m.ChatName, &starred, &m.Forwarded,
	)
	if err != nil {
		return Message{}, err
	}
	m.FromMe = fromMe != 0
	m.Revoked = revoked != 0
	m.Starred = starred != 0
	m.SenderName = PreferName(contactName, storedName)
	m.QuotedSender = PreferName(quotedContact, quotedStored)
	return m, nil
}

// InsertMessage grava uma mensagem. Retorna false se o ID já existia.
func (d *DB) InsertMessage(m Message) (bool, error) {
	res, err := d.sql.Exec(`
		INSERT INTO messages (
			id, chat_jid, sender_jid, sender_name, from_me, ts, kind, text,
			caption, quoted_id, status, revoked, view_once, read_local, forwarded
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO NOTHING`,
		m.ID, m.ChatJID, m.SenderJID, m.SenderName, boolInt(m.FromMe), m.Timestamp,
		m.Kind, m.Text, m.Caption, m.QuotedID, m.Status, boolInt(m.Revoked),
		boolInt(m.ViewOnce), boolInt(m.ReadLocal), m.Forwarded,
	)
	if err != nil {
		return false, fmt.Errorf("gravar mensagem %s: %w", m.ID, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, nil
	}
	return affected > 0, nil
}

// GetMessage carrega uma mensagem pelo ID.
func (d *DB) GetMessage(id string) (Message, error) {
	row := d.sql.QueryRow(`SELECT `+messageColumns+messageJoins+` WHERE m.id = ?`, id)
	return scanMessage(row)
}

// UpdateMessageContent aplica uma edição.
func (d *DB) UpdateMessageContent(id, text, caption string, editedAt int64) error {
	_, err := d.sql.Exec(
		`UPDATE messages SET text = ?, caption = ?, edited_at = ? WHERE id = ?`,
		text, caption, editedAt, id,
	)
	return err
}

// UpdateMessageText aplica uma edição só de texto.
func (d *DB) UpdateMessageText(id, text string, editedAt int64) error {
	return d.UpdateMessageContent(id, text, "", editedAt)
}

// RevokeMessage marca a mensagem como apagada.
func (d *DB) RevokeMessage(id string) error {
	_, err := d.sql.Exec(
		`UPDATE messages SET revoked = 1, text = '', caption = '' WHERE id = ?`, id,
	)
	return err
}

// ListMessages devolve mensagens em ordem cronológica ascendente.
func (d *DB) ListMessages(chatJID string, beforeTS int64, beforeID string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 80
	}
	rows, err := d.sql.Query(
		`SELECT `+messageColumns+messageJoins+`
		WHERE m.chat_jid = ? AND m.deleted_local = 0
		  AND (? = 0 OR m.ts < ? OR (m.ts = ? AND m.id < ?))
		ORDER BY m.ts DESC, m.id DESC
		LIMIT ?`,
		chatJID, beforeTS, beforeTS, beforeTS, beforeID, limit,
	)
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

	rows, err := d.sql.Query(
		`SELECT `+messageColumns+messageJoins+`
		JOIN messages_fts f ON f.rowid = m.rowid
		WHERE messages_fts MATCH ? AND (? = '' OR m.chat_jid = ?)
		ORDER BY m.ts DESC
		LIMIT ?`,
		match, chatJID, chatJID, limit,
	)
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
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	_, err := d.sql.Exec(
		`UPDATE messages SET read_local = 1 WHERE id IN (`+placeholders(len(ids))+`)`,
		args...,
	)
	return err
}

// UpdateMessageStatus aplica um recibo a mensagens enviadas por mim.
func (d *DB) UpdateMessageStatus(ids []string, status string) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, 0, len(ids)+2)
	args = append(args, status)
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, status)

	_, err := d.sql.Exec(`
		UPDATE messages SET status = ?
		WHERE id IN (`+placeholders(len(ids))+`)
		  AND from_me = 1
		  AND `+statusRank("?")+` > `+statusRank("status"),
		args...,
	)
	return err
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

// SetMentions grava os JIDs mencionados em uma mensagem.
func (d *DB) SetMentions(messageID string, jids []string) error {
	for _, jid := range jids {
		if jid == "" {
			continue
		}
		if _, err := d.sql.Exec(
			`INSERT INTO mentions (message_id, jid) VALUES (?, ?) ON CONFLICT DO NOTHING`,
			messageID, jid,
		); err != nil {
			return err
		}
	}
	return nil
}

// MentionsForMessages carrega os JIDs mencionados de várias mensagens.
func (d *DB) MentionsForMessages(ids []string) (map[string][]string, error) {
	result := map[string][]string{}
	if len(ids) == 0 {
		return result, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := d.sql.Query(
		`SELECT message_id, jid FROM mentions WHERE message_id IN (`+placeholders(len(ids))+`)`,
		args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var messageID, jid string
		if err := rows.Scan(&messageID, &jid); err != nil {
			return nil, err
		}
		result[messageID] = append(result[messageID], jid)
	}
	return result, rows.Err()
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
		VALUES (?, ?, ?, strftime('%s','now') * 1000)
		ON CONFLICT(message_id, sender_jid) DO UPDATE SET
			emoji = excluded.emoji,
			ts = excluded.ts`,
		messageID, senderJID, emoji,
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
		INSERT INTO stars (message_id, ts) VALUES (?, strftime('%s','now') * 1000)
		ON CONFLICT(message_id) DO NOTHING`, messageID)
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
		WHEN 'played' THEN 3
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
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := d.sql.Query(`
		SELECT message_id, sender_jid, emoji, ts
		FROM reactions WHERE message_id IN (`+placeholders(len(ids))+`)
		ORDER BY ts ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Reaction
		if err := rows.Scan(&r.MessageID, &r.SenderJID, &r.Emoji, &r.Timestamp); err != nil {
			return nil, err
		}
		result[r.MessageID] = append(result[r.MessageID], r)
	}
	return result, rows.Err()
}
