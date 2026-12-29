package store

import "time"

// Sticker é uma figurinha favorita sincronizada do celular.
type Sticker struct {
	Hash          string
	Path          string
	Mime          string
	Width         int
	Height        int
	Animated      bool
	Lottie        bool
	MediaKey      []byte
	DirectPath    string
	FileSHA256    []byte
	FileEncSHA256 []byte
	Favorite      bool
	UpdatedAt     int64
}

// UpsertStickerFavorite grava/atualiza uma figurinha favorita.
func (d *DB) UpsertStickerFavorite(s Sticker) error {
	if s.Hash == "" {
		return nil
	}
	_, err := d.sql.Exec(`
		INSERT INTO sticker_favorites (
			hash, path, mimetype, width, height, animated, lottie,
			media_key, direct_path, file_sha256, file_enc_sha256, favorite, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
		ON CONFLICT(hash) DO UPDATE SET
			path = CASE WHEN excluded.path <> '' THEN excluded.path ELSE sticker_favorites.path END,
			mimetype = CASE WHEN excluded.mimetype <> '' THEN excluded.mimetype ELSE sticker_favorites.mimetype END,
			width = CASE WHEN excluded.width > 0 THEN excluded.width ELSE sticker_favorites.width END,
			height = CASE WHEN excluded.height > 0 THEN excluded.height ELSE sticker_favorites.height END,
			animated = CASE WHEN excluded.animated = 1 THEN 1 ELSE sticker_favorites.animated END,
			lottie = CASE WHEN excluded.lottie = 1 THEN 1 ELSE sticker_favorites.lottie END,
			media_key = CASE WHEN length(excluded.media_key) > 0 THEN excluded.media_key ELSE sticker_favorites.media_key END,
			direct_path = CASE WHEN excluded.direct_path <> '' THEN excluded.direct_path ELSE sticker_favorites.direct_path END,
			file_sha256 = CASE WHEN length(excluded.file_sha256) > 0 THEN excluded.file_sha256 ELSE sticker_favorites.file_sha256 END,
			file_enc_sha256 = CASE WHEN length(excluded.file_enc_sha256) > 0 THEN excluded.file_enc_sha256 ELSE sticker_favorites.file_enc_sha256 END,
			favorite = 1,
			updated_at = excluded.updated_at`,
		s.Hash, s.Path, s.Mime, s.Width, s.Height, boolInt(s.Animated), boolInt(s.Lottie),
		s.MediaKey, s.DirectPath, s.FileSHA256, s.FileEncSHA256, time.Now().UnixMilli(),
	)
	return err
}

// RemoveStickerFavorite marca a figurinha como não favorita.
func (d *DB) RemoveStickerFavorite(hash string) error {
	_, err := d.sql.Exec(
		`UPDATE sticker_favorites SET favorite = 0, updated_at = ? WHERE hash = ?`,
		time.Now().UnixMilli(), hash,
	)
	return err
}

// SetStickerPath registra onde o arquivo da figurinha foi salvo.
func (d *DB) SetStickerPath(hash, path string) error {
	_, err := d.sql.Exec(
		`UPDATE sticker_favorites SET path = ?, updated_at = ? WHERE hash = ?`,
		path, time.Now().UnixMilli(), hash,
	)
	return err
}

// ListStickerFavorites devolve as figurinhas favoritas (com arquivo baixado primeiro).
func (d *DB) ListStickerFavorites(limit int) ([]Sticker, error) {
	if limit <= 0 {
		limit = 300
	}
	rows, err := d.sql.Query(`
		SELECT hash, path, mimetype, width, height, animated, lottie,
		       media_key, direct_path, file_sha256, file_enc_sha256, favorite, updated_at
		FROM sticker_favorites
		WHERE favorite = 1
		ORDER BY (path <> '') DESC, updated_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Sticker
	for rows.Next() {
		var s Sticker
		var animated, lottie, favorite int
		if err := rows.Scan(
			&s.Hash, &s.Path, &s.Mime, &s.Width, &s.Height, &animated, &lottie,
			&s.MediaKey, &s.DirectPath, &s.FileSHA256, &s.FileEncSHA256, &favorite, &s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		s.Animated = animated != 0
		s.Lottie = lottie != 0
		s.Favorite = favorite != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetStickerFavorite devolve uma figurinha pelo hash.
func (d *DB) GetStickerFavorite(hash string) (Sticker, error) {
	var s Sticker
	var animated, lottie, favorite int
	err := d.sql.QueryRow(`
		SELECT hash, path, mimetype, width, height, animated, lottie,
		       media_key, direct_path, file_sha256, file_enc_sha256, favorite, updated_at
		FROM sticker_favorites WHERE hash = ?`, hash,
	).Scan(
		&s.Hash, &s.Path, &s.Mime, &s.Width, &s.Height, &animated, &lottie,
		&s.MediaKey, &s.DirectPath, &s.FileSHA256, &s.FileEncSHA256, &favorite, &s.UpdatedAt,
	)
	if err != nil {
		return Sticker{}, err
	}
	s.Animated = animated != 0
	s.Lottie = lottie != 0
	s.Favorite = favorite != 0
	return s, nil
}

// CountStickerFavorites conta as figurinhas favoritas conhecidas.
func (d *DB) CountStickerFavorites() (int, error) {
	var n int
	err := d.sql.QueryRow(`SELECT COUNT(1) FROM sticker_favorites WHERE favorite = 1`).Scan(&n)
	return n, err
}

// StickersWithoutFile devolve favoritas que ainda não têm arquivo local.
func (d *DB) StickersWithoutFile(limit int) ([]Sticker, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := d.sql.Query(`
		SELECT hash, path, mimetype, width, height, animated, lottie,
		       media_key, direct_path, file_sha256, file_enc_sha256, favorite, updated_at
		FROM sticker_favorites
		WHERE favorite = 1 AND path = '' AND direct_path <> ''
		ORDER BY updated_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Sticker
	for rows.Next() {
		var s Sticker
		var animated, lottie, favorite int
		if err := rows.Scan(
			&s.Hash, &s.Path, &s.Mime, &s.Width, &s.Height, &animated, &lottie,
			&s.MediaKey, &s.DirectPath, &s.FileSHA256, &s.FileEncSHA256, &favorite, &s.UpdatedAt,
		); err != nil {
			return nil, err
		}
		s.Animated = animated != 0
		s.Lottie = lottie != 0
		s.Favorite = favorite != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

// RecentSticker devolve uma figurinha usada recentemente em conversas.
type RecentSticker struct {
	MessageID string
	Path      string
	Timestamp int64
}

// RecentStickers lista figurinhas já baixadas que apareceram em conversas.
func (d *DB) RecentStickers(limit int) ([]RecentSticker, error) {
	if limit <= 0 {
		limit = 60
	}
	rows, err := d.sql.Query(`
		SELECT m.id, mm.path, MAX(m.ts) AS max_ts
		FROM messages m
		JOIN message_media mm ON mm.message_id = m.id
		WHERE m.kind = 'sticker' AND m.revoked = 0 AND mm.path <> ''
		GROUP BY mm.path
		ORDER BY max_ts DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RecentSticker
	for rows.Next() {
		var sticker RecentSticker
		if err := rows.Scan(&sticker.MessageID, &sticker.Path, &sticker.Timestamp); err != nil {
			return nil, err
		}
		out = append(out, sticker)
	}
	return out, rows.Err()
}
