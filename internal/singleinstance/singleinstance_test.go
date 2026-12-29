package singleinstance

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNameForCanonicalizesRelativePaths(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "app.db")

	orig, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}

	absName := NameFor(dbPath)
	relName := NameFor("./app.db")
	if absName != relName {
		t.Fatalf("NameFor divergiu entre absoluto (%q) e relativo (%q)", absName, relName)
	}
}

func TestAcquireAndNotifyRoundTrip(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	name := NameFor(filepath.Join(t.TempDir(), "app.db"))

	lock, first := Acquire(name)
	if !first || lock == nil {
		t.Fatalf("primeira instância falhou: first=%v lock=%v", first, lock)
	}
	defer lock.Close()

	// Segunda tentativa antes de SetNotify deve enfileirar a notificação pendente.
	lock2, first2 := Acquire(name)
	if first2 || lock2 != nil {
		t.Fatalf("segunda instância inesperada: lock=%v first=%v", lock2, first2)
	}

	notified := make(chan struct{}, 1)
	lock.SetNotify(func() {
		select {
		case notified <- struct{}{}:
		default:
		}
	})

	select {
	case <-notified:
	case <-time.After(2 * time.Second):
		t.Fatal("notificação antecipada não foi entregue após SetNotify")
	}
}
