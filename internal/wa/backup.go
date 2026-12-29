package wa

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Backup grava uma cópia consistente do banco do app via VACUUM INTO em arquivo
// temporário e substitui o destino atomicamente.
func (m *Manager) Backup(path string) error {
	if path == "" {
		return errors.New("informe o destino do backup")
	}
	absDest, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("destino inválido: %w", err)
	}
	if m.cfg != nil {
		if absApp, err := filepath.Abs(m.cfg.AppDB); err == nil && absApp == absDest {
			return errors.New("o destino do backup não pode ser o banco em uso")
		}
		if absWA, err := filepath.Abs(m.cfg.WADB); err == nil && absWA == absDest {
			return errors.New("o destino do backup não pode ser o banco da sessão")
		}
	}

	dir := filepath.Dir(absDest)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("preparar diretório de backup: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".zapgo-backup-*.db")
	if err != nil {
		return fmt.Errorf("preparar backup: %w", err)
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	_ = os.Remove(tmpPath)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if _, err := m.db.SQL().ExecContext(ctx, `VACUUM INTO ?`, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("exportar banco: %w", err)
	}
	if err := os.Rename(tmpPath, absDest); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("finalizar backup: %w", err)
	}
	return nil
}

// writeFileAtomic escreve dados em um arquivo temporário na mesma pasta e renomeia
// atomicamente para evitar leituras de arquivos parciais por os.Stat concorrente.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
