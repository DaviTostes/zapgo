package store

import "strings"

// Chat é uma conversa exibida na barra lateral.
type Chat struct {
	JID           string
	Name          string
	Kind          string
	LastMessageID string
	LastMessageAt int64
	Preview       string
	PreviewSender string
	PreviewThumb  string
	PreviewFromMe bool
	PreviewStatus string
	UnreadCount   int
	Archived      bool
	Pinned        bool
	MutedUntil    int64
	Draft         string
	AvatarID      string
	AvatarPath    string
}

// DisplayName devolve o melhor nome disponível para a conversa.
// Conversas diretas sem contato salvo aparecem com "~" antes do número.
func (c Chat) DisplayName() string {
	if name := strings.TrimSpace(c.Name); name != "" {
		return name
	}
	user := c.JID
	if i := strings.IndexByte(c.JID, '@'); i > 0 {
		user = c.JID[:i]
	}
	if (c.Kind == "dm" || c.Kind == "") &&
		!strings.HasSuffix(c.JID, "@g.us") &&
		!strings.HasSuffix(c.JID, "@newsletter") &&
		!strings.HasPrefix(user, "120363") {
		return "~" + user
	}
	return user
}

// Message é uma mensagem persistida.
type Message struct {
	ID                 string
	ChatJID            string
	SenderJID          string
	SenderName         string
	FromMe             bool
	Timestamp          int64
	Kind               string
	Text               string
	Caption            string
	QuotedID           string
	Status             string
	Revoked            bool
	ViewOnce           bool
	ReadLocal          bool
	Starred            bool
	Forwarded          int
	EditedAt           int64
	EphemeralExpiresAt int64

	LinkURL   string
	LinkTitle string
	LinkDesc  string
	LinkThumb string

	PollName       string
	PollOptions    []string
	PollSelectable int
	PollVotes      map[int][]string

	// Campos transitórios preenchidos nas consultas.
	QuotedText   string
	QuotedSender string
	QuotedKind   string
	QuotedFromMe bool
	ChatName     string
}

// Content devolve o texto exibido para a mensagem.
func (m Message) Content() string {
	if m.Revoked {
		return "Mensagem apagada"
	}
	if m.Kind == "poll" && strings.TrimSpace(m.PollName) != "" {
		return m.PollName
	}
	if strings.TrimSpace(m.Text) != "" {
		return m.Text
	}
	if strings.TrimSpace(m.Caption) != "" {
		return m.Caption
	}
	switch m.Kind {
	case "image":
		return "[imagem]"
	case "video":
		return "[vídeo]"
	case "voice":
		return "[mensagem de voz]"
	case "audio":
		return "[áudio]"
	case "document":
		return "[documento]"
	case "sticker":
		return "[figurinha]"
	case "location":
		return "[localização]"
	case "contact":
		return "[contato]"
	case "poll":
		return "[enquete]"
	default:
		return "[mensagem]"
	}
}

// MeaningfulName rejeita nomes que são apenas números/máscaras ("+55•••27", ".", LID).
func MeaningfulName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, r := range name {
		switch {
		case r >= '0' && r <= '9':
			continue
		case r == '.' || r == ' ' || r == '+' || r == '-' || r == '(' || r == ')' || r == '~':
			continue
		case r == '•' || r == '*' || r == '·' || r == '…':
			continue
		default:
			return true
		}
	}
	return false
}

// FormatUnsavedName marca o nome de perfil (push/business) de um número não salvo
// com o prefixo "~", evitando prefixo duplicado.
func FormatUnsavedName(name string) string {
	if !MeaningfulName(name) {
		return ""
	}
	clean := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(name), "~"))
	if !MeaningfulName(clean) {
		return ""
	}
	return "~" + clean
}

// FormatContactDisplayName aplica a regra canônica de exibição:
// contato salvo (full_name) aparece exatamente como salvo; número não salvo
// aparece como "~Nome" usando o nome do WhatsApp (push/business).
func FormatContactDisplayName(fullName, pushName, businessName string) string {
	if MeaningfulName(fullName) {
		return strings.TrimSpace(fullName)
	}
	if formatted := FormatUnsavedName(pushName); formatted != "" {
		return formatted
	}
	if formatted := FormatUnsavedName(businessName); formatted != "" {
		return formatted
	}
	return ""
}

// PreferName devolve o primeiro nome com conteúdo real.
func PreferName(primary, secondary string) string {
	if MeaningfulName(primary) {
		return strings.TrimSpace(primary)
	}
	if MeaningfulName(secondary) {
		return strings.TrimSpace(secondary)
	}
	return ""
}

// PlainText remove os marcadores de formatação do WhatsApp para exibição em listas.
func PlainText(s string) string {
	return strings.NewReplacer("*", "", "_", "", "~", "", "`", "").Replace(s)
}
