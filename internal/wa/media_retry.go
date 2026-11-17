package wa

import (
	"context"
	"errors"
	"strings"
	"time"

	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waMmsRetry"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// requestMediaRetry pede ao celular para reenviar uma mídia expirada.
func (m *Manager) requestMediaRetry(messageID string) {
	m.mediaMu.Lock()
	if last, ok := m.mediaRetryAt[messageID]; ok && time.Since(last) < 10*time.Minute {
		m.mediaMu.Unlock()
		return
	}
	if m.mediaRetryAt == nil {
		m.mediaRetryAt = map[string]time.Time{}
	}
	m.mediaRetryAt[messageID] = time.Now()
	m.mediaMu.Unlock()

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	media, err := m.db.GetMedia(messageID)
	if err != nil || len(media.MediaKey) == 0 {
		return
	}
	msg, err := m.db.GetMessage(messageID)
	if err != nil {
		return
	}

	chat, err := types.ParseJID(msg.ChatJID)
	if err != nil {
		return
	}
	sender, _ := types.ParseJID(msg.SenderJID)

	info := &types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     chat,
			Sender:   sender,
			IsFromMe: msg.FromMe,
			IsGroup:  strings.HasSuffix(msg.ChatJID, "@g.us"),
		},
		ID: types.MessageID(messageID),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := cs.client.SendMediaRetryReceipt(ctx, info, media.MediaKey); err != nil {
		m.log.Warnf("pedir reenvio de mídia %s: %v", messageID, err)
	}
}

func (m *Manager) handleMediaRetry(evt *events.MediaRetry) {
	if evt == nil || evt.MessageID == "" {
		return
	}
	messageID := string(evt.MessageID)

	media, err := m.db.GetMedia(messageID)
	if err != nil || len(media.MediaKey) == 0 {
		return
	}

	notification, err := whatsmeow.DecryptMediaRetryNotification(evt, media.MediaKey)
	if err != nil {
		if !errors.Is(err, whatsmeow.ErrMediaNotAvailableOnPhone) {
			m.log.Warnf("media retry %s: %v", messageID, err)
		}
		return
	}
	if notification.GetResult() != waMmsRetry.MediaRetryNotification_SUCCESS {
		return
	}
	directPath := notification.GetDirectPath()
	if directPath == "" {
		return
	}

	if err := m.db.UpdateMediaDirectPath(messageID, directPath); err != nil {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if _, err := m.DownloadMedia(ctx, messageID); err != nil {
			m.log.Warnf("baixar mídia após retry %s: %v", messageID, err)
		}
	}()
}

// shouldRetryMedia diz se o erro indica mídia expirada/indisponível.
func shouldRetryMedia(err error) bool {
	return errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) ||
		errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) ||
		errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410) ||
		errors.Is(err, whatsmeow.ErrInvalidMediaSHA256)
}
