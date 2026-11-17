package wa

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/appstate"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"google.golang.org/protobuf/proto"
)

var (
	stickerMu       sync.Mutex
	stickerInflight = map[string]bool{}
)

// handleFavoriteSticker sincroniza favoritos/desfavoritos vindos do celular.
func (m *Manager) handleFavoriteSticker(evt *events.FavoriteSticker) {
	if evt == nil || evt.FileSHA256 == "" {
		return
	}
	action := evt.Action
	if action == nil {
		return
	}

	if action.IsFavorite != nil && !action.GetIsFavorite() {
		_ = m.db.RemoveStickerFavorite(evt.FileSHA256)
		m.emit(Event{Type: EventStickers})
		return
	}

	sticker := store.Sticker{
		Hash:          evt.FileSHA256,
		Mime:          action.GetMimetype(),
		Width:         int(action.GetWidth()),
		Height:        int(action.GetHeight()),
		Lottie:        action.GetIsLottie(),
		MediaKey:      action.GetMediaKey(),
		DirectPath:    action.GetDirectPath(),
		FileEncSHA256: action.GetFileEncSHA256(),
		Favorite:      true,
	}
	if err := m.db.UpsertStickerFavorite(sticker); err != nil {
		m.log.Warnf("salvar figurinha favorita: %v", err)
		return
	}
	m.emit(Event{Type: EventStickers})
	go m.downloadSticker(evt.FileSHA256)
}

// syncStickerFavorites busca a lista completa de favoritas (uma vez, se ainda
// não temos nenhuma) e baixa as que faltam.
func (m *Manager) syncStickerFavorites() {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	count, err := m.db.CountStickerFavorites()
	if err == nil && count == 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		if err := cs.client.FetchAppState(ctx, appstate.WAPatchRegularLow, true, false); err != nil {
			m.log.Warnf("sincronizar figurinhas favoritas: %v", err)
		}
		cancel()
	}

	m.downloadMissingStickers()
}

// downloadMissingStickers baixa favoritas que ainda não têm arquivo local.
func (m *Manager) downloadMissingStickers() {
	stickers, err := m.db.StickersWithoutFile(80)
	if err != nil {
		return
	}
	for _, sticker := range stickers {
		m.downloadSticker(sticker.Hash)
	}
}

// downloadSticker baixa e guarda o arquivo de uma figurinha favorita.
func (m *Manager) downloadSticker(hash string) {
	if hash == "" {
		return
	}

	sticker, err := m.db.GetStickerFavorite(hash)
	if err != nil {
		return
	}
	if sticker.Path != "" {
		if _, statErr := os.Stat(sticker.Path); statErr == nil {
			return
		}
	}
	if sticker.DirectPath == "" {
		return
	}

	stickerMu.Lock()
	if stickerInflight[hash] {
		stickerMu.Unlock()
		return
	}
	stickerInflight[hash] = true
	stickerMu.Unlock()
	defer func() {
		stickerMu.Lock()
		delete(stickerInflight, hash)
		stickerMu.Unlock()
	}()

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	data, err := cs.client.DownloadMediaWithPath(
		ctx, sticker.DirectPath, sticker.FileEncSHA256, sticker.FileSHA256,
		sticker.MediaKey, whatsmeow.MediaImage, "", false,
	)
	if err != nil {
		m.log.Warnf("baixar figurinha %s: %v", hash, err)
		return
	}

	dir := filepath.Join(m.cfg.MediaDir, "stickers")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	path := filepath.Join(dir, safeID(hash)+".webp")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return
	}

	sticker.Path = path
	sticker.Animated = isAnimatedStickerData(data)
	_ = m.db.UpsertStickerFavorite(sticker)
	_ = m.db.SetStickerPath(hash, path)
	m.emit(Event{Type: EventStickers})
}

func isAnimatedStickerData(data []byte) bool {
	if bytes.HasPrefix(data, []byte("GIF8")) {
		return true
	}
	if bytes.HasPrefix(data, []byte("RIFF")) && bytes.Contains(data[:min(len(data), 64)], []byte("WEBP")) {
		return bytes.Contains(data, []byte("ANIM"))
	}
	return false
}

// StickerFavorites lista as figurinhas favoritas sincronizadas.
func (m *Manager) StickerFavorites() ([]store.Sticker, error) {
	return m.db.ListStickerFavorites(300)
}

// SendStickerFavorite envia uma figurinha favorita para a conversa.
func (m *Manager) SendStickerFavorite(ctx context.Context, chatJID, hash string) (store.Message, error) {
	sticker, err := m.db.GetStickerFavorite(hash)
	if err != nil {
		return store.Message{}, errors.New("figurinha não encontrada")
	}
	if sticker.Path == "" {
		m.downloadSticker(hash)
		sticker, err = m.db.GetStickerFavorite(hash)
		if err != nil || sticker.Path == "" {
			return store.Message{}, errors.New("figurinha ainda não foi baixada")
		}
	}

	data, err := os.ReadFile(sticker.Path)
	if err != nil {
		return store.Message{}, fmt.Errorf("ler figurinha: %w", err)
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return store.Message{}, errors.New("WhatsApp desconectado")
	}

	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return store.Message{}, fmt.Errorf("conversa inválida: %w", err)
	}

	up, err := cs.client.Upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		return store.Message{}, fmt.Errorf("enviar figurinha: %w", err)
	}

	animated := sticker.Animated || isAnimatedStickerData(data)
	width, height := sticker.Width, sticker.Height
	if width <= 0 || height <= 0 {
		width, height = 512, 512
	}
	mime := sticker.Mime
	if strings.TrimSpace(mime) == "" {
		mime = "image/webp"
	}

	outgoing := &waE2E.Message{StickerMessage: &waE2E.StickerMessage{
		URL:           proto.String(up.URL),
		DirectPath:    proto.String(up.DirectPath),
		MediaKey:      up.MediaKey,
		FileSHA256:    up.FileSHA256,
		FileEncSHA256: up.FileEncSHA256,
		FileLength:    proto.Uint64(uint64(len(data))),
		Mimetype:      proto.String(mime),
		Width:         proto.Uint32(uint32(width)),
		Height:        proto.Uint32(uint32(height)),
		IsAnimated:    proto.Bool(animated),
		IsLottie:      proto.Bool(sticker.Lottie),
	}}

	resp, err := cs.client.SendMessage(ctx, jid, outgoing)
	if err != nil {
		return store.Message{}, fmt.Errorf("enviar figurinha: %w", err)
	}

	ts := resp.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}
	messageID := string(resp.ID)
	if messageID == "" {
		return store.Message{}, errors.New("o servidor não devolveu o ID da mensagem")
	}

	localPath := m.mediaFilePath(messageID, "webp")
	if err := os.MkdirAll(filepath.Dir(localPath), 0o700); err == nil {
		_ = os.WriteFile(localPath, data, 0o600)
	}

	senderJID := ""
	if cs.client.Store.ID != nil {
		senderJID = cs.client.Store.ID.ToNonAD().String()
	}

	msg := store.Message{
		ID:        messageID,
		ChatJID:   chatJID,
		SenderJID: senderJID,
		FromMe:    true,
		Timestamp: ts.UnixMilli(),
		Kind:      "sticker",
		Status:    "sent",
		ReadLocal: true,
	}

	inserted, err := m.db.InsertMessage(msg)
	if err != nil {
		return store.Message{}, err
	}
	if !inserted {
		return msg, nil
	}
	_ = m.db.UpsertMedia(store.Media{
		MessageID:     messageID,
		Mime:          mime,
		Size:          int64(len(data)),
		Width:         width,
		Height:        height,
		Path:          localPath,
		Downloaded:    true,
		MediaKey:      up.MediaKey,
		DirectPath:    up.DirectPath,
		FileSHA256:    up.FileSHA256,
		FileEncSHA256: up.FileEncSHA256,
		MediaType:     string(whatsmeow.MediaImage),
		IsAnimated:    animated,
	})
	_ = m.db.TouchChat(msg, false, "")

	chat, _ := m.db.GetChat(chatJID)
	m.emit(Event{Type: EventMessage, Message: msg, Chat: chat, ChatJID: chatJID})
	return msg, nil
}
