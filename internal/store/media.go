package store

import (
	"database/sql"
	"fmt"
)

// Media guarda os metadados e os caminhos locais de uma mídia.
type Media struct {
	MessageID     string
	Mime          string
	FileName      string
	Title         string
	Size          int64
	Width         int
	Height        int
	DurationMs    int64
	Path          string
	ThumbPath     string
	Downloaded    bool
	MediaKey      []byte
	DirectPath    string
	FileSHA256    []byte
	FileEncSHA256 []byte
	MediaType     string
	Waveform      []byte
	IsAnimated    bool

	// Thumb é transiente: bytes da miniatura embutida no protobuf.
	Thumb []byte
}

// UpsertMedia grava os metadados de mídia de uma mensagem.
func (d *DB) UpsertMedia(m Media) error {
	_, err := d.sql.Exec(`
		INSERT INTO message_media (
			message_id, mime, file_name, size, width, height, duration_ms,
			path, thumb_path, downloaded, media_key, direct_path,
			file_sha256, file_enc_sha256, media_type, waveform, title, is_animated
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(message_id) DO NOTHING`,
		m.MessageID, m.Mime, m.FileName, m.Size, m.Width, m.Height, m.DurationMs,
		m.Path, m.ThumbPath, boolInt(m.Downloaded), m.MediaKey, m.DirectPath,
		m.FileSHA256, m.FileEncSHA256, m.MediaType, m.Waveform, m.Title,
		boolInt(m.IsAnimated),
	)
	if err != nil {
		return fmt.Errorf("gravar mídia %s: %w", m.MessageID, err)
	}
	return nil
}

// GetMedia carrega os metadados de mídia de uma mensagem.
func (d *DB) GetMedia(messageID string) (Media, error) {
	var m Media
	var downloaded, animated int
	var mime, fileName, path, thumbPath, directPath, mediaType, title sql.NullString

	err := d.sql.QueryRow(`
		SELECT message_id, mime, file_name, size, width, height, duration_ms,
		       path, thumb_path, downloaded, media_key, direct_path,
		       file_sha256, file_enc_sha256, media_type, waveform, title, is_animated
		FROM message_media WHERE message_id = ?`, messageID,
	).Scan(
		&m.MessageID, &mime, &fileName, &m.Size, &m.Width, &m.Height, &m.DurationMs,
		&path, &thumbPath, &downloaded, &m.MediaKey, &directPath,
		&m.FileSHA256, &m.FileEncSHA256, &mediaType, &m.Waveform, &title, &animated,
	)
	if err != nil {
		return Media{}, err
	}

	m.Mime = mime.String
	m.FileName = fileName.String
	m.Path = path.String
	m.ThumbPath = thumbPath.String
	m.DirectPath = directPath.String
	m.MediaType = mediaType.String
	m.Title = title.String
	m.Downloaded = downloaded != 0
	m.IsAnimated = animated != 0
	return m, nil
}

// SetMediaThumb registra o caminho da miniatura e atualiza o preview da conversa.
func (d *DB) SetMediaThumb(messageID, thumbPath string) error {
	if thumbPath == "" {
		return nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`UPDATE message_media SET thumb_path = ? WHERE message_id = ?`,
		thumbPath, messageID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`UPDATE chats SET preview_thumb = ? WHERE last_message_id = ?`,
		thumbPath, messageID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// SetMediaDownloaded marca a mídia como baixada e registra os caminhos.
func (d *DB) SetMediaDownloaded(messageID, path, thumbPath string) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`
		UPDATE message_media SET downloaded = 1, path = ?,
			thumb_path = CASE WHEN ? <> '' THEN ? ELSE thumb_path END
		WHERE message_id = ?`,
		path, thumbPath, thumbPath, messageID,
	); err != nil {
		return err
	}
	// Mantém a miniatura da lista de conversas atualizada.
	preview := thumbPath
	if preview == "" {
		preview = path
	}
	if preview != "" {
		if _, err := tx.Exec(
			`UPDATE chats SET preview_thumb = ? WHERE last_message_id = ?`, preview, messageID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdateMediaDirectPath atualiza o caminho direto após um media retry.
func (d *DB) UpdateMediaDirectPath(messageID, directPath string) error {
	_, err := d.sql.Exec(
		`UPDATE message_media SET direct_path = ? WHERE message_id = ?`,
		directPath, messageID,
	)
	return err
}

// MediaForMessages carrega metadados de várias mídias de uma vez.
func (d *DB) MediaForMessages(ids []string) (map[string]Media, error) {
	result := map[string]Media{}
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
			SELECT message_id, mime, file_name, size, width, height, duration_ms,
			       path, thumb_path, downloaded, media_key, direct_path,
			       file_sha256, file_enc_sha256, media_type, waveform, title, is_animated
			FROM message_media WHERE message_id IN (`+placeholders(len(chunk))+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m Media
			var downloaded, animated int
			var mime, fileName, path, thumbPath, directPath, mediaType, title sql.NullString
			if err := rows.Scan(
				&m.MessageID, &mime, &fileName, &m.Size, &m.Width, &m.Height, &m.DurationMs,
				&path, &thumbPath, &downloaded, &m.MediaKey, &directPath,
				&m.FileSHA256, &m.FileEncSHA256, &mediaType, &m.Waveform, &title, &animated,
			); err != nil {
				rows.Close()
				return nil, err
			}
			m.Mime = mime.String
			m.FileName = fileName.String
			m.Path = path.String
			m.ThumbPath = thumbPath.String
			m.DirectPath = directPath.String
			m.MediaType = mediaType.String
			m.Title = title.String
			m.Downloaded = downloaded != 0
			m.IsAnimated = animated != 0
			result[m.MessageID] = m
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return result, nil
}
