package wa

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

func (m *Manager) handleClientEvent(cli *whatsmeow.Client, raw any) {
	if !m.isCurrentClient(cli) {
		return
	}
	m.handleEvent(raw)
}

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
		m.mu.Lock()
		m.connecting = false
		m.mu.Unlock()
		m.setError(fmt.Errorf("falha de conexão: %s", evt.Reason.String()))

	case *events.StreamReplaced:
		// Não apaga as credenciais pareadas: pode ser oscilação de conexão ou reconexão.
		m.mu.Lock()
		cs := m.cs
		m.st.Connected = false
		m.connecting = false
		m.st.LastError = "outra instância assumiu a sessão; clique em tentar novamente para reconectar"
		m.mu.Unlock()
		m.notify()
		if cs != nil {
			go cs.client.Disconnect()
		}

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
		go func() {
			lid, phone := m.contactAliases(context.Background(), evt.JID)
			m.applyContactNameAliases(normalizeJID(evt.JID), lid, phone, "", evt.NewPushName)
			if !evt.JIDAlt.IsEmpty() {
				altLid, altPhone := m.contactAliases(context.Background(), evt.JIDAlt)
				m.applyContactNameAliases(normalizeJID(evt.JIDAlt), altLid, altPhone, "", evt.NewPushName)
			}
		}()

	case *events.Contact:
		if evt.Action != nil {
			go func() {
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
			}()
		}

	case *events.GroupInfo:
		go m.handleGroupInfo(evt)

	case *events.JoinedGroup:
		go m.handleJoinedGroup(evt)

	case *events.Archive:
		if evt.Action != nil {
			chatJID := m.canonicalChatJID(evt.JID)
			if chatJID != "" {
				_ = m.db.SetChatArchived(chatJID, evt.Action.GetArchived())
				m.emitChat(chatJID)
			}
		}

	case *events.Pin:
		if evt.Action != nil {
			chatJID := m.canonicalChatJID(evt.JID)
			if chatJID != "" {
				_ = m.db.SetChatPinned(chatJID, evt.Action.GetPinned())
				m.emitChat(chatJID)
			}
		}

	case *events.Mute:
		if evt.Action != nil {
			chatJID := m.canonicalChatJID(evt.JID)
			if chatJID != "" {
				var until int64
				if evt.Action.GetMuted() {
					until = evt.Action.GetMuteEndTimestamp()
					if until > 0 && until < 1_000_000_000_000 {
						until *= 1000
					}
					if until == 0 {
						until = time.Now().Add(365 * 24 * time.Hour).UnixMilli()
					}
				}
				_ = m.db.SetChatMuted(chatJID, until)
				m.emitChat(chatJID)
			}
		}

	case *events.MarkChatAsRead:
		if evt.Action != nil {
			chatJID := m.canonicalChatJID(evt.JID)
			if chatJID != "" {
				if evt.Action.GetRead() {
					_ = m.db.SetChatRead(chatJID)
				} else {
					_ = m.db.SetChatUnread(chatJID, 1)
				}
				m.emitChat(chatJID)
			}
		}

	case *events.Star:
		if evt.Action != nil && evt.MessageID != "" {
			chatJID := m.canonicalChatJID(evt.ChatJID)
			_ = m.db.SetStar(evt.MessageID, evt.Action.GetStarred())
			if chatJID != "" {
				m.emitUpdated(chatJID, evt.MessageID)
			}
		}

	case *events.DeleteForMe:
		if evt.MessageID != "" {
			chatJID := m.canonicalChatJID(evt.ChatJID)
			if err := m.db.DeleteMessageLocal(chatJID, evt.MessageID); err == nil {
				m.emit(Event{Type: EventMessageDeleted, ChatJID: chatJID, MessageIDs: []string{evt.MessageID}})
				if chatJID != "" {
					m.emitChat(chatJID)
				}
			}
		}

	case *events.ClearChat:
		chatJID := m.canonicalChatJID(evt.JID)
		if chatJID != "" && m.db.ClearChat(chatJID) == nil {
			m.emit(Event{Type: EventChatCleared, ChatJID: chatJID})
			m.emitChat(chatJID)
		}

	case *events.DeleteChat:
		chatJID := m.canonicalChatJID(evt.JID)
		if chatJID != "" && m.db.DeleteChat(chatJID) == nil {
			m.emit(Event{Type: EventChatDeleted, ChatJID: chatJID})
			m.emit(Event{Type: EventRefresh})
		}

	case *events.Picture:
		jidStr := m.canonicalChatJID(evt.JID)
		if jidStr != "" {
			go func() {
				_ = m.db.ClearChatAvatar(jidStr)
				if evt.Remove {
					m.emitChat(jidStr)
					return
				}
				m.avatarMu.Lock()
				delete(m.avatarTried, jidStr)
				m.avatarMu.Unlock()
				m.EnsureAvatar(jidStr)
			}()
		}

	case *events.BusinessName:
		if evt.NewBusinessName != "" {
			go func() {
				lid, phone := m.contactAliases(context.Background(), evt.JID)
				m.applyContactNameAliases(normalizeJID(evt.JID), lid, phone, "", evt.NewBusinessName)
			}()
		}

	case *events.FavoriteSticker:
		go m.handleFavoriteSticker(evt)

	case *events.AppState:
		go m.handleAppStateSticker(evt)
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
		if m.OnlinePresenceEnabled() {
			_ = cs.client.SendPresence(ctx, types.PresenceAvailable)
		} else {
			_ = cs.client.SendPresence(ctx, types.PresenceUnavailable)
		}
	}()
	go func() {
		select {
		case <-m.rootDone():
			return
		case <-time.After(1500 * time.Millisecond):
		}
		if !m.isCurrentClient(cs.client) {
			return
		}
		m.refreshDirectory()
	}()
	go func() {
		select {
		case <-m.rootDone():
			return
		case <-time.After(3 * time.Second):
		}
		if !m.isCurrentClient(cs.client) {
			return
		}
		m.syncStickerFavorites()
	}()
}

// handleMessage persiste e publica uma mensagem recebida.
func (m *Manager) handleMessage(evt *events.Message) {
	if evt == nil {
		return
	}
	if evt.RawMessage != nil {
		evt.UnwrapRaw()
	}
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

	quotedText, quotedKind, quotedSender, quotedFromMe := m.quotedSnapshotFrom(evt)

	msg := store.Message{
		ID:           string(evt.Info.ID),
		ChatJID:      m.canonicalChatJID(chatJIDFull),
		SenderJID:    normalizeJID(evt.Info.Sender),
		SenderName:   sanitizeName(evt.Info.PushName),
		FromMe:       evt.Info.IsFromMe,
		Timestamp:    ts.UnixMilli(),
		Kind:         kind,
		Text:         text,
		Caption:      caption,
		QuotedID:     quotedIDFrom(evt.Message),
		QuotedText:   quotedText,
		QuotedKind:   quotedKind,
		QuotedSender: quotedSender,
		QuotedFromMe: quotedFromMe,
		Status:       status,
		ViewOnce:     evt.IsViewOnce || isViewOnceMessage(evt.Message),
		ReadLocal:    active && !evt.Info.IsFromMe,
		Forwarded:    forwardedLevelFrom(evt.Message),
	}
	if info := contextInfoFrom(evt.Message); info != nil && info.GetExpiration() > 0 {
		msg.EphemeralExpiresAt = msg.Timestamp + int64(info.GetExpiration())*1000
	}
	if kind == "poll" {
		msg.PollName, msg.PollOptions, msg.PollSelectable = pollDataFrom(evt.Message)
		if msg.PollName != "" {
			msg.Text = msg.PollName
		}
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
		lid, phone := m.contactAliases(context.Background(), evt.Info.Sender)
		if push != "" || lid != "" || phone != "" {
			_ = m.db.UpsertContactAliases(msg.SenderJID, lid, phone, push, "", "")
			m.invalidateContactCache()
		}
		// Resolve imediatamente o nome canônico (contato salvo sem "~", ou "~Nome" do WhatsApp)
		// para evitar que a mensagem chegue com o pushName e "troque de nome" ao reabrir.
		if resolved, err := m.db.ContactDisplayName(msg.SenderJID); err == nil && store.MeaningfulName(resolved) {
			msg.SenderName = strings.TrimSpace(resolved)
		} else if push != "" {
			msg.SenderName = store.FormatUnsavedName(push)
		}
	}

	inserted, err := m.db.InsertMessage(msg)
	if err != nil || !inserted {
		return store.Message{}, store.Chat{}, false
	}
	m.persistMedia(msg.ID, evt.Message)
	m.persistLink(msg.ID, evt.Message, fromHistory)
	if mentions := mentionedJIDsFrom(evt.Message); len(mentions) > 0 {
		_ = m.db.SetMentions(msg.ID, mentions)
	}

	if fromHistory {
		return msg, store.Chat{}, true
	}

	chatName := ""
	if !msg.FromMe && !strings.HasSuffix(msg.ChatJID, "@g.us") {
		if name, err := m.db.ContactDisplayName(msg.ChatJID); err == nil && store.MeaningfulName(name) {
			chatName = strings.TrimSpace(name)
		} else if push := sanitizeName(evt.Info.PushName); push != "" {
			chatName = store.FormatUnsavedName(push)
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

	unwrapped := unwrapMessage(evt.Message)
	chatJID := m.canonicalChatJID(evt.Info.Chat)

	if m.handlePollUpdate(evt) {
		return true
	}

	if reaction := unwrapped.GetReactionMessage(); reaction != nil {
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

	editedTS := evt.Info.Timestamp.UnixMilli()
	if evt.Info.Timestamp.IsZero() {
		editedTS = time.Now().UnixMilli()
	}

	if protocol := unwrapped.GetProtocolMessage(); protocol != nil {
		if protocol.GetType() == waE2E.ProtocolMessage_EPHEMERAL_SETTING {
			if emit && chatJID != "" {
				exp := protocol.GetEphemeralExpiration()
				m.emitSystemMessage(chatJID, editedTS, "eph", formatEphemeralNotice(exp > 0, exp))
			}
			return true
		}
		messageID := protocol.GetKey().GetID()
		if messageID == "" {
			return true
		}
		switch protocol.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			_ = m.db.RevokeMessage(messageID)
			if emit {
				m.emitUpdated(chatJID, messageID)
				m.emitChat(chatJID)
			}
			return true
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			_, text, caption, skip := classify(unwrapMessage(protocol.GetEditedMessage()))
			if !skip {
				_ = m.db.UpdateMessageContent(messageID, text, caption, editedTS)
				if emit {
					m.emitUpdated(chatJID, messageID)
					m.emitChat(chatJID)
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
		_, text, caption, skip := classify(unwrapped)
		if !skip {
			_ = m.db.UpdateMessageContent(messageID, text, caption, editedTS)
			if emit {
				m.emitUpdated(chatJID, messageID)
				m.emitChat(chatJID)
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
			m.emitChat(chatJID)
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

func (m *Manager) isOwnJID(jid string) bool {
	if jid == "" {
		return false
	}
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || cs.client == nil {
		return false
	}
	if cs.client.Store.ID != nil && cs.client.Store.ID.ToNonAD().String() == jid {
		return true
	}
	if !cs.client.Store.LID.IsEmpty() && cs.client.Store.LID.ToNonAD().String() == jid {
		return true
	}
	return false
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

	chatJID := m.canonicalChatJID(evt.Chat)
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
	m.emitChat(chatJID)
}

func (m *Manager) handlePresence(evt *events.Presence) {
	var lastSeen int64
	if !evt.LastSeen.IsZero() {
		lastSeen = evt.LastSeen.UnixMilli()
	}
	m.emit(Event{
		Type:     EventPresence,
		JID:      m.canonicalChatJID(evt.From),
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
		Recording:  evt.State == types.ChatPresenceComposing && evt.Media == types.ChatPresenceMediaAudio,
	})
}

// handleSessionLost descarta a sessão local e volta para o pareamento.
// É idempotente e executa Disconnect fora da fila de eventos para evitar deadlock.
func (m *Manager) handleSessionLost(reason string) {
	m.mu.Lock()
	cs := m.cs
	if cs == nil {
		m.mu.Unlock()
		return
	}
	m.cs = nil
	m.activeChat = ""
	m.connecting = false
	stop := m.qrStop
	m.qrStop = nil
	m.qrActive = false
	m.st = Status{LastError: reason}
	m.mu.Unlock()

	if stop != nil {
		stop()
	}
	m.notify()

	go func() {
		if cs.handlerID != 0 {
			cs.client.RemoveEventHandler(cs.handlerID)
		}
		cs.client.Disconnect()
		if cs.device != nil {
			_ = cs.device.Delete(context.Background())
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := m.buildClient(ctx); err != nil {
			m.setError(err)
			return
		}
		_ = m.StartPairing()
	}()
}
