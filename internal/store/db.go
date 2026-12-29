// Package store cuida do banco SQLite do aplicativo (chats, mensagens, chamadas).
package store

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// DB é o banco do aplicativo. A sessão do WhatsApp fica em outro arquivo,
// gerenciado pelo sqlstore do whatsmeow.
type DB struct {
	sql *sql.DB
}

func sqliteURI(path string) string {
	r := strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23")
	return "file:" + r.Replace(path)
}

// Open abre (ou cria) o banco do app e aplica as migrations pendentes.
func Open(path string) (*DB, error) {
	dsn := fmt.Sprintf(
		"%s?_foreign_keys=on&_journal_mode=WAL&_busy_timeout=8000&_synchronous=NORMAL"+
			"&_cache_size=-2000&_mmap_size=0&_txlock=immediate",
		sqliteURI(path),
	)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir banco %s: %w", path, err)
	}
	// Pool enxuto (2 conexões, 1 ociosa) evita multiplicar page-caches SQLite na RAM;
	// o page cache do kernel Linux mantém leituras rápidas sem inflar o RSS do processo.
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(30 * time.Second)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping banco %s: %w", path, err)
	}

	store := &DB{sql: db}
	if err := store.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

// Close fecha o banco.
func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	return d.sql.Close()
}

// SQL expõe o *sql.DB para os repositórios.
func (d *DB) SQL() *sql.DB { return d.sql }

// ShrinkMemory libera páginas ociosas do cache interno do SQLite.
func (d *DB) ShrinkMemory() {
	if d == nil || d.sql == nil {
		return
	}
	_, _ = d.sql.Exec(`PRAGMA shrink_memory`)
}

func (d *DB) migrate() error {
	if _, err := d.sql.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			applied_at INTEGER NOT NULL
		)`); err != nil {
		return fmt.Errorf("criar schema_migrations: %w", err)
	}

	names, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("listar migrations: %w", err)
	}
	sort.Slice(names, func(i, j int) bool {
		vi, ei := migrationVersion(names[i])
		vj, ej := migrationVersion(names[j])
		if ei == nil && ej == nil && vi != vj {
			return vi < vj
		}
		return names[i] < names[j]
	})

	for _, name := range names {
		version, err := migrationVersion(name)
		if err != nil {
			return err
		}

		var applied int
		if err := d.sql.QueryRow(
			`SELECT COUNT(1) FROM schema_migrations WHERE version = ?`, version,
		).Scan(&applied); err != nil {
			return fmt.Errorf("consultar migration %d: %w", version, err)
		}
		if applied > 0 {
			continue
		}

		body, err := migrationsFS.ReadFile(name)
		if err != nil {
			return fmt.Errorf("ler migration %s: %w", name, err)
		}

		tx, err := d.sql.Begin()
		if err != nil {
			return fmt.Errorf("iniciar migration %s: %w", name, err)
		}
		if _, err := tx.Exec(string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("aplicar migration %s: %w", name, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			version, time.Now().UnixMilli(),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("registrar migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}

	return nil
}

func migrationVersion(name string) (int, error) {
	base := strings.TrimSuffix(filepath.Base(name), ".sql")
	prefix, _, ok := strings.Cut(base, "_")
	if !ok {
		return 0, fmt.Errorf("nome de migration inválido: %s", name)
	}
	version, err := strconv.Atoi(prefix)
	if err != nil {
		return 0, fmt.Errorf("versão inválida em %s: %w", name, err)
	}
	return version, nil
}

// GetSetting lê uma configuração persistida.
func (d *DB) GetSetting(key string) (string, error) {
	var value string
	err := d.sql.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ler setting %q: %w", key, err)
	}
	return value, nil
}

// SetSetting grava (ou substitui) uma configuração.
func (d *DB) SetSetting(key, value string) error {
	_, err := d.sql.Exec(`
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		key, value,
	)
	if err != nil {
		return fmt.Errorf("gravar setting %q: %w", key, err)
	}
	return nil
}
