// Package config resolve os caminhos e as configurações locais do ZapGo.
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// AppName é usado nos caminhos XDG e no nome da aplicação.
const AppName = "zapgo"

// Config guarda os caminhos usados pelo aplicativo.
type Config struct {
	DataDir  string
	AppDB    string
	WADB     string
	MediaDir string
	LogDir   string
}

// Load resolve os diretórios do app, criando-os se necessário.
//
// A variável ZAPGO_DATA_DIR tem prioridade; depois XDG_DATA_HOME/zapgo e,
// por fim, ~/.local/share/zapgo.
func Load() (*Config, error) {
	dataDir := os.Getenv("ZAPGO_DATA_DIR")
	if dataDir == "" {
		if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" && filepath.IsAbs(xdg) {
			dataDir = filepath.Join(xdg, AppName)
		} else {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, fmt.Errorf("descobrir home do usuário: %w", err)
			}
			dataDir = filepath.Join(home, ".local", "share", AppName)
		}
	}
	if abs, err := filepath.Abs(dataDir); err == nil {
		dataDir = abs
	}

	cfg := &Config{
		DataDir:  dataDir,
		AppDB:    filepath.Join(dataDir, "app.db"),
		WADB:     filepath.Join(dataDir, "wa.db"),
		MediaDir: filepath.Join(dataDir, "media"),
		LogDir:   filepath.Join(dataDir, "logs"),
	}

	for _, dir := range []string{cfg.DataDir, cfg.MediaDir, cfg.LogDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("criar diretório %s: %w", dir, err)
		}
	}
	if err := os.Chmod(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("ajustar permissões de %s: %w", cfg.DataDir, err)
	}

	return cfg, nil
}
