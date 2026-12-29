// Package singleinstance garante que apenas uma instância do ZapGo rode por usuário.
package singleinstance

import (
	"fmt"
	"hash/fnv"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// NameFor gera um identificador estável por diretório de dados (um app por base).
func NameFor(key string) string {
	if abs, err := filepath.Abs(key); err == nil {
		key = abs
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(key))
	return fmt.Sprintf("zapgo-%08x", hash.Sum32())
}

// Lock representa a instância principal.
type Lock struct {
	file       *os.File
	listener   net.Listener
	socketPath string

	mu      sync.RWMutex
	notify  func()
	pending bool
	closed  bool
}

func runtimeDir() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" && filepath.IsAbs(dir) {
		return dir
	}
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("zapgo-%d", os.Getuid()))
	_ = os.MkdirAll(dir, 0o700)
	_ = os.Chmod(dir, 0o700)
	return dir
}

// Acquire tenta assumir a instância única. Se já existir outra rodando, tenta
// avisá-la para mostrar a janela e devolve ok=false.
func Acquire(name string) (*Lock, bool) {
	dir := runtimeDir()
	uid := os.Getuid()

	lockPath := filepath.Join(dir, fmt.Sprintf("%s-%d.lock", name, uid))
	socketPath := filepath.Join(dir, fmt.Sprintf("%s-%d.sock", name, uid))

	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		// Sem lock disponível, segue como instância única mesmo assim.
		return &Lock{}, true
	}

	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		notifyExisting(socketPath)
		return nil, false
	}

	// Somos a instância principal: garante um socket limpo.
	_ = os.Remove(socketPath)
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		// Sem socket ainda assim seguimos (o lock já impede duplicatas).
		return &Lock{file: file}, true
	}
	_ = os.Chmod(socketPath, 0o600)

	lock := &Lock{file: file, listener: listener, socketPath: socketPath}
	go lock.accept()
	return lock, true
}

func notifyExisting(socketPath string) {
	for attempt := 0; attempt < 3; attempt++ {
		conn, err := net.DialTimeout("unix", socketPath, 2*time.Second)
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.Write([]byte("show\n"))
		_ = conn.Close()
		return
	}
}

func (l *Lock) accept() {
	for {
		conn, err := l.listener.Accept()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 16)
		n, _ := conn.Read(buf)
		_ = conn.Close()
		if n == 0 {
			continue
		}
		l.mu.Lock()
		cb := l.notify
		if cb == nil {
			l.pending = true
		}
		l.mu.Unlock()
		if cb != nil {
			cb()
		}
	}
}

// SetNotify define o callback chamado quando outra instância tenta abrir.
func (l *Lock) SetNotify(fn func()) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.notify = fn
	fire := l.pending && fn != nil
	l.pending = false
	l.mu.Unlock()
	if fire {
		fn()
	}
}

// Close libera o lock e o socket.
func (l *Lock) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.closed = true
	l.mu.Unlock()

	if l.listener != nil {
		_ = l.listener.Close()
	}
	if l.socketPath != "" {
		_ = os.Remove(l.socketPath)
	}
	if l.file != nil {
		_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
		_ = l.file.Close()
	}
}
