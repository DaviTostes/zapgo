package wa

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
)

// Media devolve os metadados locais de uma mídia.
func (m *Manager) Media(messageID string) (store.Media, error) {
	return m.db.GetMedia(messageID)
}

// EnsureMedia baixa automaticamente imagens e figurinhas pequenas.
func (m *Manager) EnsureMedia(messageID string) {
	media, err := m.db.GetMedia(messageID)
	if err != nil || media.Downloaded || media.DirectPath == "" {
		return
	}
	if media.MediaType != string(whatsmeow.MediaImage) || media.Size > 16<<20 {
		return
	}
	if m.mediaSem == nil {
		return
	}
	m.mediaMu.Lock()
	_, busy := m.inflightMedia[messageID]
	m.mediaMu.Unlock()
	if busy {
		return
	}

	go func() {
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				select {
				case <-m.rootDone():
					return
				case <-time.After(time.Duration(attempt) * 3 * time.Second):
				}
			}

			select {
			case m.mediaSem <- struct{}{}:
			case <-m.rootDone():
				return
			}
			baseCtx := m.root
			if baseCtx == nil {
				baseCtx = context.Background()
			}
			ctx, cancel := context.WithTimeout(baseCtx, 2*time.Minute)
			_, err := m.DownloadMedia(ctx, messageID)
			cancel()
			<-m.mediaSem

			if err == nil || shouldRetryMedia(err) {
				return
			}
		}
	}()
}

// DownloadMedia baixa e salva a mídia de uma mensagem.
func (m *Manager) DownloadMedia(ctx context.Context, messageID string) (resMedia store.Media, resErr error) {
	m.mediaMu.Lock()
	if m.inflightMedia == nil {
		m.inflightMedia = map[string]*mediaInflight{}
	}
	if entry, busy := m.inflightMedia[messageID]; busy {
		m.mediaMu.Unlock()
		select {
		case <-entry.done:
			return entry.media, entry.err
		case <-ctx.Done():
			return store.Media{}, ctx.Err()
		}
	}
	entry := &mediaInflight{done: make(chan struct{})}
	m.inflightMedia[messageID] = entry
	m.mediaMu.Unlock()

	defer func() {
		entry.media = resMedia
		entry.err = resErr
		m.mediaMu.Lock()
		delete(m.inflightMedia, messageID)
		close(entry.done)
		m.mediaMu.Unlock()
	}()

	media, err := m.db.GetMedia(messageID)
	if err != nil {
		return store.Media{}, fmt.Errorf("mídia não encontrada: %w", err)
	}
	if media.Path != "" {
		if _, statErr := os.Stat(media.Path); statErr == nil {
			if !media.Downloaded {
				_ = m.db.SetMediaDownloaded(messageID, media.Path, media.ThumbPath)
				media.Downloaded = true
			}
			return media, nil
		}
	}
	if media.DirectPath == "" {
		if len(media.MediaKey) > 0 {
			go m.requestMediaRetry(messageID)
		}
		return store.Media{}, errors.New("mídia sem caminho de download")
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil {
		return store.Media{}, errors.New("WhatsApp desconectado")
	}

	data, err := cs.client.DownloadMediaWithPath(
		ctx, media.DirectPath, media.FileEncSHA256, media.FileSHA256,
		media.MediaKey, whatsmeow.MediaType(media.MediaType), "", false,
	)
	if err != nil {
		m.log.Warnf("baixar mídia %s: %v", messageID, err)
		if shouldRetryMedia(err) {
			go m.requestMediaRetry(messageID)
			m.emit(Event{Type: EventMedia, Media: media, Error: "Mídia expirada; pedindo ao celular…"})
			return store.Media{}, fmt.Errorf("mídia expirada: %w", err)
		}
		m.emit(Event{Type: EventMedia, Media: media, Error: err.Error()})
		return store.Media{}, fmt.Errorf("baixar mídia: %w", err)
	}

	path := m.mediaFilePath(messageID, extForMedia(media))
	if err := writeFileAtomic(path, data, 0o600); err != nil {
		return store.Media{}, err
	}

	thumbPath := media.ThumbPath
	if media.MediaType == string(whatsmeow.MediaVideo) {
		candidate := m.thumbPath(messageID+"_hd", "jpg")
		if err := os.MkdirAll(filepath.Dir(candidate), 0o700); err == nil {
			if err := makeThumb(path, candidate); err == nil {
				thumbPath = candidate
			}
		}
	}

	if err := m.db.SetMediaDownloaded(messageID, path, thumbPath); err != nil {
		return store.Media{}, err
	}

	media.Path = path
	media.ThumbPath = thumbPath
	media.Downloaded = true
	m.emit(Event{Type: EventMedia, Media: media})
	return media, nil
}

// EnsureVideoThumb gera em segundo plano uma miniatura nítida (HD) a partir do vídeo
// já baixado quando a miniatura atual ainda é a versão minúscula/em branco do WhatsApp.
func (m *Manager) EnsureVideoThumb(messageID string) {
	if m == nil || m.cfg == nil || messageID == "" {
		return
	}
	media, err := m.db.GetMedia(messageID)
	if err != nil || !media.Downloaded || media.Path == "" || media.MediaType != string(whatsmeow.MediaVideo) {
		return
	}
	if strings.HasSuffix(media.ThumbPath, "_hd.jpg") {
		if _, err := os.Stat(media.ThumbPath); err == nil {
			return
		}
	}
	if _, err := os.Stat(media.Path); err != nil {
		return
	}

	m.mediaMu.Lock()
	if m.videoThumbInflight == nil {
		m.videoThumbInflight = map[string]bool{}
	}
	if m.videoThumbInflight[messageID] {
		m.mediaMu.Unlock()
		return
	}
	m.videoThumbInflight[messageID] = true
	m.mediaMu.Unlock()

	go func() {
		defer func() {
			m.mediaMu.Lock()
			delete(m.videoThumbInflight, messageID)
			m.mediaMu.Unlock()
		}()

		candidate := m.thumbPath(messageID+"_hd", "jpg")
		if err := os.MkdirAll(filepath.Dir(candidate), 0o700); err != nil {
			return
		}
		if err := makeThumb(media.Path, candidate); err != nil {
			return
		}
		if err := m.db.SetMediaDownloaded(messageID, media.Path, candidate); err != nil {
			return
		}
		media.ThumbPath = candidate
		m.emit(Event{Type: EventMedia, Media: media})
	}()
}

func (m *Manager) persistMedia(messageID string, msg *waE2E.Message) {
	media, ok := m.prepareMedia(messageID, msg)
	if !ok {
		return
	}
	_ = m.db.UpsertMedia(media)
}

// prepareMedia monta os metadados e grava a miniatura embutida no disco.
func (m *Manager) prepareMedia(messageID string, msg *waE2E.Message) (store.Media, bool) {
	media, ok := mediaFromProto(msg)
	if !ok {
		return store.Media{}, false
	}
	media.MessageID = messageID

	if len(media.Thumb) > 0 && m.cfg != nil {
		ext := "jpg"
		if bytes.HasPrefix(media.Thumb, []byte("\x89PNG")) {
			ext = "png"
		}
		path := m.thumbPath(messageID, ext)
		if err := writeFileAtomic(path, media.Thumb, 0o600); err == nil {
			media.ThumbPath = path
		}
	}
	return media, true
}

func mediaFromProto(msg *waE2E.Message) (store.Media, bool) {
	msg = unwrapMessage(msg)
	if msg == nil {
		return store.Media{}, false
	}

	switch {
	case msg.GetImageMessage() != nil:
		return imageMediaFromProto(msg.GetImageMessage()), true

	case msg.GetInstantImageMessage() != nil:
		return imageMediaFromProto(msg.GetInstantImageMessage()), true

	case msg.GetVideoMessage() != nil:
		return videoMediaFromProto(msg.GetVideoMessage()), true

	case msg.GetPtvMessage() != nil:
		return videoMediaFromProto(msg.GetPtvMessage()), true

	case msg.GetAudioMessage() != nil:
		am := msg.GetAudioMessage()
		return store.Media{
			Mime:          am.GetMimetype(),
			Size:          int64(am.GetFileLength()),
			DurationMs:    int64(am.GetSeconds()) * 1000,
			MediaKey:      am.GetMediaKey(),
			DirectPath:    am.GetDirectPath(),
			FileSHA256:    am.GetFileSHA256(),
			FileEncSHA256: am.GetFileEncSHA256(),
			MediaType:     string(whatsmeow.MediaAudio),
			Waveform:      am.GetWaveform(),
		}, true

	case msg.GetDocumentMessage() != nil:
		dm := msg.GetDocumentMessage()
		return store.Media{
			Mime:          dm.GetMimetype(),
			FileName:      dm.GetFileName(),
			Title:         dm.GetTitle(),
			Size:          int64(dm.GetFileLength()),
			MediaKey:      dm.GetMediaKey(),
			DirectPath:    dm.GetDirectPath(),
			FileSHA256:    dm.GetFileSHA256(),
			FileEncSHA256: dm.GetFileEncSHA256(),
			MediaType:     string(whatsmeow.MediaDocument),
		}, true

	case msg.GetStickerMessage() != nil:
		sm := msg.GetStickerMessage()
		return store.Media{
			Mime:          sm.GetMimetype(),
			Size:          int64(sm.GetFileLength()),
			Width:         int(sm.GetWidth()),
			Height:        int(sm.GetHeight()),
			MediaKey:      sm.GetMediaKey(),
			DirectPath:    sm.GetDirectPath(),
			FileSHA256:    sm.GetFileSHA256(),
			FileEncSHA256: sm.GetFileEncSHA256(),
			MediaType:     string(whatsmeow.MediaImage),
			IsAnimated:    sm.GetIsAnimated(),
			Thumb:         sm.GetPngThumbnail(),
		}, true
	}

	return store.Media{}, false
}

func imageMediaFromProto(im *waE2E.ImageMessage) store.Media {
	return store.Media{
		Mime:          im.GetMimetype(),
		Size:          int64(im.GetFileLength()),
		Width:         int(im.GetWidth()),
		Height:        int(im.GetHeight()),
		MediaKey:      im.GetMediaKey(),
		DirectPath:    im.GetDirectPath(),
		FileSHA256:    im.GetFileSHA256(),
		FileEncSHA256: im.GetFileEncSHA256(),
		MediaType:     string(whatsmeow.MediaImage),
		Thumb:         im.GetJPEGThumbnail(),
	}
}

func videoMediaFromProto(vm *waE2E.VideoMessage) store.Media {
	return store.Media{
		Mime:          vm.GetMimetype(),
		Size:          int64(vm.GetFileLength()),
		Width:         int(vm.GetWidth()),
		Height:        int(vm.GetHeight()),
		DurationMs:    int64(vm.GetSeconds()) * 1000,
		MediaKey:      vm.GetMediaKey(),
		DirectPath:    vm.GetDirectPath(),
		FileSHA256:    vm.GetFileSHA256(),
		FileEncSHA256: vm.GetFileEncSHA256(),
		MediaType:     string(whatsmeow.MediaVideo),
		Thumb:         vm.GetJPEGThumbnail(),
	}
}

func (m *Manager) mediaFilePath(messageID, ext string) string {
	return filepath.Join(m.cfg.MediaDir, "files", safeID(messageID)+"."+ext)
}

func (m *Manager) linkThumbPath(messageID string) string {
	return filepath.Join(m.cfg.MediaDir, "links", safeID(messageID)+".jpg")
}

func (m *Manager) thumbPath(messageID, ext string) string {
	return filepath.Join(m.cfg.MediaDir, "thumbs", safeID(messageID)+"."+ext)
}

func extForMedia(media store.Media) string {
	if media.FileName != "" {
		raw := strings.TrimPrefix(strings.ToLower(filepath.Ext(media.FileName)), ".")
		ext := sanitizeExt(raw)
		if ext != "" {
			return ext
		}
	}
	switch strings.ToLower(media.Mime) {
	case "image/jpeg":
		return "jpg"
	case "image/png":
		return "png"
	case "image/webp":
		return "webp"
	case "image/gif":
		return "gif"
	case "video/mp4":
		return "mp4"
	case "video/quicktime":
		return "mov"
	case "audio/ogg", "audio/ogg; codecs=opus":
		return "ogg"
	case "audio/opus":
		return "opus"
	case "audio/mpeg":
		return "mp3"
	case "audio/mp4":
		return "m4a"
	case "application/pdf":
		return "pdf"
	default:
		return "bin"
	}
}

func sanitizeExt(raw string) string {
	if raw == "" || len(raw) > 10 {
		return ""
	}
	for _, r := range raw {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return ""
		}
	}
	return raw
}

func safeID(id string) string {
	var b strings.Builder
	b.Grow(len(id))
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "media"
	}
	return b.String()
}

func makeThumb(input, output string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Usa o filtro thumbnail para evitar o frame 0 em branco/preto (fade-in) e gera prévia nítida.
	cmd := exec.CommandContext(
		ctx, "ffmpeg", "-y", "-i", input,
		"-vf", "thumbnail=36,scale='min(640,iw)':-2", "-frames:v", "1", "-q:v", "3", output,
	)
	if _, err := cmd.CombinedOutput(); err == nil {
		if info, statErr := os.Stat(output); statErr == nil && info.Size() > 0 {
			return nil
		}
	}

	fallback := exec.CommandContext(
		ctx, "ffmpeg", "-y", "-ss", "0", "-i", input,
		"-frames:v", "1", "-vf", "scale='min(640,iw)':-2", "-q:v", "3", output,
	)
	out, err := fallback.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
