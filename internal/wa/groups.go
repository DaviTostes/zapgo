package wa

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// GroupParticipantInfo é um participante exibido na interface.
type GroupParticipantInfo struct {
	JID          string
	Phone        string
	Name         string
	AvatarJID    string
	IsAdmin      bool
	IsSuperAdmin bool
}

// GroupDetails reúne os dados de um grupo para a tela de informações.
type GroupDetails struct {
	JID          string
	Name         string
	Topic        string
	Owner        string
	InviteLink   string
	Participants []GroupParticipantInfo
}

// CreateGroup cria um grupo com os telefones informados.
func (m *Manager) CreateGroup(ctx context.Context, name string, phones []string) (store.Chat, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return store.Chat{}, errors.New("informe o nome do grupo")
	}
	if len([]rune(name)) > 25 {
		name = string([]rune(name)[:25])
	}

	var participants []types.JID
	for _, phone := range phones {
		digits := digitsOnly(phone)
		if len(digits) < 8 {
			continue
		}
		jid, err := types.ParseJID(digits + "@" + types.DefaultUserServer)
		if err != nil {
			continue
		}
		participants = append(participants, jid)
	}
	if len(participants) == 0 {
		return store.Chat{}, errors.New("informe ao menos um participante")
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return store.Chat{}, errors.New("WhatsApp desconectado")
	}

	info, err := cs.client.CreateGroup(ctx, whatsmeow.ReqCreateGroup{Name: name, Participants: participants})
	if err != nil {
		return store.Chat{}, fmt.Errorf("criar grupo: %w", err)
	}

	chatJID := info.JID.ToNonAD().String()
	chat := store.Chat{
		JID:           chatJID,
		Name:          name,
		Kind:          "group",
		LastMessageAt: time.Now().UnixMilli(),
		Preview:       "Grupo criado",
	}
	if err := m.db.UpsertChatHistory(chat); err != nil {
		return store.Chat{}, err
	}
	m.emitChat(chatJID)
	return chat, nil
}

// GroupDetails carrega os dados do grupo direto do WhatsApp.
func (m *Manager) GroupDetails(ctx context.Context, chatJID string) (GroupDetails, error) {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return GroupDetails{}, errors.New("WhatsApp desconectado")
	}

	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return GroupDetails{}, err
	}

	info, err := cs.client.GetGroupInfo(ctx, jid)
	if err != nil {
		return GroupDetails{}, fmt.Errorf("carregar grupo: %w", err)
	}

	details := GroupDetails{
		JID:   chatJID,
		Name:  info.Name,
		Topic: info.Topic,
		Owner: info.OwnerJID.ToNonAD().String(),
	}
	for _, participant := range info.Participants {
		phoneJID := normalizeJID(participant.PhoneNumber)
		avatarJID := phoneJID
		if avatarJID == "" {
			avatarJID = normalizeJID(participant.JID)
		}
		details.Participants = append(details.Participants, GroupParticipantInfo{
			JID:          normalizeJID(participant.JID),
			Phone:        participant.PhoneNumber.User,
			Name:         m.participantName(ctx, cs, participant),
			AvatarJID:    avatarJID,
			IsAdmin:      participant.IsAdmin,
			IsSuperAdmin: participant.IsSuperAdmin,
		})
	}

	if link, err := cs.client.GetGroupInviteLink(ctx, jid, false); err == nil {
		details.InviteLink = link
	}
	return details, nil
}

// participantName resolve o melhor nome para um participante: contato salvo,
// nome exibido pelo grupo e, por fim, o telefone.
func (m *Manager) participantName(ctx context.Context, cs *clientSet, participant types.GroupParticipant) string {
	candidates := []types.JID{participant.PhoneNumber, participant.JID, participant.LID}

	for _, candidate := range candidates {
		if candidate.IsEmpty() {
			continue
		}
		contact, err := cs.client.Store.Contacts.GetContact(ctx, candidate)
		if err != nil || !contact.Found {
			continue
		}
		if full := sanitizeName(contact.FullName); full != "" {
			return full
		}
		if push := sanitizeName(contact.PushName); push != "" {
			return push
		}
		if business := sanitizeName(contact.BusinessName); business != "" {
			return business
		}
	}

	if name := sanitizeName(participant.DisplayName); name != "" {
		return name
	}

	for _, candidate := range candidates {
		if candidate.IsEmpty() {
			continue
		}
		if name := m.SenderDisplayName(normalizeJID(candidate)); name != "" {
			return name
		}
	}

	if phone := participant.PhoneNumber.User; phone != "" {
		return phone
	}
	if user := participant.JID.User; user != "" {
		return user
	}
	return "Participante"
}

// GroupInviteLink devolve (ou recria) o link de convite.
func (m *Manager) GroupInviteLink(ctx context.Context, chatJID string, reset bool) (string, error) {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return "", errors.New("WhatsApp desconectado")
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return "", err
	}
	return cs.client.GetGroupInviteLink(ctx, jid, reset)
}

// GroupAdd adiciona um participante pelo telefone.
func (m *Manager) GroupAdd(ctx context.Context, chatJID, phone string) error {
	digits := digitsOnly(phone)
	if len(digits) < 8 {
		return errors.New("telefone inválido")
	}
	return m.updateParticipants(ctx, chatJID, digits+"@"+types.DefaultUserServer, whatsmeow.ParticipantChangeAdd)
}

// GroupRemove remove um participante.
func (m *Manager) GroupRemove(ctx context.Context, chatJID, participantJID string) error {
	return m.updateParticipants(ctx, chatJID, participantJID, whatsmeow.ParticipantChangeRemove)
}

// GroupLeave sai do grupo.
func (m *Manager) GroupLeave(ctx context.Context, chatJID string) error {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return errors.New("WhatsApp desconectado")
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return err
	}
	if err := cs.client.LeaveGroup(ctx, jid); err != nil {
		return fmt.Errorf("sair do grupo: %w", err)
	}
	_ = m.db.SetChatArchived(chatJID, true)
	m.emitChat(chatJID)
	return nil
}

func (m *Manager) updateParticipants(ctx context.Context, chatJID, participantJID string, action whatsmeow.ParticipantChange) error {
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
	participant, err := types.ParseJID(participantJID)
	if err != nil {
		return err
	}
	if _, err := cs.client.UpdateGroupParticipants(ctx, chat, []types.JID{participant}, action); err != nil {
		return fmt.Errorf("atualizar participantes: %w", err)
	}
	return nil
}

// BlockContact bloqueia/desbloqueia um contato.
func (m *Manager) BlockContact(ctx context.Context, chatJID string, block bool) error {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return errors.New("WhatsApp desconectado")
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return err
	}
	action := events.BlocklistChangeActionBlock
	if !block {
		action = events.BlocklistChangeActionUnblock
	}
	if _, err := cs.client.UpdateBlocklist(ctx, jid, action, ""); err != nil {
		return fmt.Errorf("bloquear contato: %w", err)
	}
	return nil
}

// SetDisappearing define o timer de mensagens temporárias do chat.
func (m *Manager) SetDisappearing(ctx context.Context, chatJID string, timer time.Duration) error {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return errors.New("WhatsApp desconectado")
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return err
	}
	if err := cs.client.SetDisappearingTimer(ctx, jid, timer, time.Now()); err != nil {
		return fmt.Errorf("mensagens temporárias: %w", err)
	}
	return nil
}
