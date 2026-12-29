package wa

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/appstate"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/proto/waServerSync"
	"github.com/polymorfa/hypermeow/proto/waSyncAction"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"google.golang.org/protobuf/proto"
)

func decodeStickerSHA256(hash string) []byte {
	if hash == "" {
		return nil
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if raw, err := enc.DecodeString(hash); err == nil && len(raw) == 32 {
			return raw
		}
	}
	return nil
}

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
		FileSHA256:    decodeStickerSHA256(evt.FileSHA256),
		FileEncSHA256: action.GetFileEncSHA256(),
		Favorite:      true,
	}
	if err := m.db.UpsertStickerFavorite(sticker); err != nil {
		m.log.Warnf("salvar figurinha favorita: %v", err)
		return
	}
	m.emit(Event{Type: EventStickers})
	go m.downloadSticker(context.Background(), evt.FileSHA256)
}

// syncStickerFavorites sincroniza automaticamente as figurinhas favoritas do celular
// (usando fallback tolerante a LTHash quando o snapshot regular_low do servidor diverge)
// e baixa em paralelo todas as que ainda não estão em disco.
func (m *Manager) syncStickerFavorites() {
	m.stickerSyncMu.Lock()
	defer m.stickerSyncMu.Unlock()

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	count, _ := m.db.CountStickerFavorites()
	needFull := count == 0
	if last, err := m.db.GetSetting("stickers.last_sync"); err == nil && last != "" {
		if when, parseErr := time.Parse(time.RFC3339, last); parseErr == nil {
			cooldown := 30 * time.Minute
			if needFull {
				cooldown = 2 * time.Minute
			}
			if time.Since(when) < cooldown {
				go m.downloadMissingStickers(context.Background())
				return
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	m.stickerSyncing.Store(true)
	m.emit(Event{Type: EventStickers})
	defer func() {
		m.stickerSyncing.Store(false)
		m.emit(Event{Type: EventStickers})
	}()

	cs.client.EmitStickerEventsOnFullSync = true
	cs.client.EmitAppStateEventsOnFullSync = true
	fetchErr := cs.client.FetchAppState(ctx, appstate.WAPatchRegularLow, needFull, false)
	cs.client.EmitAppStateEventsOnFullSync = false

	if fetchErr != nil && (errors.Is(fetchErr, appstate.ErrMismatchingLTHash) ||
		strings.Contains(fetchErr.Error(), "mismatching") ||
		strings.Contains(fetchErr.Error(), "failed to verify")) {
		if _, relaxErr := m.fetchFavoriteStickersRelaxed(ctx, cs); relaxErr == nil {
			fetchErr = nil
		} else {
			fetchErr = relaxErr
		}
	}

	if fetchErr != nil {
		m.logStickerError(fetchErr)
	} else {
		_ = m.db.SetSetting("stickers.last_sync", time.Now().Format(time.RFC3339))
	}

	go m.downloadMissingStickers(context.Background())
}

// EnsureStickersSynced dispara uma sincronização em segundo plano se ainda não há
// favoritas ou se o último sync já expirou.
func (m *Manager) EnsureStickersSynced() {
	go m.syncStickerFavorites()
}

// StickersSyncing informa se há uma sincronização de figurinhas em andamento.
func (m *Manager) StickersSyncing() bool {
	return m.stickerSyncing.Load()
}

// fetchFavoriteStickersRelaxed faz fallback quando o snapshot regular_low do WhatsApp
// falha na verificação de LTHash (comum em contas antigas). A descriptografia AES
// das mutações continua validada pela chave real da conta.
func (m *Manager) fetchFavoriteStickersRelaxed(ctx context.Context, cs *clientSet) (int, error) {
	if cs == nil || cs.client == nil || !cs.client.IsConnected() {
		return 0, errors.New("WhatsApp desconectado")
	}
	internals := cs.client.DangerousInternals()
	proc := appstate.NewProcessor(cs.client.Store, m.log)
	state := appstate.HashState{}
	hasMore := true
	wantSnapshot := true
	found := 0

	for hasMore {
		patches, err := internals.FetchAppStatePatches(ctx, appstate.WAPatchRegularLow, state.Version, wantSnapshot)
		if err != nil {
			return found, err
		}
		wantSnapshot = false
		hasMore = patches.HasMorePatches

		mutations, newState, err := proc.DecodePatches(ctx, patches, state, false)
		if err != nil {
			if errors.Is(err, appstate.ErrKeyNotFound) {
				go internals.RequestMissingAppStateKeys(context.Background(), patches)
			}
			return found, err
		}
		state = newState
		for _, mut := range mutations {
			if len(mut.Index) < 2 || mut.Index[0] != appstate.IndexFavoriteSticker || mut.Index[1] == "" {
				continue
			}
			if mut.Operation == waServerSync.SyncdMutation_REMOVE {
				_ = m.db.RemoveStickerFavorite(mut.Index[1])
				m.emit(Event{Type: EventStickers})
				continue
			}
			if mut.Operation != waServerSync.SyncdMutation_SET || mut.Action == nil {
				continue
			}
			act := mut.Action.GetStickerAction()
			if act == nil {
				continue
			}
			if act.IsFavorite == nil || act.GetIsFavorite() {
				found++
			}
			m.handleFavoriteSticker(&events.FavoriteSticker{
				FileSHA256:   mut.Index[1],
				Action:       act,
				FromFullSync: true,
			})
		}
	}
	return found, nil
}

// downloadMissingStickers baixa favoritas que ainda não têm arquivo local em paralelo.
func (m *Manager) downloadMissingStickers(ctx context.Context) {
	stickers, err := m.db.StickersWithoutFile(300)
	if err != nil || len(stickers) == 0 {
		return
	}
	for _, sticker := range stickers {
		if ctx.Err() != nil {
			return
		}
		hash := sticker.Hash
		go m.downloadSticker(ctx, hash)
	}
}

// downloadSticker baixa e guarda o arquivo de uma figurinha favorita.
func (m *Manager) downloadSticker(ctx context.Context, hash string) {
	if hash == "" || m.cfg == nil {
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

	m.stickerMu.Lock()
	if m.stickerInflight == nil {
		m.stickerInflight = map[string]chan struct{}{}
	}
	if ch, busy := m.stickerInflight[hash]; busy {
		m.stickerMu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
		}
		return
	}
	ch := make(chan struct{})
	m.stickerInflight[hash] = ch
	m.stickerMu.Unlock()
	defer func() {
		m.stickerMu.Lock()
		delete(m.stickerInflight, hash)
		close(ch)
		m.stickerMu.Unlock()
	}()

	if m.stickerSem != nil {
		select {
		case m.stickerSem <- struct{}{}:
			defer func() { <-m.stickerSem }()
		case <-ctx.Done():
			return
		case <-m.rootDone():
			return
		}
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	dlCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	fileSHA := sticker.FileSHA256
	if len(fileSHA) != 32 {
		fileSHA = decodeStickerSHA256(sticker.Hash)
	}

	data, err := cs.client.DownloadMediaWithPath(
		dlCtx, sticker.DirectPath, sticker.FileEncSHA256, fileSHA,
		sticker.MediaKey, whatsmeow.MediaImage, "", len(fileSHA) != 32,
	)
	if err != nil {
		m.log.Warnf("baixar figurinha %s: %v", hash, err)
		return
	}

	ext := ".webp"
	if sticker.Lottie || strings.Contains(strings.ToLower(sticker.Mime), "was") {
		ext = ".was"
	}
	path := filepath.Join(m.cfg.MediaDir, "stickers", safeID(hash)+ext)
	if err := writeFileAtomic(path, data, 0o600); err != nil {
		return
	}

	sticker.Path = path
	sticker.FileSHA256 = fileSHA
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
	needDownload := sticker.Path == ""
	if !needDownload {
		if _, statErr := os.Stat(sticker.Path); statErr != nil {
			needDownload = true
		}
	}
	if needDownload {
		m.downloadSticker(ctx, hash)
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
	_ = writeFileAtomic(localPath, data, 0o600)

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

// SyncStickersNow força a sincronização completa das figurinhas favoritas.
func (m *Manager) SyncStickersNow(ctx context.Context) error {
	m.stickerSyncMu.Lock()
	defer m.stickerSyncMu.Unlock()

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return errors.New("WhatsApp desconectado")
	}

	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return humanizeStickerError(lastErr)
			case <-time.After(time.Duration(attempt) * 3 * time.Second):
			}
		}

		cs.client.EmitAppStateEventsOnFullSync = true
		err := cs.client.FetchAppState(ctx, appstate.WAPatchRegularLow, true, false)
		cs.client.EmitAppStateEventsOnFullSync = false
		if err == nil {
			_ = m.db.SetSetting("stickers.last_sync", time.Now().Format(time.RFC3339))
			go m.downloadMissingStickers(context.Background())
			return nil
		}
		lastErr = err
		m.logStickerError(err)
		if !strings.Contains(err.Error(), "mismatching") && !strings.Contains(err.Error(), "verify") {
			break
		}
	}

	// Fallback tolerante a LTHash quando o snapshot do servidor diverge.
	if lastErr != nil && (errors.Is(lastErr, appstate.ErrMismatchingLTHash) ||
		strings.Contains(lastErr.Error(), "mismatching") ||
		strings.Contains(lastErr.Error(), "failed to verify")) {
		if _, err := m.fetchFavoriteStickersRelaxed(ctx, cs); err == nil {
			_ = m.db.SetSetting("stickers.last_sync", time.Now().Format(time.RFC3339))
			go m.downloadMissingStickers(context.Background())
			return nil
		}
	}

	// Última tentativa: sync incremental.
	if err := cs.client.FetchAppState(ctx, appstate.WAPatchRegularLow, false, false); err == nil {
		_ = m.db.SetSetting("stickers.last_sync", time.Now().Format(time.RFC3339))
		go m.downloadMissingStickers(context.Background())
		return nil
	}
	return humanizeStickerError(lastErr)
}

// RemoveStickerFavorite remove uma figurinha das favoritas (sincronizando com o celular).
func (m *Manager) RemoveStickerFavorite(ctx context.Context, hash string) error {
	if hash == "" {
		return nil
	}
	rawSHA := decodeStickerSHA256(hash)
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs != nil && cs.client.IsConnected() && len(rawSHA) == 32 {
		if patch, err := appstate.BuildFavoriteSticker(rawSHA, &waSyncAction.StickerAction{
			IsFavorite: proto.Bool(false),
		}); err == nil {
			_ = cs.client.SendAppState(ctx, patch)
		}
	}
	_ = m.db.RemoveStickerFavorite(hash)
	m.emit(Event{Type: EventStickers})
	return nil
}

func (m *Manager) logStickerError(err error) {
	if err == nil {
		return
	}
	m.log.Warnf("sincronizar figurinhas: %v", err)
	if m.cfg == nil {
		return
	}
	dir := filepath.Join(m.cfg.DataDir, "logs")
	if mkErr := os.MkdirAll(dir, 0o700); mkErr != nil {
		return
	}
	line := fmt.Sprintf("%s sticker sync: %v\n", time.Now().Format(time.RFC3339), err)
	if file, openErr := os.OpenFile(filepath.Join(dir, "app.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); openErr == nil {
		_, _ = file.WriteString(line)
		_ = file.Close()
	}
}

func humanizeStickerError(err error) error {
	text := err.Error()
	switch {
	case strings.Contains(text, "mismatching") || strings.Contains(text, "failed to verify"):
		return errors.New("o WhatsApp mudou o estado durante a sincronização; tente de novo em instantes")
	case strings.Contains(text, "rate limited") || strings.Contains(text, "429"):
		return errors.New("o WhatsApp limitou a sincronização agora; tente de novo em alguns minutos")
	case strings.Contains(text, "context deadline exceeded") || strings.Contains(text, "timeout"):
		return errors.New("a sincronização demorou demais; tente de novo")
	case strings.Contains(text, "disconnected") || strings.Contains(text, "not connected"):
		return errors.New("WhatsApp desconectado")
	default:
		return err
	}
}

// FavoriteSticker marca/desmarca uma figurinha recebida ou enviada como favorita.
func (m *Manager) FavoriteSticker(ctx context.Context, messageID string, favorite bool) error {
	media, err := m.db.GetMedia(messageID)
	if err != nil {
		return errors.New("mídia não encontrada")
	}
	if media.Path == "" {
		if _, err := m.DownloadMedia(ctx, messageID); err != nil {
			return err
		}
		if media, err = m.db.GetMedia(messageID); err != nil || media.Path == "" {
			return errors.New("figurinha não baixada")
		}
	}

	data, err := os.ReadFile(media.Path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("arquivo vazio")
	}
	hash := sha256.Sum256(data)

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return errors.New("WhatsApp desconectado")
	}

	action := &waSyncAction.StickerAction{
		IsFavorite:    proto.Bool(favorite),
		MediaKey:      media.MediaKey,
		FileEncSHA256: media.FileEncSHA256,
		DirectPath:    proto.String(media.DirectPath),
		Mimetype:      proto.String(media.Mime),
		Width:         proto.Uint32(uint32(media.Width)),
		Height:        proto.Uint32(uint32(media.Height)),
		FileLength:    proto.Uint64(uint64(media.Size)),
	}
	if media.Mime == "" {
		action.Mimetype = proto.String("image/webp")
	}

	patch, err := appstate.BuildFavoriteSticker(hash[:], action)
	if err != nil {
		return err
	}
	if err := cs.client.SendAppState(ctx, patch); err != nil {
		return err
	}

	hashKey := base64.StdEncoding.EncodeToString(hash[:])
	if favorite {
		_ = m.db.UpsertStickerFavorite(store.Sticker{
			Hash:          hashKey,
			Path:          media.Path,
			Mime:          media.Mime,
			Width:         media.Width,
			Height:        media.Height,
			Animated:      media.IsAnimated || isAnimatedStickerData(data),
			MediaKey:      media.MediaKey,
			DirectPath:    media.DirectPath,
			FileSHA256:    hash[:],
			FileEncSHA256: media.FileEncSHA256,
			Favorite:      true,
		})
	} else {
		_ = m.db.RemoveStickerFavorite(hashKey)
	}
	m.emit(Event{Type: EventStickers})
	return nil
}

// handleAppStateSticker lê mutações de figurinha vindas do snapshot completo.
func (m *Manager) handleAppStateSticker(evt *events.AppState) {
	if evt == nil || len(evt.Index) < 2 || evt.Index[0] != appstate.IndexFavoriteSticker {
		return
	}
	action := evt.SyncActionValue.GetStickerAction()
	if action == nil {
		return
	}
	hash := evt.Index[1]
	if hash == "" {
		return
	}
	if action.IsFavorite != nil && !action.GetIsFavorite() {
		_ = m.db.RemoveStickerFavorite(hash)
		m.emit(Event{Type: EventStickers})
		return
	}

	sticker := store.Sticker{
		Hash:          hash,
		Mime:          action.GetMimetype(),
		Width:         int(action.GetWidth()),
		Height:        int(action.GetHeight()),
		Lottie:        action.GetIsLottie(),
		MediaKey:      action.GetMediaKey(),
		DirectPath:    action.GetDirectPath(),
		FileSHA256:    decodeStickerSHA256(hash),
		FileEncSHA256: action.GetFileEncSHA256(),
		Favorite:      true,
	}
	if err := m.db.UpsertStickerFavorite(sticker); err != nil {
		return
	}
	m.emit(Event{Type: EventStickers})
	go m.downloadSticker(context.Background(), hash)
}

// RecentStickers lista figurinhas que já apareceram em conversas.
func (m *Manager) RecentStickers(limit int) ([]store.RecentSticker, error) {
	return m.db.RecentStickers(limit)
}
