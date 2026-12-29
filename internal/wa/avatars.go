package wa

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
)

// EnsureAvatar baixa a foto de perfil da conversa se ainda não houver cache.
func (m *Manager) EnsureAvatar(chatJID string) {
	if chatJID == "" || m.cfg == nil {
		return
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	var existingID string
	if chat, err := m.db.GetChat(chatJID); err == nil {
		if chat.AvatarPath != "" {
			if _, err := os.Stat(chat.AvatarPath); err == nil {
				return
			}
			// Arquivo sumiu: ignora o ID antigo para forçar o servidor a mandar a URL.
			existingID = ""
		} else {
			existingID = chat.AvatarID
		}
	}

	now := time.Now()
	m.avatarMu.Lock()
	if m.avatarInflight == nil {
		m.avatarInflight = map[string]bool{}
	}
	if m.avatarTried == nil {
		m.avatarTried = map[string]time.Time{}
	}
	if m.avatarInflight[chatJID] || now.Sub(m.avatarTried[chatJID]) < 3*time.Minute {
		m.avatarMu.Unlock()
		return
	}
	pruneTimeMap(m.avatarTried, 1000, 10*time.Minute, now)
	m.avatarInflight[chatJID] = true
	m.avatarTried[chatJID] = now
	m.avatarMu.Unlock()

	go func() {
		if m.avatarSem != nil {
			select {
			case m.avatarSem <- struct{}{}:
				defer func() { <-m.avatarSem }()
			case <-m.rootDone():
				m.avatarMu.Lock()
				delete(m.avatarInflight, chatJID)
				m.avatarMu.Unlock()
				return
			}
		}
		defer func() {
			m.avatarMu.Lock()
			delete(m.avatarInflight, chatJID)
			m.avatarMu.Unlock()
		}()

		baseCtx := m.root
		if baseCtx == nil {
			baseCtx = context.Background()
		}
		m.fetchAvatar(baseCtx, chatJID, existingID)
	}()
}

func pruneTimeMap(m map[string]time.Time, limit int, maxAge time.Duration, now time.Time) {
	if len(m) < limit {
		return
	}
	for k, ts := range m {
		if now.Sub(ts) >= maxAge {
			delete(m, k)
		}
	}
}

func (m *Manager) fetchAvatar(parentCtx context.Context, chatJID, existingID string) string {
	if m.cfg == nil {
		return ""
	}
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return ""
	}

	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return ""
	}

	ctx, cancel := context.WithTimeout(parentCtx, 30*time.Second)
	defer cancel()

	info, err := cs.client.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{
		Preview:    true,
		ExistingID: existingID,
	})
	if err != nil || info == nil || info.URL == "" {
		return ""
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return ""
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil || len(data) == 0 {
		return ""
	}

	path := filepath.Join(m.cfg.MediaDir, "avatars", safeID(chatJID)+".jpg")
	if err := writeFileAtomic(path, data, 0o600); err != nil {
		return ""
	}

	// Só atualiza a conversa quando ela existe; contatos avulsos usam o arquivo.
	if m.db.SetChatAvatar(chatJID, info.ID, path) == nil {
		m.emitChat(chatJID)
	}
	return path
}

// CachedAvatarPath devolve a foto já baixada de uma conversa ou contato.
func (m *Manager) CachedAvatarPath(jid string) string {
	if jid == "" {
		return ""
	}
	if chat, err := m.db.GetChat(jid); err == nil && chat.AvatarPath != "" {
		if _, err := os.Stat(chat.AvatarPath); err == nil {
			return chat.AvatarPath
		}
	}
	if m.cfg == nil {
		return ""
	}
	path := filepath.Join(m.cfg.MediaDir, "avatars", safeID(jid)+".jpg")
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

// FetchParticipantAvatars baixa em paralelo as fotos de participantes de grupo.
// Devolve apenas as que ficaram disponíveis em cache.
func (m *Manager) FetchParticipantAvatars(ctx context.Context, jids []string) map[string]string {
	result := map[string]string{}
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	connected := cs != nil && cs.client.IsConnected()

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)

	for _, jid := range jids {
		if jid == "" {
			continue
		}
		if path := m.CachedAvatarPath(jid); path != "" {
			mu.Lock()
			result[jid] = path
			mu.Unlock()
			continue
		}
		if !connected {
			continue
		}

		now := time.Now()
		m.avatarMu.Lock()
		if m.avatarInflight == nil {
			m.avatarInflight = map[string]bool{}
		}
		if m.avatarTried == nil {
			m.avatarTried = map[string]time.Time{}
		}
		if m.avatarInflight[jid] || now.Sub(m.avatarTried[jid]) < 5*time.Minute {
			m.avatarMu.Unlock()
			continue
		}
		pruneTimeMap(m.avatarTried, 1000, 10*time.Minute, now)
		m.avatarInflight[jid] = true
		m.avatarTried[jid] = now
		m.avatarMu.Unlock()

		wg.Add(1)
		go func(jid string) {
			defer wg.Done()
			defer func() {
				m.avatarMu.Lock()
				delete(m.avatarInflight, jid)
				m.avatarMu.Unlock()
			}()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			if path := m.fetchAvatar(ctx, jid, ""); path != "" {
				mu.Lock()
				result[jid] = path
				mu.Unlock()
			}
		}(jid)
	}

	wg.Wait()
	return result
}

// RefreshAvatars busca fotos para as conversas mais recentes que ainda não têm.
func (m *Manager) RefreshAvatars() {
	chats, err := m.db.ListChats(100)
	if err != nil {
		return
	}
	for _, chat := range chats {
		if chat.AvatarPath == "" {
			m.EnsureAvatar(chat.JID)
		}
	}
}

// refreshDirectory sincroniza nomes de contatos/grupos e fotos.
func (m *Manager) refreshDirectory() {
	m.directoryMu.Lock()
	if m.directoryRunning {
		m.directoryMu.Unlock()
		return
	}
	m.directoryRunning = true
	m.directoryMu.Unlock()
	defer func() {
		m.directoryMu.Lock()
		m.directoryRunning = false
		m.directoryMu.Unlock()
	}()

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	if contacts, err := cs.client.Store.Contacts.GetAllContacts(ctx); err == nil {
		for jid, contact := range contacts {
			jidStr := normalizeJID(jid)
			if jidStr == "" {
				continue
			}
			lid, phone := m.contactAliases(ctx, jid)
			pushName := sanitizeName(contact.PushName)
			fullName := sanitizeName(contact.FullName)
			_ = m.db.UpsertContactAliases(jidStr, lid, phone, pushName, fullName, contact.BusinessName)

			name := store.FormatContactDisplayName(fullName, pushName, contact.BusinessName)
			if name == "" {
				continue
			}
			if chat, err := m.db.GetChat(jidStr); err == nil && chat.Kind == "dm" && chat.Name != name {
				_ = m.db.SetChatName(jidStr, name)
				m.emitChat(jidStr)
			}
		}
	}

	// Garante nomes mesmo quando o app state não trouxe o contato no mapa geral.
	if chats, err := m.db.ListChats(500); err == nil {
		for _, chat := range chats {
			if chat.Kind == "group" {
				continue
			}
			jid, err := types.ParseJID(chat.JID)
			if err != nil {
				continue
			}
			info, err := cs.client.Store.Contacts.GetContact(ctx, jid)
			if err != nil || !info.Found {
				continue
			}
			lid, phone := m.contactAliases(ctx, jid)
			_ = m.db.UpsertContactAliases(chat.JID, lid, phone, sanitizeName(info.PushName), sanitizeName(info.FullName), info.BusinessName)
		}
	}

	if groups, err := cs.client.GetJoinedGroups(ctx); err == nil {
		for _, group := range groups {
			jidStr := normalizeJID(group.JID)
			if jidStr == "" {
				continue
			}
			if group.Name != "" {
				if chat, err := m.db.GetChat(jidStr); err == nil && chat.Name != group.Name {
					_ = m.db.SetChatName(jidStr, group.Name)
					m.emitChat(jidStr)
				}
			}

			for _, participant := range group.Participants {
				participantJID := normalizeJID(participant.JID)
				if participantJID == "" {
					continue
				}
				lid := normalizeJID(participant.LID)
				phone := normalizeJID(participant.PhoneNumber)
				pushName := sanitizeName(participant.DisplayName)
				fullName := ""
				for _, cand := range []types.JID{participant.PhoneNumber, participant.JID, participant.LID} {
					if cand.IsEmpty() {
						continue
					}
					if info, err := cs.client.Store.Contacts.GetContact(ctx, cand); err == nil && info.Found {
						if full := sanitizeName(info.FullName); full != "" && fullName == "" {
							fullName = full
						}
						if push := sanitizeName(info.PushName); push != "" {
							pushName = push
						}
					}
				}
				if lid == "" && participant.JID.Server == types.HiddenUserServer {
					lid = participantJID
				}
				if phone == "" && participant.JID.Server == types.DefaultUserServer {
					phone = participantJID
				}
				if pushName != "" || fullName != "" || lid != "" || phone != "" {
					_ = m.db.UpsertContactAliases(participantJID, lid, phone, pushName, fullName, "")
				}
			}
		}
	}

	m.invalidateContactCache()
	m.RefreshAvatars()
	m.mergeDuplicateChats()
	m.emit(Event{Type: EventRefresh})
}

// contactAliases resolve telefone/LID a partir do JID.
func (m *Manager) contactAliases(ctx context.Context, jid types.JID) (lid, phone string) {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil {
		return "", ""
	}
	clean := jid.ToNonAD()
	if clean.Server == types.HiddenUserServer {
		lid = normalizeJID(clean)
		if pn, err := cs.client.Store.LIDs.GetPNForLID(ctx, clean); err == nil {
			phone = normalizeJID(pn)
		}
		return lid, phone
	}
	phone = normalizeJID(clean)
	if l, err := cs.client.Store.LIDs.GetLIDForPN(ctx, clean); err == nil {
		lid = normalizeJID(l)
	}
	return lid, phone
}

// applyContactName atualiza contato e o nome da conversa correspondente.
func (m *Manager) applyContactName(jidStr, fullName, pushName string) {
	m.applyContactNameAliases(jidStr, "", "", fullName, pushName)
}

// applyContactNameAliases atualiza contato e nome, incluindo aliases LID/telefone.
func (m *Manager) applyContactNameAliases(jidStr, lid, phone, fullName, pushName string) {
	if jidStr == "" {
		return
	}
	fullName = sanitizeName(fullName)
	pushName = sanitizeName(pushName)
	if fullName != "" || pushName != "" || lid != "" || phone != "" {
		_ = m.db.UpsertContactAliases(jidStr, lid, phone, pushName, fullName, "")
		m.invalidateContactCache()
	}

	targetJID := jidStr
	if phone != "" && strings.HasSuffix(jidStr, "@lid") {
		if has, err := m.db.HasChat(phone); err == nil && has {
			targetJID = phone
		}
	}

	preferred := fullName
	if preferred == "" {
		// Não sobrescreve nome salvo no contato quando chegou apenas pushName.
		if existing, err := m.db.ContactDisplayName(targetJID); err == nil && existing != "" {
			preferred = sanitizeName(existing)
		} else {
			preferred = store.FormatUnsavedName(pushName)
		}
	}
	if preferred == "" {
		return
	}

	chat, err := m.db.GetChat(targetJID)
	if err != nil || chat.Kind == "group" {
		return
	}
	if chat.Name == preferred {
		return
	}
	_ = m.db.SetChatName(targetJID, preferred)
	m.emitChat(targetJID)
}

// SenderDisplayName devolve o nome salvo ou push name conhecido para um JID (com cache em memória).
func (m *Manager) SenderDisplayName(jid string) string {
	if jid == "" || m.db == nil {
		return ""
	}
	now := time.Now()
	m.contactCacheMu.RLock()
	if entry, ok := m.contactNameCache[jid]; ok && now.Sub(entry.at) < contactCacheTTL {
		m.contactCacheMu.RUnlock()
		return entry.name
	}
	m.contactCacheMu.RUnlock()

	name, _ := m.db.ContactDisplayName(jid)
	clean := sanitizeName(name)

	m.contactCacheMu.Lock()
	if m.contactNameCache == nil {
		m.contactNameCache = map[string]cachedContactName{}
	} else if len(m.contactNameCache) > 2000 {
		clear(m.contactNameCache)
	}
	m.contactNameCache[jid] = cachedContactName{name: clean, at: now}
	m.contactCacheMu.Unlock()
	return clean
}

// refreshGroupMembers atualiza nomes/aliases dos participantes de um grupo.
func (m *Manager) refreshGroupMembers(ctx context.Context, groupJID types.JID) {
	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}

	info, err := cs.client.GetGroupInfo(ctx, groupJID)
	if err != nil {
		return
	}
	if info.Name != "" {
		groupStr := normalizeJID(groupJID)
		if chat, err := m.db.GetChat(groupStr); err == nil && chat.Name != info.Name {
			_ = m.db.SetChatName(groupStr, info.Name)
			m.emitChat(groupStr)
		}
	}

	for _, participant := range info.Participants {
		participantJID := normalizeJID(participant.JID)
		if participantJID == "" {
			continue
		}

		fullName := ""
		pushName := ""
		for _, candidate := range []types.JID{participant.JID, participant.LID, participant.PhoneNumber} {
			if candidate.IsEmpty() {
				continue
			}
			contact, err := cs.client.Store.Contacts.GetContact(ctx, candidate)
			if err != nil || !contact.Found {
				continue
			}
			if full := sanitizeName(contact.FullName); full != "" && fullName == "" {
				fullName = full
			}
			if push := sanitizeName(contact.PushName); push != "" && pushName == "" {
				pushName = push
			}
		}
		if pushName == "" {
			pushName = sanitizeName(participant.DisplayName)
		}

		lid := normalizeJID(participant.LID)
		phone := normalizeJID(participant.PhoneNumber)
		if lid == "" && participant.JID.Server == types.HiddenUserServer {
			lid = participantJID
		}
		if phone == "" && participant.JID.Server == types.DefaultUserServer {
			phone = participantJID
		}

		if fullName != "" || pushName != "" || lid != "" || phone != "" {
			_ = m.db.UpsertContactAliases(participantJID, lid, phone, pushName, fullName, "")
		}
	}

	m.emit(Event{Type: EventRefresh})
}
