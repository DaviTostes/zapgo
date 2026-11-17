package conversation

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// voiceRecorder grava o microfone em OGG/Opus via ffmpeg.
type voiceRecorder struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	path  string
}

func startRecording() (*voiceRecorder, error) {
	path := filepath.Join(
		os.TempDir(),
		fmt.Sprintf("zapgo-voice-%d.ogg", time.Now().UnixNano()),
	)

	cmd := exec.Command(
		"ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
		"-f", "pulse", "-i", "default",
		"-ac", "1", "-ar", "48000", "-c:a", "libopus", "-b:a", "32k",
		"-application", "voip", path,
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("preparar microfone: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("iniciar gravação: %w", err)
	}
	return &voiceRecorder{cmd: cmd, stdin: stdin, path: path}, nil
}

// Stop finaliza a gravação e devolve o caminho do OGG.
func (r *voiceRecorder) Stop() (string, error) {
	_ = r.stdin.Close()
	_ = r.cmd.Process.Signal(os.Interrupt)

	done := make(chan error, 1)
	go func() { done <- r.cmd.Wait() }()

	select {
	case <-done:
	case <-time.After(6 * time.Second):
		_ = r.cmd.Process.Kill()
		<-done
	}

	info, err := os.Stat(r.path)
	if err != nil || info.Size() == 0 {
		_ = os.Remove(r.path)
		return "", errors.New("gravação vazia ou microfone indisponível")
	}
	return r.path, nil
}
