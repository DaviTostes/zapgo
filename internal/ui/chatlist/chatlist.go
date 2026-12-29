// Package chatlist monta a barra lateral com busca, filtros e lista de conversas.
package chatlist

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	"github.com/davitostes/zapgo/internal/wa"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

// Cache de pixmaps dos tiques em memória para evitar recarregar/escalar do disco.
var (
	tickMu       sync.Mutex
	tickPixCache = map[string]*qt.QPixmap{}
)

func tickPixmap(doubled bool, color string) *qt.QPixmap {
	key := fmt.Sprintf("%t|%s", doubled, color)
	tickMu.Lock()
	if cached, ok := tickPixCache[key]; ok {
		tickMu.Unlock()
		return cached
	}
	tickMu.Unlock()

	path := icons.TickImage(doubled, false, color)
	if path == "" {
		return nil
	}
	pixmap := qt.NewQPixmap4(path)
	if pixmap.IsNull() {
		pixmap.Delete()
		return nil
	}
	scaled := pixmap.Scaled3(18, 12, qt.KeepAspectRatio, qt.SmoothTransformation)
	pixmap.Delete()

	tickMu.Lock()
	if len(tickPixCache) > 128 {
		clear(tickPixCache)
	}
	tickPixCache[key] = scaled
	tickMu.Unlock()
	return scaled
}

func repolish(w *qt.QWidget) {
	if style := w.Style(); style != nil {
		style.Unpolish(w)
		style.Polish(w)
	}
}

const rowHeight = 72

// metaColumnWidth reserva a coluna de hora/badge. Sem largura fixa, conversas
// com horas longas ou muitos não lidos empurram a prévia para a esquerda.
const metaColumnWidth = 58

// unreadBadgeText limita o contador para o badge não crescer sem controle.
func unreadBadgeText(count int) string {
	if count > 99 {
		return "99+"
	}
	return fmt.Sprintf("%d", count)
}

// Screen é a barra lateral.
type Screen struct {
	root     *qt.QWidget
	search   *qt.QLineEdit
	list     *qt.QListWidget
	empty    *qt.QLabel
	sync     *qt.QLabel
	compose  *qt.QToolButton
	settings *qt.QToolButton
	markAll  *qt.QToolButton
	more     *qt.QToolButton
	chips    [4]*qt.QPushButton

	accountPhone  string
	mgr           *wa.Manager
	onOpen        func(store.Chat)
	onUnlink      func()
	onSearch      func()
	onStarred     func()
	onNewChat     func()
	onNewGroup    func()
	onCalls       func()
	onBackup      func()
	onSettings    func()
	onCleared     func(store.Chat)
	onMarkAllRead func()

	chats          []store.Chat
	rows           map[string]*rowWidget
	selected       string
	rebuilding     bool
	filter         int
	hideTimer      *qt.QTimer
	refreshTimer   *qt.QTimer
	reorderTimer   *qt.QTimer
	materialTimer  *qt.QTimer
	searchTimer    *qt.QTimer
	typingAnim     *qt.QTimer
	typingPhase    int
	entrance       bool
	syncGen        int
	emptyShown     bool
	emptyGen       int
	chipLabels     [4]string
	chipActive     int
	hasUnread      bool
	refreshLoading bool
	refreshQueued  bool
}

// New monta a barra lateral.
func New(mgr *wa.Manager) *Screen {
	s := &Screen{root: qt.NewQWidget2(), mgr: mgr, rows: map[string]*rowWidget{}, entrance: true, chipActive: -1}
	s.root.SetObjectName(*qt.NewQAnyStringView3("sidePanel"))
	s.root.SetAttribute(qt.WA_StyledBackground)

	title := qt.NewQLabel3("Mensagens")
	title.SetObjectName(*qt.NewQAnyStringView3("sideTitle"))

	btnIconSz := qt.NewQSize2(20, 20)
	defer btnIconSz.Delete()
	handCursor := qt.NewQCursor2(qt.PointingHandCursor)
	defer handCursor.Delete()

	s.compose = qt.NewQToolButton2()
	s.compose.SetToolTip("Nova conversa")
	s.compose.SetIconSize(btnIconSz)
	s.compose.SetFixedSize2(34, 34)
	s.compose.SetCursor(handCursor)
	s.compose.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.compose.OnClicked(func() {
		if s.onNewChat != nil {
			s.onNewChat()
		}
	})

	s.settings = qt.NewQToolButton2()
	s.settings.SetToolTip("Aparência e ajustes")
	s.settings.SetIconSize(btnIconSz)
	s.settings.SetFixedSize2(34, 34)
	s.settings.SetCursor(handCursor)
	s.settings.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.settings.OnClicked(func() {
		if s.onSettings != nil {
			s.onSettings()
		}
	})

	s.more = qt.NewQToolButton2()
	s.more.SetToolTip("Mais opções")
	s.more.SetIconSize(btnIconSz)
	s.more.SetFixedSize2(34, 34)
	s.more.SetCursor(handCursor)
	s.more.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.more.OnClicked(func() { s.showSideMenu() })

	s.markAll = qt.NewQToolButton2()
	s.markAll.SetToolTip("Marcar todas como lidas")
	s.markAll.SetIconSize(btnIconSz)
	s.markAll.SetFixedSize2(34, 34)
	s.markAll.SetCursor(handCursor)
	s.markAll.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.markAll.SetVisible(false)
	s.markAll.OnClicked(func() {
		if s.onMarkAllRead != nil {
			s.onMarkAllRead()
		}
	})

	header := qt.NewQHBoxLayout2()
	header.SetContentsMargins(4, 4, 2, 4)
	header.SetSpacing(4)
	header.AddWidget(title.QWidget)
	header.AddStretch()
	header.AddWidget(s.compose.QWidget)
	header.AddWidget(s.settings.QWidget)
	header.AddWidget(s.markAll.QWidget)
	header.AddWidget(s.more.QWidget)

	s.search = qt.NewQLineEdit2()
	s.search.SetPlaceholderText("Buscar conversas…")
	s.search.SetClearButtonEnabled(true)
	s.search.OnTextChanged(func(string) {
		if s.rebuilding {
			return
		}
		if s.searchTimer != nil {
			s.searchTimer.Start(160)
			return
		}
		s.rebuild()
	})
	s.search.OnReturnPressed(func() {
		if s.list.Count() == 0 {
			return
		}
		item := s.list.CurrentItem()
		if item == nil {
			item = s.list.Item(0)
		}
		s.Select(itemJID(item))
		s.list.SetFocus()
	})
	s.search.OnKeyPressEvent(func(super func(event *qt.QKeyEvent), event *qt.QKeyEvent) {
		if qt.Key(event.Key()) == qt.Key_Escape && s.search.Text() != "" {
			s.search.Clear()
			return
		}
		super(event)
	})

	chipsRow := qt.NewQHBoxLayout2()
	chipsRow.SetSpacing(4)
	chipsRow.SetContentsMargins(0, 0, 0, 0)
	chipsHost := qt.NewQWidget2()
	chipsHost.SetLayout(chipsRow.QLayout)

	chipsScroll := qt.NewQScrollArea2()
	chipsScroll.SetWidgetResizable(true)
	chipsScroll.SetFrameShape(qt.QFrame__NoFrame)
	chipsScroll.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	chipsScroll.SetVerticalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	chipsScroll.SetFixedHeight(32)
	chipsScroll.SetWidget(chipsHost)

	for i := 0; i < 4; i++ {
		chip := qt.NewQPushButton3("")
		chip.SetFixedHeight(28)
		chip.SetCursor(handCursor)
		index := i
		chip.OnClicked(func() {
			if s.filter != index {
				anim.Pulse(chip.QWidget, 160)
			}
			s.filter = index
			s.updateChips()
			s.rebuildAnimated()
		})
		s.chips[i] = chip
		chipsRow.AddWidget(chip.QWidget)
	}
	chipsRow.AddStretch()

	s.sync = qt.NewQLabel3("")
	s.sync.SetObjectName(*qt.NewQAnyStringView3("hint"))
	s.sync.SetVisible(false)

	s.list = qt.NewQListWidget2()
	s.list.SetFrameShape(qt.QFrame__NoFrame)
	s.list.SetSpacing(2)
	s.list.SetUniformItemSizes(true)
	s.list.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	s.list.SetVerticalScrollMode(qt.QAbstractItemView__ScrollPerPixel)
	s.list.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	s.list.SetVerticalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	s.list.SetFocusPolicy(qt.NoFocus)
	s.list.OnCurrentItemChanged(func(current, previous *qt.QListWidgetItem) {
		if s.rebuilding || current == nil {
			return
		}
		s.selectChat(itemJID(current))
	})

	s.empty = qt.NewQLabel3("Nenhuma conversa por aqui.\nQuando chegar uma mensagem, ela aparece nesta lista.")
	s.empty.SetParent(s.list.Viewport())
	s.empty.SetObjectName(*qt.NewQAnyStringView3("sideEmpty"))
	s.empty.SetAlignment(qt.AlignCenter)
	s.empty.SetWordWrap(true)
	s.empty.SetAttribute(qt.WA_TransparentForMouseEvents)
	s.empty.SetVisible(false)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(12, 10, 12, 10)
	layout.SetSpacing(10)
	layout.AddLayout(header.QLayout)
	layout.AddWidget(s.search.QWidget)
	layout.AddWidget(chipsScroll.QWidget)
	layout.AddWidget(s.sync.QWidget)
	layout.AddWidget2(s.list.QWidget, 1)
	s.root.SetLayout(layout.QLayout)
	// Largura fixa: a coluna não pode crescer conforme o conteúdo das linhas.
	s.root.SetFixedWidth(400)

	s.refreshTimer = qt.NewQTimer2(s.root.QObject)
	s.refreshTimer.SetSingleShot(true)
	s.refreshTimer.SetInterval(120)
	s.refreshTimer.OnTimeout(func() { s.refreshAsync() })

	s.reorderTimer = qt.NewQTimer2(s.root.QObject)
	s.reorderTimer.SetSingleShot(true)
	s.reorderTimer.SetInterval(500)
	s.reorderTimer.OnTimeout(func() { s.refreshAsync() })

	s.searchTimer = qt.NewQTimer2(s.root.QObject)
	s.searchTimer.SetSingleShot(true)
	s.searchTimer.OnTimeout(func() { s.rebuildAnimated() })

	s.materialTimer = qt.NewQTimer2(s.root.QObject)
	s.materialTimer.SetSingleShot(true)
	s.materialTimer.SetInterval(16)
	s.materialTimer.OnTimeout(func() { s.materializeVisible() })
	s.list.VerticalScrollBar().OnValueChanged(func(int) {
		if s.materialTimer != nil && !s.materialTimer.IsActive() {
			s.materialTimer.Start(16)
		}
	})
	s.list.OnResizeEvent(func(super func(e *qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		if s.materialTimer != nil {
			s.materialTimer.Start(0)
		}
		s.placeEmptyState()
	})

	s.applyIcons()
	for _, button := range []*qt.QToolButton{s.compose, s.settings, s.markAll, s.more} {
		hoverIcon(button)
	}
	s.updateChips()

	return s
}

// Widget devolve o widget raiz.
func (s *Screen) Widget() *qt.QWidget { return s.root }

func (s *Screen) SetOnOpen(fn func(store.Chat))    { s.onOpen = fn }
func (s *Screen) SetOnUnlink(fn func())            { s.onUnlink = fn }
func (s *Screen) SetOnSearch(fn func())            { s.onSearch = fn }
func (s *Screen) SetOnStarred(fn func())           { s.onStarred = fn }
func (s *Screen) SetOnNewChat(fn func())           { s.onNewChat = fn }
func (s *Screen) SetOnNewGroup(fn func())          { s.onNewGroup = fn }
func (s *Screen) SetOnCalls(fn func())             { s.onCalls = fn }
func (s *Screen) SetOnBackup(fn func())            { s.onBackup = fn }
func (s *Screen) SetOnSettings(fn func())          { s.onSettings = fn }
func (s *Screen) SetOnCleared(fn func(store.Chat)) { s.onCleared = fn }
func (s *Screen) SetOnMarkAllRead(fn func())       { s.onMarkAllRead = fn }
func (s *Screen) SetAccount(phone string)          { s.accountPhone = phone }
func (s *Screen) Selected() string                 { return s.selected }

// ShowStatus exibe um aviso curto na linha de status da lista.
func (s *Screen) ShowStatus(text string) { s.SetSync(100, text) }

// ClearSelection desmarca a conversa selecionada (usado ao arquivar ou desconectar).
func (s *Screen) ClearSelection() {
	if s.selected == "" {
		return
	}
	if old := s.rows[s.selected]; old != nil {
		old.SetSelected(false)
	}
	s.selected = ""
	if s.list != nil {
		s.rebuilding = true
		s.list.ClearSelection()
		s.list.SetCurrentItem(nil)
		s.rebuilding = false
	}
}

// SetSearch aplica um texto de busca (usado por testes/preview).
func (s *Screen) SetSearch(text string) {
	if s.search == nil {
		return
	}
	s.search.SetText(text)
}

// FocusSearch coloca o cursor na busca de conversas.
func (s *Screen) FocusSearch() {
	if s.search == nil {
		return
	}
	s.search.SetFocus()
	s.search.SelectAll()
}

// SelectRelative move a seleção para a conversa anterior (-1) ou próxima (+1).
func (s *Screen) SelectRelative(delta int) {
	if s.list == nil || delta == 0 {
		return
	}
	count := s.list.Count()
	if count == 0 {
		return
	}
	cur := s.list.CurrentRow()
	next := cur + delta
	if cur < 0 {
		if delta > 0 {
			next = 0
		} else {
			next = count - 1
		}
	}
	if next < 0 {
		next = 0
	}
	if next >= count {
		next = count - 1
	}
	if next == cur {
		return
	}
	if item := s.list.Item(next); item != nil {
		s.Select(itemJID(item))
		s.list.ScrollToItem(item)
	}
}

// Refresh agenda uma recarga assíncrona das conversas sem travar a UI.
func (s *Screen) Refresh() {
	if s.refreshTimer != nil {
		s.refreshTimer.Start(120)
		return
	}
	s.refreshAsync()
}

func (s *Screen) refreshAsync() {
	if s.refreshLoading {
		s.refreshQueued = true
		return
	}
	s.refreshLoading = true
	s.refreshQueued = false
	go func() {
		chats, err := s.mgr.Chats(500)
		mainthread.Start(func() {
			s.refreshLoading = false
			if err == nil {
				s.applyChats(chats)
			}
			if s.refreshQueued {
				s.refreshQueued = false
				s.refreshAsync()
			}
		})
	}()
}

// RefreshNow recarrega as conversas imediatamente (usado no preview inicial).
func (s *Screen) RefreshNow() {
	chats, err := s.mgr.Chats(500)
	if err != nil {
		return
	}
	s.applyChats(chats)
}

func (s *Screen) applyChats(chats []store.Chat) {
	visible := s.visibleChats(chats)
	if s.sameOrder(visible) {
		s.chats = chats
		for _, chat := range visible {
			if row := s.rows[chat.JID]; row != nil {
				row.Update(chat)
			}
		}
		s.updateChips()
		if s.empty != nil {
			s.updateEmptyVisibility()
		}
		return
	}

	s.chats = chats
	s.updateChips()
	s.rebuildWith(visible)
}

// visibleChats aplica filtro/chip/busca e devolve as conversas exibidas na ordem.
func (s *Screen) visibleChats(chats []store.Chat) []store.Chat {
	filterText := strings.ToLower(strings.TrimSpace(s.search.Text()))
	out := make([]store.Chat, 0, len(chats))
	for _, chat := range chats {
		switch s.filter {
		case 1:
			if chat.Archived || chat.UnreadCount == 0 {
				continue
			}
		case 2:
			if chat.Archived || chat.Kind != "group" {
				continue
			}
		case 3:
			if !chat.Archived {
				continue
			}
		default:
			if chat.Archived {
				continue
			}
		}
		if filterText != "" {
			preview := chat.Preview
			if s.mgr != nil {
				preview = s.mgr.ResolveMentionsText(preview)
			}
			if !strings.Contains(strings.ToLower(chat.DisplayName()), filterText) &&
				!strings.Contains(strings.ToLower(preview), filterText) {
				continue
			}
		}
		out = append(out, chat)
	}
	return out
}

// sameOrder compara os JIDs visíveis com os itens já montados na lista.
func (s *Screen) sameOrder(visible []store.Chat) bool {
	if s.list == nil || s.list.Count() != len(visible) {
		return false
	}
	for i, chat := range visible {
		if itemJID(s.list.Item(i)) != chat.JID {
			return false
		}
	}
	return true
}

// Touch atualiza uma conversa existente sem reconstruir a lista inteira.
func (s *Screen) Touch(chat store.Chat) {
	if chat.JID == "" {
		s.Refresh()
		return
	}
	row := s.rows[chat.JID]
	if row == nil {
		s.Refresh()
		return
	}

	old := row.chat
	unreadToggled := (old.UnreadCount == 0) != (chat.UnreadCount == 0)
	if old.Archived != chat.Archived || old.Pinned != chat.Pinned ||
		old.MutedUntil != chat.MutedUntil || old.Kind != chat.Kind ||
		(s.filter == 1 && unreadToggled) ||
		strings.TrimSpace(s.search.Text()) != "" {
		s.Refresh()
		return
	}

	row.Update(chat)
	for i := range s.chats {
		if s.chats[i].JID == chat.JID {
			s.chats[i] = chat
			break
		}
	}
	s.updateChips()

	if chat.LastMessageAt != old.LastMessageAt && s.reorderTimer != nil {
		s.reorderTimer.Start(500)
	}
}

// startTypingAnim faz os pontinhos de "digitando…" pularem na lista.
func (s *Screen) startTypingAnim() {
	if s.typingAnim == nil {
		s.typingAnim = qt.NewQTimer2(s.root.QObject)
		s.typingAnim.SetInterval(420)
		s.typingAnim.OnTimeout(func() {
			s.typingPhase = (s.typingPhase + 1) % 3
			now := time.Now()
			any := false
			for _, row := range s.rows {
				if row.typingName == "" {
					continue
				}
				if !row.typingUntil.IsZero() && now.After(row.typingUntil) {
					row.typingName = ""
					row.typingRecording = false
					row.typingUntil = time.Time{}
					row.refreshPreview()
					continue
				}
				any = true
				row.refreshPreview()
			}
			if !any {
				s.typingAnim.Stop()
			}
		})
	}
	if !s.typingAnim.IsActive() {
		s.typingAnim.Start(420)
	}
}

// SetTyping mostra "digitando…" na prévia da conversa.
func (s *Screen) SetTyping(jid, name string, typing bool, recording ...bool) {
	row := s.rows[jid]
	if row == nil {
		return
	}
	if typing {
		isRecording := len(recording) > 0 && recording[0]
		row.SetTypingState(name, isRecording)
		s.startTypingAnim()
		return
	}
	row.ClearTyping()
}

// SetSync mostra o progresso da sincronização.
func (s *Screen) SetSync(progress int, label string) {
	if progress >= 100 {
		s.showSyncLabel(label)
		if s.hideTimer == nil {
			s.hideTimer = qt.NewQTimer2(s.root.QObject)
			s.hideTimer.SetSingleShot(true)
			s.hideTimer.OnTimeout(func() {
				s.syncGen++
				gen := s.syncGen
				anim.FadeOut(s.sync.QWidget, 140, false, func() {
					if gen == s.syncGen {
						s.sync.SetVisible(false)
					}
				})
			})
		}
		s.hideTimer.Start(3000)
		return
	}
	if label == "" {
		label = fmt.Sprintf("Sincronizando histórico… %d%%", progress)
	}
	s.showSyncLabel(label)
}

func (s *Screen) showSyncLabel(label string) {
	if s.sync == nil {
		return
	}
	if s.hideTimer != nil {
		s.hideTimer.Stop()
	}
	s.syncGen++
	s.sync.SetText(label)
	if !s.sync.IsVisible() {
		s.sync.SetVisible(true)
		anim.FadeIn(s.sync.QWidget, 0, anim.Fast)
	}
}

// RefreshTheme reaplica cores e ícones sem recriar itens nem linhas montadas.
func (s *Screen) RefreshTheme() {
	s.applyIcons()
	s.updateChips()
	for _, row := range s.rows {
		if !row.mounted {
			continue
		}
		if row.chat.AvatarPath == "" {
			row.setFallbackAvatar(row.chat)
		} else if !row.avatarLoaded {
			row.setFallbackAvatar(row.chat)
			row.loadAvatar()
		}
		row.applySelected(row.selected)
		row.refreshPreview()
	}
	s.list.Viewport().Update()
}

func (s *Screen) applyIcons() {
	t := theme.Current()
	s.compose.SetIcon(icons.AssetColored("compose", t.Muted, 20))
	s.settings.SetIcon(icons.AssetColored("gear", t.Muted, 20))
	s.markAll.SetIcon(icons.AssetColored("check-double", t.Muted, 20))
	s.more.SetIcon(icons.AssetColored("more", t.Muted, 20))
}

// hoverIcon anima levemente o ícone dos botões do cabeçalho sem sobrepor animações.
func hoverIcon(button *qt.QToolButton) {
	if button == nil {
		return
	}
	base := button.IconSize()
	if base == nil {
		return
	}
	baseW, baseH := base.Width(), base.Height()
	var activeAnim *qt.QPropertyAnimation

	animate := func(targetW, targetH int) {
		if activeAnim != nil {
			activeAnim.Stop()
			activeAnim.DeleteLater()
			activeAnim = nil
		}
		target := qt.NewQSize2(targetW, targetH)
		if !anim.Enabled() {
			button.SetIconSize(target)
			target.Delete()
			return
		}
		current := button.IconSize()
		ownedCurrent := false
		if current == nil {
			current = qt.NewQSize2(baseW, baseH)
			ownedCurrent = true
		}
		animation := qt.NewQPropertyAnimation4(button.QObject, []byte("iconSize"), button.QObject)
		animation.SetDuration(anim.Fast)
		vStart := qt.NewQVariant22(current)
		vEnd := qt.NewQVariant22(target)
		curve := qt.NewQEasingCurve3(qt.QEasingCurve__OutCubic)
		animation.SetStartValue(vStart)
		animation.SetEndValue(vEnd)
		animation.SetEasingCurve(curve)
		vStart.Delete()
		vEnd.Delete()
		curve.Delete()
		if ownedCurrent {
			current.Delete()
		}
		target.Delete()

		activeAnim = animation
		animation.OnFinished(func() {
			if activeAnim == animation {
				activeAnim = nil
			}
			animation.DeleteLater()
		})
		animation.Start()
	}
	button.OnEnterEvent(func(super func(event *qt.QEnterEvent), event *qt.QEnterEvent) {
		animate(baseW+2, baseH+2)
		super(event)
	})
	button.OnLeaveEvent(func(super func(event *qt.QEvent), event *qt.QEvent) {
		animate(baseW, baseH)
		super(event)
	})
}

// showRowMenu abre as ações da conversa na lista lateral.
func (s *Screen) showRowMenu(chat store.Chat) {
	if chat.JID == "" {
		return
	}
	menu := qt.NewQMenu(s.root)
	defer menu.DeleteLater()

	open := menu.AddActionWithText("Abrir conversa")
	open.OnTriggered(func() {
		s.Select(chat.JID)
	})

	pinLabel := "Fixar conversa"
	if chat.Pinned {
		pinLabel = "Desafixar conversa"
	}
	pin := menu.AddActionWithText(pinLabel)
	pin.OnTriggered(func() {
		_ = s.mgr.SetChatPinned(chat.JID, !chat.Pinned)
		s.Refresh()
	})

	muted := chat.MutedUntil > time.Now().UnixMilli()
	if muted {
		unmute := menu.AddActionWithText("Reativar notificações")
		unmute.OnTriggered(func() {
			_ = s.mgr.SetChatMuted(chat.JID, 0)
			s.Refresh()
		})
	} else {
		mute := menu.AddMenuWithTitle("Silenciar")
		mute.AddActionWithText("Por 8 horas").OnTriggered(func() {
			_ = s.mgr.SetChatMuted(chat.JID, time.Now().Add(8*time.Hour).UnixMilli())
			s.Refresh()
		})
		mute.AddActionWithText("Por 1 semana").OnTriggered(func() {
			_ = s.mgr.SetChatMuted(chat.JID, time.Now().Add(7*24*time.Hour).UnixMilli())
			s.Refresh()
		})
	}

	archiveLabel := "Arquivar conversa"
	if chat.Archived {
		archiveLabel = "Desarquivar conversa"
	}
	archive := menu.AddActionWithText(archiveLabel)
	archive.OnTriggered(func() {
		_ = s.mgr.SetChatArchived(chat.JID, !chat.Archived)
		s.Refresh()
	})

	if chat.UnreadCount == 0 {
		unread := menu.AddActionWithText("Marcar como não lida")
		unread.OnTriggered(func() {
			_ = s.mgr.MarkChatUnread(chat.JID)
			s.Refresh()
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
			return
		}
		if s.onCleared != nil {
			s.onCleared(chat)
		}
		s.Refresh()
	})

	menu.ExecWithPos(qt.QCursor_Pos())
}

func (s *Screen) showSideMenu() {
	t := theme.Current()
	menu := qt.NewQMenu(s.root)
	defer menu.DeleteLater()

	newChat := menu.AddAction2(icons.AssetColored("compose", t.Muted, 16), "Nova conversa…")
	newChat.OnTriggered(func() {
		if s.onNewChat != nil {
			s.onNewChat()
		}
	})

	newGroup := menu.AddAction2(icons.AssetColored("compose", t.Muted, 16), "Novo grupo…")
	newGroup.OnTriggered(func() {
		if s.onNewGroup != nil {
			s.onNewGroup()
		}
	})

	calls := menu.AddAction2(icons.AssetColored("phone", t.Muted, 16), "Histórico de chamadas")
	calls.OnTriggered(func() {
		if s.onCalls != nil {
			s.onCalls()
		}
	})

	search := menu.AddAction2(icons.AssetColored("search", t.Muted, 16), "Buscar mensagens…")
	search.OnTriggered(func() {
		if s.onSearch != nil {
			s.onSearch()
		}
	})

	starred := menu.AddAction2(icons.AssetColored("smile", t.Muted, 16), "Mensagens favoritas")
	starred.OnTriggered(func() {
		if s.onStarred != nil {
			s.onStarred()
		}
	})

	markAll := menu.AddAction2(icons.AssetColored("check-double", t.Muted, 16), "Marcar todas como lidas")
	markAll.SetEnabled(s.hasUnread)
	markAll.OnTriggered(func() {
		if s.onMarkAllRead != nil {
			s.onMarkAllRead()
		}
	})

	backup := menu.AddAction2(icons.AssetColored("backup", t.Muted, 16), "Exportar backup…")
	backup.OnTriggered(func() {
		if s.onBackup != nil {
			s.onBackup()
		}
	})

	menu.AddSeparator()

	unlink := menu.AddAction2(icons.AssetColored("logout", t.Danger, 16), "Desvincular dispositivo")
	unlink.OnTriggered(func() {
		if s.onUnlink != nil {
			s.onUnlink()
		}
	})

	menu.ExecWithPos(qt.QCursor_Pos())
}

func (s *Screen) updateChips() {
	active, archived, unreadActive, groupsActive := 0, 0, 0, 0
	hasUnread := false
	for _, chat := range s.chats {
		if chat.UnreadCount > 0 {
			hasUnread = true
		}
		if chat.Archived {
			archived++
			continue
		}
		active++
		if chat.UnreadCount > 0 {
			unreadActive++
		}
		if chat.Kind == "group" {
			groupsActive++
		}
	}
	if s.markAll != nil && s.hasUnread != hasUnread {
		s.hasUnread = hasUnread
		s.markAll.SetVisible(hasUnread)
	}

	labels := [4]string{
		fmt.Sprintf("Todas (%d)", active),
		fmt.Sprintf("Não lidas (%d)", unreadActive),
		fmt.Sprintf("Grupos (%d)", groupsActive),
		fmt.Sprintf("Arquivadas (%d)", archived),
	}
	activeChanged := s.chipActive != s.filter
	for i, chip := range s.chips {
		if chip == nil {
			continue
		}
		if labels[i] != s.chipLabels[i] {
			s.chipLabels[i] = labels[i]
			chip.SetText(labels[i])
		}
		if !activeChanged {
			continue
		}
		obj := "chip"
		if i == s.filter {
			obj = "chipActive"
		}
		chip.SetObjectName(*qt.NewQAnyStringView3(obj))
		repolish(chip.QWidget)
	}
	s.chipActive = s.filter
}

// Reveal limpa filtro/busca, se necessário, e seleciona a conversa. Devolve
// false quando a conversa não está na lista (por exemplo, arquivada).
func (s *Screen) Reveal(jid string) bool {
	if jid == "" {
		return false
	}
	if s.filter != 0 || strings.TrimSpace(s.search.Text()) != "" {
		s.filter = 0
		s.rebuilding = true
		s.search.Clear()
		s.rebuilding = false
		s.updateChips()
		s.rebuildAnimated()
	}
	for i := 0; i < s.list.Count(); i++ {
		if itemJID(s.list.Item(i)) == jid {
			s.Select(jid)
			return true
		}
	}
	return false
}

// Select abre a conversa com o JID informado, se estiver na lista.
func (s *Screen) Select(jid string) {
	if jid == "" || jid == s.selected {
		return
	}
	for i := 0; i < s.list.Count(); i++ {
		item := s.list.Item(i)
		if itemJID(item) != jid {
			continue
		}
		s.rebuilding = true
		s.list.SetCurrentItem(item)
		s.rebuilding = false
		s.scrollToRow(i)
		s.selectChat(jid)
		return
	}
}

// scrollToRow centraliza a linha com uma rolagem animada.
func (s *Screen) scrollToRow(row int) {
	if s.list == nil {
		return
	}
	bar := s.list.VerticalScrollBar()
	if bar == nil {
		return
	}
	height := s.list.Viewport().Height()
	target := row*(rowHeight+2) - height/2 + rowHeight/2
	anim.AnimateScroll(bar, target, anim.Base)
}

// OpenFirst abre a primeira conversa da lista quando nada está selecionado.
func (s *Screen) OpenFirst() {
	if s.selected != "" || s.list.Count() == 0 {
		return
	}
	item := s.list.Item(0)
	if item == nil {
		return
	}
	s.rebuilding = true
	s.list.SetCurrentItem(item)
	s.rebuilding = false
	s.selectChat(itemJID(item))
}

func (s *Screen) rebuild() { s.rebuildWith(s.visibleChats(s.chats)) }

// rebuildAnimated é usado só em ações explícitas (busca/filtro).
func (s *Screen) rebuildAnimated() {
	if anim.Enabled() && s.list != nil && s.list.Count() > 0 && !s.rebuilding {
		anim.Crossfade(s.list.QWidget, 140, s.rebuild)
		return
	}
	s.rebuild()
}

func (s *Screen) rebuildWith(visible []store.Chat) {
	scroll := s.list.VerticalScrollBar().Value()

	// Preserva estado ativo de digitação durante reordenações.
	type typingSnap struct {
		name      string
		recording bool
		until     time.Time
	}
	savedTyping := map[string]typingSnap{}
	now := time.Now()
	for jid, row := range s.rows {
		if row.typingName != "" && (row.typingUntil.IsZero() || now.Before(row.typingUntil)) {
			savedTyping[jid] = typingSnap{name: row.typingName, recording: row.typingRecording, until: row.typingUntil}
		}
	}

	s.list.SetUpdatesEnabled(false)
	s.rebuilding = true
	s.list.Clear()
	s.rows = map[string]*rowWidget{}
	s.rebuilding = false

	itemSz := qt.NewQSize2(1, rowHeight)
	defer itemSz.Delete()

	for index, chat := range visible {
		item := qt.NewQListWidgetItem2("")
		v := qt.NewQVariant11(chat.JID)
		item.SetData(userRole, v)
		v.Delete()
		item.SetSizeHint(itemSz)

		s.rebuilding = true
		s.list.AddItemWithItem(item)
		s.rebuilding = false

		row := newRow(chat, s)
		row.index = index
		row.selected = chat.JID == s.selected
		if snap, ok := savedTyping[chat.JID]; ok {
			row.typingName = snap.name
			row.typingRecording = snap.recording
			row.typingUntil = snap.until
		}
		s.rows[chat.JID] = row

		if chat.JID == s.selected {
			s.rebuilding = true
			s.list.SetCurrentItem(item)
			s.rebuilding = false
		}
	}

	s.list.VerticalScrollBar().SetValue(scroll)
	if s.empty != nil {
		switch {
		case strings.TrimSpace(s.search.Text()) != "":
			s.empty.SetText("Nenhuma conversa encontrada.")
		case s.filter == 3:
			s.empty.SetText("Nenhuma conversa arquivada.")
		case s.filter == 1:
			s.empty.SetText("Nenhuma conversa não lida.")
		case s.filter == 2:
			s.empty.SetText("Nenhum grupo por aqui.")
		default:
			s.empty.SetText("Nenhuma conversa por aqui.\nQuando chegar uma mensagem, ela aparece nesta lista.")
		}
		s.updateEmptyVisibility()
	}
	s.materializeVisible()
	s.list.SetUpdatesEnabled(true)

	if s.materialTimer != nil {
		s.materialTimer.Start(0)
	}
}

func (s *Screen) updateEmptyVisibility() {
	if s.empty == nil || s.list == nil {
		return
	}
	show := s.list.Count() == 0
	if show == s.emptyShown {
		s.placeEmptyState()
		return
	}
	s.emptyShown = show
	if show {
		s.emptyGen++
		s.empty.SetVisible(true)
		s.placeEmptyState()
		anim.FadeIn(s.empty.QWidget, 0, anim.Base)
	} else {
		s.emptyGen++
		gen := s.emptyGen
		anim.FadeOut(s.empty.QWidget, 100, false, func() {
			if gen == s.emptyGen && !s.emptyShown {
				s.empty.SetVisible(false)
			}
		})
	}
}

func (s *Screen) placeEmptyState() {
	if s.empty == nil || s.list == nil {
		return
	}
	viewport := s.list.Viewport()
	width, height := viewport.Width(), viewport.Height()
	if width <= 0 {
		return
	}
	s.empty.SetGeometry(16, 0, width-32, height)
	s.empty.Raise()
}

// materializeVisible cria os widgets das linhas próximas da área visível.
func (s *Screen) materializeVisible() {
	count := s.list.Count()
	if count == 0 {
		return
	}

	first, last := 0, 0
	height := s.list.Viewport().Height()
	if height <= 0 {
		height = 600
	}

	if item := s.list.ItemAt2(4, 4); item != nil {
		if index := s.list.Row(item); index >= 0 {
			first = index
		}
	}
	last = first + height/rowHeight + 4
	if item := s.list.ItemAt2(4, height-4); item != nil {
		if index := s.list.Row(item); index >= 0 {
			last = index
		}
	}
	if limit := first + height/rowHeight + 8; last > limit {
		last = limit
	}

	first -= 6
	if first < 0 {
		first = 0
	}
	last += 8
	if last >= count {
		last = count - 1
	}

	for index := first; index <= last; index++ {
		s.materializeRow(index)
	}
	s.dematerializeOutside(first-10, last+10)
	s.entrance = false
}

func (s *Screen) dematerializeOutside(first, last int) {
	if first < 0 {
		first = 0
	}
	for _, row := range s.rows {
		if !row.mounted || (row.index >= first && row.index <= last) {
			continue
		}
		item := s.list.Item(row.index)
		if item != nil {
			s.list.RemoveItemWidget(item)
		}
		row.unmount()
	}
}

func (s *Screen) materializeRow(index int) {
	item := s.list.Item(index)
	if item == nil {
		return
	}
	row := s.rows[itemJID(item)]
	if row == nil || row.mounted {
		return
	}
	row.index = index
	row.mount()
	if row.root == nil {
		return
	}
	s.rebuilding = true
	s.list.SetItemWidget(item, row.root)
	s.rebuilding = false
	row.loadAvatar()
}

func itemJID(item *qt.QListWidgetItem) string {
	if item == nil {
		return ""
	}
	value := item.Data(userRole)
	if value == nil {
		return ""
	}
	return value.ToString()
}

func (s *Screen) selectChat(jid string) {
	if jid == "" || jid == s.selected {
		return
	}
	if old := s.rows[s.selected]; old != nil {
		old.SetSelected(false)
	}
	s.selected = jid
	if row := s.rows[jid]; row != nil {
		row.SetSelected(true)
	}
	for _, chat := range s.chats {
		if chat.JID == jid {
			if s.onOpen != nil {
				s.onOpen(chat)
			}
			return
		}
	}
}

const userRole = 256

type rowWidget struct {
	root         *qt.QWidget
	avatar       *qt.QLabel
	name         *qt.QLabel
	preview      *qt.QLabel
	previewRow   *qt.QWidget
	ticksLabel   *qt.QLabel
	thumbLabel   *qt.QLabel
	senderLabel  *qt.QLabel
	time         *qt.QLabel
	badge        *qt.QLabel
	chat         store.Chat
	avatarPath   string
	avatarLoaded bool
	selected     bool
	mounted      bool
	appeared     bool
	index        int
	screen       *Screen

	typingName      string
	typingRecording bool
	typingUntil     time.Time
	typingTimer     *qt.QTimer

	lastTheme     string
	previewText   string
	previewStyled bool
	senderText    string
	tickKey       string
	thumbKey      string
	thumbVisible  bool
	nameText      string
	timeText      string
	badgeText     string
}

// newRow cria apenas o modelo da linha; os widgets entram em mount().
func newRow(chat store.Chat, screen *Screen) *rowWidget {
	return &rowWidget{chat: chat, selected: false, screen: screen}
}

// mount constrói os widgets da linha (chamado quando ela fica visível).
func (r *rowWidget) mount() {
	if r.mounted {
		return
	}
	r.mounted = true
	chat := r.chat

	r.root = qt.NewQWidget2()
	r.root.SetObjectName(*qt.NewQAnyStringView3("chatRow"))
	r.root.SetAttribute(qt.WA_StyledBackground)

	r.avatar = qt.NewQLabel3("")
	r.avatar.SetFixedSize2(48, 48)
	r.avatar.SetAlignment(qt.AlignCenter)
	r.setFallbackAvatar(chat)

	r.name = qt.NewQLabel3("")
	r.name.SetObjectName(*qt.NewQAnyStringView3("chatName"))
	r.name.SetSizePolicy2(qt.QSizePolicy__Ignored, qt.QSizePolicy__Preferred)
	r.nameText = elideText(r.name, chat.DisplayName(), 190)
	r.name.SetText(r.nameText)

	r.ticksLabel = qt.NewQLabel3("")
	r.ticksLabel.SetFixedSize2(18, 12)
	r.ticksLabel.SetVisible(false)

	r.thumbLabel = qt.NewQLabel3("")
	r.thumbLabel.SetFixedSize2(16, 16)
	r.thumbLabel.SetVisible(false)

	r.senderLabel = qt.NewQLabel3("")
	r.senderLabel.SetObjectName(*qt.NewQAnyStringView3("chatSender"))
	r.senderLabel.SetSizePolicy2(qt.QSizePolicy__Preferred, qt.QSizePolicy__Preferred)
	r.senderLabel.SetMaximumWidth(96)
	r.senderLabel.SetVisible(false)

	r.preview = qt.NewQLabel3("")
	r.preview.SetObjectName(*qt.NewQAnyStringView3("chatPreview"))
	r.preview.SetSizePolicy2(qt.QSizePolicy__Ignored, qt.QSizePolicy__Preferred)

	r.previewRow = qt.NewQWidget2()
	previewLayout := qt.NewQHBoxLayout2()
	previewLayout.SetContentsMargins(0, 0, 0, 0)
	previewLayout.SetSpacing(4)
	previewLayout.AddWidget(r.ticksLabel.QWidget)
	previewLayout.AddWidget(r.thumbLabel.QWidget)
	previewLayout.AddWidget(r.senderLabel.QWidget)
	previewLayout.AddWidget2(r.preview.QWidget, 1)
	r.previewRow.SetLayout(previewLayout.QLayout)

	r.timeText = formatTime(chat.LastMessageAt)
	r.time = qt.NewQLabel3(r.timeText)
	r.time.SetObjectName(*qt.NewQAnyStringView3("chatTime"))
	r.time.SetAlignment(qt.AlignRight | qt.AlignVCenter)

	r.badge = qt.NewQLabel3("")
	r.badge.SetObjectName(*qt.NewQAnyStringView3("unreadBadge"))
	r.badge.SetAlignment(qt.AlignCenter)
	r.badge.SetFixedHeight(20)
	r.badge.SetMinimumWidth(20)
	r.badge.SetMaximumWidth(metaColumnWidth)
	if chat.UnreadCount > 0 {
		r.badgeText = unreadBadgeText(chat.UnreadCount)
		r.badge.SetText(r.badgeText)
		r.badge.SetVisible(true)
	} else {
		r.badgeText = ""
		r.badge.SetVisible(false)
	}

	// Coluna de hora/badge com largura fixa: sem isso a prévia termina em
	// posições diferentes conforme o formato da hora e o número de não lidas.
	metaCol := qt.NewQWidget2()
	metaCol.SetFixedWidth(metaColumnWidth)
	metaCol.SetAttribute(qt.WA_TransparentForMouseEvents)
	meta := qt.NewQVBoxLayout2()
	meta.SetSpacing(4)
	meta.SetContentsMargins(0, 0, 0, 0)
	meta.AddWidget(r.time.QWidget)
	meta.AddStretch()
	meta.AddWidget3(r.badge.QWidget, 0, qt.AlignRight)
	metaCol.SetLayout(meta.QLayout)

	text := qt.NewQVBoxLayout2()
	text.SetSpacing(3)
	text.SetContentsMargins(0, 0, 0, 0)
	text.AddWidget(r.name.QWidget)
	text.AddWidget(r.previewRow)

	layout := qt.NewQHBoxLayout2()
	layout.SetContentsMargins(10, 8, 12, 8)
	layout.SetSpacing(10)
	layout.AddWidget(r.avatar.QWidget)
	layout.AddLayout2(text.QLayout, 1)
	layout.AddWidget(metaCol)
	r.root.SetLayout(layout.QLayout)
	r.root.SetFixedHeight(rowHeight)
	cursor := qt.NewQCursor2(qt.PointingHandCursor)
	r.root.SetCursor(cursor)
	cursor.Delete()

	// Apenas os filhos ficam transparentes para o mouse; r.root recebe hover,
	// clique esquerdo e clique direito (menu de contexto).
	r.root.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton && r.screen != nil {
			r.screen.Select(r.chat.JID)
			event.Accept()
			return
		}
		super(event)
	})
	r.root.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		if r.screen != nil {
			r.screen.showRowMenu(r.chat)
		}
		event.Accept()
	})
	r.root.OnResizeEvent(func(super func(event *qt.QResizeEvent), event *qt.QResizeEvent) {
		super(event)
		name := elideText(r.name, r.chat.DisplayName(), 190)
		if name != r.nameText {
			r.nameText = name
			r.name.SetText(name)
		}
		r.refreshPreview()
	})

	for _, w := range []*qt.QWidget{
		r.avatar.QWidget, r.name.QWidget, r.previewRow,
		r.ticksLabel.QWidget, r.thumbLabel.QWidget, r.senderLabel.QWidget,
		r.preview.QWidget, r.time.QWidget, r.badge.QWidget,
	} {
		w.SetAttribute(qt.WA_TransparentForMouseEvents)
	}

	r.refreshPreview()
	r.applySelected(r.selected)
	if r.typingName != "" {
		r.SetTypingState(r.typingName, r.typingRecording)
	}
}

// unmount libera os widgets e zera o cache de diff para que a remontagem repovoe tudo.
func (r *rowWidget) unmount() {
	if !r.mounted {
		return
	}
	if r.typingTimer != nil {
		r.typingTimer.Stop()
	}
	r.mounted = false
	r.root = nil
	r.avatar = nil
	r.name = nil
	r.preview = nil
	r.previewRow = nil
	r.ticksLabel = nil
	r.thumbLabel = nil
	r.senderLabel = nil
	r.time = nil
	r.badge = nil
	r.typingTimer = nil
	r.avatarLoaded = false
	r.avatarPath = ""
	r.lastTheme = ""
	r.previewText = ""
	r.previewStyled = false
	r.senderText = ""
	r.tickKey = ""
	r.thumbKey = ""
	r.thumbVisible = false
	r.nameText = ""
	r.timeText = ""
	r.badgeText = ""
}

func (r *rowWidget) Update(chat store.Chat) {
	if !r.mounted {
		r.chat = chat
		return
	}
	if chat == r.chat && (chat.AvatarPath == "" || r.avatarLoaded) {
		return
	}
	moreUnread := chat.UnreadCount > r.chat.UnreadCount
	r.chat = chat
	name := elideText(r.name, chat.DisplayName(), 190)
	if name != r.nameText {
		r.nameText = name
		r.name.SetText(name)
	}
	r.refreshPreview()
	timeText := formatTime(chat.LastMessageAt)
	if timeText != r.timeText {
		r.timeText = timeText
		r.time.SetText(timeText)
	}
	if chat.UnreadCount > 0 {
		text := unreadBadgeText(chat.UnreadCount)
		if text != r.badgeText {
			r.badgeText = text
			r.badge.SetText(text)
		}
		r.badge.SetVisible(true)
	} else {
		r.badgeText = ""
		r.badge.SetVisible(false)
	}
	if chat.AvatarPath != r.avatarPath {
		r.setFallbackAvatar(chat)
		r.loadAvatar()
	} else if !r.avatarLoaded && chat.AvatarPath != "" {
		r.loadAvatar()
	}
	if moreUnread {
		anim.Pulse(r.badge.QWidget, 260)
	}
}

func (r *rowWidget) SetTypingState(name string, recording bool) {
	r.typingName = name
	r.typingRecording = recording
	r.typingUntil = time.Now().Add(6 * time.Second)
	if !r.mounted {
		return
	}
	if r.typingTimer == nil {
		r.typingTimer = qt.NewQTimer2(r.root.QObject)
		r.typingTimer.SetSingleShot(true)
		r.typingTimer.SetInterval(6000)
		r.typingTimer.OnTimeout(func() {
			r.typingName = ""
			r.typingRecording = false
			r.typingUntil = time.Time{}
			r.refreshPreview()
		})
	}
	r.typingTimer.Start(6000)
	r.refreshPreview()
}

// ClearTyping remove o indicador de digitação.
func (r *rowWidget) ClearTyping() {
	r.typingName = ""
	r.typingRecording = false
	r.typingUntil = time.Time{}
	if r.typingTimer != nil {
		r.typingTimer.Stop()
	}
	r.refreshPreview()
}

func (r *rowWidget) refreshPreview() {
	if r.preview == nil {
		return
	}
	t := theme.Current()
	themeChanged := r.lastTheme != t.ID
	r.lastTheme = t.ID

	if r.typingName != "" {
		r.ticksLabel.SetVisible(false)
		r.thumbLabel.SetVisible(false)
		r.senderLabel.SetVisible(false)
		if !r.previewStyled {
			r.preview.SetObjectName(*qt.NewQAnyStringView3("chatPreviewActive"))
			repolish(r.preview.QWidget)
			r.previewStyled = true
		}
		label := "digitando"
		if r.typingRecording {
			label = "gravando áudio"
		}
		dots := 1
		if r.screen != nil {
			dots = r.screen.typingPhase + 1
			if dots > 3 {
				dots = 3
			}
		}
		r.preview.SetText(label + strings.Repeat(".", dots))
		r.previewText = ""
		return
	}
	if r.previewStyled {
		r.preview.SetObjectName(*qt.NewQAnyStringView3("chatPreview"))
		repolish(r.preview.QWidget)
		r.previewStyled = false
	}

	chat := r.chat

	// Ticks (enviada/entregue/lida) como imagem.
	read := chat.PreviewStatus == "read" || chat.PreviewStatus == "played"
	doubled := chat.PreviewStatus != "sent" && chat.PreviewStatus != ""
	tickKey := "none"
	tickColor := t.Muted
	if read {
		tickColor = t.ReadTick()
	}
	if chat.PreviewFromMe && chat.PreviewStatus != "" {
		tickKey = fmt.Sprintf("%t|%s", doubled, tickColor)
	}
	if tickKey != r.tickKey {
		r.tickKey = tickKey
		if tickKey == "none" {
			r.ticksLabel.SetVisible(false)
		} else if pixmap := tickPixmap(doubled, tickColor); pixmap != nil {
			r.ticksLabel.SetPixmap(pixmap)
			r.ticksLabel.SetVisible(true)
		}
	}

	// Miniatura da última mídia (figurinha/imagem).
	body := store.PlainText(chat.Preview)
	if r.screen != nil && r.screen.mgr != nil {
		body = r.screen.mgr.ResolveMentionsText(body)
	}
	body = strings.ReplaceAll(body, "\n", " ")
	if chat.PreviewThumb != r.thumbKey {
		r.thumbKey = chat.PreviewThumb
		r.thumbVisible = false
		if chat.PreviewThumb != "" {
			if _, statErr := os.Stat(chat.PreviewThumb); statErr == nil {
				if pixmap := avatars.Scaled(chat.PreviewThumb, 16, 16); pixmap != nil {
					r.thumbLabel.SetPixmap(pixmap)
					r.thumbVisible = true
				}
			}
		}
		r.thumbLabel.SetVisible(r.thumbVisible)
	}
	hasThumb := r.thumbVisible

	hasDraft := strings.TrimSpace(chat.Draft) != ""
	if hasDraft {
		body = "Rascunho: " + strings.TrimSpace(chat.Draft)
		hasThumb = false
		r.thumbLabel.SetVisible(false)
	} else if hasThumb {
		switch strings.TrimSpace(body) {
		case "[figurinha]", "[imagem]":
			body = ""
		}
	}

	// Quem enviou (Você ou participante do grupo).
	sender := ""
	if !hasDraft {
		if chat.PreviewFromMe {
			sender = "Você:"
		} else if chat.Kind == "group" && strings.TrimSpace(chat.PreviewSender) != "" {
			sender = truncate(chat.PreviewSender, 20) + ":"
		}
	}
	if sender != r.senderText || themeChanged {
		r.senderText = sender
		if sender != "" {
			r.senderLabel.SetText(elideText(r.senderLabel, sender, 84))
			r.senderLabel.SetVisible(true)
		} else {
			r.senderLabel.SetVisible(false)
		}
	}

	if chat.MutedUntil > time.Now().UnixMilli() {
		body = "Silenciada · " + body
	}

	fallback := 200
	if sender != "" {
		fallback = 150
	}
	if hasThumb {
		fallback -= 20
	}
	r.thumbLabel.SetVisible(hasThumb)
	text := elideText(r.preview, body, fallback)
	if text != r.previewText {
		r.previewText = text
		r.preview.SetText(text)
	}
}

func (r *rowWidget) setFallbackAvatar(chat store.Chat) {
	r.avatarPath = chat.AvatarPath
	r.avatarLoaded = false
	r.avatar.Clear()
	r.avatar.SetText(modal.Initials(chat.DisplayName()))
	r.avatar.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:24px;color:#ffffff;font-weight:700;font-size:15px;",
		theme.AvatarColor(theme.Current(), chat.JID),
	))
}

func (r *rowWidget) loadAvatar() {
	if r.avatarLoaded || r.chat.AvatarPath == "" {
		return
	}
	if pixmap := avatars.Rounded(r.chat.AvatarPath, 48); pixmap != nil {
		r.avatar.SetPixmap(pixmap)
		r.avatar.SetText("")
		r.avatar.SetStyleSheet("")
		r.avatarLoaded = true
	}
}

// SetSelected muda o fundo da linha.
func (r *rowWidget) SetSelected(selected bool) {
	r.selected = selected
	if !r.mounted {
		return
	}
	r.applySelected(selected)
}

func (r *rowWidget) applySelected(selected bool) {
	if r.root == nil {
		return
	}
	obj := "chatRow"
	if selected {
		obj = "chatRowSelected"
	}
	if r.root.ObjectName() != obj {
		r.root.SetObjectName(*qt.NewQAnyStringView3(obj))
		repolish(r.root)
	}
}

func truncate(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max-1]) + "…"
}

// elideText corta o texto com "…" de acordo com a largura real do label.
func elideText(label *qt.QLabel, text string, fallback int) string {
	text = strings.ReplaceAll(text, "\n", " ")
	if label == nil {
		return text
	}
	width := label.Width()
	if width < 40 {
		width = fallback
	}
	if metrics := label.FontMetrics(); metrics != nil {
		return metrics.ElidedText(text, qt.ElideRight, width)
	}
	return text
}

func formatTime(ms int64) string {
	if ms <= 0 {
		return ""
	}
	t := time.UnixMilli(ms)
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	if t.Year() == now.Year() {
		return t.Format("02/01")
	}
	return t.Format("02/01/06")
}
