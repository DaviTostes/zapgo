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

	var outgoing *waE2E.Message
	if quotedID != "" {
		quoted, err := m.db.GetMessage(quotedID)
		if err != nil {
			return store.Message{}, fmt.Errorf("mensagem citada não encontrada: %w", err)
		}

		info := &waE2E.ContextInfo{StanzaID: proto.String(quotedID)}
		if strings.HasSuffix(chatJID, "@g.us") && quoted.SenderJID != "" {
			info.Participant = proto.String(quoted.SenderJID)
		}
		outgoing = &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String(text),
			ContextInfo: info,
		}}
	} else {
		outgoing = &waE2E.Message{Conversation: proto.String(text)}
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

	msg := store.Message{
		ID:        string(resp.ID),
		ChatJID:   chatJID,
		SenderJID: senderJID,
		FromMe:    true,
		Timestamp: ts.UnixMilli(),
		Kind:      "text",
		Text:      text,
		QuotedID:  quotedID,
		Status:    "sent",
		ReadLocal: true,
	}

	inserted, err := m.db.InsertMessage(msg)
	if err != nil {
		return store.Message{}, err
	}
	if inserted {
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
		sender, _ = types.ParseJID(target.SenderJID)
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

	outgoing := cs.client.BuildEdit(chat, types.MessageID(messageID), &waE2E.Message{
		Conversation: proto.String(text),
	})
	if _, err := cs.client.SendMessage(ctx, chat, outgoing); err != nil {
		return fmt.Errorf("editar mensagem: %w", err)
	}

	if err := m.db.UpdateMessageContent(messageID, text, "", time.Now().UnixMilli()); err != nil {
		return err
	}
	m.emitUpdated(chatJID, messageID)
	return nil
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
	return nil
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
