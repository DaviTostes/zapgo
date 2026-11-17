package wa

import (
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waHistorySync"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// handleHistorySync importa os blocos de histórico enviados pelo celular.
func (m *Manager) handleHistorySync(evt *events.HistorySync) {
	data := evt.Data
	if data == nil {
		return
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil {
		return
	}

	conversations := data.GetConversations()
	total := len(conversations)

	for i, conv := range conversations {
		m.importConversation(cs.client, conv)

		if total > 0 && (i%10 == 0 || i == total-1) {
			progress := int(data.GetProgress())
			if progress == 0 {
				progress = (i + 1) * 100 / total
			}
			m.emit(Event{
				Type:     EventSync,
				Progress: progress,
				Label:    "Sincronizando histórico…",
			})
		}
	}

	m.emit(Event{Type: EventRefresh})
	go m.RefreshAvatars()
	_ = m.db.SetSetting("last_history_sync", time.Now().Format(time.RFC3339))

	progress := int(data.GetProgress())
	if progress >= 100 {
		m.emit(Event{Type: EventSync, Progress: 100, Label: "Histórico sincronizado"})
		go func() {
			m.mergeDuplicateChats()
			m.refreshDirectory()
		}()
	}
}

func (m *Manager) importConversation(client *whatsmeow.Client, conv *waHistorySync.Conversation) {
	if conv == nil {
		return
	}

	jid, err := types.ParseJID(conv.GetID())
	if err != nil || !isChatServer(jid) {
		return
	}

	chatJID := m.canonicalChatJID(jid)
	name := conv.GetName()
	kind := chatKind(jid)

	lastAt := unixToMillis(conv.GetLastMsgTimestamp())
	if lastAt == 0 {
		lastAt = unixToMillis(conv.GetConversationTimestamp())
	}

	chat := store.Chat{
		JID:           chatJID,
		Name:          name,
		Kind:          kind,
		LastMessageAt: lastAt,
		UnreadCount:   int(conv.GetUnreadCount()),
		Archived:      conv.GetArchived(),
		Pinned:        conv.GetPinned() > 0,
		MutedUntil:    unixToMillis(conv.GetMuteEndTime()),
	}
	_ = m.db.UpsertChatHistory(chat)

	if kind == "dm" && name != "" {
		_ = m.db.UpsertContactFull(chatJID, name, "", "")
	}

	var messages []store.Message
	var medias []store.Media
	var lastMsg store.Message

	for _, hm := range conv.GetMessages() {
		wm := hm.GetMessage()
		if wm == nil {
			continue
		}
		parsed, err := client.ParseWebMessage(jid, wm)
		if err != nil || parsed == nil {
			continue
		}
		if m.applySpecial(parsed, false) {
			continue
		}

		msg, ok := m.buildMessage(parsed, false)
		if !ok {
			continue
		}
		messages = append(messages, msg)
		if media, ok := m.prepareMedia(msg.ID, parsed.Message); ok {
			medias = append(medias, media)
		}
		if msg.Timestamp >= lastMsg.Timestamp {
			lastMsg = msg
		}
	}

	if len(messages) > 0 {
		if _, err := m.db.ImportBatch(messages, medias); err != nil {
			m.log.Warnf("importar lote de %s: %v", chatJID, err)
		}
	}
	if lastMsg.ID != "" {
		_ = m.db.TouchChat(lastMsg, false, "")
	}
}

// unixToMillis aceita segundos ou milissegundos.
func unixToMillis(v uint64) int64 {
	if v == 0 {
		return 0
	}
	if v > 1_000_000_000_000 {
		return int64(v)
	}
	return int64(v) * 1000
}
