package conversation

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/mediaview"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

// resizeComposer cresce o campo de texto conforme as linhas visuais e ativa
// rolagem interna ao atingir o limite.
func (s *Screen) resizeComposer() {
	if s.input == nil {
		return
	}
	// Em QPlainTextEdit, doc.Size().Height() devolve o número de linhas visuais
	// (já contando quebras automáticas), não pixels.
	visualLines := s.input.BlockCount()
	if doc := s.input.Document(); doc != nil {
		if size := doc.Size(); size != nil {
			if h := int(math.Ceil(size.Height())); h > visualLines {
				visualLines = h
			}
		}
	}
	if visualLines < 1 {
		visualLines = 1
	}
	lineHeight := 20
	if metrics := s.input.FontMetrics(); metrics != nil && metrics.Height() > 0 {
		lineHeight = metrics.Height()
	}
	height := visualLines*lineHeight + 24
	const (
		minHeight = 46
		maxHeight = 180
	)
	if height < minHeight {
		height = minHeight
	}
	if height > maxHeight {
		height = maxHeight
		s.input.SetVerticalScrollBarPolicy(qt.ScrollBarAsNeeded)
	} else {
		s.input.SetVerticalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	}

	current := s.input.Height()
	if current == height {
		return
	}
	if s.composerAnim != nil {
		s.composerAnim.Stop()
		s.composerAnim.DeleteLater()
		s.composerAnim = nil
	}
	if !anim.Enabled() || current <= 0 {
		s.input.SetFixedHeight(height)
		s.placeToast()
		s.placeDownButton()
		s.schedulePlace()
		return
	}
	animation := qt.NewQVariantAnimation2(s.input.QObject)
	animation.SetDuration(anim.Duration(120))
	animation.SetStartValue(qt.NewQVariant9(float64(current)))
	animation.SetEndValue(qt.NewQVariant9(float64(height)))
	animation.SetEasingCurve(qt.NewQEasingCurve3(qt.QEasingCurve__OutCubic))
	animation.OnValueChanged(func(value *qt.QVariant) {
		s.input.SetFixedHeight(int(value.ToDouble()))
		s.schedulePlace()
	})
	animation.OnFinished(func() {
		if s.composerAnim != animation {
			return
		}
		s.input.SetFixedHeight(height)
		s.composerAnim = nil
		animation.DeleteLater()
		s.schedulePlace()
	})
	s.composerAnim = animation
	animation.Start()
}

func (s *Screen) scheduleResizeComposer() {
	if s.composerTimer != nil {
		s.composerTimer.Start(0)
	}
}

func (s *Screen) closeMentionPopup() {
	if s.mentionPopup != nil {
		s.mentionPopup.SetVisible(false)
	}
}

// utf16Prefix retorna o prefixo UTF-8 de text correspondente a utf16Len unidades UTF-16.
func utf16Prefix(text string, utf16Len int) string {
	if utf16Len <= 0 {
		return ""
	}
	units := 0
	for i, r := range text {
		n := 1
		if r > 0xFFFF {
			n = 2
		}
		if units+n > utf16Len {
			return text[:i]
		}
		units += n
		if units == utf16Len {
			return text[:i+len(string(r))]
		}
	}
	return text
}

// mentionToken devolve o token "@query" imediatamente antes do cursor, se houver.
func (s *Screen) mentionToken() (string, bool) {
	if s.chat.Kind != "group" || s.input == nil {
		return "", false
	}
	cursor := s.input.TextCursor()
	prefix := utf16Prefix(cursor.Block().Text(), cursor.PositionInBlock())
	if prefix == "" {
		return "", false
	}
	at := strings.LastIndexByte(prefix, '@')
	if at < 0 {
		return "", false
	}
	// O "@" precisa iniciar o bloco ou vir logo após espaço.
	if at > 0 {
		prev := rune(prefix[at-1])
		if !unicode.IsSpace(prev) {
			return "", false
		}
	}
	query := prefix[at+1:]
	// Espaço depois do token encerra a sugestão.
	for _, r := range query {
		if unicode.IsSpace(r) {
			return "", false
		}
	}
	return query, true
}

func (s *Screen) updateMentionPopup() {
	query, ok := s.mentionToken()
	if !ok {
		s.closeMentionPopup()
		return
	}
	if s.mentionFor != s.chat.JID || len(s.mentionPeople) == 0 {
		people, err := s.mgr.ChatParticipants(s.chat.JID)
		if err != nil || len(people) == 0 {
			s.closeMentionPopup()
			return
		}
		s.mentionPeople = people
		s.mentionFor = s.chat.JID
	}

	needle := foldDiacritics(strings.TrimSpace(query))
	matches := make([]store.Participant, 0, 8)
	for _, person := range s.mentionPeople {
		name := strings.TrimSpace(person.Name)
		user := jidUser(person.JID)
		if name == "" && user == "" {
			continue
		}
		if needle != "" &&
			!strings.Contains(foldDiacritics(name), needle) &&
			!strings.Contains(strings.ToLower(user), needle) {
			continue
		}
		matches = append(matches, person)
		if len(matches) == 8 {
			break
		}
	}
	if len(matches) == 0 {
		s.closeMentionPopup()
		return
	}

	if s.mentionPopup == nil {
		list := qt.NewQListWidget(s.page.QWidget)
		list.SetObjectName(*qt.NewQAnyStringView3("mentionPopup"))
		list.SetFrameShape(qt.QFrame__NoFrame)
		list.SetVerticalScrollBarPolicy(qt.ScrollBarAlwaysOff)
		list.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
		list.SetFocusPolicy(qt.NoFocus)
		list.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		list.OnItemClicked(func(item *qt.QListWidgetItem) {
			s.applyMentionItem(item)
		})
		s.mentionPopup = list
	}
	s.mentionPopup.Clear()
	for _, person := range matches {
		item := qt.NewQListWidgetItem2(mentionLabel(person))
		item.SetSizeHint(qt.NewQSize2(10, 34))
		item.SetData(256, qt.NewQVariant11(person.JID))
		item.SetData(257, qt.NewQVariant11(person.Name))
		s.mentionPopup.AddItemWithItem(item)
	}
	height := len(matches)*34 + 8
	s.mentionPopup.SetFixedSize2(270, height)
	s.mentionPopup.SetCurrentRow(0)

	x, y := 18, 150
	if s.composerWrap != nil && s.page != nil {
		pos := s.composerWrap.MapTo2(s.page.QWidget, qt.NewQPoint2(0, 0))
		bannerH := 0
		if s.banner != nil && s.banner.IsVisible() {
			bannerH = s.banner.Height()
		}
		x = pos.X() + 8
		y = pos.Y() - bannerH - height - 8
	}
	if x < 8 {
		x = 8
	}
	if y < 70 {
		y = 70
	}
	s.mentionPopup.Move(x, y)
	s.mentionPopup.Show()
	s.mentionPopup.Raise()
}

func mentionLabel(person store.Participant) string {
	name := strings.TrimSpace(person.Name)
	user := jidUser(person.JID)
	if name == "" {
		if user != "" {
			return "~" + user
		}
		return person.JID
	}
	if user != "" && !strings.Contains(name, user) {
		return name + "  ·  " + user
	}
	return name
}

// currentMentionPicks devolve as menções escolhidas na conversa aberta.
func (s *Screen) currentMentionPicks() map[string]string {
	if s.mentionPicks == nil || s.mentionPicksFor != s.chat.JID {
		s.mentionPicks = map[string]string{}
		s.mentionPicksFor = s.chat.JID
	}
	return s.mentionPicks
}

// pickMentionName escolhe o texto a inserir e o associa ao JID. Usa o primeiro
// nome; se ele já aponta para outra pessoa, usa o nome completo ou o número.
func pickMentionName(picks map[string]string, fullName, jid string) string {
	if jid == "" {
		return ""
	}
	var options []string
	if fields := strings.Fields(fullName); len(fields) > 0 {
		options = append(options, fields[0], strings.Join(fields, " "))
	}
	for _, name := range append(options, jidUser(jid)) {
		if current, exists := picks[name]; !exists || current == jid {
			picks[name] = jid
			return name
		}
	}
	return ""
}

func (s *Screen) applyMentionItem(item *qt.QListWidgetItem) {
	if item == nil || s.input == nil {
		s.closeMentionPopup()
		return
	}
	fullName := ""
	if nameValue := item.Data(257); nameValue != nil {
		fullName = strings.TrimSpace(nameValue.ToString())
	}
	jid := ""
	if jidValue := item.Data(256); jidValue != nil {
		jid = jidValue.ToString()
	}
	name := pickMentionName(s.currentMentionPicks(), fullName, jid)
	if name == "" {
		s.closeMentionPopup()
		return
	}

	cursor := s.input.TextCursor()
	block := cursor.Block()
	prefix := utf16Prefix(block.Text(), cursor.PositionInBlock())
	at := strings.LastIndexByte(prefix, '@')
	if at < 0 {
		s.closeMentionPopup()
		return
	}
	start := block.Position() + len(utf16.Encode([]rune(prefix[:at])))
	end := cursor.Position()
	cursor.SetPosition(start)
	cursor.SetPosition2(end, qt.QTextCursor__KeepAnchor)
	cursor.InsertText("@" + name + " ")
	s.input.SetTextCursor(cursor)
	s.input.SetFocus()
	s.closeMentionPopup()
}

func (s *Screen) onInputChanged(text string) {
	if s.chat.JID == "" {
		return
	}
	if strings.TrimSpace(text) == "" {
		s.typingStop.Stop()
		s.typingSent = time.Time{}
		s.mgr.SendTyping(context.Background(), s.chat.JID, false)
		return
	}
	if s.typingSent.IsZero() || time.Since(s.typingSent) > 2500*time.Millisecond {
		s.typingSent = time.Now()
		s.mgr.SendTyping(context.Background(), s.chat.JID, true)
	}
	s.typingStop.Start(2500)
}

func (s *Screen) sendCurrent() {
	s.closeMentionPopup()
	text := strings.TrimSpace(s.input.ToPlainText())
	if text == "" || s.chat.JID == "" || !s.connected {
		return
	}

	chatJID := s.chat.JID
	isGroup := s.chat.Kind == "group"
	var editMsg store.Message
	editID := ""
	if s.editTo != nil {
		editID = s.editTo.ID
		editMsg = *s.editTo
	}
	var replyMsg store.Message
	replyID := ""
	if s.replyTo != nil {
		replyID = s.replyTo.ID
		replyMsg = *s.replyTo
	}

	// O campo mostra "@Nome"; o WhatsApp só reconhece "@<usuário do JID>".
	outText := text
	var mentions []string
	if isGroup {
		outText, mentions = s.mgr.EncodeMentions(chatJID, text, s.currentMentionPicks())
	}

	restoredDraft := ""
	hadSavedDraft := s.hasSavedDraft
	if hadSavedDraft {
		restoredDraft = s.savedDraft
		s.savedDraft = ""
		s.hasSavedDraft = false
	}

	s.replyTo = nil
	s.editTo = nil
	s.hideComposerBanner()
	s.fillingInput = true
	if editID != "" && hadSavedDraft {
		s.input.SetPlainText(restoredDraft)
	} else {
		s.input.Clear()
	}
	s.fillingInput = false
	s.resizeComposer()
	if editID == "" {
		go func(jid string) { _ = s.mgr.SetDraft(jid, "") }(chatJID)
	}
	s.typingStop.Stop()
	s.typingSent = time.Time{}
	s.mgr.SendTyping(context.Background(), chatJID, false)

	tempID := ""
	if editID == "" {
		tempID = s.addOptimistic(outText, replyMsg)
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		var sentMsg store.Message
		var err error
		if editID != "" {
			err = s.mgr.EditMessage(ctx, chatJID, editID, outText)
		} else {
			sentMsg, err = s.mgr.SendTextQuotedMentions(ctx, chatJID, outText, replyID, mentions)
		}
		if err == nil {
			if tempID != "" {
				mainthread.Start(func() {
					s.removeOptimistic(tempID)
					if s.chat.JID == chatJID && sentMsg.ID != "" {
						s.Append(sentMsg)
					}
				})
			}
			return
		}

		mainthread.Start(func() {
			if tempID != "" {
				s.removeOptimistic(tempID)
			}
			if s.chat.JID != chatJID {
				return
			}
			s.setNotice("Falha ao enviar: " + err.Error())
			if s.input.ToPlainText() == "" {
				if editID != "" {
					s.setEdit(editMsg)
				} else if replyID != "" {
					s.setReply(replyMsg)
				}
				s.fillingInput = true
				s.input.SetPlainText(text)
				s.fillingInput = false
				s.resizeComposer()
			}
		})
	}()
}

func (s *Screen) addOptimistic(text string, reply store.Message) string {
	id := fmt.Sprintf("local-%d", time.Now().UnixNano())
	msg := store.Message{
		ID:        id,
		ChatJID:   s.chat.JID,
		FromMe:    true,
		Timestamp: time.Now().UnixMilli(),
		Kind:      "text",
		Text:      text,
		Status:    "sending",
		ReadLocal: true,
	}
	if reply.ID != "" {
		msg.QuotedID = reply.ID
		msg.QuotedText = reply.Content()
		msg.QuotedKind = reply.Kind
		msg.QuotedFromMe = reply.FromMe
		if !reply.FromMe {
			msg.QuotedSender = reply.SenderName
		}
	}
	if s.pendingSends == nil {
		s.pendingSends = map[string]string{}
		s.pendingSentAt = map[string]int64{}
	}
	s.pendingSends[id] = text
	s.pendingSentAt[id] = msg.Timestamp
	s.appendBubble(msg)
	return id
}

func (s *Screen) confirmOptimistic(m store.Message) {
	if !m.FromMe || len(s.pendingSends) == 0 {
		return
	}
	text := strings.TrimSpace(m.Text)
	for id, pending := range s.pendingSends {
		if strings.TrimSpace(pending) != text {
			continue
		}
		if ts := s.pendingSentAt[id]; ts > 0 && m.Timestamp-ts > 120_000 {
			continue
		}
		if b := s.bubbles[id]; b != nil {
			b.root.DeleteLater()
			delete(s.bubbles, id)
		}
		delete(s.pendingSends, id)
		delete(s.pendingSentAt, id)
		return
	}
}

func (s *Screen) removeOptimistic(id string) {
	if b := s.bubbles[id]; b != nil {
		b.root.DeleteLater()
		delete(s.bubbles, id)
	}
	delete(s.pendingSends, id)
	delete(s.pendingSentAt, id)
}

// SaveDraft persiste o texto atual do compositor sem bloquear a thread da UI.
func (s *Screen) SaveDraft() {
	if s.chat.JID == "" || s.input == nil {
		return
	}
	chatJID := s.chat.JID
	draft := s.input.ToPlainText()
	if s.editTo != nil && s.hasSavedDraft {
		draft = s.savedDraft
	}
	go func() {
		_ = s.mgr.SetDraft(chatJID, draft)
	}()
}

func (s *Screen) saveDraftSync() {
	if s.chat.JID == "" || s.input == nil {
		return
	}
	draft := s.input.ToPlainText()
	if s.editTo != nil && s.hasSavedDraft {
		draft = s.savedDraft
	}
	_ = s.mgr.SetDraft(s.chat.JID, draft)
}

func (s *Screen) showComposerBanner() {
	if s.banner == nil {
		return
	}
	s.banner.SetVisible(true)
	anim.FadeIn(s.banner.QWidget, 0, 140)
	s.schedulePlace()
}

func (s *Screen) hideComposerBanner() {
	if s.banner == nil || !s.banner.IsVisible() {
		return
	}
	anim.FadeOut(s.banner.QWidget, 100, true, func() { s.schedulePlace() })
}

func (s *Screen) setReply(m store.Message) {
	if s.editTo != nil {
		s.clearComposerMode()
	}
	s.replyTo = &m
	snippet := strings.ReplaceAll(s.mgr.ResolveMentionsText(m.Content()), "\n", " ")
	if runes := []rune(snippet); len(runes) > 70 {
		snippet = string(runes[:70]) + "…"
	}
	s.bannerTitle.SetText("Respondendo " + bubbleSender(m))
	s.bannerText.SetText(snippet)
	s.showComposerBanner()
	s.placeDownButton()
	s.placeToast()
	s.schedulePlace()
	s.input.SetFocus()
}

func (s *Screen) setEdit(m store.Message) {
	if s.editTo == nil {
		s.savedDraft = s.input.ToPlainText()
		s.hasSavedDraft = true
	}
	s.replyTo = nil
	s.editTo = &m
	snippet := strings.ReplaceAll(s.mgr.ResolveMentionsText(m.Content()), "\n", " ")
	if runes := []rune(snippet); len(runes) > 70 {
		snippet = string(runes[:70]) + "…"
	}
	s.bannerTitle.SetText("Editando mensagem")
	s.bannerText.SetText(snippet)
	s.showComposerBanner()
	s.placeDownButton()
	s.placeToast()
	s.schedulePlace()
	s.fillingInput = true
	editable, picks := s.mgr.DecodeMentions(m.ChatJID, m.Text, s.currentMentionPicks())
	s.mentionPicks = picks
	s.input.SetPlainText(editable)
	s.fillingInput = false
	s.resizeComposer()
	s.input.SetFocus()
}

func (s *Screen) clearComposerMode() {
	wasEdit := s.editTo != nil
	s.replyTo = nil
	s.editTo = nil
	s.hideComposerBanner()
	s.placeDownButton()
	s.placeToast()
	s.schedulePlace()
	if wasEdit {
		s.fillingInput = true
		if s.hasSavedDraft {
			s.input.SetPlainText(s.savedDraft)
		} else {
			s.input.Clear()
		}
		s.fillingInput = false
		s.savedDraft = ""
		s.hasSavedDraft = false
		s.resizeComposer()
	}
}

func (s *Screen) sendStickerFile(path string) {
	if s.chat.JID == "" || !s.connected || path == "" {
		return
	}
	chatJID := s.chat.JID
	s.setNotice("Enviando figurinha…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if _, err := s.mgr.SendMedia(ctx, chatJID, path, "", false); err != nil {
			mainthread.Start(func() {
				if s.chat.JID == chatJID {
					s.setNotice("Falha ao enviar figurinha: " + err.Error())
				}
			})
			return
		}
		mainthread.Start(func() {
			if s.chat.JID == chatJID {
				s.setNotice("")
			}
		})
	}()
}

func (s *Screen) sendSticker(hash string) {
	if s.chat.JID == "" || !s.connected || hash == "" {
		return
	}
	chatJID := s.chat.JID
	s.setNotice("Enviando figurinha…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if _, err := s.mgr.SendStickerFavorite(ctx, chatJID, hash); err != nil {
			mainthread.Start(func() {
				if s.chat.JID == chatJID {
					s.setNotice("Falha ao enviar figurinha: " + err.Error())
				}
			})
			return
		}
		mainthread.Start(func() {
			if s.chat.JID == chatJID {
				s.setNotice("")
			}
		})
	}()
}

func (s *Screen) attachImages() {
	if s.chat.JID == "" || !s.connected {
		return
	}
	files := qt.QFileDialog_GetOpenFileNames4(
		s.root, "Enviar imagem ou vídeo", "",
		"Mídia (*.jpg *.jpeg *.png *.webp *.gif *.mp4 *.mov *.mkv *.webm)",
	)
	if len(files) > 0 {
		s.sendFiles(files)
	}
}

func (s *Screen) attachFiles() {
	if s.chat.JID == "" || !s.connected {
		return
	}
	files := qt.QFileDialog_GetOpenFileNames4(
		s.root, "Enviar arquivos", "",
		"Mídia (*.jpg *.jpeg *.png *.webp *.gif *.mp4 *.mov *.ogg *.opus *.mp3 *.m4a *.wav);;Todos os arquivos (*)",
	)
	if len(files) == 0 {
		return
	}
	s.sendFiles(files)
}

func (s *Screen) sendFiles(paths []string) {
	if s.chat.JID == "" || !s.connected || len(paths) == 0 {
		return
	}
	valid := filterRegularFiles(paths)
	if len(valid) == 0 {
		s.setNotice("Selecione arquivos válidos (pastas não podem ser enviadas)")
		return
	}
	s.confirmAndSendMedia(valid, false)
}

func filterRegularFiles(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		out = append(out, path)
	}
	return out
}

func (s *Screen) confirmAndSendMedia(paths []string, temp bool) {
	cleanupTemp := func() {
		if !temp {
			return
		}
		for _, path := range paths {
			_ = os.Remove(path)
		}
	}

	if s.chat.JID == "" || !s.connected || len(paths) == 0 {
		cleanupTemp()
		return
	}

	initialCaption := ""
	if s.input != nil && s.editTo == nil {
		initialCaption = strings.TrimSpace(s.input.ToPlainText())
	}

	caption, ok := mediaview.ConfirmSend(s.root, paths, initialCaption)
	if !ok {
		cleanupTemp()
		if s.input != nil {
			s.input.SetFocus()
		}
		return
	}

	chatJID := s.chat.JID
	caption, _ = s.mgr.EncodeMentions(chatJID, caption, s.currentMentionPicks())
	replyID := ""
	if s.replyTo != nil {
		replyID = s.replyTo.ID
	}

	if s.editTo == nil {
		s.closeMentionPopup()
		if initialCaption != "" {
			s.fillingInput = true
			s.input.Clear()
			s.fillingInput = false
			s.resizeComposer()
			go func(jid string) { _ = s.mgr.SetDraft(jid, "") }(chatJID)
			s.typingStop.Stop()
			s.typingSent = time.Time{}
			s.mgr.SendTyping(context.Background(), chatJID, false)
		}
		if s.replyTo != nil {
			s.clearComposerMode()
		}
	}

	total := len(paths)
	if total == 1 {
		s.setNotice("Enviando mídia…")
	} else {
		s.setNotice(fmt.Sprintf("Enviando 1 de %d…", total))
	}

	go func() {
		defer cleanupTemp()

		var lastErr error
		for i, path := range paths {
			if total > 1 && i > 0 {
				idx := i + 1
				mainthread.Start(func() {
					if s.chat.JID == chatJID {
						s.setNotice(fmt.Sprintf("Enviando %d de %d…", idx, total))
					}
				})
			}
			fileCaption := ""
			fileReply := ""
			if i == 0 {
				fileCaption = caption
				fileReply = replyID
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			_, err := s.mgr.SendMediaQuoted(ctx, chatJID, path, fileCaption, fileReply, false)
			cancel()
			if err != nil {
				lastErr = err
				break
			}
		}

		mainthread.Start(func() {
			if s.chat.JID != chatJID {
				return
			}
			if lastErr != nil {
				s.setNotice("Falha ao enviar: " + lastErr.Error())
			} else {
				s.setNotice("")
			}
		})
	}()
}

func (s *Screen) setRecordButtonState(recording bool) {
	t := theme.Current()
	s.record.Style().Unpolish(s.record.QWidget)
	if recording {
		s.record.SetObjectName(*qt.NewQAnyStringView3("composerBtnRecording"))
		s.record.SetIcon(icons.AssetColored("stop", "#ffffff", 22))
		s.record.SetToolTip("Parar e enviar (0:00) · Esc cancela")
	} else {
		s.record.SetObjectName(*qt.NewQAnyStringView3("composerBtn"))
		s.record.SetIcon(icons.AssetColored("mic", t.Muted, 22))
		s.record.SetToolTip("Gravar mensagem de voz")
	}
	s.record.Style().Polish(s.record.QWidget)
}

func (s *Screen) toggleRecording() {
	if s.recorder != nil {
		s.finishRecording()
		return
	}
	if s.chat.JID == "" || !s.connected {
		return
	}

	rec, err := startRecording()
	if err != nil {
		s.setNotice("Microfone indisponível: " + err.Error())
		return
	}
	s.recorder = rec
	s.recordChatJID = s.chat.JID
	s.recordSeconds = 0
	s.setRecordButtonState(true)
	s.recordTimer.Start(1000)
	s.refreshStatus()
	s.attach.SetEnabled(false)
	s.emoji.SetEnabled(false)
	s.send.SetEnabled(false)
	s.input.SetEnabled(false)
	s.record.SetFocus()
}

func (s *Screen) cancelRecording() {
	rec := s.recorder
	s.recorder = nil
	s.recordChatJID = ""
	s.recordSeconds = 0
	if s.recordTimer != nil {
		s.recordTimer.Stop()
	}
	if s.record != nil {
		s.setRecordButtonState(false)
	}
	enabled := s.connected && s.chat.JID != ""
	if s.attach != nil {
		s.attach.SetEnabled(enabled)
		s.emoji.SetEnabled(enabled)
		s.send.SetEnabled(enabled)
		s.input.SetEnabled(enabled)
	}
	if rec != nil {
		rec.Cancel()
	}
	s.refreshStatus()
}

func (s *Screen) finishRecording() {
	rec := s.recorder
	chatJID := s.recordChatJID
	s.recorder = nil
	s.recordChatJID = ""
	s.recordSeconds = 0
	s.recordTimer.Stop()
	s.setRecordButtonState(false)
	enabled := s.connected && s.chat.JID != ""
	s.attach.SetEnabled(enabled)
	s.emoji.SetEnabled(enabled)
	s.send.SetEnabled(enabled)
	s.input.SetEnabled(enabled)

	if rec == nil || chatJID == "" {
		s.refreshStatus()
		return
	}

	replyID := ""
	if s.replyTo != nil {
		replyID = s.replyTo.ID
		s.clearComposerMode()
	}

	s.setNotice("Enviando áudio…")
	go func() {
		path, err := rec.Stop()
		if err != nil {
			mainthread.Start(func() {
				if s.chat.JID == chatJID {
					s.setNotice("Falha na gravação: " + err.Error())
				}
			})
			return
		}
		defer os.Remove(path)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, err = s.mgr.SendMediaQuoted(ctx, chatJID, path, "", replyID, true)

		mainthread.Start(func() {
			if s.chat.JID != chatJID {
				return
			}
			if err != nil {
				s.setNotice("Falha ao enviar áudio: " + err.Error())
				return
			}
			s.setNotice("")
		})
	}()
}

// isPastedImagePath informa se o caminho tem extensão de imagem aceita ao colar
// um arquivo copiado no gerenciador de arquivos.
func isPastedImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

func (s *Screen) pasteClipboardImage() bool {
	if s.chat.JID == "" || !s.connected || s.input == nil || s.editTo != nil {
		return false
	}
	clipboard := qt.QGuiApplication_Clipboard()
	if clipboard == nil {
		return false
	}
	mime := clipboard.MimeData()
	if mime == nil {
		return false
	}

	if mime.HasImage() {
		image := clipboard.Image()
		if image == nil || image.IsNull() {
			return false
		}
		path := filepath.Join(os.TempDir(), fmt.Sprintf("zapgo-paste-%d.png", time.Now().UnixNano()))
		if !image.Save2(path, "PNG") {
			s.setNotice("Não foi possível colar a imagem")
			return true
		}
		s.confirmAndSendMedia([]string{path}, true)
		return true
	}

	if !mime.HasUrls() {
		return false
	}
	var paths []string
	for _, url := range mime.Urls() {
		path := url.ToLocalFile()
		if path == "" {
			continue
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return false
	}
	s.confirmAndSendMedia(paths, false)
	return true
}

func (s *Screen) enableDrops(w *qt.QWidget) {
	w.SetAcceptDrops(true)
	w.OnDragEnterEvent(func(super func(event *qt.QDragEnterEvent), event *qt.QDragEnterEvent) {
		if event.MimeData().HasUrls() {
			event.AcceptProposedAction()
			return
		}
		super(event)
	})
	w.OnDropEvent(func(super func(event *qt.QDropEvent), event *qt.QDropEvent) {
		if !event.MimeData().HasUrls() {
			super(event)
			return
		}
		var paths []string
		for _, url := range event.MimeData().Urls() {
			if path := url.ToLocalFile(); path != "" {
				paths = append(paths, path)
			}
		}
		event.AcceptProposedAction()
		s.sendFiles(paths)
	})
}

func (s *Screen) setComposerEnabled(enabled bool) {
	s.input.SetEnabled(enabled)
	s.attach.SetEnabled(enabled)
	s.emoji.SetEnabled(enabled)
	s.record.SetEnabled(enabled)
	s.send.SetEnabled(enabled)
	if enabled {
		s.input.SetFocus()
	}
}
