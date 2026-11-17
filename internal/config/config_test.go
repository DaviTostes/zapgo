package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadUsesEnvOverride(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dados")
	t.Setenv("ZAPGO_DATA_DIR", dir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DataDir != dir {
		t.Fatalf("DataDir = %q, quer %q", cfg.DataDir, dir)
	}
	if cfg.AppDB != filepath.Join(dir, "app.db") {
		t.Fatalf("AppDB = %q", cfg.AppDB)
	}

	for _, path := range []string{cfg.DataDir, cfg.MediaDir, cfg.LogDir} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
		if !info.IsDir() {
			t.Fatalf("%s não é diretório", path)
		}
	}
}
