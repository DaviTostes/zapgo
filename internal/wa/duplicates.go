package wa

import (
	"time"

	"github.com/polymorfa/hypermeow/types"
)

// canonicalChatJID resolve conversas endereçadas por LID para o JID de telefone
// quando conhecemos o par, evitando conversas duplicadas da mesma pessoa.
func (m *Manager) canonicalChatJID(jid types.JID) string {
	out := normalizeJID(jid)
	if out == "" || jid.Server != types.HiddenUserServer {
		return out
	}
	if _, phone, err := m.db.ContactAliases(out); err == nil && phone != "" && phone != out {
		return phone
	}
	return out
}

// mergeDuplicateChatsSoon evita rodar a junção a cada mensagem.
func (m *Manager) mergeDuplicateChatsSoon() {
	m.mergeMu.Lock()
	if time.Since(m.mergeAt) < 30*time.Second {
		m.mergeMu.Unlock()
		return
	}
	m.mergeAt = time.Now()
	m.mergeMu.Unlock()
	go m.mergeDuplicateChats()
}

// mergeDuplicateChats junta conversas que existem tanto por LID quanto por
// telefone para o mesmo contato.
func (m *Manager) mergeDuplicateChats() {
	m.mergeMu.Lock()
	if m.mergeRunning {
		m.mergeMu.Unlock()
		return
	}
	m.mergeRunning = true
	m.mergeMu.Unlock()
	defer func() {
		m.mergeMu.Lock()
		m.mergeRunning = false
		m.mergeMu.Unlock()
	}()

	pairs, err := m.db.ContactAliasPairs()
	if err != nil {
		return
	}
	changed := false
	for _, pair := range pairs {
		lid, phone := pair[0], pair[1]
		if lid == "" || phone == "" || lid == phone {
			continue
		}
		if _, err := m.db.GetChat(lid); err != nil {
			continue
		}

		if _, err := m.db.GetChat(phone); err != nil {
			// Só existe a conversa por LID: renomeia para o JID de telefone.
			if err := m.db.RenameChat(lid, phone); err != nil {
				m.log.Warnf("renomear conversa %s/%s: %v", lid, phone, err)
				continue
			}
			m.remapActiveChat(lid, phone)
			if name, nameErr := m.db.ContactDisplayName(phone); nameErr == nil && name != "" {
				_ = m.db.SetChatName(phone, name)
			}
			m.emitChat(phone)
			changed = true
			continue
		}

		if err := m.db.MergeChats(phone, []string{lid}); err != nil {
			m.log.Warnf("juntar conversas %s/%s: %v", lid, phone, err)
			continue
		}
		m.remapActiveChat(lid, phone)
		// Prefere o nome completo do contato salvo após a junção.
		if name, err := m.db.ContactDisplayName(phone); err == nil && name != "" {
			_ = m.db.SetChatName(phone, name)
		}
		m.emitChat(phone)
		changed = true
	}
	if changed {
		m.emit(Event{Type: EventRefresh})
	}
}

func (m *Manager) remapActiveChat(oldJID, newJID string) {
	m.mu.Lock()
	if m.activeChat == oldJID {
		m.activeChat = newJID
	}
	m.mu.Unlock()
}
