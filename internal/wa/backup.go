package wa

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// Backup grava uma cópia consistente do banco do app via VACUUM INTO.
func (m *Manager) Backup(path string) error {
	if path == "" {
		return errors.New("informe o destino do backup")
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("preparar backup: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if _, err := m.db.SQL().ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("exportar banco: %w", err)
	}
	return nil
}
