package wa

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
)

// CreatePoll envia uma enquete para a conversa.
func (m *Manager) CreatePoll(ctx context.Context, chatJID, question string, options []string, selectable int) (store.Message, error) {
	question = strings.TrimSpace(question)
	if question == "" || len(options) < 2 {
		return store.Message{}, errors.New("enquete precisa de pergunta e duas opções")
	}
	if selectable < 0 {
		selectable = 1
	}
	if selectable > len(options) {
		selectable = len(options)
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return store.Message{}, errors.New("WhatsApp desconectado")
	}
	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return store.Message{}, errors.New("conversa inválida")
	}

	outgoing := cs.client.BuildPollCreation(question, options, selectable)
	resp, err := cs.client.SendMessage(ctx, jid, outgoing)
	if err != nil {
		return store.Message{}, err
	}
	ts := resp.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}
	msg := store.Message{
		ID:             string(resp.ID),
		ChatJID:        chatJID,
		SenderJID:      m.ownJID(),
		FromMe:         true,
		Timestamp:      ts.UnixMilli(),
		Kind:           "poll",
		Text:           question,
		Status:         "sent",
		ReadLocal:      true,
		PollName:       question,
		PollOptions:    options,
		PollSelectable: selectable,
	}
	inserted, err := m.db.InsertMessage(msg)
	if err != nil {
		return store.Message{}, err
	}
	if inserted {
		_ = m.db.TouchChat(msg, false, "")
		chat, _ := m.db.GetChat(chatJID)
		m.emit(Event{Type: EventMessage, Message: msg, Chat: chat, ChatJID: chatJID})
	}
	return msg, nil
}

// VotePoll alterna o voto do usuário em uma opção da enquete (suporta única, múltipla e ilimitada).
func (m *Manager) VotePoll(ctx context.Context, chatJID, messageID, option string) error {
	m.pollMu.Lock()
	defer m.pollMu.Unlock()

	poll, err := m.db.GetMessage(messageID)
	if err != nil {
		return errors.New("enquete não encontrada")
	}
	index := -1
	for i, name := range poll.PollOptions {
		if strings.EqualFold(name, option) {
			index = i
			break
		}
	}
	if index < 0 {
		return errors.New("opção inválida")
	}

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
	sender, _ := types.ParseJID(poll.SenderJID)

	voter := m.ownJID()
	votes := poll.PollVotes
	if votes == nil {
		votes = map[int][]string{}
	}

	selectedSet := map[int]bool{}
	for idx, list := range votes {
		for _, j := range list {
			if j == voter {
				selectedSet[idx] = true
				break
			}
		}
	}

	if selectedSet[index] {
		delete(selectedSet, index)
	} else {
		if poll.PollSelectable == 1 {
			selectedSet = map[int]bool{index: true}
		} else {
			if poll.PollSelectable > 1 && len(selectedSet) >= poll.PollSelectable {
				return errors.New("limite de opções selecionáveis atingido")
			}
			selectedSet[index] = true
		}
	}

	selectedNames := make([]string, 0, len(selectedSet))
	for i, name := range poll.PollOptions {
		if selectedSet[i] {
			selectedNames = append(selectedNames, name)
		}
	}

	info := &types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     jid,
			Sender:   sender,
			IsFromMe: poll.FromMe,
			IsGroup:  strings.HasSuffix(chatJID, "@g.us"),
		},
		ID:        types.MessageID(poll.ID),
		Timestamp: time.UnixMilli(poll.Timestamp),
	}
	voteMsg, err := cs.client.BuildPollVote(ctx, info, selectedNames)
	if err != nil {
		return err
	}
	if _, err := cs.client.SendMessage(ctx, jid, voteMsg); err != nil {
		return err
	}

	applyVoterSelections(votes, voter, selectedSet)
	if err := m.db.SetPollVotes(messageID, votes); err != nil {
		return err
	}
	m.emitUpdated(chatJID, messageID)
	return nil
}

// handlePollUpdate descriptografa e aplica o conjunto completo de votos recebidos.
func (m *Manager) handlePollUpdate(evt *events.Message) bool {
	update := unwrapMessage(evt.Message).GetPollUpdateMessage()
	if update == nil {
		return false
	}
	pollID := update.GetPollCreationMessageKey().GetID()
	if pollID == "" {
		return true
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil {
		return true
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vote, err := cs.client.DecryptPollVote(ctx, evt)
	if err != nil {
		return true
	}

	m.pollMu.Lock()
	defer m.pollMu.Unlock()

	poll, err := m.db.GetMessage(pollID)
	if err != nil {
		return true
	}
	hashes := whatsmeow.HashPollOptions(poll.PollOptions)

	voter := normalizeJID(evt.Info.Sender)
	if evt.Info.IsFromMe {
		voter = m.ownJID()
	}
	votes := poll.PollVotes
	if votes == nil {
		votes = map[int][]string{}
	}

	// No protocolo do WhatsApp, PollUpdateMessage sempre traz o conjunto completo
	// de opções selecionadas pelo votante (vazio = removeu todos os votos).
	selectedSet := map[int]bool{}
	for _, selected := range vote.GetSelectedOptions() {
		for i, hash := range hashes {
			if bytes.Equal(hash, selected) {
				selectedSet[i] = true
				break
			}
		}
	}
	applyVoterSelections(votes, voter, selectedSet)

	if err := m.db.SetPollVotes(pollID, votes); err != nil {
		return true
	}
	m.emitUpdated(poll.ChatJID, pollID)
	return true
}

func applyVoterSelections(votes map[int][]string, voter string, selected map[int]bool) {
	for key, list := range votes {
		filtered := list[:0]
		for _, j := range list {
			if j != voter {
				filtered = append(filtered, j)
			}
		}
		if len(filtered) == 0 {
			delete(votes, key)
		} else {
			votes[key] = filtered
		}
	}
	for idx := range selected {
		votes[idx] = append(votes[idx], voter)
	}
}
