package wa

import (
	"regexp"
	"strings"
)

var (
	mentionTokenPattern   = regexp.MustCompile(`@([0-9]{5,}|[\p{L}][\p{L}\p{N}_.]*)`)
	numericMentionPattern = regexp.MustCompile(`@(\d{5,})`)
)

// ResolveMentionsText substitui menções numéricas ("@237460202246394") pelo nome
// conhecido do contato ("@Herick Sales" ou "@~Nome") para prévias, busca e notificações.
func (m *Manager) ResolveMentionsText(text string) string {
	if m == nil || !strings.Contains(text, "@") {
		return text
	}
	return numericMentionPattern.ReplaceAllStringFunc(text, func(match string) string {
		part := match[1:]
		if name := m.NameForUserPart(part); name != "" {
			return "@" + strings.TrimSpace(strings.TrimPrefix(name, "@"))
		}
		return match
	})
}

// MentionJIDs resolve @número/@Nome digitados para os JIDs dos participantes.
func (m *Manager) MentionJIDs(chatJID, text string) []string {
	if !strings.HasSuffix(chatJID, "@g.us") || !strings.Contains(text, "@") {
		return nil
	}
	tokens := mentionTokenPattern.FindAllStringSubmatch(text, 20)
	if len(tokens) == 0 {
		return nil
	}

	participants, err := m.db.ChatParticipants(chatJID)
	if err != nil {
		return nil
	}

	byName := map[string]string{}
	byUser := map[string]string{}
	addUser := func(raw, target string) {
		if raw == "" {
			return
		}
		if i := strings.IndexByte(raw, '@'); i > 0 {
			raw = raw[:i]
		}
		if raw != "" {
			byUser[raw] = target
		}
	}
	for _, p := range participants {
		addUser(p.JID, p.JID)
		if lid, phone, err := m.db.ContactAliases(p.JID); err == nil {
			addUser(lid, p.JID)
			addUser(phone, p.JID)
		}
		name := strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(p.Name), "~")))
		if name == "" {
			continue
		}
		byName[name] = p.JID
		if fields := strings.Fields(name); len(fields) > 0 {
			if _, exists := byName[fields[0]]; !exists {
				byName[fields[0]] = p.JID
			}
		}
	}

	seen := map[string]bool{}
	var jids []string
	for _, token := range tokens {
		value := token[1]
		jid := byUser[value]
		if jid == "" {
			jid = byName[strings.ToLower(value)]
		}
		if jid == "" || seen[jid] {
			continue
		}
		seen[jid] = true
		jids = append(jids, jid)
	}
	return jids
}
