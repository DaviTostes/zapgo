package wa

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"google.golang.org/protobuf/proto"
)

// SendText envia uma mensagem de texto.
func (m *Manager) SendText(ctx context.Context, chatJID, text string) (store.Message, error) {
	return m.SendTextQuoted(ctx, chatJID, text, "")
}

// SendTextQuoted envia texto respondendo a outra mensagem.
func (m *Manager) SendTextQuoted(ctx context.Context, chatJID, text, quotedID string) (store.Message, error) {
	return m.SendTextQuotedMentions(ctx, chatJID, text, quotedID, nil)
}

// SendTextQuotedMentions envia texto com citação e menções.
func (m *Manager) SendTextQuotedMentions(ctx context.Context, chatJID, text, quotedID string, mentions []string) (store.Message, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return store.Message{}, errors.New("mensagem vazia")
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

	var quotedMessage store.Message
	var info *waE2E.ContextInfo
	if quotedID != "" {
		quoted, err := m.db.GetMessage(quotedID)
		if err != nil {
			return store.Message{}, fmt.Errorf("mensagem citada não encontrada: %w", err)
		}
		quotedMessage = quoted

		info = &waE2E.ContextInfo{StanzaID: proto.String(quotedID)}
		if strings.HasSuffix(chatJID, "@g.us") && quoted.SenderJID != "" {
			info.Participant = proto.String(quoted.SenderJID)
		}
	}
	if len(mentions) > 0 {
		if info == nil {
			info = &waE2E.ContextInfo{}
		}
		info.MentionedJID = append(info.MentionedJID, mentions...)
	}

	var outgoing *waE2E.Message
	var linkThumbData []byte
	if m.PreviewEnabled() && FirstURL(text) != "" {
		if previewMsg, thumbData := m.buildLinkContext(ctx, text, info); previewMsg != nil {
			outgoing = previewMsg
			linkThumbData = thumbData
		}
	}
	if outgoing == nil {
		if info != nil {
			outgoing = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text:        proto.String(text),
				ContextInfo: info,
			}}
		} else {
			outgoing = &waE2E.Message{Conversation: proto.String(text)}
		}
	}

	resp, err := cs.client.SendMessage(ctx, jid, outgoing)
	if err != nil {
		return store.Message{}, fmt.Errorf("enviar mensagem: %w", err)
	}

	ts := resp.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}

	senderJID := ""
	if cs.client.Store.ID != nil {
		senderJID = cs.client.Store.ID.ToNonAD().String()
	}

	messageID := string(resp.ID)
	linkThumb := ""
	if len(linkThumbData) > 0 && messageID != "" && m.cfg != nil {
		path := m.linkThumbPath(messageID)
		if err := writeFileAtomic(path, linkThumbData, 0o600); err == nil {
			linkThumb = path
		}
	}

	msg := store.Message{
		ID:           messageID,
		ChatJID:      chatJID,
		SenderJID:    senderJID,
		FromMe:       true,
		Timestamp:    ts.UnixMilli(),
		Kind:         "text",
		Text:         text,
		QuotedID:     quotedID,
		Status:       "sent",
		ReadLocal:    true,
		QuotedText:   quotedMessage.Content(),
		QuotedKind:   quotedMessage.Kind,
		QuotedSender: quotedSenderName(quotedMessage),
		QuotedFromMe: quotedMessage.FromMe,
	}
	if ext := outgoing.GetExtendedTextMessage(); ext != nil && ext.GetMatchedText() != "" {
		msg.LinkURL = ext.GetMatchedText()
		msg.LinkTitle = ext.GetTitle()
		msg.LinkDesc = ext.GetDescription()
		msg.LinkThumb = linkThumb
	}

	inserted, err := m.db.InsertMessage(msg)
	if err != nil {
		return store.Message{}, err
	}
	if inserted {
		if len(mentions) > 0 {
			_ = m.db.SetMentions(msg.ID, mentions)
		}
		if err := m.db.TouchChat(msg, false, ""); err != nil {
			return store.Message{}, err
		}
		chat, _ := m.db.GetChat(chatJID)
		m.emit(Event{Type: EventMessage, Message: msg, Chat: chat, ChatJID: chatJID})
	}
	return msg, nil
}

// SendReaction envia (ou remove, com emoji vazio) uma reação.
func (m *Manager) SendReaction(ctx context.Context, chatJID, messageID, emoji string) error {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return errors.New("WhatsApp desconectado")
	}

	chat, err := types.ParseJID(chatJID)
	if err != nil {
		return err
	}

	target, err := m.db.GetMessage(messageID)
	if err != nil {
		return fmt.Errorf("mensagem não encontrada: %w", err)
	}

	sender := types.EmptyJID
	if !target.FromMe {
		parsedSender, err := types.ParseJID(target.SenderJID)
		if err != nil || parsedSender.IsEmpty() {
			return errors.New("remetente da mensagem inválido")
		}
		sender = parsedSender
	}

	outgoing := cs.client.BuildReaction(chat, sender, types.MessageID(messageID), emoji)
	if _, err := cs.client.SendMessage(ctx, chat, outgoing); err != nil {
		return fmt.Errorf("enviar reação: %w", err)
	}

	own := ""
	if cs.client.Store.ID != nil {
		own = cs.client.Store.ID.ToNonAD().String()
	}
	if err := m.db.SetReaction(messageID, own, emoji); err != nil {
		return err
	}
	m.emitReaction(chatJID, messageID)
	return nil
}

// EditMessage edita o texto de uma mensagem enviada por mim.
func (m *Manager) EditMessage(ctx context.Context, chatJID, messageID, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("mensagem vazia")
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return errors.New("WhatsApp desconectado")
	}

	chat, err := types.ParseJID(chatJID)
	if err != nil {
		return err
	}

	text, mentions := m.editMentions(chatJID, messageID, text)
	edited := &waE2E.Message{Conversation: proto.String(text)}
	if len(mentions) > 0 {
		edited = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String(text),
			ContextInfo: &waE2E.ContextInfo{MentionedJID: mentions},
		}}
	}
	outgoing := cs.client.BuildEdit(chat, types.MessageID(messageID), edited)
	if _, err := cs.client.SendMessage(ctx, chat, outgoing); err != nil {
		return fmt.Errorf("editar mensagem: %w", err)
	}

	if err := m.db.UpdateMessageText(messageID, text, time.Now().UnixMilli()); err != nil {
		return err
	}
	_ = m.db.SetMentions(messageID, mentions)
	m.emitUpdated(chatJID, messageID)
	m.emitChat(chatJID)
	return nil
}

// editMentions resolve as menções do texto editado e preserva as originais que
// continuam nele, mesmo de quem ainda não falou no grupo.
func (m *Manager) editMentions(chatJID, messageID, text string) (string, []string) {
	text, mentions := m.EncodeMentions(chatJID, text, nil)
	seen := map[string]bool{}
	for _, jid := range mentions {
		seen[jid] = true
	}
	users := map[string]bool{}
	for _, match := range numericMentionPattern.FindAllStringSubmatch(text, -1) {
		users[match[1]] = true
	}
	if previous, err := m.db.MentionsForMessages([]string{messageID}); err == nil {
		for _, jid := range previous[messageID] {
			if !seen[jid] && users[mentionUser(jid)] {
				seen[jid] = true
				mentions = append(mentions, jid)
			}
		}
	}
	return text, mentions
}

// RevokeMessage apaga uma mensagem minha para todos.
func (m *Manager) RevokeMessage(ctx context.Context, chatJID, messageID string) error {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return errors.New("WhatsApp desconectado")
	}

	chat, err := types.ParseJID(chatJID)
	if err != nil {
		return err
	}
	if _, err := cs.client.RevokeMessage(ctx, chat, types.MessageID(messageID)); err != nil {
		return fmt.Errorf("apagar mensagem: %w", err)
	}

	if err := m.db.RevokeMessage(messageID); err != nil {
		return err
	}
	m.emitUpdated(chatJID, messageID)
	m.emitChat(chatJID)
	return nil
}

// DeleteMessageLocal apaga uma mensagem apenas localmente ("Apagar para mim").
func (m *Manager) DeleteMessageLocal(chatJID, messageID string) error {
	if err := m.db.DeleteMessageLocal(chatJID, messageID); err != nil {
		return err
	}
	if chatJID != "" {
		m.emitChat(chatJID)
	}
	return nil
}

// StarredMessages lista mensagens favoritadas (globais ou de uma conversa).
func (m *Manager) StarredMessages(chatJID string, limit int) ([]store.Message, error) {
	return m.db.ListStarredMessages(chatJID, limit)
}

// StarMessage favorita/desfavorita uma mensagem localmente.
func (m *Manager) StarMessage(messageID string, starred bool) error {
	return m.db.SetStar(messageID, starred)
}

// Reactions lista as reações de uma mensagem.
func (m *Manager) Reactions(messageID string) ([]store.Reaction, error) {
	return m.db.Reactions(messageID)
}

// Search busca mensagens no índice FTS5.
func (m *Manager) Search(query, chatJID string, limit int) ([]store.Message, error) {
	return m.db.SearchMessages(query, chatJID, limit)
}

// SetDraft guarda o rascunho da conversa.
func (m *Manager) SetDraft(chatJID, draft string) error {
	return m.db.SetChatDraft(chatJID, draft)
}

// GetSetting lê uma configuração persistida.
func (m *Manager) GetSetting(key string) (string, error) {
	return m.db.GetSetting(key)
}

// SetSetting grava uma configuração.
func (m *Manager) SetSetting(key, value string) error {
	return m.db.SetSetting(key, value)
}

// MarkChatUnread marca a conversa como não lida.
func (m *Manager) MarkChatUnread(chatJID string) error {
	if err := m.db.SetChatUnread(chatJID, 1); err != nil {
		return err
	}
	m.emit(Event{Type: EventRefresh})
	return nil
}

// MarkAllRead marca todas as conversas como lidas localmente e envia os
// recibos de leitura em segundo plano.
func (m *Manager) MarkAllRead() error {
	targets, err := m.db.MarkAllRead()
	if err != nil {
		return err
	}
	m.emit(Event{Type: EventRefresh})
	if len(targets) > 0 {
		go m.sendAllReadReceipts(targets)
	}
	return nil
}

// sendAllReadReceipts envia os recibos das mensagens marcadas como lidas.
// Grupos exigem um recibo por remetente, então agrupamos por autor.
func (m *Manager) sendAllReadReceipts(targets map[string][]store.UnreadRef) {
	if !m.ReadReceiptsEnabled() {
		return
	}
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	for chatJID, refs := range targets {
		if len(refs) == 0 {
			continue
		}
		chat, err := types.ParseJID(chatJID)
		if err != nil {
			continue
		}

		switch chat.Server {
		case types.GroupServer:
			bySender := map[string][]types.MessageID{}
			for _, ref := range refs {
				if ref.SenderJID == "" {
					continue
				}
				bySender[ref.SenderJID] = append(bySender[ref.SenderJID], types.MessageID(ref.ID))
			}
			for senderJID, ids := range bySender {
				sender, err := types.ParseJID(senderJID)
				if err != nil {
					continue
				}
				sendCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				_ = cs.client.MarkRead(sendCtx, ids, time.Now(), chat, sender)
				cancel()
			}
		case types.DefaultUserServer, types.HiddenUserServer:
			ids := make([]string, 0, len(refs))
			for _, ref := range refs {
				ids = append(ids, ref.ID)
			}
			m.markRead(chatJID, ids)
		}

		// Evita uma rajada de recibos quando há muitas conversas não lidas.
		time.Sleep(80 * time.Millisecond)
	}
}

// ClearChat remove o histórico local da conversa.
func (m *Manager) ClearChat(chatJID string) error {
	if err := m.db.ClearChat(chatJID); err != nil {
		return err
	}
	if chat, err := m.db.GetChat(chatJID); err == nil {
		m.emit(Event{Type: EventChat, Chat: chat})
	}
	m.emit(Event{Type: EventRefresh})
	return nil
}

// UnreadIDs devolve as mensagens não lidas de uma conversa.
func (m *Manager) UnreadIDs(chatJID string) ([]string, error) {
	return m.db.UnreadIncomingIDsFor(chatJID)
}

// Message carrega uma mensagem pelo ID.
func (m *Manager) Message(messageID string) (store.Message, error) {
	return m.db.GetMessage(messageID)
}

// SetChatPinned fixa/desfixa uma conversa localmente.
func (m *Manager) SetChatPinned(chatJID string, pinned bool) error {
	if err := m.db.SetChatPinned(chatJID, pinned); err != nil {
		return err
	}
	m.emitChat(chatJID)
	return nil
}

// SetChatMuted silencia a conversa até o horário informado (0 = desmutar).
func (m *Manager) SetChatMuted(chatJID string, until int64) error {
	if err := m.db.SetChatMuted(chatJID, until); err != nil {
		return err
	}
	m.emitChat(chatJID)
	return nil
}

// SetChatArchived arquiva/desarquiva uma conversa.
func (m *Manager) SetChatArchived(chatJID string, archived bool) error {
	if err := m.db.SetChatArchived(chatJID, archived); err != nil {
		return err
	}
	m.emitChat(chatJID)
	return nil
}

func (m *Manager) emitChat(chatJID string) {
	chat, err := m.db.GetChat(chatJID)
	if err != nil {
		return
	}
	m.emit(Event{Type: EventChat, Chat: chat})
}

func (m *Manager) emitReaction(chatJID, messageID string) {
	reactions, err := m.db.Reactions(messageID)
	if err != nil {
		return
	}
	m.emit(Event{
		Type:       EventReaction,
		ChatJID:    chatJID,
		MessageIDs: []string{messageID},
		Reactions:  reactions,
	})
}

func (m *Manager) emitUpdated(chatJID, messageID string) {
	msg, err := m.db.GetMessage(messageID)
	if err != nil {
		return
	}
	m.emit(Event{Type: EventMessageUpdated, ChatJID: chatJID, Message: msg})
}

// quotedSenderName devolve o nome exibido da mensagem citada.
func quotedSenderName(m store.Message) string {
	if m.FromMe {
		return ""
	}
	if name := strings.TrimSpace(m.SenderName); store.MeaningfulName(name) {
		return name
	}
	return ""
}
