package store

import (
	"fmt"
)

// ImportBatch grava várias mensagens (e mídias) em uma única transação.
// É usado pelo HistorySync para reduzir drasticamente o custo de I/O.
func (d *DB) ImportBatch(messages []Message, medias []Media) (int, error) {
	if len(messages) == 0 && len(medias) == 0 {
		return 0, nil
	}

	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	messageStmt, err := tx.Prepare(`
		INSERT INTO messages (
			id, chat_jid, sender_jid, sender_name, from_me, ts, kind, text,
			caption, quoted_id, status, revoked, view_once, read_local
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO NOTHING`)
	if err != nil {
		return 0, err
	}
	defer messageStmt.Close()

	inserted := 0
	for _, m := range messages {
		res, err := messageStmt.Exec(
			m.ID, m.ChatJID, m.SenderJID, m.SenderName, boolInt(m.FromMe), m.Timestamp,
			m.Kind, m.Text, m.Caption, m.QuotedID, m.Status, boolInt(m.Revoked),
			boolInt(m.ViewOnce), boolInt(m.ReadLocal),
		)
		if err != nil {
			return inserted, fmt.Errorf("importar mensagem %s: %w", m.ID, err)
		}
		if affected, err := res.RowsAffected(); err == nil {
			inserted += int(affected)
		}
	}

	if len(medias) > 0 {
		mediaStmt, err := tx.Prepare(`
			INSERT INTO message_media (
				message_id, mime, file_name, size, width, height, duration_ms,
				path, thumb_path, downloaded, media_key, direct_path,
				file_sha256, file_enc_sha256, media_type, waveform, title, is_animated
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(message_id) DO NOTHING`)
		if err != nil {
			return inserted, err
		}
		defer mediaStmt.Close()

		for _, m := range medias {
			if _, err := mediaStmt.Exec(
				m.MessageID, m.Mime, m.FileName, m.Size, m.Width, m.Height, m.DurationMs,
				m.Path, m.ThumbPath, boolInt(m.Downloaded), m.MediaKey, m.DirectPath,
				m.FileSHA256, m.FileEncSHA256, m.MediaType, m.Waveform, m.Title,
				boolInt(m.IsAnimated),
			); err != nil {
				return inserted, fmt.Errorf("importar mídia %s: %w", m.MessageID, err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return inserted, err
	}
	return inserted, nil
}
