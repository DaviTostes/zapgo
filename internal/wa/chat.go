package wa

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/types"
)

// Chats lista as conversas persistidas.
func (m *Manager) Chats(limit int) ([]store.Chat, error) {
	return m.db.ListAllChats(limit)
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

// ChatParticipants devolve os remetentes conhecidos de uma conversa.
func (m *Manager) ChatParticipants(chatJID string) ([]store.Participant, error) {
	return m.db.ChatParticipants(chatJID)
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
	}
	// Zera o contador local e emite imediatamente sem bloquear esperando rede.
	_ = m.db.SetChatRead(chatJID)
	if chat, err := m.db.GetChat(chatJID); err == nil {
		m.emit(Event{Type: EventChat, Chat: chat})
	}
	if len(ids) > 0 {
		go m.markRead(chatJID, ids)
	}

	if cs == nil || !cs.client.IsConnected() {
		return
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil || jid.IsEmpty() {
		return
	}
	if m.OnlinePresenceEnabled() {
		_ = cs.client.SendPresence(ctx, types.PresenceAvailable)
	}
	if jid.Server == types.DefaultUserServer || jid.Server == types.HiddenUserServer {
		_ = cs.client.SubscribePresence(ctx, jid.ToNonAD())
	}
	if jid.Server == types.GroupServer {
		m.groupRefreshMu.Lock()
		if m.groupRefreshAt == nil {
			m.groupRefreshAt = map[string]time.Time{}
		}
		needRefresh := time.Since(m.groupRefreshAt[chatJID]) >= 5*time.Minute
		if needRefresh {
			m.groupRefreshAt[chatJID] = time.Now()
		}
		m.groupRefreshMu.Unlock()
		if needRefresh {
			go func() {
				memberCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
				defer cancel()
				m.refreshGroupMembers(memberCtx, jid)
			}()
		}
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
	if typing && !m.TypingPresenceEnabled() {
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

const (
	settingReadReceipts   = "privacy.read_receipts"
	settingTypingPresence = "privacy.typing"
	settingOnlinePresence = "privacy.online"
)

func (m *Manager) boolSetting(key string, def bool) bool {
	if m == nil || m.db == nil {
		return def
	}
	raw, err := m.db.GetSetting(key)
	if err != nil || raw == "" {
		return def
	}
	return raw != "0" && raw != "false"
}

func (m *Manager) setBoolSetting(key string, enabled bool) error {
	if m == nil || m.db == nil {
		return nil
	}
	val := "0"
	if enabled {
		val = "1"
	}
	return m.db.SetSetting(key, val)
}

// ReadReceiptsEnabled informa se o ZapGo envia confirmações de leitura (✓✓ azul).
func (m *Manager) ReadReceiptsEnabled() bool {
	return m.boolSetting(settingReadReceipts, true)
}

// SetReadReceiptsEnabled ativa/desativa o envio de confirmações de leitura pelo ZapGo.
func (m *Manager) SetReadReceiptsEnabled(enabled bool) error {
	return m.setBoolSetting(settingReadReceipts, enabled)
}

// TypingPresenceEnabled informa se o ZapGo envia o indicador "digitando…".
func (m *Manager) TypingPresenceEnabled() bool {
	return m.boolSetting(settingTypingPresence, true)
}

// SetTypingPresenceEnabled ativa/desativa o envio do indicador "digitando…".
func (m *Manager) SetTypingPresenceEnabled(enabled bool) error {
	return m.setBoolSetting(settingTypingPresence, enabled)
}

// OnlinePresenceEnabled informa se o ZapGo publica presença "online".
func (m *Manager) OnlinePresenceEnabled() bool {
	return m.boolSetting(settingOnlinePresence, true)
}

// SetOnlinePresenceEnabled ativa/desativa a publicação de presença online pelo ZapGo.
func (m *Manager) SetOnlinePresenceEnabled(enabled bool) error {
	if err := m.setBoolSetting(settingOnlinePresence, enabled); err != nil {
		return err
	}
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return nil
	}
	presence := types.PresenceUnavailable
	if enabled {
		presence = types.PresenceAvailable
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = cs.client.SendPresence(ctx, presence)
	}()
	return nil
}

// markRead envia recibo de leitura. Em grupos o envio fica para depois (o
// MarkRead exige agrupar por autor).
func (m *Manager) markRead(chatJID string, ids []string) {
	if len(ids) == 0 || !m.ReadReceiptsEnabled() {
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

func phoneDigits(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// phoneJIDCandidates gera JIDs candidatos para um número (incluindo a variação
// com/sem 9º dígito usada pelo WhatsApp em celulares brasileiros).
func phoneJIDCandidates(digits string) []string {
	if len(digits) < 8 {
		return nil
	}
	out := []string{digits + "@" + types.DefaultUserServer}
	if strings.HasPrefix(digits, "55") {
		if len(digits) == 13 && digits[4] == '9' {
			out = append(out, digits[:4]+digits[5:]+"@"+types.DefaultUserServer)
		} else if len(digits) == 12 {
			out = append(out, digits[:4]+"9"+digits[4:]+"@"+types.DefaultUserServer)
		}
	}
	return out
}

// ContactAvatarForPhone devolve o caminho local da foto de perfil caso já exista
// conversa ou contato salvo com esse telefone.
func (m *Manager) ContactAvatarForPhone(phone string) string {
	if m == nil || m.db == nil {
		return ""
	}
	for _, jid := range phoneJIDCandidates(phoneDigits(phone)) {
		if chat, err := m.db.GetChat(jid); err == nil && chat.AvatarPath != "" {
			return chat.AvatarPath
		}
	}
	return ""
}

// ResolvePhoneChat encontra uma conversa existente para o telefone ou consulta o
// WhatsApp (IsOnWhatsApp) para obter o JID canônico antes de abrir o chat.
func (m *Manager) ResolvePhoneChat(ctx context.Context, phone, displayName string) (store.Chat, bool, error) {
	digits := phoneDigits(phone)
	if len(digits) < 8 {
		return store.Chat{}, false, errors.New("número de telefone inválido")
	}

	if m != nil && m.db != nil {
		for _, cand := range phoneJIDCandidates(digits) {
			if chat, err := m.db.GetChat(cand); err == nil {
				return chat, true, nil
			}
		}
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()

	canonical := digits + "@" + types.DefaultUserServer
	if cs != nil && cs.client.IsConnected() {
		resps, err := cs.client.IsOnWhatsApp(ctx, []string{"+" + digits})
		if err == nil && len(resps) > 0 {
			if !resps[0].IsIn || resps[0].JID.IsEmpty() {
				return store.Chat{}, false, nil
			}
			canonical = resps[0].JID.ToNonAD().String()
			if m != nil && m.db != nil {
				if chat, err := m.db.GetChat(canonical); err == nil {
					return chat, true, nil
				}
			}
		}
	}

	name := strings.TrimSpace(displayName)
	if name == "" {
		name = strings.TrimSpace(phone)
	}
	return store.Chat{
		JID:  canonical,
		Name: name,
		Kind: "dm",
	}, true, nil
}
