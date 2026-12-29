package conversation

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/groupview"
	"github.com/davitostes/zapgo/internal/ui/mediaview"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

func (s *Screen) showChatMenu() {
	if s.chat.JID == "" {
		return
	}
	chat := s.chat
	muted := chat.MutedUntil > time.Now().UnixMilli()

	menu := qt.NewQMenu(s.root)
	defer menu.DeleteLater()

	pinLabel := "Fixar conversa"
	if chat.Pinned {
		pinLabel = "Desafixar conversa"
	}
	pin := menu.AddActionWithText(pinLabel)
	pin.OnTriggered(func() {
		_ = s.mgr.SetChatPinned(chat.JID, !chat.Pinned)
		s.refreshChat()
		if chat.Pinned {
			s.setNotice("Conversa desafixada")
		} else {
			s.setNotice("Conversa fixada")
		}
	})

	if muted {
		unmute := menu.AddActionWithText("Reativar notificações")
		unmute.OnTriggered(func() {
			_ = s.mgr.SetChatMuted(chat.JID, 0)
			s.refreshChat()
			s.setNotice("Notificações reativadas")
		})
	} else {
		mute8 := menu.AddActionWithText("Silenciar por 8 horas")
		mute8.OnTriggered(func() {
			_ = s.mgr.SetChatMuted(chat.JID, time.Now().Add(8*time.Hour).UnixMilli())
			s.refreshChat()
			s.setNotice("Conversa silenciada por 8 horas")
		})
		mute7 := menu.AddActionWithText("Silenciar por 1 semana")
		mute7.OnTriggered(func() {
			_ = s.mgr.SetChatMuted(chat.JID, time.Now().Add(7*24*time.Hour).UnixMilli())
			s.refreshChat()
			s.setNotice("Conversa silenciada por 1 semana")
		})
	}

	if chat.Archived {
		unarchive := menu.AddActionWithText("Desarquivar conversa")
		unarchive.OnTriggered(func() {
			_ = s.mgr.SetChatArchived(chat.JID, false)
			s.setNotice("Conversa desarquivada")
		})
	} else {
		archive := menu.AddActionWithText("Arquivar conversa")
		archive.OnTriggered(func() {
			_ = s.mgr.SetChatArchived(chat.JID, true)
			s.setNotice("Conversa arquivada")
		})
	}

	if chat.UnreadCount == 0 {
		unread := menu.AddActionWithText("Marcar como não lida")
		unread.OnTriggered(func() {
			if err := s.mgr.MarkChatUnread(chat.JID); err != nil {
				s.setNotice("Falha ao marcar: " + err.Error())
				return
			}
			s.setNotice("Conversa marcada como não lida")
		})
	}

	menu.AddSeparator()

	if chat.Kind == "group" {
		info := menu.AddActionWithText("Informações do grupo")
		info.OnTriggered(func() { groupview.ShowInfo(s.root, s.mgr, chat) })
	}

	if s.onStarredChat != nil {
		starred := menu.AddActionWithText("Mensagens favoritas")
		starred.OnTriggered(func() { s.onStarredChat(chat.JID) })
	}

	tempMenu := menu.AddMenuWithTitle("Mensagens temporárias")
	for _, option := range []struct {
		label string
		value time.Duration
	}{
		{"Desligadas", 0},
		{"24 horas", 24 * time.Hour},
		{"7 dias", 7 * 24 * time.Hour},
		{"90 dias", 90 * 24 * time.Hour},
	} {
		value := option.value
		action := tempMenu.AddActionWithText(option.label)
		action.OnTriggered(func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := s.mgr.SetDisappearing(ctx, chat.JID, value); err != nil {
					mainthread.Start(func() {
						if s.chat.JID == chat.JID {
							s.setNotice("Falha: " + err.Error())
						}
					})
					return
				}
				mainthread.Start(func() {
					if s.chat.JID == chat.JID {
						s.setNotice("Mensagens temporárias atualizadas")
					}
				})
			}()
		})
	}

	menu.AddSeparator()

	clear := menu.AddActionWithText("Limpar conversa")
	clear.OnTriggered(func() {
		if !modal.Ask(s.root, modal.Confirm{
			Title:   "Limpar conversa",
			Message: "Apagar o histórico local desta conversa?",
			Confirm: "Limpar",
			Danger:  true,
		}) {
			return
		}
		if err := s.mgr.ClearChat(chat.JID); err != nil {
			s.setNotice("Falha ao limpar: " + err.Error())
			return
		}
		if s.chat.JID == chat.JID {
			s.clearMessagesState()
			s.resetMessages()
			s.loadInitial()
			s.setNotice("Conversa limpa")
		}
	})

	if chat.Kind != "group" {
		unblock := menu.AddActionWithText("Desbloquear contato")
		unblock.OnTriggered(func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := s.mgr.BlockContact(ctx, chat.JID, false); err != nil {
					mainthread.Start(func() {
						if s.chat.JID == chat.JID {
							s.setNotice("Falha ao desbloquear: " + err.Error())
						}
					})
					return
				}
				mainthread.Start(func() {
					if s.chat.JID == chat.JID {
						s.setNotice("Contato desbloqueado")
					}
				})
			}()
		})

		block := menu.AddActionWithText("Bloquear contato")
		block.OnTriggered(func() {
			if !modal.Ask(s.root, modal.Confirm{
				Title:   "Bloquear contato",
				Message: "Bloquear este contato no WhatsApp? Você não receberá novas mensagens dele.",
				Confirm: "Bloquear",
				Danger:  true,
			}) {
				return
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := s.mgr.BlockContact(ctx, chat.JID, true); err != nil {
					mainthread.Start(func() {
						if s.chat.JID == chat.JID {
							s.setNotice("Falha ao bloquear: " + err.Error())
						}
					})
					return
				}
				mainthread.Start(func() {
					if s.chat.JID == chat.JID {
						s.setNotice("Contato bloqueado")
					}
				})
			}()
		})
	}

	menu.ExecWithPos(qt.QCursor_Pos())
}

func (s *Screen) showMessageMenu(b *bubble) {
	if b == nil {
		return
	}
	msgID := b.message.ID
	msg := b.message
	media := b.media
	chatJID := s.chat.JID

	menu := qt.NewQMenu(s.root)
	defer menu.DeleteLater()

	if msg.Kind == "system" {
		if text := msg.Content(); text != "" {
			copyAction := menu.AddActionWithText("Copiar texto")
			copyAction.OnTriggered(func() {
				qt.QGuiApplication_Clipboard().SetText(text)
				s.showToast("Texto copiado")
			})
		}
		delLocal := menu.AddActionWithText("Apagar para mim")
		delLocal.OnTriggered(func() {
			if s.chat.JID == chatJID {
				s.deleteLocal(chatJID, msgID)
			}
		})
		menu.ExecWithPos(qt.QCursor_Pos())
		return
	}

	if !msg.Revoked {
		reply := menu.AddActionWithText("Responder")
		reply.OnTriggered(func() {
			if s.chat.JID == chatJID {
				s.setReply(msg)
			}
		})

		reactAction := menu.AddActionWithText("Reagir…")
		reactAction.OnTriggered(func() {
			if cur := s.bubbles[msgID]; cur != nil && s.chat.JID == chatJID {
				s.showReactionBar(cur)
			}
		})

		if msg.Content() != "" || (media.Downloaded && media.Path != "") {
			forward := menu.AddActionWithText("Encaminhar…")
			forward.OnTriggered(func() { s.forwardMessage(msg, media) })
		}
	}

	if msg.FromMe && msg.Kind == "text" && !msg.Revoked {
		edit := menu.AddActionWithText("Editar")
		edit.OnTriggered(func() {
			if s.chat.JID == chatJID {
				s.setEdit(msg)
			}
		})
	}

	if !msg.Revoked && isMediaKind(msg.Kind) {
		if media.Downloaded && media.Path != "" {
			if msg.Kind == "image" || msg.Kind == "sticker" {
				copyImg := menu.AddActionWithText("Copiar imagem")
				copyImg.OnTriggered(func() {
					if err := mediaview.CopyImage(media.Path); err != nil {
						s.setNotice("Falha ao copiar imagem: " + err.Error())
						return
					}
					s.showToast("Imagem copiada")
				})
			}
			saveAs := menu.AddActionWithText("Salvar como…")
			saveAs.OnTriggered(func() {
				saved, err := mediaview.SaveAs(s.root, media.Path, suggestedMediaFilename(msg, media))
				if err != nil {
					s.setNotice("Falha ao salvar: " + err.Error())
					return
				}
				if saved {
					s.showToast("Arquivo salvo")
				}
			})
		} else {
			dl := menu.AddActionWithText(downloadLabel(media, msg.Kind))
			dl.OnTriggered(func() {
				if cur := s.bubbles[msgID]; cur != nil && s.chat.JID == chatJID {
					s.downloadMedia(cur, false, false)
				}
			})
		}
	}

	if msg.Content() != "" && !msg.Revoked {
		copyAction := menu.AddActionWithText("Copiar texto")
		copyAction.OnTriggered(func() {
			text := msg.Content()
			if s.mgr != nil {
				text = s.mgr.ResolveMentionsText(text)
			}
			qt.QGuiApplication_Clipboard().SetText(text)
			s.showToast("Texto copiado")
		})
	}

	if msg.LinkURL != "" && !msg.Revoked {
		copyLink := menu.AddActionWithText("Copiar link")
		copyLink.OnTriggered(func() {
			qt.QGuiApplication_Clipboard().SetText(msg.LinkURL)
			s.showToast("Link copiado")
		})
	}

	starLabel := "Favoritar mensagem"
	if msg.Starred {
		starLabel = "Desfavoritar mensagem"
	}
	star := menu.AddActionWithText(starLabel)
	star.OnTriggered(func() {
		if cur := s.bubbles[msgID]; cur != nil && s.chat.JID == chatJID {
			s.toggleStar(cur)
		}
	})

	if msg.Kind == "sticker" && !msg.Revoked {
		fav := menu.AddActionWithText("Salvar nas figurinhas favoritas")
		fav.OnTriggered(func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
				defer cancel()
				if err := s.mgr.FavoriteSticker(ctx, msgID, true); err != nil {
					mainthread.Start(func() {
						if s.chat.JID == chatJID {
							s.setNotice("Falha ao favoritar: " + err.Error())
						}
					})
					return
				}
				mainthread.Start(func() { s.showToast("Figurinha favoritada") })
			}()
		})
	}

	menu.AddSeparator()

	selectAction := menu.AddActionWithText("Selecionar mensagens")
	selectAction.OnTriggered(func() {
		if cur := s.bubbles[msgID]; cur != nil && s.chat.JID == chatJID {
			s.enterSelectMode(cur)
		}
	})

	info := menu.AddActionWithText("Informações da mensagem")
	info.OnTriggered(func() {
		if cur := s.bubbles[msgID]; cur != nil && s.chat.JID == chatJID {
			s.showMessageInfo(cur)
		}
	})

	menu.AddSeparator()
	delLocal := menu.AddActionWithText("Apagar para mim")
	delLocal.OnTriggered(func() {
		if s.chat.JID == chatJID {
			s.deleteLocal(chatJID, msgID)
		}
	})

	if msg.FromMe && !msg.Revoked {
		del := menu.AddActionWithText("Apagar para todos")
		del.OnTriggered(func() {
			if s.chat.JID == chatJID {
				s.revoke(chatJID, msgID)
			}
		})
	}

	menu.ExecWithPos(qt.QCursor_Pos())
}

func (s *Screen) deleteLocal(chatJID, msgID string) {
	if !modal.Ask(s.root, modal.Confirm{
		Title:   "Apagar para mim",
		Message: "Remover esta mensagem do histórico local neste dispositivo?",
		Confirm: "Apagar",
		Danger:  true,
	}) {
		return
	}
	go func() {
		if err := s.mgr.DeleteMessageLocal(chatJID, msgID); err != nil {
			mainthread.Start(func() {
				if s.chat.JID == chatJID {
					s.setNotice("Falha ao apagar: " + err.Error())
				}
			})
			return
		}
		mainthread.Start(func() {
			if s.chat.JID == chatJID {
				s.removeBubble(msgID)
				s.showToast("Mensagem apagada")
			}
		})
	}()
}

func isMediaKind(kind string) bool {
	switch kind {
	case "image", "sticker", "video", "audio", "voice", "document":
		return true
	}
	return false
}

func suggestedMediaFilename(msg store.Message, media store.Media) string {
	if name := strings.TrimSpace(media.FileName); name != "" {
		return name
	}
	ext := strings.ToLower(filepath.Ext(media.Path))
	if ext == "" {
		switch msg.Kind {
		case "image":
			ext = ".jpg"
		case "sticker":
			ext = ".webp"
		case "video":
			ext = ".mp4"
		case "audio", "voice":
			ext = ".ogg"
		default:
			ext = ".bin"
		}
	}
	stamp := time.Now().Format("20060102-150405")
	if msg.Timestamp > 0 {
		stamp = time.UnixMilli(msg.Timestamp).Format("20060102-150405")
	}
	prefix := "zapgo-" + msg.Kind
	if msg.Kind == "" {
		prefix = "zapgo-midia"
	}
	return prefix + "-" + stamp + ext
}

// showMessageInfo mostra quem recebeu/leu a mensagem e quando.
func (s *Screen) showMessageInfo(b *bubble) {
	if b == nil || b.message.ID == "" {
		return
	}
	t := theme.Current()

	snippet := store.PlainText(b.message.Content())
	if runes := []rune(strings.ReplaceAll(snippet, "\n", " ")); len(runes) > 140 {
		snippet = string(runes[:140]) + "…"
	}
	if strings.TrimSpace(snippet) == "" {
		snippet = "Mensagem sem texto"
	}

	sentAt := time.UnixMilli(b.message.Timestamp).Format("02/01/2006 às 15:04")
	shell := modal.NewShell(s.root, "Informações da mensagem", "Enviada em "+sentAt)
	defer shell.DeleteLater()
	shell.SetMinimumWidth(460)
	shell.Resize(480, 600)

	snippetLabel := qt.NewQLabel3(snippet)
	snippetLabel.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	snippetLabel.SetWordWrap(true)
	shell.Add(snippetLabel.QWidget)

	content := qt.NewQVBoxLayout2()
	content.SetContentsMargins(0, 2, 0, 0)
	content.SetSpacing(8)

	receipts, _ := s.mgr.Receipts(b.message.ID)
	byType := map[string][]store.Receipt{}
	for _, receipt := range receipts {
		if receipt.Type == "" {
			continue
		}
		byType[receipt.Type] = append(byType[receipt.Type], receipt)
	}

	labels := map[string]string{
		"delivered": "Entregue",
		"read":      "Lida",
		"played":    "Ouvida",
	}

	shown := false
	for _, category := range []string{"delivered", "read", "played"} {
		list := byType[category]
		if len(list) == 0 {
			continue
		}
		shown = true
		content.AddWidget(modal.Section(fmt.Sprintf("%s (%d)", labels[category], len(list))).QWidget)

		for _, receipt := range list {
			name := cleanSenderName(s.mgr.SenderDisplayName(receipt.JID))
			if name == "" {
				if user := jidUser(receipt.JID); user != "" {
					name = "~" + user
				} else {
					name = receipt.JID
				}
			}
			content.AddWidget(modal.Row(modal.RowOptions{
				AvatarPath: s.mgr.CachedAvatarPath(receipt.JID),
				Badge:      name,
				BadgeColor: theme.AvatarColor(t, receipt.JID),
				Title:      name,
				Caption:    time.UnixMilli(receipt.Timestamp).Format("15:04"),
			}))
		}
	}

	if !shown {
		hint := "Ainda sem confirmações de entrega ou leitura."
		if !b.message.FromMe {
			hint = "Mensagem recebida."
		}
		content.AddWidget(modal.Hint(hint).QWidget)
	}

	if summary := reactionSummary(b.reactions); summary != "" {
		content.AddWidget(modal.Section("Reações").QWidget)
		reactions := qt.NewQLabel3(summary)
		reactions.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
		reactions.SetWordWrap(true)
		content.AddWidget(reactions.QWidget)
	}

	content.AddStretch()

	scroll := qt.NewQScrollArea2()
	scroll.SetWidgetResizable(true)
	scroll.SetFrameShape(qt.QFrame__NoFrame)
	scroll.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	scrollBody := qt.NewQWidget2()
	scrollBody.SetLayout(content.QLayout)
	scroll.SetWidget(scrollBody)
	scroll.SetStyleSheet("QScrollArea{background:transparent;border:none;}")

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { shell.Accept() })

	shell.AddExpanding(scroll.QWidget)
	shell.Footer(closeBtn)
	shell.Exec()
}

func (s *Screen) showReactionBar(b *bubble) {
	if b == nil || s.page == nil {
		return
	}
	chatJID := s.chat.JID
	msgID := b.message.ID
	s.closeSharePanel()
	gen := s.shareGen

	overlay := qt.NewQWidget(s.page.QWidget)
	overlay.SetObjectName(*qt.NewQAnyStringView3("reactionOverlay"))
	overlay.SetAttribute(qt.WA_StyledBackground)
	overlay.SetGeometry(0, 0, s.page.Width(), s.page.Height())
	overlay.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		s.closeSharePanelAnimated()
	})
	overlay.SetFocusPolicy(qt.StrongFocus)
	overlay.OnKeyPressEvent(func(super func(event *qt.QKeyEvent), event *qt.QKeyEvent) {
		if qt.Key(event.Key()) == qt.Key_Escape {
			s.closeSharePanelAnimated()
			return
		}
		super(event)
	})
	overlay.Show()
	overlay.Raise()
	overlay.SetFocus()
	s.shareOverlay = overlay

	panel := qt.NewQFrame(s.page.QWidget)
	panel.SetObjectName(*qt.NewQAnyStringView3("reactionPanel"))
	panel.SetAttribute(qt.WA_StyledBackground)
	s.sharePanel = panel
	s.shareIsReaction = true
	s.reactionBubbleID = msgID

	row := qt.NewQHBoxLayout2()
	row.SetContentsMargins(8, 5, 8, 5)
	row.SetSpacing(2)
	for _, emoji := range []string{"👍", "❤️", "😂", "😮", "😢", "🙏", "🔥", "👏"} {
		value := emoji
		btn := qt.NewQToolButton2()
		btn.SetText(value)
		btn.SetFixedSize2(40, 40)
		cur := qt.NewQCursor2(qt.PointingHandCursor)
		btn.SetCursor(cur)
		cur.Delete()
		btn.OnClicked(func() {
			if gen != s.shareGen {
				return
			}
			s.closeSharePanel()
			s.react(chatJID, msgID, value)
		})
		row.AddWidget(btn.QWidget)
	}
	panel.SetLayout(row.QLayout)
	panel.AdjustSize()
	panel.Show()

	s.placeSharePanel()
	anim.SlideIn(panel.QWidget, 0, 8, anim.Fast)
}

func (s *Screen) react(chatJID, messageID, emoji string) {
	if chatJID == "" || messageID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.mgr.SendReaction(ctx, chatJID, messageID, emoji); err != nil {
			mainthread.Start(func() {
				if s.chat.JID == chatJID {
					s.setNotice("Falha ao reagir: " + err.Error())
				}
			})
		}
	}()
}

func (s *Screen) revoke(chatJID, messageID string) {
	if chatJID == "" || messageID == "" {
		return
	}
	res := modal.Ask(s.root, modal.Confirm{
		Title:   "Apagar mensagem",
		Message: "Apagar esta mensagem para todos? Essa ação não pode ser desfeita.",
		Confirm: "Apagar",
		Danger:  true,
	})
	if !res {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.mgr.RevokeMessage(ctx, chatJID, messageID); err != nil {
			mainthread.Start(func() {
				if s.chat.JID == chatJID {
					s.setNotice("Falha ao apagar: " + err.Error())
				}
			})
		}
	}()
}

func (s *Screen) toggleStar(b *bubble) {
	starred := !b.message.Starred
	if err := s.mgr.StarMessage(b.message.ID, starred); err != nil {
		s.setNotice("Falha ao favoritar: " + err.Error())
		return
	}
	b.message.Starred = starred
	b.rebuild(s)
}

func (s *Screen) pickForwardTarget(title, subtitle string) (string, bool) {
	chats, err := s.mgr.Chats(100)
	if err != nil || len(chats) == 0 {
		return "", false
	}

	shell := modal.NewShell(s.root, title, subtitle)
	defer shell.DeleteLater()
	shell.SetMinimumWidth(460)
	shell.Resize(480, 560)

	search := qt.NewQLineEdit2()
	search.SetPlaceholderText("Buscar conversa…")
	search.SetClearButtonEnabled(true)

	list := modal.List()
	type forwardRow struct {
		item *qt.QListWidgetItem
		text string
	}
	rows := make([]forwardRow, 0, len(chats))
	t := theme.Current()
	for _, chat := range chats {
		preview := store.PlainText(chat.Preview)
		preview = strings.ReplaceAll(preview, "\n", " ")
		if strings.TrimSpace(preview) == "" {
			preview = "Sem mensagens ainda"
		}
		row := modal.Row(modal.RowOptions{
			AvatarPath: chat.AvatarPath,
			Badge:      chat.DisplayName(),
			BadgeColor: theme.AvatarColor(t, chat.JID),
			Title:      chat.DisplayName(),
			Subtitle:   preview,
		})
		item := modal.AddRow(list, row)
		v := qt.NewQVariant11(chat.JID)
		item.SetData(256, v)
		v.Delete()
		rows = append(rows, forwardRow{
			item: item,
			text: foldDiacritics(chat.DisplayName() + " " + preview),
		})
	}
	search.OnTextChanged(func(text string) {
		filter := foldDiacritics(strings.TrimSpace(text))
		for _, entry := range rows {
			entry.item.SetHidden(filter != "" && !strings.Contains(entry.text, filter))
		}
	})

	forwardBtn := modal.Primary("Encaminhar")
	forwardBtn.SetEnabled(false)

	targetJID := ""
	choose := func(item *qt.QListWidgetItem) {
		if item == nil {
			return
		}
		v := item.Data(256)
		if v == nil {
			return
		}
		targetJID = v.ToString()
		if targetJID != "" {
			shell.Accept()
		}
	}
	list.OnItemActivated(choose)
	list.OnItemSelectionChanged(func() {
		forwardBtn.SetEnabled(list.CurrentItem() != nil)
	})
	forwardBtn.SetDefault(true)

	cancelBtn := modal.Secondary("Cancelar")
	cancelBtn.OnClicked(func() { shell.Reject() })
	forwardBtn.OnClicked(func() { choose(list.CurrentItem()) })
	shell.Add(search.QWidget)
	shell.AddExpanding(list.QWidget)
	shell.Footer(cancelBtn, forwardBtn)
	search.SetFocus()
	if shell.Exec() != int(qt.QDialog__Accepted) || targetJID == "" {
		return "", false
	}
	return targetJID, true
}

func (s *Screen) forwardMessage(m store.Message, media store.Media) {
	targetJID, ok := s.pickForwardTarget("Encaminhar mensagem", "Escolha a conversa que vai receber a mensagem.")
	if !ok || targetJID == "" {
		return
	}
	originJID := s.chat.JID

	isMedia := false
	switch m.Kind {
	case "image", "video", "audio", "voice", "document", "sticker":
		isMedia = media.Downloaded && media.Path != ""
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var err error
		if isMedia {
			_, err = s.mgr.SendMedia(ctx, targetJID, media.Path, m.Caption, m.Kind == "voice")
		} else {
			_, err = s.mgr.SendTextQuoted(ctx, targetJID, m.Content(), "")
		}
		if err != nil {
			mainthread.Start(func() {
				if s.chat.JID == originJID {
					s.setNotice("Falha ao encaminhar: " + err.Error())
				}
			})
			return
		}
		mainthread.Start(func() { s.showToast("Mensagem encaminhada") })
	}()
}

// showPollDialog cria uma enquete.
func (s *Screen) showPollDialog() {
	if s.chat.JID == "" || !s.connected {
		return
	}
	shell := modal.NewShell(s.root, "Nova enquete", "Pergunte algo e ofereça de 2 a 12 opções de resposta.")
	defer shell.DeleteLater()
	shell.SetMinimumWidth(480)

	question := qt.NewQLineEdit2()
	question.SetPlaceholderText("Pergunta")
	question.SetMaxLength(255)

	options := qt.NewQPlainTextEdit2()
	options.SetPlaceholderText("Uma opção por linha")
	options.SetFixedHeight(170)

	allowMultiple := qt.NewQCheckBox3("Permitir múltiplas respostas")

	errLabel := qt.NewQLabel3("")
	errLabel.SetObjectName(*qt.NewQAnyStringView3("error"))
	errLabel.SetWordWrap(true)
	errLabel.SetVisible(false)

	shell.Add(modal.Field("Pergunta").QWidget)
	shell.Add(question.QWidget)
	shell.Add(modal.Field("Opções").QWidget)
	shell.Add(options.QWidget)
	shell.Add(modal.Hint("Uma opção por linha. Mínimo 2, máximo 12.").QWidget)
	shell.Add(allowMultiple.QWidget)
	shell.Add(errLabel.QWidget)

	cancel := modal.Secondary("Cancelar")
	send := modal.Primary("Criar enquete")
	send.SetDefault(true)
	cancel.OnClicked(func() { shell.Reject() })

	send.OnClicked(func() {
		text := strings.TrimSpace(question.Text())
		var list []string
		for _, line := range strings.Split(options.ToPlainText(), "\n") {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				list = append(list, trimmed)
			}
		}
		if text == "" {
			errLabel.SetText("Escreva a pergunta da enquete.")
			errLabel.SetVisible(true)
			question.SetFocus()
			return
		}
		if len(list) < 2 {
			errLabel.SetText("Informe pelo menos 2 opções.")
			errLabel.SetVisible(true)
			options.SetFocus()
			return
		}
		if len(list) > 12 {
			list = list[:12]
		}
		errLabel.SetVisible(false)
		selectable := 1
		if allowMultiple.IsChecked() {
			selectable = len(list)
		}
		shell.Accept()

		chatJID := s.chat.JID
		s.setNotice("Enviando enquete…")
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			if _, err := s.mgr.CreatePoll(ctx, chatJID, text, list, selectable); err != nil {
				mainthread.Start(func() {
					if s.chat.JID == chatJID {
						s.setNotice("Falha ao criar enquete: " + err.Error())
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
	})

	shell.Footer(cancel, send)
	question.SetFocus()
	shell.Exec()
}
