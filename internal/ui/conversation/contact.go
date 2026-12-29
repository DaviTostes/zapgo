package conversation

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

type contactEntry struct {
	Name  string
	Phone string
}

// parseContactEntries extrai nome(s) e telefone(s) do texto salvo nas mensagens
// de contato (tanto contato único quanto lista de contatos).
func parseContactEntries(raw string) ([]contactEntry, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []contactEntry{{Name: "Contato compartilhado"}}, ""
	}
	lines := strings.Split(trimmed, "\n")
	cleanLines := make([]string, 0, len(lines))
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" {
			cleanLines = append(cleanLines, t)
		}
	}
	if len(cleanLines) == 0 {
		return []contactEntry{{Name: "Contato compartilhado"}}, ""
	}

	// Lista de contatos (ContactsArrayMessage):
	// "👥 Contatos (N)\n• Nome (+55 ...)\n… e mais M"
	if strings.HasPrefix(cleanLines[0], "👥") {
		var entries []contactEntry
		var extra string
		for _, line := range cleanLines[1:] {
			if strings.HasPrefix(line, "…") {
				extra = line
				continue
			}
			item := strings.TrimSpace(strings.TrimPrefix(line, "•"))
			if item == "" {
				continue
			}
			entry := parseBulletContact(item)
			if entry.Name != "" || entry.Phone != "" {
				entries = append(entries, entry)
			}
		}
		if len(entries) > 0 {
			return entries, extra
		}
		fallback := strings.TrimSpace(strings.TrimPrefix(cleanLines[0], "👥"))
		if fallback == "" {
			fallback = "Contatos compartilhados"
		}
		return []contactEntry{{Name: fallback}}, extra
	}

	// Contato único (ContactMessage): "👤 Nome\n+55 22 99940-9935"
	first := strings.TrimSpace(strings.TrimPrefix(cleanLines[0], "👤"))
	if first == "" {
		first = "Contato"
	}
	phone := ""
	if len(cleanLines) > 1 {
		phone = cleanLines[1]
	} else if looksLikePhone(first) {
		phone = first
	}
	return []contactEntry{{Name: first, Phone: phone}}, ""
}

func parseBulletContact(item string) contactEntry {
	if open := strings.LastIndexByte(item, '('); open > 0 && strings.HasSuffix(item, ")") {
		inside := strings.TrimSpace(item[open+1 : len(item)-1])
		before := strings.TrimSpace(item[:open])
		if before != "" && looksLikePhone(inside) {
			return contactEntry{Name: before, Phone: inside}
		}
	}
	if looksLikePhone(item) {
		return contactEntry{Name: item, Phone: item}
	}
	return contactEntry{Name: item}
}

func looksLikePhone(s string) bool {
	digits := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+' || r == '-' || r == ' ' || r == '(' || r == ')' || r == '.' || r == '\u00a0':
		default:
			return false
		}
	}
	return digits >= 7
}

func (s *Screen) buildContactCard(b *bubble) *qt.QFrame {
	entries, extra := parseContactEntries(b.message.Text)
	if len(entries) == 0 {
		return nil
	}

	frame := qt.NewQFrame2()
	frame.SetObjectName(*qt.NewQAnyStringView3("contactCard"))
	frame.SetAttribute(qt.WA_StyledBackground)
	s.bindBubbleClickWidget(frame, b, nil)
	frame.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		s.showMessageMenu(b)
	})

	outer := qt.NewQVBoxLayout2()
	outer.SetContentsMargins(0, 0, 0, 0)
	outer.SetSpacing(0)

	if len(entries) == 1 {
		s.populateSingleContactCard(outer, b, entries[0])
	} else {
		s.populateMultiContactCard(outer, b, entries, extra)
	}

	frame.SetLayout(outer.QLayout)
	return frame
}

func (s *Screen) makeContactAvatar(entry contactEntry, size int) *qt.QLabel {
	avatar := qt.NewQLabel3("")
	avatar.SetFixedSize2(size, size)
	avatar.SetAlignment(qt.AlignCenter)
	avatar.SetAttribute(qt.WA_TransparentForMouseEvents)

	var avatarPath string
	if entry.Phone != "" && s.mgr != nil {
		avatarPath = s.mgr.ContactAvatarForPhone(entry.Phone)
	}
	if avatarPath != "" {
		if pix := avatars.Rounded(avatarPath, size); pix != nil {
			avatar.SetPixmap(pix)
			avatar.SetStyleSheet("background:transparent;border:none;")
			return avatar
		}
	}

	seed := entry.Phone
	if seed == "" {
		seed = entry.Name
	}
	fontSize := 15
	if size <= 36 {
		fontSize = 12
	}
	avatar.SetText(modal.Initials(entry.Name))
	avatar.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:%dpx;color:#ffffff;font-weight:700;font-size:%dpx;border:none;",
		avatarColor(theme.Current(), seed), size/2, fontSize,
	))
	return avatar
}

func (s *Screen) populateSingleContactCard(outer *qt.QVBoxLayout, b *bubble, entry contactEntry) {
	header := qt.NewQWidget2()
	header.SetAttribute(qt.WA_TransparentForMouseEvents)
	header.SetStyleSheet("background:transparent;")
	hRow := qt.NewQHBoxLayout2()
	hRow.SetContentsMargins(12, 11, 12, 10)
	hRow.SetSpacing(10)

	avatar := s.makeContactAvatar(entry, 44)
	hRow.AddWidget3(avatar.QWidget, 0, qt.AlignVCenter)

	info := qt.NewQVBoxLayout2()
	info.SetContentsMargins(0, 0, 0, 0)
	info.SetSpacing(2)

	nameLbl := qt.NewQLabel3(elideText(entry.Name, 44))
	nameLbl.SetObjectName(*qt.NewQAnyStringView3("contactName"))
	nameLbl.SetWordWrap(true)
	nameLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
	info.AddWidget(nameLbl.QWidget)

	sub := entry.Phone
	if sub == "" || sub == entry.Name {
		sub = "Contato"
	}
	phoneLbl := qt.NewQLabel3(sub)
	phoneLbl.SetObjectName(*qt.NewQAnyStringView3("contactPhone"))
	phoneLbl.SetWordWrap(false)
	phoneLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
	info.AddWidget(phoneLbl.QWidget)

	hRow.AddLayout2(info.QLayout, 1)
	header.SetLayout(hRow.QLayout)
	outer.AddWidget(header)

	hasPhone := looksLikePhone(entry.Phone)

	div := qt.NewQFrame2()
	div.SetObjectName(*qt.NewQAnyStringView3("contactDivider"))
	div.SetAttribute(qt.WA_TransparentForMouseEvents)
	outer.AddWidget(div.QWidget)

	actions := qt.NewQWidget2()
	actions.SetStyleSheet("background:transparent;")
	aRow := qt.NewQHBoxLayout2()
	aRow.SetContentsMargins(6, 4, 6, 4)
	aRow.SetSpacing(4)

	if hasPhone {
		chatBtn := qt.NewQPushButton3("Conversar")
		chatBtn.SetObjectName(*qt.NewQAnyStringView3("contactActionPrimary"))
		chatBtn.SetFixedHeight(32)
		cur := qt.NewQCursor2(qt.PointingHandCursor)
		chatBtn.SetCursor(cur)
		cur.Delete()
		chatBtn.SetToolTip("Abrir conversa com " + entry.Name)
		s.wireOpenContactButton(chatBtn, b, entry, "Conversar")
		aRow.AddWidget2(chatBtn.QWidget, 1)

		vdiv := qt.NewQFrame2()
		vdiv.SetObjectName(*qt.NewQAnyStringView3("contactVDivider"))
		vdiv.SetFixedHeight(18)
		vdiv.SetAttribute(qt.WA_TransparentForMouseEvents)
		aRow.AddWidget3(vdiv.QWidget, 0, qt.AlignVCenter)
	}

	copyLabel := "Copiar"
	copyValue := entry.Phone
	copyToast := "Número copiado"
	if !hasPhone {
		copyLabel = "Copiar nome"
		copyValue = entry.Name
		copyToast = "Contato copiado"
	}
	copyBtn := qt.NewQPushButton3(copyLabel)
	copyBtn.SetObjectName(*qt.NewQAnyStringView3("contactActionBtn"))
	copyBtn.SetFixedHeight(32)
	cur := qt.NewQCursor2(qt.PointingHandCursor)
	copyBtn.SetCursor(cur)
	cur.Delete()
	copyBtn.SetToolTip("Copiar " + copyValue)
	copyBtn.OnClicked(func() {
		if s.selectMode {
			s.toggleBubbleSelection(b)
			return
		}
		qt.QGuiApplication_Clipboard().SetText(copyValue)
		s.showToast(copyToast)
	})
	aRow.AddWidget2(copyBtn.QWidget, 1)

	actions.SetLayout(aRow.QLayout)
	outer.AddWidget(actions)
}

func (s *Screen) populateMultiContactCard(outer *qt.QVBoxLayout, b *bubble, entries []contactEntry, extra string) {
	headerLbl := qt.NewQLabel3(fmt.Sprintf("Contatos (%d)", len(entries)))
	headerLbl.SetObjectName(*qt.NewQAnyStringView3("contactSection"))
	headerLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
	headerWrap := qt.NewQWidget2()
	headerWrap.SetAttribute(qt.WA_TransparentForMouseEvents)
	headerWrap.SetStyleSheet("background:transparent;")
	hl := qt.NewQHBoxLayout2()
	hl.SetContentsMargins(12, 9, 12, 6)
	hl.AddWidget(headerLbl.QWidget)
	hl.AddStretch()
	headerWrap.SetLayout(hl.QLayout)
	outer.AddWidget(headerWrap)

	for i, entry := range entries {
		if i > 0 {
			div := qt.NewQFrame2()
			div.SetObjectName(*qt.NewQAnyStringView3("contactDivider"))
			div.SetAttribute(qt.WA_TransparentForMouseEvents)
			outer.AddWidget(div.QWidget)
		}

		rowWidget := qt.NewQWidget2()
		rowWidget.SetStyleSheet("background:transparent;")
		entryBox := qt.NewQVBoxLayout2()
		entryBox.SetContentsMargins(10, 8, 10, 6)
		entryBox.SetSpacing(4)

		topRow := qt.NewQHBoxLayout2()
		topRow.SetContentsMargins(0, 0, 0, 0)
		topRow.SetSpacing(9)

		avatar := s.makeContactAvatar(entry, 36)
		topRow.AddWidget3(avatar.QWidget, 0, qt.AlignVCenter)

		info := qt.NewQVBoxLayout2()
		info.SetContentsMargins(0, 0, 0, 0)
		info.SetSpacing(1)

		nameLbl := qt.NewQLabel3(elideText(entry.Name, 34))
		nameLbl.SetObjectName(*qt.NewQAnyStringView3("contactName"))
		nameLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
		info.AddWidget(nameLbl.QWidget)

		if entry.Phone != "" && entry.Phone != entry.Name {
			phoneLbl := qt.NewQLabel3(entry.Phone)
			phoneLbl.SetObjectName(*qt.NewQAnyStringView3("contactPhone"))
			phoneLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
			info.AddWidget(phoneLbl.QWidget)
		}
		topRow.AddLayout2(info.QLayout, 1)
		entryBox.AddLayout(topRow.QLayout)

		if looksLikePhone(entry.Phone) {
			actRow := qt.NewQHBoxLayout2()
			actRow.SetContentsMargins(0, 2, 0, 0)
			actRow.SetSpacing(4)

			chatBtn := qt.NewQPushButton3("Conversar")
			chatBtn.SetObjectName(*qt.NewQAnyStringView3("contactActionPrimary"))
			chatBtn.SetFixedHeight(28)
			cur := qt.NewQCursor2(qt.PointingHandCursor)
			chatBtn.SetCursor(cur)
			cur.Delete()
			chatBtn.SetToolTip("Abrir conversa com " + entry.Name)
			s.wireOpenContactButton(chatBtn, b, entry, "Conversar")
			actRow.AddWidget2(chatBtn.QWidget, 1)

			vdiv := qt.NewQFrame2()
			vdiv.SetObjectName(*qt.NewQAnyStringView3("contactVDivider"))
			vdiv.SetFixedHeight(16)
			vdiv.SetAttribute(qt.WA_TransparentForMouseEvents)
			actRow.AddWidget3(vdiv.QWidget, 0, qt.AlignVCenter)

			copyVal := entry.Phone
			copyBtn := qt.NewQPushButton3("Copiar")
			copyBtn.SetObjectName(*qt.NewQAnyStringView3("contactActionBtn"))
			copyBtn.SetFixedHeight(28)
			cur2 := qt.NewQCursor2(qt.PointingHandCursor)
			copyBtn.SetCursor(cur2)
			cur2.Delete()
			copyBtn.SetToolTip("Copiar " + copyVal)
			copyBtn.OnClicked(func() {
				if s.selectMode {
					s.toggleBubbleSelection(b)
					return
				}
				qt.QGuiApplication_Clipboard().SetText(copyVal)
				s.showToast("Número copiado")
			})
			actRow.AddWidget2(copyBtn.QWidget, 1)
			entryBox.AddLayout(actRow.QLayout)
		}

		rowWidget.SetLayout(entryBox.QLayout)
		outer.AddWidget(rowWidget)
	}

	if extra != "" {
		extraLbl := qt.NewQLabel3(extra)
		extraLbl.SetObjectName(*qt.NewQAnyStringView3("contactPhone"))
		extraLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
		extraWrap := qt.NewQWidget2()
		extraWrap.SetAttribute(qt.WA_TransparentForMouseEvents)
		extraWrap.SetStyleSheet("background:transparent;")
		el := qt.NewQHBoxLayout2()
		el.SetContentsMargins(12, 2, 12, 8)
		el.AddWidget(extraLbl.QWidget)
		el.AddStretch()
		extraWrap.SetLayout(el.QLayout)
		outer.AddWidget(extraWrap)
	}
}

func (s *Screen) wireOpenContactButton(btn *qt.QPushButton, b *bubble, entry contactEntry, idleLabel string) {
	msgID := b.message.ID
	btn.OnClicked(func() {
		if s.selectMode {
			s.toggleBubbleSelection(b)
			return
		}
		if s.mgr == nil || entry.Phone == "" {
			return
		}
		btn.SetEnabled(false)
		btn.SetText("Abrindo…")
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			chat, onWA, err := s.mgr.ResolvePhoneChat(ctx, entry.Phone, entry.Name)
			mainthread.Start(func() {
				if s.bubbles[msgID] == b {
					btn.SetEnabled(true)
					btn.SetText(idleLabel)
				}
				if err != nil {
					s.setNotice("Falha ao abrir contato: " + err.Error())
					return
				}
				if !onWA {
					s.showToast("Número não está no WhatsApp")
					return
				}
				if s.onOpenChat != nil {
					s.onOpenChat(chat)
					return
				}
				s.Open(chat)
			})
		}()
	})
}
