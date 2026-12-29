package wa

import (
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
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

// isViewOnceMessage informa se o envelope da mensagem é de visualização única.
func isViewOnceMessage(msg *waE2E.Message) bool {
	for i := 0; i < 6 && msg != nil; i++ {
		if msg.GetViewOnceMessage().GetMessage() != nil ||
			msg.GetViewOnceMessageV2().GetMessage() != nil ||
			msg.GetViewOnceMessageV2Extension().GetMessage() != nil {
			return true
		}
		switch {
		case msg.GetEphemeralMessage().GetMessage() != nil:
			msg = msg.GetEphemeralMessage().GetMessage()
		case msg.GetDeviceSentMessage().GetMessage() != nil:
			msg = msg.GetDeviceSentMessage().GetMessage()
		case msg.GetAssociatedChildMessage().GetMessage() != nil:
			msg = msg.GetAssociatedChildMessage().GetMessage()
		default:
			return false
		}
	}
	return false
}

// unwrapMessage desembrulha todos os envelopes comuns do protocolo WhatsApp
// (temporária, visualização única, álbum, envio por outro dispositivo, menção de grupo, etc.).
func unwrapMessage(msg *waE2E.Message) *waE2E.Message {
	for i := 0; i < 6 && msg != nil; i++ {
		switch {
		case msg.GetEphemeralMessage().GetMessage() != nil:
			msg = msg.GetEphemeralMessage().GetMessage()
		case msg.GetViewOnceMessage().GetMessage() != nil:
			msg = msg.GetViewOnceMessage().GetMessage()
		case msg.GetViewOnceMessageV2().GetMessage() != nil:
			msg = msg.GetViewOnceMessageV2().GetMessage()
		case msg.GetViewOnceMessageV2Extension().GetMessage() != nil:
			msg = msg.GetViewOnceMessageV2Extension().GetMessage()
		case msg.GetDocumentWithCaptionMessage().GetMessage() != nil:
			msg = msg.GetDocumentWithCaptionMessage().GetMessage()
		case msg.GetEditedMessage().GetMessage() != nil:
			msg = msg.GetEditedMessage().GetMessage()
		case msg.GetDeviceSentMessage().GetMessage() != nil:
			msg = msg.GetDeviceSentMessage().GetMessage()
		case msg.GetAssociatedChildMessage().GetMessage() != nil:
			msg = msg.GetAssociatedChildMessage().GetMessage()
		case msg.GetGroupMentionedMessage().GetMessage() != nil:
			msg = msg.GetGroupMentionedMessage().GetMessage()
		case msg.GetLottieStickerMessage().GetMessage() != nil:
			msg = msg.GetLottieStickerMessage().GetMessage()
		case msg.GetAudioStickerMessage().GetMessage() != nil:
			msg = msg.GetAudioStickerMessage().GetMessage()
		case msg.GetBotInvokeMessage().GetMessage() != nil:
			msg = msg.GetBotInvokeMessage().GetMessage()
		case msg.GetBotForwardedMessage().GetMessage() != nil:
			msg = msg.GetBotForwardedMessage().GetMessage()
		case msg.GetBotTaskMessage().GetMessage() != nil:
			msg = msg.GetBotTaskMessage().GetMessage()
		case msg.GetPollCreationMessageV4().GetMessage() != nil:
			msg = msg.GetPollCreationMessageV4().GetMessage()
		case msg.GetSpoilerMessage().GetMessage() != nil:
			msg = msg.GetSpoilerMessage().GetMessage()
		case msg.GetGroupStatusMessage().GetMessage() != nil:
			msg = msg.GetGroupStatusMessage().GetMessage()
		case msg.GetGroupStatusMessageV2().GetMessage() != nil:
			msg = msg.GetGroupStatusMessageV2().GetMessage()
		case msg.GetGroupStatusMentionMessage().GetMessage() != nil:
			msg = msg.GetGroupStatusMentionMessage().GetMessage()
		case msg.GetStatusMentionMessage().GetMessage() != nil:
			msg = msg.GetStatusMentionMessage().GetMessage()
		case msg.GetEventCoverImage().GetMessage() != nil:
			msg = msg.GetEventCoverImage().GetMessage()
		case msg.GetLimitSharingMessage().GetMessage() != nil:
			msg = msg.GetLimitSharingMessage().GetMessage()
		case msg.GetQuestionMessage().GetMessage() != nil:
			msg = msg.GetQuestionMessage().GetMessage()
		case msg.GetQuestionReplyMessage().GetMessage() != nil:
			msg = msg.GetQuestionReplyMessage().GetMessage()
		case msg.GetCommentMessage().GetMessage() != nil:
			msg = msg.GetCommentMessage().GetMessage()
		default:
			return msg
		}
	}
	return msg
}

// classify extrai o tipo e o conteúdo textual de uma mensagem.
// skip=true para mensagens de protocolo/controle que não devem virar bolha.
func classify(msg *waE2E.Message) (kind, text, caption string, skip bool) {
	msg = unwrapMessage(msg)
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

	case msg.GetInstantImageMessage() != nil:
		return "image", "", msg.GetInstantImageMessage().GetCaption(), false

	case msg.GetVideoMessage() != nil:
		return "video", "", msg.GetVideoMessage().GetCaption(), false

	case msg.GetPtvMessage() != nil:
		return "video", "", msg.GetPtvMessage().GetCaption(), false

	case msg.GetAudioMessage() != nil:
		if msg.GetAudioMessage().GetPTT() {
			return "voice", "", "", false
		}
		return "audio", "", "", false

	case msg.GetDocumentMessage() != nil:
		return "document", "", msg.GetDocumentMessage().GetCaption(), false

	case msg.GetStickerMessage() != nil:
		return "sticker", "", "", false

	case msg.GetLocationMessage() != nil:
		return "location", formatLocation(msg.GetLocationMessage()), "", false

	case msg.GetLiveLocationMessage() != nil:
		return "location", formatLiveLocation(msg.GetLiveLocationMessage()), "", false

	case msg.GetContactMessage() != nil:
		return "contact", formatContactCard(msg.GetContactMessage()), "", false

	case msg.GetContactsArrayMessage() != nil:
		return "contact", formatContactsArray(msg.GetContactsArrayMessage()), "", false

	case msg.GetPollCreationMessage() != nil ||
		msg.GetPollCreationMessageV2() != nil ||
		msg.GetPollCreationMessageV3() != nil ||
		msg.GetPollCreationMessageV5() != nil ||
		msg.GetPollCreationMessageV6() != nil:
		return "poll", "", "", false

	case msg.GetGroupInviteMessage() != nil:
		return "text", formatGroupInvite(msg.GetGroupInviteMessage()), "", false

	case msg.GetEventMessage() != nil:
		return "text", formatEventMessage(msg.GetEventMessage()), "", false

	case msg.GetScheduledCallCreationMessage() != nil:
		return "text", formatScheduledCall(msg.GetScheduledCallCreationMessage()), "", false

	case msg.GetCallLogMesssage() != nil:
		return "system", formatCallLog(msg.GetCallLogMesssage()), "", false

	case msg.GetCall() != nil:
		return "system", "Chamada", "", false

	case msg.GetBcallMessage() != nil:
		return "system", "Chamada em grupo", "", false

	case msg.GetPinInChatMessage() != nil:
		switch msg.GetPinInChatMessage().GetType() {
		case waE2E.PinInChatMessage_PIN_FOR_ALL:
			return "system", "Uma mensagem foi fixada na conversa", "", false
		case waE2E.PinInChatMessage_UNPIN_FOR_ALL:
			return "system", "Uma mensagem foi desafixada", "", false
		default:
			return "", "", "", true
		}

	case msg.GetMessageHistoryNotice() != nil:
		return "system", "Histórico recente do grupo compartilhado", "", false

	case msg.GetButtonsMessage() != nil:
		return "text", formatButtonsMessage(msg.GetButtonsMessage()), "", false

	case msg.GetListMessage() != nil:
		return "text", formatListMessage(msg.GetListMessage()), "", false

	case msg.GetTemplateMessage() != nil:
		return "text", formatTemplateMessage(msg.GetTemplateMessage()), "", false

	case msg.GetInteractiveMessage() != nil:
		return "text", formatInteractiveMessage(msg.GetInteractiveMessage()), "", false

	case msg.GetButtonsResponseMessage() != nil:
		t := strings.TrimSpace(msg.GetButtonsResponseMessage().GetSelectedDisplayText())
		if t == "" {
			t = strings.TrimSpace(msg.GetButtonsResponseMessage().GetSelectedButtonID())
		}
		if t == "" {
			return "", "", "", true
		}
		return "text", t, "", false

	case msg.GetListResponseMessage() != nil:
		t := strings.TrimSpace(msg.GetListResponseMessage().GetTitle())
		if d := strings.TrimSpace(msg.GetListResponseMessage().GetDescription()); d != "" && d != t {
			if t != "" {
				t += "\n" + d
			} else {
				t = d
			}
		}
		if t == "" {
			return "", "", "", true
		}
		return "text", t, "", false

	case msg.GetTemplateButtonReplyMessage() != nil:
		t := strings.TrimSpace(msg.GetTemplateButtonReplyMessage().GetSelectedDisplayText())
		if t == "" {
			t = strings.TrimSpace(msg.GetTemplateButtonReplyMessage().GetSelectedID())
		}
		if t == "" {
			return "", "", "", true
		}
		return "text", t, "", false

	case msg.GetInteractiveResponseMessage() != nil:
		t := strings.TrimSpace(msg.GetInteractiveResponseMessage().GetBody().GetText())
		if t == "" {
			return "", "", "", true
		}
		return "text", t, "", false

	case msg.GetProductMessage() != nil:
		return "text", formatProductMessage(msg.GetProductMessage()), "", false

	case msg.GetOrderMessage() != nil:
		return "text", formatOrderMessage(msg.GetOrderMessage()), "", false

	case msg.GetInvoiceMessage() != nil:
		return "text", formatInvoiceMessage(msg.GetInvoiceMessage()), "", false

	case msg.GetStickerPackMessage() != nil:
		sp := msg.GetStickerPackMessage()
		name := strings.TrimSpace(sp.GetName())
		if name == "" {
			return "text", "Pacote de figurinhas", "", false
		}
		if n := len(sp.GetStickers()); n > 0 {
			return "text", fmt.Sprintf("Pacote de figurinhas: %s (%d)", name, n), "", false
		}
		return "text", "Pacote de figurinhas: " + name, "", false

	case msg.GetNewsletterAdminInviteMessage() != nil:
		inv := msg.GetNewsletterAdminInviteMessage()
		return "text", formatNewsletterInvite(inv.GetNewsletterName(), inv.GetCaption(), true), "", false

	case msg.GetNewsletterFollowerInviteMessageV2() != nil:
		inv := msg.GetNewsletterFollowerInviteMessageV2()
		return "text", formatNewsletterInvite(inv.GetNewsletterName(), inv.GetCaption(), false), "", false

	case msg.GetEventInviteMessage() != nil:
		return "text", "Convite para evento", "", false

	case msg.GetMusicMessage() != nil:
		mm := msg.GetMusicMessage()
		if uri := strings.TrimSpace(mm.GetSongUri()); uri != "" {
			return "text", "Música: " + uri, "", false
		}
		return "text", "Música compartilhada", "", false

	case msg.GetRichResponseMessage() != nil:
		if txt := formatRichResponse(msg.GetRichResponseMessage()); txt != "" {
			return "text", txt, "", false
		}
		return "", "", "", true

	case msg.GetSendPaymentMessage() != nil,
		msg.GetRequestPaymentMessage() != nil,
		msg.GetDeclinePaymentRequestMessage() != nil,
		msg.GetCancelPaymentRequestMessage() != nil,
		msg.GetPaymentInviteMessage() != nil,
		msg.GetSplitPaymentMessage() != nil,
		msg.GetPaymentReminderMessage() != nil:
		return "text", "Mensagem de pagamento do WhatsApp", "", false

	case msg.GetRequestPhoneNumberMessage() != nil:
		return "text", "Solicitação de número de telefone", "", false

	case msg.GetRequestLocationMessage() != nil:
		return "text", "Solicitação de localização", "", false

	case msg.GetHighlyStructuredMessage() != nil:
		return "text", "Mensagem comercial do WhatsApp", "", false

	// Mensagens de protocolo, chaves de criptografia, controle interno,
	// compartilhamento de histórico de grupo, contêiner de álbum e sincronização.
	case msg.GetProtocolMessage() != nil,
		msg.GetReactionMessage() != nil,
		msg.GetEncReactionMessage() != nil,
		msg.GetPollUpdateMessage() != nil,
		msg.GetPollResultSnapshotMessage() != nil,
		msg.GetPollResultSnapshotMessageV3() != nil,
		msg.GetPollAddOptionMessage() != nil,
		msg.GetPollCreationOptionImageMessage() != nil,
		msg.GetSenderKeyDistributionMessage() != nil,
		msg.GetFastRatchetKeySenderKeyDistributionMessage() != nil,
		msg.GetGroupRootKeyShare() != nil,
		msg.GetRootSecretDistributeMessage() != nil,
		msg.GetMessageHistoryBundle() != nil,
		msg.GetKeepInChatMessage() != nil,
		msg.GetStickerSyncRmrMessage() != nil,
		msg.GetPlaceholderMessage() != nil,
		msg.GetSecretEncryptedMessage() != nil,
		msg.GetEncCommentMessage() != nil,
		msg.GetEncEventResponseMessage() != nil,
		msg.GetAlbumMessage() != nil,
		msg.GetStatusNotificationMessage() != nil,
		msg.GetStatusLinkPreviewMetadata() != nil,
		msg.GetStatusStickerInteractionMessage() != nil,
		msg.GetStatusQuestionAnswerMessage() != nil,
		msg.GetStatusQuotedMessage() != nil,
		msg.GetBotPlatformRegistrationSuccessMessage() != nil,
		msg.GetAcp2SettingMessage() != nil,
		msg.GetBotGroupParticipantMessage() != nil,
		msg.GetRequestLocationUpdateMessage() != nil,
		msg.GetSplitPaymentUpdateMessage() != nil,
		msg.GetScheduledCallEditMessage() != nil,
		msg.GetChat() != nil,
		msg.GetQuestionResponseMessage() != nil,
		msg.GetConditionalRevealMessage() != nil,
		msg.GetNewsletterAdminProfileMessage() != nil,
		msg.GetNewsletterAdminProfileStatusMessage() != nil,
		msg.GetNewsletterScheduledMessage() != nil:
		return "", "", "", true

	default:
		// Mensagem vazia ou apenas com MessageContextInfo (comum em troca de chaves/sincronização):
		// nunca deve virar uma bolha "[mensagem]" quebrada.
		return "", "", "", true
	}
}

func formatLocation(lm *waE2E.LocationMessage) string {
	var lines []string
	title := strings.TrimSpace(lm.GetName())
	if title == "" {
		title = "Localização"
	}
	lines = append(lines, "📍 "+title)
	if addr := strings.TrimSpace(lm.GetAddress()); addr != "" {
		lines = append(lines, addr)
	}
	if comment := strings.TrimSpace(lm.GetComment()); comment != "" {
		lines = append(lines, comment)
	}
	if u := strings.TrimSpace(lm.GetURL()); u != "" {
		lines = append(lines, u)
	} else if lm.GetDegreesLatitude() != 0 || lm.GetDegreesLongitude() != 0 {
		lines = append(lines, fmt.Sprintf("https://maps.google.com/?q=%.6f,%.6f", lm.GetDegreesLatitude(), lm.GetDegreesLongitude()))
	}
	return strings.Join(lines, "\n")
}

func formatLiveLocation(llm *waE2E.LiveLocationMessage) string {
	var lines []string
	lines = append(lines, "📍 Localização em tempo real")
	if cap := strings.TrimSpace(llm.GetCaption()); cap != "" {
		lines = append(lines, cap)
	}
	if llm.GetDegreesLatitude() != 0 || llm.GetDegreesLongitude() != 0 {
		lines = append(lines, fmt.Sprintf("https://maps.google.com/?q=%.6f,%.6f", llm.GetDegreesLatitude(), llm.GetDegreesLongitude()))
	}
	return strings.Join(lines, "\n")
}

func formatContactCard(cm *waE2E.ContactMessage) string {
	name := strings.TrimSpace(cm.GetDisplayName())
	if name == "" {
		name = parseVCardField(cm.GetVcard(), "FN")
	}
	if name == "" {
		name = "Contato"
	}
	phone := parseVCardPhone(cm.GetVcard())
	if phone != "" && phone != name {
		return fmt.Sprintf("👤 %s\n%s", name, phone)
	}
	return "👤 " + name
}

func formatContactsArray(cam *waE2E.ContactsArrayMessage) string {
	contacts := cam.GetContacts()
	if len(contacts) == 0 {
		if name := strings.TrimSpace(cam.GetDisplayName()); name != "" {
			return "👥 " + name
		}
		return "👥 Contatos"
	}
	lines := []string{fmt.Sprintf("👥 Contatos (%d)", len(contacts))}
	limit := min(8, len(contacts))
	for i := 0; i < limit; i++ {
		c := contacts[i]
		name := strings.TrimSpace(c.GetDisplayName())
		if name == "" {
			name = parseVCardField(c.GetVcard(), "FN")
		}
		phone := parseVCardPhone(c.GetVcard())
		switch {
		case name != "" && phone != "" && name != phone:
			lines = append(lines, fmt.Sprintf("• %s (%s)", name, phone))
		case name != "":
			lines = append(lines, "• "+name)
		case phone != "":
			lines = append(lines, "• "+phone)
		}
	}
	if len(contacts) > limit {
		lines = append(lines, fmt.Sprintf("… e mais %d", len(contacts)-limit))
	}
	return strings.Join(lines, "\n")
}

func parseVCardField(vcard, prefix string) string {
	upperPrefix := strings.ToUpper(prefix)
	for _, raw := range strings.Split(vcard, "\n") {
		line := strings.TrimSpace(raw)
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToUpper(line[:colon])
		if key == upperPrefix || strings.HasPrefix(key, upperPrefix+";") || strings.HasSuffix(key, "."+upperPrefix) {
			if val := strings.TrimSpace(line[colon+1:]); val != "" {
				return val
			}
		}
	}
	return ""
}

func parseVCardPhone(vcard string) string {
	var waidFallback string
	for _, raw := range strings.Split(vcard, "\n") {
		line := strings.TrimSpace(raw)
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := strings.ToUpper(line[:colon])
		if key == "TEL" || strings.HasPrefix(key, "TEL;") || strings.Contains(key, ".TEL") {
			if val := strings.TrimSpace(line[colon+1:]); phoneDigits(val) != "" {
				return val
			}
			if waidFallback == "" {
				for _, part := range strings.Split(line[:colon], ";") {
					if eq := strings.IndexByte(part, '='); eq > 0 && strings.EqualFold(strings.TrimSpace(part[:eq]), "waid") {
						if d := phoneDigits(part[eq+1:]); d != "" {
							waidFallback = "+" + d
						}
					}
				}
			}
		}
	}
	return waidFallback
}

func formatGroupInvite(gim *waE2E.GroupInviteMessage) string {
	name := strings.TrimSpace(gim.GetGroupName())
	if name == "" {
		name = "grupo"
	}
	lines := []string{fmt.Sprintf("👥 Convite para o grupo “%s”", name)}
	if cap := strings.TrimSpace(gim.GetCaption()); cap != "" {
		lines = append(lines, cap)
	}
	if code := strings.TrimSpace(gim.GetInviteCode()); code != "" {
		lines = append(lines, "https://chat.whatsapp.com/"+code)
	}
	return strings.Join(lines, "\n")
}

func formatEventMessage(em *waE2E.EventMessage) string {
	prefix := "📅 Evento"
	if em.GetIsCanceled() {
		prefix = "📅 Evento cancelado"
	}
	name := strings.TrimSpace(em.GetName())
	header := prefix
	if name != "" {
		header += ": " + name
	}
	lines := []string{header}
	if start := em.GetStartTime(); start > 0 {
		t := time.Unix(start, 0)
		lines = append(lines, "🕒 "+t.Format("02/01/2006 às 15:04"))
	}
	if desc := strings.TrimSpace(em.GetDescription()); desc != "" {
		lines = append(lines, desc)
	}
	if loc := em.GetLocation(); loc != nil {
		if locName := strings.TrimSpace(loc.GetName()); locName != "" {
			lines = append(lines, "📍 "+locName)
		}
	}
	if link := strings.TrimSpace(em.GetJoinLink()); link != "" {
		lines = append(lines, link)
	}
	return strings.Join(lines, "\n")
}

func formatScheduledCall(sc *waE2E.ScheduledCallCreationMessage) string {
	title := strings.TrimSpace(sc.GetTitle())
	if title == "" {
		title = "Chamada agendada"
	} else {
		title = "Chamada agendada: " + title
	}
	if ms := sc.GetScheduledTimestampMS(); ms > 0 {
		t := time.UnixMilli(ms)
		return fmt.Sprintf("📅 %s\n🕒 %s", title, t.Format("02/01/2006 às 15:04"))
	}
	return "📅 " + title
}

func formatCallLog(cl *waE2E.CallLogMessage) string {
	kind := "Chamada de voz"
	if cl.GetIsVideo() {
		kind = "Chamada de vídeo"
	}
	switch cl.GetCallOutcome() {
	case waE2E.CallLogMessage_MISSED, waE2E.CallLogMessage_SILENCED_BY_DND, waE2E.CallLogMessage_SILENCED_UNKNOWN_CALLER:
		return kind + " perdida"
	case waE2E.CallLogMessage_REJECTED:
		return kind + " recusada"
	case waE2E.CallLogMessage_FAILED:
		return kind + " não atendida"
	default:
		if secs := cl.GetDurationSecs(); secs > 0 {
			return fmt.Sprintf("%s · %d:%02d", kind, secs/60, secs%60)
		}
		return kind
	}
}

func formatButtonsMessage(bm *waE2E.ButtonsMessage) string {
	var parts []string
	if h := strings.TrimSpace(bm.GetText()); h != "" {
		parts = append(parts, h)
	}
	if body := strings.TrimSpace(bm.GetContentText()); body != "" {
		parts = append(parts, body)
	}
	if footer := strings.TrimSpace(bm.GetFooterText()); footer != "" {
		parts = append(parts, footer)
	}
	var btns []string
	for _, b := range bm.GetButtons() {
		if label := strings.TrimSpace(b.GetButtonText().GetDisplayText()); label != "" {
			btns = append(btns, "["+label+"]")
		}
	}
	if len(btns) > 0 {
		parts = append(parts, strings.Join(btns, " "))
	}
	if len(parts) == 0 {
		return "Mensagem interativa"
	}
	return strings.Join(parts, "\n")
}

func formatListMessage(lm *waE2E.ListMessage) string {
	var parts []string
	if t := strings.TrimSpace(lm.GetTitle()); t != "" {
		parts = append(parts, "*"+t+"*")
	}
	if d := strings.TrimSpace(lm.GetDescription()); d != "" {
		parts = append(parts, d)
	}
	if f := strings.TrimSpace(lm.GetFooterText()); f != "" {
		parts = append(parts, f)
	}
	if b := strings.TrimSpace(lm.GetButtonText()); b != "" {
		parts = append(parts, "["+b+"]")
	}
	if len(parts) == 0 {
		return "Lista de opções"
	}
	return strings.Join(parts, "\n")
}

func formatTemplateMessage(tm *waE2E.TemplateMessage) string {
	if im := tm.GetInteractiveMessageTemplate(); im != nil {
		return formatInteractiveMessage(im)
	}
	h := tm.GetHydratedTemplate()
	if h == nil {
		h = tm.GetHydratedFourRowTemplate()
	}
	if h != nil {
		var parts []string
		if title := strings.TrimSpace(h.GetHydratedTitleText()); title != "" {
			parts = append(parts, "*"+title+"*")
		}
		if body := strings.TrimSpace(h.GetHydratedContentText()); body != "" {
			parts = append(parts, body)
		}
		if footer := strings.TrimSpace(h.GetHydratedFooterText()); footer != "" {
			parts = append(parts, footer)
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return "Mensagem comercial do WhatsApp"
}

func formatInteractiveMessage(im *waE2E.InteractiveMessage) string {
	var parts []string
	if header := im.GetHeader(); header != nil {
		if title := strings.TrimSpace(header.GetTitle()); title != "" {
			parts = append(parts, "*"+title+"*")
		}
		if sub := strings.TrimSpace(header.GetSubtitle()); sub != "" {
			parts = append(parts, sub)
		}
	}
	if body := strings.TrimSpace(im.GetBody().GetText()); body != "" {
		parts = append(parts, body)
	}
	if footer := strings.TrimSpace(im.GetFooter().GetText()); footer != "" {
		parts = append(parts, footer)
	}
	if len(parts) == 0 {
		return "Mensagem interativa"
	}
	return strings.Join(parts, "\n")
}

func formatProductMessage(pm *waE2E.ProductMessage) string {
	var parts []string
	if prod := pm.GetProduct(); prod != nil {
		if title := strings.TrimSpace(prod.GetTitle()); title != "" {
			parts = append(parts, "🛍️ "+title)
		}
		if desc := strings.TrimSpace(prod.GetDescription()); desc != "" {
			parts = append(parts, desc)
		}
	}
	if body := strings.TrimSpace(pm.GetBody()); body != "" {
		parts = append(parts, body)
	}
	if len(parts) == 0 {
		return "🛍️ Produto do catálogo"
	}
	return strings.Join(parts, "\n")
}

func formatOrderMessage(om *waE2E.OrderMessage) string {
	title := strings.TrimSpace(om.GetOrderTitle())
	if title == "" {
		title = "Pedido"
	}
	header := "🛒 " + title
	if count := om.GetItemCount(); count > 0 {
		if count == 1 {
			header += " (1 item)"
		} else {
			header += fmt.Sprintf(" (%d itens)", count)
		}
	}
	if msg := strings.TrimSpace(om.GetMessage()); msg != "" {
		return header + "\n" + msg
	}
	return header
}

func formatInvoiceMessage(inv *waE2E.InvoiceMessage) string {
	if note := strings.TrimSpace(inv.GetNote()); note != "" {
		return "🧾 " + note
	}
	return "🧾 Fatura"
}

func formatNewsletterInvite(name, caption string, admin bool) string {
	role := "Convite para o canal"
	if admin {
		role = "Convite de administrador do canal"
	}
	name = strings.TrimSpace(name)
	header := "📢 " + role
	if name != "" {
		header += " “" + name + "”"
	}
	if cap := strings.TrimSpace(caption); cap != "" {
		return header + "\n" + cap
	}
	return header
}

func formatRichResponse(rr *waE2E.AIRichResponseMessage) string {
	var parts []string
	for _, sub := range rr.GetSubmessages() {
		if t := strings.TrimSpace(sub.GetMessageText()); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

// pollDataFrom extrai pergunta/opções de uma enquete (desembrulhando envelopes).
func pollDataFrom(msg *waE2E.Message) (string, []string, int) {
	msg = unwrapMessage(msg)
	if msg == nil {
		return "", nil, 0
	}
	var poll *waE2E.PollCreationMessage
	switch {
	case msg.GetPollCreationMessage() != nil:
		poll = msg.GetPollCreationMessage()
	case msg.GetPollCreationMessageV2() != nil:
		poll = msg.GetPollCreationMessageV2()
	case msg.GetPollCreationMessageV3() != nil:
		poll = msg.GetPollCreationMessageV3()
	case msg.GetPollCreationMessageV5() != nil:
		poll = msg.GetPollCreationMessageV5()
	case msg.GetPollCreationMessageV6() != nil:
		poll = msg.GetPollCreationMessageV6()
	default:
		return "", nil, 0
	}
	options := make([]string, 0, len(poll.GetOptions()))
	for _, option := range poll.GetOptions() {
		options = append(options, option.GetOptionName())
	}
	return poll.GetName(), options, int(poll.GetSelectableOptionsCount())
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
	msg = unwrapMessage(msg)
	if msg == nil {
		return nil
	}
	switch {
	case msg.GetExtendedTextMessage() != nil:
		return msg.GetExtendedTextMessage().GetContextInfo()
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetContextInfo()
	case msg.GetInstantImageMessage() != nil:
		return msg.GetInstantImageMessage().GetContextInfo()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetContextInfo()
	case msg.GetPtvMessage() != nil:
		return msg.GetPtvMessage().GetContextInfo()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetContextInfo()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetContextInfo()
	case msg.GetStickerMessage() != nil:
		return msg.GetStickerMessage().GetContextInfo()
	case msg.GetLocationMessage() != nil:
		return msg.GetLocationMessage().GetContextInfo()
	case msg.GetLiveLocationMessage() != nil:
		return msg.GetLiveLocationMessage().GetContextInfo()
	case msg.GetContactMessage() != nil:
		return msg.GetContactMessage().GetContextInfo()
	case msg.GetContactsArrayMessage() != nil:
		return msg.GetContactsArrayMessage().GetContextInfo()
	case msg.GetGroupInviteMessage() != nil:
		return msg.GetGroupInviteMessage().GetContextInfo()
	case msg.GetEventMessage() != nil:
		return msg.GetEventMessage().GetContextInfo()
	case msg.GetButtonsMessage() != nil:
		return msg.GetButtonsMessage().GetContextInfo()
	case msg.GetListMessage() != nil:
		return msg.GetListMessage().GetContextInfo()
	case msg.GetInteractiveMessage() != nil:
		return msg.GetInteractiveMessage().GetContextInfo()
	case msg.GetTemplateMessage() != nil:
		return msg.GetTemplateMessage().GetContextInfo()
	case msg.GetPollCreationMessage() != nil:
		return msg.GetPollCreationMessage().GetContextInfo()
	case msg.GetPollCreationMessageV2() != nil:
		return msg.GetPollCreationMessageV2().GetContextInfo()
	case msg.GetPollCreationMessageV3() != nil:
		return msg.GetPollCreationMessageV3().GetContextInfo()
	case msg.GetPollCreationMessageV5() != nil:
		return msg.GetPollCreationMessageV5().GetContextInfo()
	case msg.GetPollCreationMessageV6() != nil:
		return msg.GetPollCreationMessageV6().GetContextInfo()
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

// quotedSnapshotFrom extrai do ContextInfo o conteúdo da mensagem citada
// (fallback quando a mensagem original não está no banco local).
func (m *Manager) quotedSnapshotFrom(evt *events.Message) (text, kind, sender string, fromMe bool) {
	info := contextInfoFrom(evt.Message)
	if info == nil {
		return "", "", "", false
	}
	quoted := info.GetQuotedMessage()
	if quoted != nil {
		k, t, caption, skip := classify(quoted)
		if !skip {
			kind = k
			text = store.PlainText(t)
			if strings.TrimSpace(text) == "" {
				text = store.PlainText(caption)
			}
		}
	}

	participant := ""
	if raw := info.GetParticipant(); raw != "" {
		if parsed, err := types.ParseJID(raw); err == nil {
			participant = normalizeJID(parsed)
		}
	}
	if participant != "" && participant != "0@s.whatsapp.net" {
		fromMe = m.isOwnJID(participant)
	} else {
		fromMe = !evt.Info.IsFromMe
	}
	if fromMe {
		sender = ""
	} else if participant != "" {
		if name, err := m.db.ContactDisplayName(participant); err == nil {
			sender = sanitizeName(name)
		}
	}
	return text, kind, sender, fromMe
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
