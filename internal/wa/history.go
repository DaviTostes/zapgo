package wa

import (
	"context"
	"encoding/base64"
	"time"

	"github.com/davitostes/zapgo/internal/memtrim"
	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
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

	// Serializa chunks para evitar contenção de escrita SQLite e progresso fora de ordem.
	m.historyMu.Lock()
	defer m.historyMu.Unlock()

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil {
		return
	}

	// Importa push names enviados em blocos HistorySync_PUSH_NAME em uma única transação.
	if rawPushnames := data.GetPushnames(); len(rawPushnames) > 0 {
		batch := make(map[string]string, len(rawPushnames))
		for _, pn := range rawPushnames {
			if pn == nil {
				continue
			}
			name := sanitizeName(pn.GetPushname())
			if name == "" {
				continue
			}
			jid, err := types.ParseJID(pn.GetID())
			if err != nil || jid.IsEmpty() {
				continue
			}
			batch[normalizeJID(jid)] = name
		}
		_ = m.db.UpsertContactNamesBatch(batch)
		m.invalidateContactCache()
	}

	// Importa figurinhas favoritas vindas no HistorySync (quando presentes).
	if favs := data.GetFavoriteStickers(); len(favs) > 0 {
		added := 0
		for _, sm := range favs {
			if sm == nil {
				continue
			}
			hash := sm.GetImageHash()
			if hash == "" && len(sm.GetFileSHA256()) > 0 {
				hash = base64.StdEncoding.EncodeToString(sm.GetFileSHA256())
			}
			if hash == "" {
				continue
			}
			st := store.Sticker{
				Hash:          hash,
				Mime:          sm.GetMimetype(),
				Width:         int(sm.GetWidth()),
				Height:        int(sm.GetHeight()),
				Lottie:        sm.GetIsLottie(),
				MediaKey:      sm.GetMediaKey(),
				DirectPath:    sm.GetDirectPath(),
				FileSHA256:    sm.GetFileSHA256(),
				FileEncSHA256: sm.GetFileEncSHA256(),
				Favorite:      true,
			}
			if err := m.db.UpsertStickerFavorite(st); err == nil {
				added++
			}
		}
		if added > 0 {
			m.emit(Event{Type: EventStickers})
			go m.downloadMissingStickers(context.Background())
		}
	}

	conversations := data.GetConversations()
	total := len(conversations)

	for i, conv := range conversations {
		m.importConversation(cs.client, conv)
		if i > 0 && i%4 == 0 {
			// Pequena pausa para não reter o lock de escrita do SQLite quando a UI precisa ler/gravar.
			time.Sleep(2 * time.Millisecond)
		}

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
	_ = m.db.SetSetting("last_history_sync", time.Now().Format(time.RFC3339))

	progress := int(data.GetProgress())
	if progress >= 100 {
		m.emit(Event{Type: EventSync, Progress: 100, Label: "Histórico sincronizado"})
		go m.refreshDirectory()
		go func() {
			m.ShrinkMemory()
			memtrim.Trim()
		}()
	} else if total > 0 {
		go m.RefreshAvatars()
		memtrim.TrimC()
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
	var specials []*events.Message
	type linkItem struct {
		id  string
		msg *waE2E.Message
	}
	var links []linkItem
	var mentionsByMsg []struct {
		id   string
		jids []string
	}
	var starredIDs []string
	var lastMsg store.Message

	for _, hm := range conv.GetMessages() {
		wm := hm.GetMessage()
		if wm == nil {
			continue
		}
		if wm.GetMessage() == nil && wm.GetMessageStubType() != 0 {
			if stubMsg, ok := m.systemMessageFromWebStub(chatJID, wm); ok {
				messages = append(messages, stubMsg)
				if stubMsg.Timestamp >= lastMsg.Timestamp {
					lastMsg = stubMsg
				}
			}
			continue
		}
		parsed, err := client.ParseWebMessage(jid, wm)
		if err != nil || parsed == nil {
			continue
		}
		if parsed.RawMessage != nil {
			parsed.UnwrapRaw()
		}
		if isSpecialMessage(parsed) {
			specials = append(specials, parsed)
			continue
		}

		msg, ok := m.buildMessage(parsed, false)
		if !ok {
			continue
		}
		messages = append(messages, msg)
		if wm.GetStarred() {
			starredIDs = append(starredIDs, msg.ID)
		}
		if media, ok := m.prepareMedia(msg.ID, parsed.Message); ok {
			medias = append(medias, media)
		}
		unwrapped := unwrapMessage(parsed.Message)
		if ext := unwrapped.GetExtendedTextMessage(); ext != nil &&
			(ext.GetMatchedText() != "" || ext.GetTitle() != "" || ext.GetDescription() != "" || len(ext.GetJPEGThumbnail()) > 0) {
			links = append(links, linkItem{id: msg.ID, msg: unwrapped})
		}
		if mentions := mentionedJIDsFrom(parsed.Message); len(mentions) > 0 {
			mentionsByMsg = append(mentionsByMsg, struct {
				id   string
				jids []string
			}{id: msg.ID, jids: mentions})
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
	for _, id := range starredIDs {
		_ = m.db.SetStar(id, true)
	}
	for _, item := range links {
		m.persistLink(item.id, item.msg, true)
	}
	for _, item := range mentionsByMsg {
		_ = m.db.SetMentions(item.id, item.jids)
	}
	// Aplica edições, revogações, reações e votos depois que as mensagens do lote já existem no banco.
	for _, parsed := range specials {
		m.applySpecial(parsed, false)
	}
	if lastMsg.ID != "" {
		_ = m.db.TouchChat(lastMsg, false, "")
	}
}

func isSpecialMessage(evt *events.Message) bool {
	if evt == nil || evt.Message == nil {
		return false
	}
	unwrapped := unwrapMessage(evt.Message)
	if unwrapped.GetPollUpdateMessage() != nil || unwrapped.GetReactionMessage() != nil {
		return true
	}
	if protocol := unwrapped.GetProtocolMessage(); protocol != nil {
		switch protocol.GetType() {
		case waE2E.ProtocolMessage_REVOKE, waE2E.ProtocolMessage_MESSAGE_EDIT:
			return true
		}
	}
	switch evt.Info.Edit {
	case types.EditAttributeMessageEdit, types.EditAttributeSenderRevoke, types.EditAttributeAdminRevoke:
		return true
	}
	return false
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
