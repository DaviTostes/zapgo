package store

import "time"

// Call registra uma chamada de voz/vídeo.
type Call struct {
	ID         string
	PeerJID    string
	Direction  string
	Media      string
	Status     string
	StartedAt  int64
	EndedAt    int64
	DurationMs int64
}

// SaveCall cria/atualiza o registro de uma chamada.
func (d *DB) SaveCall(c Call) error {
	if c.StartedAt == 0 {
		c.StartedAt = time.Now().UnixMilli()
	}
	if c.Direction != "in" && c.Direction != "out" {
		c.Direction = "in"
	}
	if c.Media != "audio" && c.Media != "video" {
		c.Media = "audio"
	}
	_, err := d.sql.Exec(`
		INSERT INTO calls (id, peer_jid, direction, media, status, started_at, ended_at, duration_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			status = excluded.status,
			ended_at = excluded.ended_at,
			duration_ms = excluded.duration_ms`,
		c.ID, c.PeerJID, c.Direction, c.Media, c.Status, c.StartedAt, c.EndedAt, c.DurationMs,
	)
	return err
}

// UpdateCall atualiza o estado final da chamada.
func (d *DB) UpdateCall(id, status string, endedAt, durationMs int64) error {
	_, err := d.sql.Exec(
		`UPDATE calls SET status = ?, ended_at = ?, duration_ms = ? WHERE id = ?`,
		status, endedAt, durationMs, id,
	)
	return err
}

// ListCalls devolve o histórico de chamadas, mais recentes primeiro.
func (d *DB) ListCalls(limit int) ([]Call, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.sql.Query(`
		SELECT id, peer_jid, direction, media, status, started_at, ended_at, duration_ms
		FROM calls ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var calls []Call
	for rows.Next() {
		var c Call
		if err := rows.Scan(
			&c.ID, &c.PeerJID, &c.Direction, &c.Media, &c.Status,
			&c.StartedAt, &c.EndedAt, &c.DurationMs,
		); err != nil {
			return nil, err
		}
		calls = append(calls, c)
	}
	return calls, rows.Err()
}
