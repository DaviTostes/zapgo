package store

import (
	"path/filepath"
	"testing"
)

func TestOpenAppliesMigrationsAndFTS(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")

	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.SQL().Exec(`
		INSERT INTO messages (id, chat_jid, sender_jid, ts, text, caption)
		VALUES ('m1', '5511999999999@s.whatsapp.net', '5511888888888@s.whatsapp.net', 1, 'Olá mundo', '')`,
	); err != nil {
		t.Fatalf("insert message: %v", err)
	}

	var found int
	if err := db.SQL().QueryRow(
		`SELECT COUNT(*) FROM messages_fts WHERE messages_fts MATCH 'ola'`,
	).Scan(&found); err != nil {
		t.Fatalf("buscar no FTS: %v", err)
	}
	if found != 1 {
		t.Fatalf("esperava 1 resultado no FTS, veio %d", found)
	}

	if _, err := db.SQL().Exec(`DELETE FROM messages WHERE id = 'm1'`); err != nil {
		t.Fatalf("delete message: %v", err)
	}

	if err := db.SQL().QueryRow(
		`SELECT COUNT(*) FROM messages_fts WHERE messages_fts MATCH 'ola'`,
	).Scan(&found); err != nil {
		t.Fatalf("buscar no FTS após delete: %v", err)
	}
	if found != 0 {
		t.Fatalf("esperava FTS vazio após delete, veio %d", found)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	if err := db.SetSetting("tema", "escuro"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	got, err := db.GetSetting("tema")
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if got != "escuro" {
		t.Fatalf("esperava %q, veio %q", "escuro", got)
	}
	if missing, err := db.GetSetting("nao-existe"); err != nil || missing != "" {
		t.Fatalf("setting inexistente: got=%q err=%v", missing, err)
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")

	db, err := Open(path)
	if err != nil {
		t.Fatalf("primeiro Open: %v", err)
	}
	_ = db.Close()

	db, err = Open(path)
	if err != nil {
		t.Fatalf("segundo Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	var applied int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("contar migrations: %v", err)
	}
	if applied != 13 {
		t.Fatalf("esperava 13 migrations aplicadas, veio %d", applied)
	}
}
