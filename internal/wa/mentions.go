package wa

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/davitostes/zapgo/internal/store"
)

var numericMentionPattern = regexp.MustCompile(`@(\d{5,})`)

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
	_, jids := m.EncodeMentions(chatJID, text, nil)
	return jids
}

// EncodeMentions troca "@Nome" por "@<usuário do JID>", formato que o WhatsApp
// exige para reconhecer a menção, e devolve os JIDs mencionados. picked liga o
// nome inserido pela lista de sugestões ao JID escolhido e tem prioridade;
// nomes digitados à mão que servem para mais de uma pessoa ficam como texto.
func (m *Manager) EncodeMentions(chatJID, text string, picked map[string]string) (string, []string) {
	if !strings.HasSuffix(chatJID, "@g.us") || !strings.Contains(text, "@") {
		return text, nil
	}
	participants, err := m.db.ChatParticipants(chatJID)
	if err != nil {
		participants = nil
	}
	resolver := newMentionResolver(m.db, participants, picked)

	var out strings.Builder
	var jids []string
	seen := map[string]bool{}
	for i := 0; i < len(text); {
		if text[i] == '@' && mentionStartsAt(text, i) {
			if jid, size := resolver.match(text[i+1:]); size > 0 {
				out.WriteString("@" + mentionUser(jid))
				if !seen[jid] {
					seen[jid] = true
					jids = append(jids, jid)
				}
				i += 1 + size
				continue
			}
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String(), jids
}

// DecodeMentions faz o inverso de EncodeMentions para edição: troca "@número"
// pelo nome e devolve as escolhas necessárias para codificar de volta. Escolhas
// já existentes em picked nunca são redefinidas para outra pessoa.
func (m *Manager) DecodeMentions(chatJID, text string, picked map[string]string) (string, map[string]string) {
	picks := make(map[string]string, len(picked))
	for name, jid := range picked {
		picks[name] = jid
	}
	if !strings.HasSuffix(chatJID, "@g.us") || !strings.Contains(text, "@") {
		return text, picks
	}
	participants, err := m.db.ChatParticipants(chatJID)
	if err != nil {
		return text, picks
	}
	resolver := newMentionResolver(m.db, participants, nil)
	decoded := numericMentionPattern.ReplaceAllStringFunc(text, func(match string) string {
		jid := resolver.byNumber(match[1:])
		name := strings.TrimSpace(strings.TrimPrefix(m.NameForUserPart(match[1:]), "@"))
		if jid == "" || name == "" {
			return match
		}
		if current, exists := picks[name]; exists && current != jid {
			return match
		}
		picks[name] = jid
		return "@" + name
	})
	return decoded, picks
}

type mentionLabel struct {
	name string
	jid  string
}

type mentionResolver struct {
	db           *store.DB
	participants []store.Participant
	picked       []mentionLabel
	names        []mentionLabel
	users        map[string]string
	aliases      map[string]string
}

func newMentionResolver(db *store.DB, participants []store.Participant, picked map[string]string) *mentionResolver {
	r := &mentionResolver{db: db, participants: participants, users: map[string]string{}}
	for name, jid := range picked {
		if name != "" && jid != "" {
			r.picked = append(r.picked, mentionLabel{name: name, jid: jid})
		}
	}

	full := map[string]string{}
	first := map[string]string{}
	add := func(labels map[string]string, name, jid string) {
		if current, exists := labels[name]; exists && !r.samePerson(current, jid) {
			labels[name] = "" // Ambíguo: não arrisca mencionar a pessoa errada.
			return
		}
		if _, exists := labels[name]; !exists {
			labels[name] = jid
		}
	}
	for _, p := range participants {
		r.users[mentionUser(p.JID)] = p.JID
		name := strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(p.Name), "~")))
		if name == "" {
			continue
		}
		add(full, name, p.JID)
		add(first, strings.Fields(name)[0], p.JID)
	}
	// Nome completo de alguém vence o primeiro nome de outra pessoa.
	for name, jid := range first {
		if _, exists := full[name]; !exists {
			full[name] = jid
		}
	}
	for name, jid := range full {
		r.names = append(r.names, mentionLabel{name: name, jid: jid})
	}

	// Mais longos primeiro: "@Ana Paula" não pode casar só com "@Ana".
	for _, labels := range [][]mentionLabel{r.picked, r.names} {
		sort.Slice(labels, func(i, j int) bool { return len(labels[i].name) > len(labels[j].name) })
	}
	return r
}

func (r *mentionResolver) samePerson(a, b string) bool {
	if a == b {
		return true
	}
	if a == "" || b == "" {
		return false
	}
	lid, phone, err := r.db.ContactAliases(a)
	return err == nil && (lid == b || phone == b)
}

// byNumber acha o participante pelo número, inclusive por telefone/LID alternativo.
func (r *mentionResolver) byNumber(user string) string {
	if jid := r.users[user]; jid != "" {
		return jid
	}
	if r.aliases == nil {
		r.aliases = map[string]string{}
		for _, p := range r.participants {
			if lid, phone, err := r.db.ContactAliases(p.JID); err == nil {
				r.aliases[mentionUser(lid)] = p.JID
				r.aliases[mentionUser(phone)] = p.JID
			}
		}
		delete(r.aliases, "")
	}
	return r.aliases[user]
}

// match resolve a menção no início de rest (texto após o "@") e devolve o JID e
// quantos bytes ela ocupa; tamanho zero quando não há menção.
func (r *mentionResolver) match(rest string) (string, int) {
	for _, label := range r.picked {
		if size := matchMentionName(rest, label.name); size > 0 {
			return label.jid, size
		}
	}

	digits := 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		digits++
	}
	if digits >= 5 && mentionEndsAt(rest, digits) {
		if jid := r.byNumber(rest[:digits]); jid != "" {
			return jid, digits
		}
	}

	trimmed := strings.TrimPrefix(rest, "~")
	for _, label := range r.names {
		if size := matchMentionName(trimmed, label.name); size > 0 {
			if label.jid == "" {
				return "", 0
			}
			return label.jid, size + len(rest) - len(trimmed)
		}
	}
	return "", 0
}

// matchMentionName compara sem diferenciar maiúsculas e exige fim de palavra.
func matchMentionName(text, name string) int {
	size := 0
	for _, want := range name {
		got, n := utf8.DecodeRuneInString(text[size:])
		if n == 0 || unicode.ToLower(got) != unicode.ToLower(want) {
			return 0
		}
		size += n
	}
	if !mentionEndsAt(text, size) {
		return 0
	}
	return size
}

func mentionEndsAt(text string, end int) bool {
	next, n := utf8.DecodeRuneInString(text[end:])
	return n == 0 || (!unicode.IsLetter(next) && !unicode.IsDigit(next) && next != '_')
}

// mentionStartsAt evita tratar e-mails e URLs como menção.
func mentionStartsAt(text string, at int) bool {
	prev, n := utf8.DecodeLastRuneInString(text[:at])
	return n == 0 || (!unicode.IsLetter(prev) && !unicode.IsDigit(prev) && !strings.ContainsRune("_/.-+", prev))
}

func mentionUser(jid string) string {
	user, _, _ := strings.Cut(jid, "@")
	return user
}
