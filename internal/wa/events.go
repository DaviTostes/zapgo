package wa

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// handleEvent normaliza os eventos do whatsmeow.
func (m *Manager) handleEvent(raw any) {
	switch evt := raw.(type) {
	case *events.Connected:
		m.onConnected()

	case *events.Disconnected:
		m.mu.Lock()
		m.st.Connected = false
		m.connecting = false
		m.mu.Unlock()
		m.notify()

	case *events.PairSuccess:
		m.mu.Lock()
		m.st.Paired = true
		m.st.Phone = evt.ID.User
		m.st.QR = ""
		m.st.QRExpiresAt = time.Time{}
		m.st.LastError = ""
		m.mu.Unlock()
		m.notify()

	case *events.PairError:
		m.setError(fmt.Errorf("pareamento falhou: %w", evt.Error))

	case *events.LoggedOut:
		m.handleSessionLost("sessão encerrada no celular")

	case *events.ConnectFailure:
		if evt.Reason.IsLoggedOut() {
			m.handleSessionLost("dispositivo desconectado: " + evt.Reason.String())
			return
		}
		m.setError(fmt.Errorf("falha de conexão: %s", evt.Reason.String()))

	case *events.StreamReplaced:
		m.handleSessionLost("outra instância assumiu a sessão")

	case *events.StreamError:
		m.setError(fmt.Errorf("erro de conexão: %s", evt.Code))

	case *events.ClientOutdated:
		m.setError(fmt.Errorf("cliente desatualizado; atualize o ZapGo"))

	case *events.TemporaryBan:
		m.setError(fmt.Errorf("%s", evt.String()))

	case *events.Message:
		m.handleMessage(evt)

	case *events.Receipt:
		m.handleReceipt(evt)

	case *events.Presence:
		m.handlePresence(evt)

	case *events.ChatPresence:
		m.handleChatPresence(evt)

	case *events.HistorySync:
		go m.handleHistorySync(evt)

	case *events.MediaRetry:
		go m.handleMediaRetry(evt)

	case *events.PushName:
		lid, phone := m.contactAliases(context.Background(), evt.JID)
		m.applyContactNameAliases(normalizeJID(evt.JID), lid, phone, "", evt.NewPushName)
		if !evt.JIDAlt.IsEmpty() {
			altLid, altPhone := m.contactAliases(context.Background(), evt.JIDAlt)
			m.applyContactNameAliases(normalizeJID(evt.JIDAlt), altLid, altPhone, "", evt.NewPushName)
		}

	case *events.Contact:
		if evt.Action != nil {
			fullName := evt.Action.GetFullName()
			if fullName == "" {
				fullName = evt.Action.GetFirstName()
			}
			lid, phone := m.contactAliases(context.Background(), evt.JID)
			if actionLid := evt.Action.GetLidJID(); actionLid != "" {
				lid = actionLid
			}
			if actionPn := evt.Action.GetPnJID(); actionPn != "" {
				phone = actionPn
			}
			m.applyContactNameAliases(normalizeJID(evt.JID), lid, phone, fullName, "")
		}

	case *events.GroupInfo:
		if evt.Name != nil && evt.Name.Name != "" {
			jidStr := normalizeJID(evt.JID)
			if jidStr != "" {
				_ = m.db.SetChatName(jidStr, evt.Name.Name)
				m.emitChat(jidStr)
			}
		}

	case *events.FavoriteSticker:
		m.handleFavoriteSticker(evt)
	}
}

func (m *Manager) onConnected() {
	m.mu.Lock()
	m.connecting = false
	m.st.Connected = true
	m.st.LastError = ""
	m.st.QR = ""
	m.st.QRExpiresAt = time.Time{}

	cs := m.cs
	if cs != nil && cs.device != nil {
		m.st.Paired = cs.device.ID != nil
		if cs.device.ID != nil {
			m.st.Phone = cs.device.ID.User
		}
		if cs.device.PushName != "" {
			m.st.PushName = cs.device.PushName
		}
	}
	m.mu.Unlock()

	m.notify()
	m.emit(Event{Type: EventRefresh})

	if cs == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = cs.client.SendPresence(ctx, types.PresenceAvailable)
	}()
	go func() {
		time.Sleep(1500 * time.Millisecond)
		m.mergeDuplicateChats()
		m.refreshDirectory()
	}()
	go func() {
		time.Sleep(5 * time.Second)
		m.syncStickerFavorites()
	}()
}

// handleMessage persiste e publica uma mensagem recebida.
func (m *Manager) handleMessage(evt *events.Message) {
	if m.handleGroupHistory(evt) || m.applySpecial(evt, true) {
		return
	}

	chatJID := m.canonicalChatJID(evt.Info.Chat)
	m.mu.RLock()
	active := chatJID != "" && chatJID == m.activeChat && m.uiVisible
	m.mu.RUnlock()

	msg, chat, ok := m.persistMessage(evt, active, false)
	if !ok {
		return
	}

	m.emit(Event{Type: EventMessage, Message: msg, Chat: chat, ChatJID: msg.ChatJID})
	if raw := normalizeJID(evt.Info.Chat); raw != "" && raw != msg.ChatJID {
		// A mensagem veio por LID; pode haver uma conversa antiga duplicada.
		m.mergeDuplicateChatsSoon()
	}
	if active && !msg.FromMe {
		go m.markRead(msg.ChatJID, []string{msg.ID})
	}
}

// buildMessage normaliza a mensagem sem gravar nada.
func (m *Manager) buildMessage(evt *events.Message, active bool) (store.Message, bool) {
	if evt == nil {
		return store.Message{}, false
	}
	if evt.RawMessage != nil {
		evt.UnwrapRaw()
	}

	kind, text, caption, skip := classify(evt.Message)
	if skip {
		return store.Message{}, false
	}

	chatJIDFull := evt.Info.Chat
	if chatJIDFull.IsEmpty() || !isChatServer(chatJIDFull) {
		return store.Message{}, false
	}

	ts := evt.Info.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}

	status := ""
	if evt.Info.IsFromMe {
		status = "sent"
	}

	msg := store.Message{
		ID:         string(evt.Info.ID),
		ChatJID:    m.canonicalChatJID(chatJIDFull),
		SenderJID:  normalizeJID(evt.Info.Sender),
		SenderName: sanitizeName(evt.Info.PushName),
		FromMe:     evt.Info.IsFromMe,
		Timestamp:  ts.UnixMilli(),
		Kind:       kind,
		Text:       text,
		Caption:    caption,
		QuotedID:   quotedIDFrom(evt.Message),
		Status:     status,
		ViewOnce:   evt.IsViewOnce,
		ReadLocal:  active && !evt.Info.IsFromMe,
		Forwarded:  forwardedLevelFrom(evt.Message),
	}
	if msg.ID == "" {
		return store.Message{}, false
	}
	return msg, true
}

// persistMessage grava a mensagem, atualiza a conversa e devolve os dados.
func (m *Manager) persistMessage(evt *events.Message, active, fromHistory bool) (store.Message, store.Chat, bool) {
	msg, ok := m.buildMessage(evt, active)
	if !ok {
		return store.Message{}, store.Chat{}, false
	}

	if !fromHistory && !msg.FromMe && msg.SenderJID != "" {
		push := sanitizeName(evt.Info.PushName)
		if push != "" {
			lid, phone := m.contactAliases(context.Background(), evt.Info.Sender)
			_ = m.db.UpsertContactAliases(msg.SenderJID, lid, phone, push, "", "")
		}
	}

	inserted, err := m.db.InsertMessage(msg)
	if err != nil || !inserted {
		return store.Message{}, store.Chat{}, false
	}
	m.persistMedia(msg.ID, evt.Message)
	if mentions := mentionedJIDsFrom(evt.Message); len(mentions) > 0 {
		_ = m.db.SetMentions(msg.ID, mentions)
	}

	if fromHistory {
		return msg, store.Chat{}, true
	}

	chatName := ""
	if !msg.FromMe && strings.HasSuffix(msg.ChatJID, "@g.us") == false {
		chatName = sanitizeName(evt.Info.PushName)
		if name, err := m.db.ContactDisplayName(msg.ChatJID); err == nil && name != "" {
			chatName = name
		}
	}
	increment := !msg.FromMe && !active
	_ = m.db.TouchChat(msg, increment, chatName)

	chat, _ := m.db.GetChat(msg.ChatJID)
	return msg, chat, true
}

// applySpecial trata reações, edições e revogações sem criar bolhas novas.
func (m *Manager) applySpecial(evt *events.Message, emit bool) bool {
	if evt == nil || evt.Message == nil {
		return false
	}

	chatJID := normalizeJID(evt.Info.Chat)

	if reaction := evt.Message.GetReactionMessage(); reaction != nil {
		messageID := reaction.GetKey().GetID()
		if messageID == "" {
			return true
		}
		sender := normalizeJID(evt.Info.Sender)
		if evt.Info.IsFromMe {
			sender = m.ownJID()
		}
		_ = m.db.SetReaction(messageID, sender, reaction.GetText())
		if emit {
			m.emitReaction(chatJID, messageID)
		}
		return true
	}

	if protocol := evt.Message.GetProtocolMessage(); protocol != nil {
		messageID := protocol.GetKey().GetID()
		if messageID == "" {
			return true
		}
		switch protocol.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			_ = m.db.RevokeMessage(messageID)
			if emit {
				m.emitUpdated(chatJID, messageID)
			}
			return true
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			_, text, caption, skip := classify(protocol.GetEditedMessage())
			if !skip {
				_ = m.db.UpdateMessageContent(messageID, text, caption, time.Now().UnixMilli())
				if emit {
					m.emitUpdated(chatJID, messageID)
				}
			}
			return true
		}
	}

	switch evt.Info.Edit {
	case types.EditAttributeMessageEdit:
		messageID := string(evt.Info.ID)
		if messageID == "" {
			return true
		}
		_, text, caption, skip := classify(evt.Message)
		if !skip {
			_ = m.db.UpdateMessageContent(messageID, text, caption, time.Now().UnixMilli())
			if emit {
				m.emitUpdated(chatJID, messageID)
			}
		}
		return true

	case types.EditAttributeSenderRevoke, types.EditAttributeAdminRevoke:
		messageID := string(evt.Info.ID)
		if messageID == "" {
			return true
		}
		_ = m.db.RevokeMessage(messageID)
		if emit {
			m.emitUpdated(chatJID, messageID)
		}
		return true
	}

	return false
}

func (m *Manager) ownJID() string {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || cs.client == nil || cs.client.Store.ID == nil {
		return ""
	}
	return cs.client.Store.ID.ToNonAD().String()
}

func (m *Manager) handleReceipt(evt *events.Receipt) {
	var status string
	switch evt.Type {
	case types.ReceiptTypeDelivered:
		status = "delivered"
	case types.ReceiptTypeRead, types.ReceiptTypeReadSelf:
		status = "read"
	case types.ReceiptTypePlayed:
		status = "played"
	default:
		return
	}

	chatJID := normalizeJID(evt.Chat)
	ids := make([]string, 0, len(evt.MessageIDs))
	for _, id := range evt.MessageIDs {
		ids = append(ids, string(id))
	}
	if len(ids) == 0 {
		return
	}

	ts := evt.Timestamp.UnixMilli()
	for _, id := range ids {
		_ = m.db.StoreReceipt(id, normalizeJID(evt.Sender), status, ts)
	}
	_ = m.db.UpdateMessageStatus(ids, status)

	m.emit(Event{
		Type:       EventReceipt,
		ChatJID:    chatJID,
		MessageIDs: ids,
		Status:     status,
	})
}

func (m *Manager) handlePresence(evt *events.Presence) {
	var lastSeen int64
	if !evt.LastSeen.IsZero() {
		lastSeen = evt.LastSeen.UnixMilli()
	}
	m.emit(Event{
		Type:     EventPresence,
		JID:      normalizeJID(evt.From),
		Online:   !evt.Unavailable,
		LastSeen: lastSeen,
	})
}

func (m *Manager) handleChatPresence(evt *events.ChatPresence) {
	if evt.IsFromMe {
		return
	}
	senderJID := normalizeJID(evt.Sender)
	name := ""
	if senderJID != "" {
		if resolved, err := m.db.ContactDisplayName(senderJID); err == nil {
			name = sanitizeName(resolved)
		}
	}

	m.emit(Event{
		Type:       EventTyping,
		ChatJID:    m.canonicalChatJID(evt.Chat),
		SenderJID:  senderJID,
		SenderName: name,
		Typing:     evt.State == types.ChatPresenceComposing,
	})
}

// handleSessionLost descarta a sessão local e volta para o pareamento.
// É idempotente: eventos repetidos depois do primeiro não fazem nada.
func (m *Manager) handleSessionLost(reason string) {
	m.mu.Lock()
	cs := m.cs
	if cs == nil {
		m.mu.Unlock()
		return
	}
	m.cs = nil
	m.activeChat = ""
	stop := m.qrStop
	m.qrStop = nil
	m.qrActive = false
	m.st = Status{LastError: reason}
	m.mu.Unlock()

	if stop != nil {
		stop()
	}
	cs.client.Disconnect()
	if cs.device != nil {
		_ = cs.device.Delete(context.Background())
	}
	m.notify()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.buildClient(ctx); err != nil {
			m.setError(err)
			return
		}
		_ = m.StartPairing()
	}()
}
