package wa

import (
	"context"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/types"
)

// Chats lista as conversas persistidas.
func (m *Manager) Chats(limit int) ([]store.Chat, error) {
	return m.db.ListChats(limit)
}

// Messages lista mensagens de uma conversa (ordem cronológica).
func (m *Manager) Messages(chatJID string, beforeTS int64, beforeID string, limit int) ([]store.Message, error) {
	return m.db.ListMessages(chatJID, beforeTS, beforeID, limit)
}

// MediasFor carrega metadados de mídia em lote.
func (m *Manager) MediasFor(ids []string) (map[string]store.Media, error) {
	return m.db.MediaForMessages(ids)
}

// ReactionsFor carrega reações em lote.
func (m *Manager) ReactionsFor(ids []string) (map[string][]store.Reaction, error) {
	return m.db.ReactionsForMessages(ids)
}

// Chat devolve uma conversa pelo JID.
func (m *Manager) Chat(chatJID string) (store.Chat, error) {
	return m.db.GetChat(chatJID)
}

// OpenChat marca a conversa como ativa, zera não lidas e assina presença.
func (m *Manager) OpenChat(ctx context.Context, chatJID string) {
	m.mu.Lock()
	m.activeChat = chatJID
	cs := m.cs
	m.mu.Unlock()

	ids, err := m.db.UnreadIncomingIDs(chatJID)
	if err == nil && len(ids) > 0 {
		_ = m.db.SetMessagesReadLocal(ids)
		m.markRead(chatJID, ids)
	}
	// Ao abrir, o contador local sempre zera (mesmo sem mensagens pendentes,
	// para não deixar selo preso em conversa aberta).
	_ = m.db.SetChatRead(chatJID)
	if chat, err := m.db.GetChat(chatJID); err == nil {
		m.emit(Event{Type: EventChat, Chat: chat})
	}

	if cs == nil {
		return
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil || jid.IsEmpty() {
		return
	}
	_ = cs.client.SendPresence(ctx, types.PresenceAvailable)
	if jid.Server == types.DefaultUserServer || jid.Server == types.HiddenUserServer {
		_ = cs.client.SubscribePresence(ctx, jid.ToNonAD())
	}
	if jid.Server == types.GroupServer {
		go func() {
			memberCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			m.refreshGroupMembers(memberCtx, jid)
		}()
	}
}

// CloseChat limpa a conversa ativa.
func (m *Manager) CloseChat() {
	m.mu.Lock()
	m.activeChat = ""
	m.mu.Unlock()
}

// SendTyping publica o estado "digitando" no chat sem bloquear a UI.
func (m *Manager) SendTyping(ctx context.Context, chatJID string, typing bool) {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return
	}

	state := types.ChatPresencePaused
	if typing {
		state = types.ChatPresenceComposing
	}

	go func() {
		sendCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = cs.client.SendChatPresence(sendCtx, jid, state, types.ChatPresenceMediaText)
	}()
}

// markRead envia recibo de leitura. Em grupos o envio fica para depois (o
// MarkRead exige agrupar por autor).
func (m *Manager) markRead(chatJID string, ids []string) {
	if len(ids) == 0 {
		return
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return
	}
	if jid.Server != types.DefaultUserServer && jid.Server != types.HiddenUserServer {
		return
	}

	msgIDs := make([]types.MessageID, 0, len(ids))
	for _, id := range ids {
		msgIDs = append(msgIDs, types.MessageID(id))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = cs.client.MarkRead(ctx, msgIDs, time.Now(), jid, jid)
}
