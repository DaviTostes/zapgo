package wa

import (
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/proto/waWeb"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// handleGroupInfo aplica mudanças de metadados e registra avisos de sistema no grupo.
func (m *Manager) handleGroupInfo(evt *events.GroupInfo) {
	if evt == nil {
		return
	}
	chatJID := normalizeJID(evt.JID)
	if chatJID == "" {
		return
	}

	ts := evt.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}
	tsMS := ts.UnixMilli()

	actor := m.actorName(evt.Sender, evt.SenderPN)

	if evt.Name != nil && evt.Name.Name != "" {
		_ = m.db.SetChatName(chatJID, evt.Name.Name)
		m.emitChat(chatJID)
		if actor != "" {
			m.emitSystemMessage(chatJID, tsMS, "gname", fmt.Sprintf("%s alterou o nome do grupo para “%s”", actor, evt.Name.Name))
		} else {
			m.emitSystemMessage(chatJID, tsMS, "gname", fmt.Sprintf("Nome do grupo alterado para “%s”", evt.Name.Name))
		}
	}

	if evt.Topic != nil {
		if evt.Topic.TopicDeleted {
			if actor != "" {
				m.emitSystemMessage(chatJID, tsMS, "gtopic", actor+" removeu a descrição do grupo")
			} else {
				m.emitSystemMessage(chatJID, tsMS, "gtopic", "A descrição do grupo foi removida")
			}
		} else {
			if actor != "" {
				m.emitSystemMessage(chatJID, tsMS, "gtopic", actor+" alterou a descrição do grupo")
			} else {
				m.emitSystemMessage(chatJID, tsMS, "gtopic", "A descrição do grupo foi alterada")
			}
		}
	}

	if len(evt.Join) > 0 {
		names := m.formatJIDList(evt.Join)
		switch {
		case evt.JoinReason == "invite":
			if len(evt.Join) == 1 {
				m.emitSystemMessage(chatJID, tsMS, "gjoin", names+" entrou usando o link de convite do grupo")
			} else {
				m.emitSystemMessage(chatJID, tsMS, "gjoin", names+" entraram usando o link de convite do grupo")
			}
		case actor != "":
			m.emitSystemMessage(chatJID, tsMS, "gjoin", fmt.Sprintf("%s adicionou %s", actor, names))
		default:
			if len(evt.Join) == 1 {
				m.emitSystemMessage(chatJID, tsMS, "gjoin", names+" entrou no grupo")
			} else {
				m.emitSystemMessage(chatJID, tsMS, "gjoin", names+" entraram no grupo")
			}
		}
	}

	if len(evt.Leave) > 0 {
		names := m.formatJIDList(evt.Leave)
		selfLeave := len(evt.Leave) == 1 && evt.Sender != nil && normalizeJID(evt.Leave[0]) == normalizeJID(*evt.Sender)
		if actor != "" && !selfLeave {
			m.emitSystemMessage(chatJID, tsMS, "gleave", fmt.Sprintf("%s removeu %s", actor, names))
		} else if len(evt.Leave) == 1 {
			m.emitSystemMessage(chatJID, tsMS, "gleave", names+" saiu do grupo")
		} else {
			m.emitSystemMessage(chatJID, tsMS, "gleave", names+" saíram do grupo")
		}
	}

	if len(evt.Promote) > 0 {
		names := m.formatJIDList(evt.Promote)
		if len(evt.Promote) == 1 {
			m.emitSystemMessage(chatJID, tsMS, "gpromote", names+" agora é admin do grupo")
		} else {
			m.emitSystemMessage(chatJID, tsMS, "gpromote", names+" agora são admins do grupo")
		}
	}

	if len(evt.Demote) > 0 {
		names := m.formatJIDList(evt.Demote)
		if len(evt.Demote) == 1 {
			m.emitSystemMessage(chatJID, tsMS, "gdemote", names+" deixou de ser admin")
		} else {
			m.emitSystemMessage(chatJID, tsMS, "gdemote", names+" deixaram de ser admins")
		}
	}

	if evt.Locked != nil {
		if evt.Locked.IsLocked {
			m.emitSystemMessage(chatJID, tsMS, "glock", "Apenas admins podem editar as configurações do grupo")
		} else {
			m.emitSystemMessage(chatJID, tsMS, "glock", "Todos os participantes podem editar as configurações do grupo")
		}
	}

	if evt.Announce != nil {
		if evt.Announce.IsAnnounce {
			m.emitSystemMessage(chatJID, tsMS, "gannounce", "Apenas admins podem enviar mensagens neste grupo")
		} else {
			m.emitSystemMessage(chatJID, tsMS, "gannounce", "Todos os participantes podem enviar mensagens neste grupo")
		}
	}

	if evt.Ephemeral != nil {
		m.emitSystemMessage(chatJID, tsMS, "geph", formatEphemeralNotice(evt.Ephemeral.IsEphemeral, evt.Ephemeral.DisappearingTimer))
	}

	if evt.NewInviteLink != nil {
		if actor != "" {
			m.emitSystemMessage(chatJID, tsMS, "glink", actor+" redefiniu o link de convite do grupo")
		} else {
			m.emitSystemMessage(chatJID, tsMS, "glink", "O link de convite do grupo foi redefinido")
		}
	}

	if evt.Delete != nil && evt.Delete.Deleted {
		m.emitSystemMessage(chatJID, tsMS, "gdel", "Este grupo foi encerrado")
	}
}

// handleJoinedGroup registra a entrada do próprio usuário em um grupo.
func (m *Manager) handleJoinedGroup(evt *events.JoinedGroup) {
	if evt == nil {
		return
	}
	chatJID := normalizeJID(evt.JID)
	if chatJID == "" {
		return
	}
	tsMS := time.Now().UnixMilli()
	chat := store.Chat{
		JID:           chatJID,
		Name:          evt.Name,
		Kind:          "group",
		LastMessageAt: tsMS,
	}
	_ = m.db.UpsertChatHistory(chat)

	actor := m.actorName(evt.Sender, evt.SenderPN)
	text := "Você entrou no grupo"
	switch {
	case evt.Type == "new" && actor != "" && actor != "Você":
		text = fmt.Sprintf("%s criou o grupo “%s” e adicionou você", actor, evt.Name)
	case evt.Reason == "invite":
		text = "Você entrou usando o link de convite do grupo"
	case actor != "" && actor != "Você":
		text = actor + " adicionou você ao grupo"
	}
	m.emitSystemMessage(chatJID, tsMS, "gjoined", text)
	go m.EnsureAvatar(chatJID)
}

func (m *Manager) emitSystemMessage(chatJID string, tsMS int64, tag, text string) {
	text = strings.TrimSpace(text)
	if chatJID == "" || text == "" {
		return
	}
	if tsMS <= 0 {
		tsMS = time.Now().UnixMilli()
	}
	msg := store.Message{
		ID:        fmt.Sprintf("sys-%s-%d-%d", tag, tsMS, time.Now().UnixNano()%1_000_000),
		ChatJID:   chatJID,
		Timestamp: tsMS,
		Kind:      "system",
		Text:      text,
		ReadLocal: true,
	}
	inserted, err := m.db.InsertMessage(msg)
	if err != nil || !inserted {
		return
	}
	_ = m.db.TouchChat(msg, false, "")
	chat, _ := m.db.GetChat(chatJID)
	m.emit(Event{Type: EventMessage, Message: msg, Chat: chat, ChatJID: chatJID})
}

func (m *Manager) actorName(sender, senderPN *types.JID) string {
	for _, ptr := range []*types.JID{senderPN, sender} {
		if ptr == nil || ptr.IsEmpty() {
			continue
		}
		jidStr := normalizeJID(*ptr)
		if m.isOwnJID(jidStr) {
			return "Você"
		}
		if name := sanitizeName(m.SenderDisplayName(jidStr)); name != "" {
			return name
		}
		if user := ptr.User; user != "" {
			return "~" + user
		}
	}
	return ""
}

func (m *Manager) formatJIDList(jids []types.JID) string {
	names := make([]string, 0, len(jids))
	for _, jid := range jids {
		if jid.IsEmpty() {
			continue
		}
		jidStr := normalizeJID(jid)
		if m.isOwnJID(jidStr) {
			names = append(names, "você")
			continue
		}
		if name := sanitizeName(m.SenderDisplayName(jidStr)); name != "" {
			names = append(names, name)
		} else if jid.User != "" {
			names = append(names, "~"+jid.User)
		}
	}
	return joinPortugueseList(names)
}

func (m *Manager) resolveStubJID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if parsed, err := types.ParseJID(raw); err == nil && !parsed.IsEmpty() {
		jidStr := normalizeJID(parsed)
		if m.isOwnJID(jidStr) {
			return "você"
		}
		if name := sanitizeName(m.SenderDisplayName(jidStr)); name != "" {
			return name
		}
		if parsed.User != "" {
			return "~" + parsed.User
		}
	}
	return raw
}

func joinPortugueseList(items []string) string {
	switch len(items) {
	case 0:
		return "alguém"
	case 1:
		return items[0]
	case 2:
		return items[0] + " e " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " e " + items[len(items)-1]
	}
}

func formatEphemeralNotice(enabled bool, seconds uint32) string {
	if !enabled || seconds == 0 {
		return "Mensagens temporárias desativadas"
	}
	switch {
	case seconds <= 86400:
		return "Mensagens temporárias ativadas (24 horas)"
	case seconds <= 7*86400:
		return "Mensagens temporárias ativadas (7 dias)"
	case seconds <= 90*86400:
		return "Mensagens temporárias ativadas (90 dias)"
	default:
		days := seconds / 86400
		return fmt.Sprintf("Mensagens temporárias ativadas (%d dias)", days)
	}
}

// systemMessageFromWebStub converte stub messages do HistorySync em avisos de sistema legíveis.
func (m *Manager) systemMessageFromWebStub(chatJID string, wm *waWeb.WebMessageInfo) (store.Message, bool) {
	if wm == nil || wm.GetMessage() != nil || wm.GetMessageStubType() == 0 {
		return store.Message{}, false
	}
	id := wm.GetKey().GetID()
	if id == "" {
		return store.Message{}, false
	}
	tsMS := unixToMillis(wm.GetMessageTimestamp())
	if tsMS == 0 {
		return store.Message{}, false
	}

	params := wm.GetMessageStubParameters()
	resolveParams := func() string {
		names := make([]string, 0, len(params))
		for _, p := range params {
			if n := m.resolveStubJID(p); n != "" {
				names = append(names, n)
			}
		}
		return joinPortugueseList(names)
	}

	actor := ""
	if p := wm.GetParticipant(); p != "" {
		actor = m.resolveStubJID(p)
		if actor == "você" {
			actor = "Você"
		}
	} else if wm.GetKey().GetFromMe() {
		actor = "Você"
	}

	var text string
	switch wm.GetMessageStubType() {
	case waWeb.WebMessageInfo_GROUP_CREATE:
		if len(params) > 0 && params[0] != "" {
			text = fmt.Sprintf("Grupo “%s” criado", params[0])
		} else {
			text = "Grupo criado"
		}
	case waWeb.WebMessageInfo_GROUP_CHANGE_SUBJECT:
		if len(params) > 0 && params[0] != "" {
			if actor != "" {
				text = fmt.Sprintf("%s alterou o nome do grupo para “%s”", actor, params[0])
			} else {
				text = fmt.Sprintf("Nome do grupo alterado para “%s”", params[0])
			}
		}
	case waWeb.WebMessageInfo_GROUP_CHANGE_ICON:
		if actor != "" {
			text = actor + " alterou a foto do grupo"
		} else {
			text = "A foto do grupo foi alterada"
		}
	case waWeb.WebMessageInfo_GROUP_CHANGE_DESCRIPTION:
		if actor != "" {
			text = actor + " alterou a descrição do grupo"
		} else {
			text = "A descrição do grupo foi alterada"
		}
	case waWeb.WebMessageInfo_GROUP_CHANGE_RESTRICT:
		text = "As configurações de edição do grupo foram alteradas"
	case waWeb.WebMessageInfo_GROUP_CHANGE_ANNOUNCE:
		text = "As permissões de envio de mensagens do grupo foram alteradas"
	case waWeb.WebMessageInfo_GROUP_PARTICIPANT_ADD, waWeb.WebMessageInfo_COMMUNITY_PARTICIPANT_ADD_RICH:
		names := resolveParams()
		if actor != "" {
			text = fmt.Sprintf("%s adicionou %s", actor, names)
		} else {
			text = names + " entrou no grupo"
		}
	case waWeb.WebMessageInfo_GROUP_PARTICIPANT_REMOVE:
		names := resolveParams()
		if actor != "" {
			text = fmt.Sprintf("%s removeu %s", actor, names)
		} else {
			text = names + " foi removido do grupo"
		}
	case waWeb.WebMessageInfo_GROUP_PARTICIPANT_LEAVE:
		names := resolveParams()
		if len(params) > 1 {
			text = names + " saíram do grupo"
		} else {
			text = names + " saiu do grupo"
		}
	case waWeb.WebMessageInfo_GROUP_PARTICIPANT_INVITE,
		waWeb.WebMessageInfo_GROUP_PARTICIPANT_ACCEPT,
		waWeb.WebMessageInfo_GROUP_PARTICIPANT_LINKED_GROUP_JOIN:
		names := resolveParams()
		text = names + " entrou usando o link de convite"
	case waWeb.WebMessageInfo_GROUP_PARTICIPANT_PROMOTE:
		text = resolveParams() + " agora é admin do grupo"
	case waWeb.WebMessageInfo_GROUP_PARTICIPANT_DEMOTE:
		text = resolveParams() + " deixou de ser admin"
	case waWeb.WebMessageInfo_GROUP_DELETE, waWeb.WebMessageInfo_GROUP_DEACTIVATED:
		text = "Este grupo foi encerrado"
	case waWeb.WebMessageInfo_CHANGE_EPHEMERAL_SETTING:
		text = "Configuração de mensagens temporárias alterada"
	case waWeb.WebMessageInfo_CALL_MISSED_VOICE:
		text = "Chamada de voz perdida"
	case waWeb.WebMessageInfo_CALL_MISSED_VIDEO:
		text = "Chamada de vídeo perdida"
	case waWeb.WebMessageInfo_CALL_MISSED_GROUP_VOICE:
		text = "Chamada de voz em grupo perdida"
	case waWeb.WebMessageInfo_CALL_MISSED_GROUP_VIDEO:
		text = "Chamada de vídeo em grupo perdida"
	case waWeb.WebMessageInfo_PINNED_MESSAGE_IN_CHAT:
		text = "Uma mensagem foi fixada na conversa"
	case waWeb.WebMessageInfo_GROUP_CHANGE_RECENT_HISTORY_SHARING:
		text = "Compartilhamento de histórico recente alterado"
	default:
		return store.Message{}, false
	}

	if text == "" {
		return store.Message{}, false
	}
	return store.Message{
		ID:        id,
		ChatJID:   chatJID,
		Timestamp: tsMS,
		Kind:      "system",
		Text:      text,
		ReadLocal: true,
	}, true
}
