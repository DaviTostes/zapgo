package wa

import (
	"strings"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
)

// normalizeJID remove o device e devolve a forma canônica (usuário@servidor).
func normalizeJID(jid types.JID) string {
	if jid.IsEmpty() {
		return ""
	}
	return jid.ToNonAD().String()
}

// chatKind classifica o servidor do JID.
func chatKind(jid types.JID) string {
	switch jid.Server {
	case types.GroupServer:
		return "group"
	case types.NewsletterServer:
		return "newsletter"
	default:
		return "dm"
	}
}

// isChatServer diz se o JID é uma conversa que deve aparecer no app.
func isChatServer(jid types.JID) bool {
	switch jid.Server {
	case types.DefaultUserServer, types.HiddenUserServer, types.GroupServer, types.NewsletterServer:
		return true
	default:
		return false
	}
}

// classify extrai o tipo e o conteúdo textual de uma mensagem.
// skip=true para mensagens que não devem virar bolha (reações, protocolo, etc.).
func classify(msg *waE2E.Message) (kind, text, caption string, skip bool) {
	if msg == nil {
		return "", "", "", true
	}

	switch {
	case msg.GetConversation() != "":
		return "text", msg.GetConversation(), "", false

	case msg.GetExtendedTextMessage() != nil:
		return "text", msg.GetExtendedTextMessage().GetText(), "", false

	case msg.GetImageMessage() != nil:
		return "image", "", msg.GetImageMessage().GetCaption(), false

	case msg.GetVideoMessage() != nil:
		return "video", "", msg.GetVideoMessage().GetCaption(), false

	case msg.GetAudioMessage() != nil:
		if msg.GetAudioMessage().GetPTT() {
			return "voice", "", "", false
		}
		return "audio", "", "", false

	case msg.GetDocumentMessage() != nil:
		return "document", "", msg.GetDocumentMessage().GetCaption(), false

	case msg.GetStickerMessage() != nil:
		return "sticker", "", "", false

	case msg.GetLocationMessage() != nil || msg.GetLiveLocationMessage() != nil:
		return "location", "", "", false

	case msg.GetContactMessage() != nil || msg.GetContactsArrayMessage() != nil:
		return "contact", "", "", false

	case msg.GetPollCreationMessage() != nil ||
		msg.GetPollCreationMessageV2() != nil ||
		msg.GetPollCreationMessageV3() != nil:
		return "poll", "", "", false

	case msg.GetProtocolMessage() != nil:
		// Edição/revogação entram no M3.
		return "", "", "", true

	case msg.GetMessageHistoryBundle() != nil || msg.GetMessageHistoryNotice() != nil:
		return "", "", "", true

	case msg.GetReactionMessage() != nil:
		return "", "", "", true

	case msg.GetPollUpdateMessage() != nil:
		return "", "", "", true

	case msg.GetSenderKeyDistributionMessage() != nil:
		return "", "", "", true

	case msg.GetMessageContextInfo() != nil:
		return "", "", "", true

	default:
		return "unknown", "", "", false
	}
}

// previewText resume o conteúdo para a lista de conversas.
func previewText(kind, text, caption string) string {
	content := text
	if strings.TrimSpace(content) == "" {
		content = caption
	}
	if strings.TrimSpace(content) == "" {
		switch kind {
		case "image":
			content = "[imagem]"
		case "video":
			content = "[vídeo]"
		case "voice":
			content = "[mensagem de voz]"
		case "audio":
			content = "[áudio]"
		case "document":
			content = "[documento]"
		case "sticker":
			content = "[figurinha]"
		case "location":
			content = "[localização]"
		case "contact":
			content = "[contato]"
		case "poll":
			content = "[enquete]"
		default:
			content = "[mensagem]"
		}
	}

	content = store.PlainText(content)
	content = strings.ReplaceAll(content, "\n", " ")
	content = strings.TrimSpace(content)
	if len([]rune(content)) > 90 {
		content = string([]rune(content)[:90]) + "…"
	}
	return content
}

// sanitizeName descarta nomes que são apenas números/pontuação (LIDs e placeholders).
func sanitizeName(name string) string {
	if store.MeaningfulName(name) {
		return strings.TrimSpace(name)
	}
	return ""
}

// displayNameForSender usa o push name quando existir; senão o usuário do JID.
func displayNameForSender(pushName, jid string) string {
	if name := strings.TrimSpace(pushName); name != "" {
		return name
	}
	if i := strings.IndexByte(jid, '@'); i > 0 {
		return jid[:i]
	}
	return jid
}

func contextInfoFrom(msg *waE2E.Message) *waE2E.ContextInfo {
	if msg == nil {
		return nil
	}
	switch {
	case msg.GetExtendedTextMessage() != nil:
		return msg.GetExtendedTextMessage().GetContextInfo()
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetContextInfo()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetContextInfo()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetContextInfo()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetContextInfo()
	case msg.GetStickerMessage() != nil:
		return msg.GetStickerMessage().GetContextInfo()
	case msg.GetLocationMessage() != nil:
		return msg.GetLocationMessage().GetContextInfo()
	case msg.GetContactMessage() != nil:
		return msg.GetContactMessage().GetContextInfo()
	}
	return nil
}

// quotedIDFrom extrai o ID da mensagem citada, quando existir.
func quotedIDFrom(msg *waE2E.Message) string {
	info := contextInfoFrom(msg)
	if info == nil {
		return ""
	}
	return info.GetStanzaID()
}

// mentionedJIDsFrom devolve os JIDs marcados com @ na mensagem.
func mentionedJIDsFrom(msg *waE2E.Message) []string {
	info := contextInfoFrom(msg)
	if info == nil {
		return nil
	}
	out := make([]string, 0, len(info.GetMentionedJID()))
	for _, jid := range info.GetMentionedJID() {
		if jid == "" {
			continue
		}
		out = append(out, jid)
	}
	return out
}

// forwardedLevelFrom devolve 0 (normal), 1 (encaminhada) ou 2 (encaminhada com frequência).
func forwardedLevelFrom(msg *waE2E.Message) int {
	info := contextInfoFrom(msg)
	if info == nil {
		return 0
	}
	if !info.GetIsForwarded() && info.GetForwardingScore() == 0 {
		return 0
	}
	if info.GetForwardingScore() >= 5 {
		return 2
	}
	return 1
}
