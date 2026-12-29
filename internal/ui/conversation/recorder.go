package conversation

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// voiceRecorder grava o microfone em OGG/Opus via ffmpeg.
type voiceRecorder struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr bytes.Buffer
	path   string
	mu     sync.Mutex
	done   chan error
	closed bool
}

func startRecording() (*voiceRecorder, error) {
	path := filepath.Join(
		os.TempDir(),
		fmt.Sprintf("zapgo-voice-%d.ogg", time.Now().UnixNano()),
	)

	r := &voiceRecorder{
		path: path,
		done: make(chan error, 1),
	}
	cmd := exec.Command(
		"ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
		"-f", "pulse", "-i", "default",
		"-ac", "1", "-ar", "48000", "-c:a", "libopus", "-b:a", "32k",
		"-application", "voip", path,
	)
	cmd.Stderr = &r.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("preparar microfone: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("iniciar gravação: %w", err)
	}
	r.cmd = cmd
	r.stdin = stdin
	go func() {
		r.done <- cmd.Wait()
	}()
	return r, nil
}

// Stop finaliza a gravação e devolve o caminho do OGG (deve ser chamado fora da thread do Qt).
func (r *voiceRecorder) Stop() (string, error) {
	if r == nil {
		return "", errors.New("gravação inativa")
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return "", errors.New("gravação já encerrada")
	}
	r.closed = true
	r.mu.Unlock()

	if r.stdin != nil {
		_, _ = io.WriteString(r.stdin, "q\n")
		_ = r.stdin.Close()
	}
	if r.cmd != nil && r.cmd.Process != nil {
		_ = r.cmd.Process.Signal(os.Interrupt)
	}

	select {
	case <-r.done:
	case <-time.After(4 * time.Second):
		if r.cmd != nil && r.cmd.Process != nil {
			_ = r.cmd.Process.Kill()
		}
		<-r.done
	}

	info, err := os.Stat(r.path)
	if err != nil || info.Size() == 0 {
		_ = os.Remove(r.path)
		if msg := strings.TrimSpace(r.stderr.String()); msg != "" {
			return "", fmt.Errorf("microfone indisponível (%s)", msg)
		}
		return "", errors.New("gravação vazia ou microfone indisponível")
	}
	return r.path, nil
}

// Cancel encerra o processo do ffmpeg e descarta o arquivo temporário.
func (r *voiceRecorder) Cancel() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	r.mu.Unlock()

	if r.stdin != nil {
		_ = r.stdin.Close()
	}
	if r.cmd != nil && r.cmd.Process != nil {
		_ = r.cmd.Process.Kill()
	}
	go func() {
		<-r.done
		_ = os.Remove(r.path)
	}()
}
