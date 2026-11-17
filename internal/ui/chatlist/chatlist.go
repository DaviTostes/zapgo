// Package chatlist monta a barra lateral com busca, filtros e lista de conversas.
package chatlist

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/theme"
	"github.com/davitostes/zapgo/internal/wa"
	qt "github.com/mappu/miqt/qt6"
)

const rowHeight = 72

// Screen é a barra lateral.
type Screen struct {
	root     *qt.QWidget
	search   *qt.QLineEdit
	list     *qt.QListWidget
	sync     *qt.QLabel
	account  *qt.QLabel
	compose  *qt.QToolButton
	settings *qt.QToolButton
	more     *qt.QToolButton
	chips    [3]*qt.QPushButton

	mgr        *wa.Manager
	onOpen     func(store.Chat)
	onUnlink   func()
	onSearch   func()
	onNewGroup func()
	onCalls    func()
	onBackup   func()
	onSettings func()

	chats         []store.Chat
	rows          map[string]*rowWidget
	selected      string
	rebuilding    bool
	filter        int
	hideTimer     *qt.QTimer
	refreshTimer  *qt.QTimer
	reorderTimer  *qt.QTimer
	materialTimer *qt.QTimer
}

// New monta a barra lateral.
func New(mgr *wa.Manager) *Screen {
	s := &Screen{root: qt.NewQWidget2(), mgr: mgr, rows: map[string]*rowWidget{}}
	s.root.SetObjectName(*qt.NewQAnyStringView3("sidePanel"))
	s.root.SetAttribute(qt.WA_StyledBackground)

	title := qt.NewQLabel3("Mensagens")
	title.SetObjectName(*qt.NewQAnyStringView3("sideTitle"))

	s.compose = qt.NewQToolButton2()
	s.compose.SetToolTip("Novo grupo")
	s.compose.SetIconSize(qt.NewQSize2(20, 20))
	s.compose.SetFixedSize2(32, 32)
	s.compose.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.compose.OnClicked(func() {
		if s.onNewGroup != nil {
			s.onNewGroup()
		}
	})

	s.settings = qt.NewQToolButton2()
	s.settings.SetToolTip("Aparência e ajustes")
	s.settings.SetIconSize(qt.NewQSize2(20, 20))
	s.settings.SetFixedSize2(32, 32)
	s.settings.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.settings.OnClicked(func() {
		if s.onSettings != nil {
			s.onSettings()
		}
	})

	s.more = qt.NewQToolButton2()
	s.more.SetToolTip("Mais opções")
	s.more.SetIconSize(qt.NewQSize2(20, 20))
	s.more.SetFixedSize2(32, 32)
	s.more.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.more.OnClicked(func() { s.showSideMenu() })

	s.account = qt.NewQLabel3("")
	s.account.SetObjectName(*qt.NewQAnyStringView3("note"))
	s.account.SetVisible(false)

	header := qt.NewQHBoxLayout2()
	header.SetContentsMargins(4, 2, 4, 2)
	header.SetSpacing(4)
	header.AddWidget(title.QWidget)
	header.AddStretch()
	header.AddWidget(s.compose.QWidget)
	header.AddWidget(s.settings.QWidget)
	header.AddWidget(s.more.QWidget)

	s.search = qt.NewQLineEdit2()
	s.search.SetPlaceholderText("Buscar conversas…    Ctrl+K")
	s.search.SetClearButtonEnabled(true)
	s.search.OnTextChanged(func(string) { s.rebuild() })

	chipsRow := qt.NewQHBoxLayout2()
	chipsRow.SetSpacing(6)
	for i := 0; i < 3; i++ {
		chip := qt.NewQPushButton3("")
		chip.SetFixedHeight(28)
		chip.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		index := i
		chip.OnClicked(func() {
			s.filter = index
			s.updateChips()
			s.rebuild()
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
	s.list.SetUniformItemSizes(false)
	s.list.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	s.list.SetVerticalScrollMode(qt.QAbstractItemView__ScrollPerPixel)
	s.list.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	s.list.SetFocusPolicy(qt.NoFocus)
	s.list.OnCurrentItemChanged(func(current, previous *qt.QListWidgetItem) {
		if s.rebuilding || current == nil {
			return
		}
		s.selectChat(itemJID(current))
	})

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(14, 14, 10, 10)
	layout.SetSpacing(10)
	layout.AddLayout(header.QLayout)
	layout.AddWidget(s.search.QWidget)
	layout.AddLayout(chipsRow.QLayout)
	layout.AddWidget(s.sync.QWidget)
	layout.AddWidget2(s.list.QWidget, 1)
	s.root.SetLayout(layout.QLayout)
	s.root.SetMinimumWidth(340)
	s.root.SetMaximumWidth(420)

	s.refreshTimer = qt.NewQTimer2(s.root.QObject)
	s.refreshTimer.SetSingleShot(true)
	s.refreshTimer.SetInterval(120)
	s.refreshTimer.OnTimeout(func() { s.RefreshNow() })

	s.reorderTimer = qt.NewQTimer2(s.root.QObject)
	s.reorderTimer.SetSingleShot(true)
	s.reorderTimer.SetInterval(500)
	s.reorderTimer.OnTimeout(func() { s.RefreshNow() })

	s.materialTimer = qt.NewQTimer2(s.root.QObject)
	s.materialTimer.SetSingleShot(true)
	s.materialTimer.SetInterval(0)
	s.materialTimer.OnTimeout(func() { s.materializeVisible() })
	s.list.VerticalScrollBar().OnValueChanged(func(int) {
		if s.materialTimer != nil {
			s.materialTimer.Start(0)
		}
	})
	s.list.OnResizeEvent(func(super func(e *qt.QResizeEvent), e *qt.QResizeEvent) {
		super(e)
		if s.materialTimer != nil {
			s.materialTimer.Start(0)
		}
	})

	s.applyIcons()
	s.updateChips()

	return s
}

// Widget devolve o widget raiz.
func (s *Screen) Widget() *qt.QWidget { return s.root }

func (s *Screen) SetOnOpen(fn func(store.Chat)) { s.onOpen = fn }
func (s *Screen) SetOnUnlink(fn func())         { s.onUnlink = fn }
func (s *Screen) SetOnSearch(fn func())         { s.onSearch = fn }
func (s *Screen) SetOnNewGroup(fn func())       { s.onNewGroup = fn }
func (s *Screen) SetOnCalls(fn func())          { s.onCalls = fn }
func (s *Screen) SetOnBackup(fn func())         { s.onBackup = fn }
func (s *Screen) SetOnSettings(fn func())       { s.onSettings = fn }
func (s *Screen) SetAccount(phone string)       { s.account.SetText("+" + phone) }
func (s *Screen) Selected() string              { return s.selected }

// Refresh agenda uma recarga das conversas.
func (s *Screen) Refresh() {
	if s.refreshTimer != nil {
		s.refreshTimer.Start(120)
		return
	}
	s.RefreshNow()
}

// RefreshNow recarrega as conversas imediatamente.
func (s *Screen) RefreshNow() {
	chats, err := s.mgr.Chats(500)
	if err != nil {
		return
	}

	// Caminho rápido: se a ordem/filtro não mudaram, atualiza as linhas no lugar
	// em vez de recriar centenas de widgets.
	visible := s.visibleChats(chats)
	if s.sameOrder(visible) {
		s.chats = chats
		for _, chat := range visible {
			if row := s.rows[chat.JID]; row != nil {
				row.Update(chat)
			}
		}
		s.updateChips()
		return
	}

	s.chats = chats
	s.updateChips()
	s.rebuild()
}

// visibleChats aplica filtro/chip/busca e devolve as conversas exibidas na ordem.
func (s *Screen) visibleChats(chats []store.Chat) []store.Chat {
	filterText := strings.ToLower(strings.TrimSpace(s.search.Text()))
	out := make([]store.Chat, 0, len(chats))
	for _, chat := range chats {
		switch s.filter {
		case 1:
			if chat.UnreadCount == 0 {
				continue
			}
		case 2:
			if chat.Kind != "group" {
				continue
			}
		}
		if filterText != "" &&
			!strings.Contains(strings.ToLower(chat.DisplayName()), filterText) &&
			!strings.Contains(strings.ToLower(chat.Preview), filterText) {
			continue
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
	if chat.Archived || old.Pinned != chat.Pinned || old.MutedUntil != chat.MutedUntil || old.Kind != chat.Kind {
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

// SetTyping mostra "digitando…" na prévia da conversa.
func (s *Screen) SetTyping(jid, name string, typing bool) {
	row := s.rows[jid]
	if row == nil {
		return
	}
	if typing {
		row.SetTyping(name)
		return
	}
	row.ClearTyping()
}

// SetSync mostra o progresso da sincronização.
func (s *Screen) SetSync(progress int, label string) {
	if progress >= 100 {
		s.sync.SetText(label)
		s.sync.SetVisible(true)
		if s.hideTimer == nil {
			s.hideTimer = qt.NewQTimer2(s.root.QObject)
			s.hideTimer.SetSingleShot(true)
			s.hideTimer.OnTimeout(func() { s.sync.SetVisible(false) })
		}
		s.hideTimer.Start(3000)
		return
	}
	if label == "" {
		label = fmt.Sprintf("Sincronizando histórico… %d%%", progress)
	}
	s.sync.SetText(label)
	s.sync.SetVisible(true)
}

// RefreshTheme reaplica cores e ícones.
func (s *Screen) RefreshTheme() {
	s.applyIcons()
	s.updateChips()
	s.rebuild()
}

func (s *Screen) applyIcons() {
	t := theme.Current()
	s.compose.SetIcon(icons.AssetColored("compose", t.Muted, 20))
	s.settings.SetIcon(icons.AssetColored("gear", t.Muted, 20))
	s.more.SetIcon(icons.AssetColored("more", t.Muted, 20))
}

func (s *Screen) showSideMenu() {
	t := theme.Current()
	menu := qt.NewQMenu(s.root)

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
	t := theme.Current()
	total, unread, groups := len(s.chats), 0, 0
	for _, chat := range s.chats {
		if chat.UnreadCount > 0 {
			unread++
		}
		if chat.Kind == "group" {
			groups++
		}
	}

	labels := []string{
		fmt.Sprintf("Todas (%d)", total),
		fmt.Sprintf("Não lidas (%d)", unread),
		fmt.Sprintf("Grupos (%d)", groups),
	}
	for i, chip := range s.chips {
		if chip == nil {
			continue
		}
		chip.SetText(labels[i])
		active := i == s.filter
		if active {
			chip.SetStyleSheet(fmt.Sprintf(`
				QPushButton { background-color:%s; color:%s; border:none; border-radius:14px; padding:5px 13px; font-size:12px; font-weight:600; }
			`, t.ChipActive, t.ChipActiveText))
		} else {
			chip.SetStyleSheet(fmt.Sprintf(`
				QPushButton { background-color:%s; color:%s; border:1px solid %s; border-radius:14px; padding:5px 13px; font-size:12px; font-weight:500; }
				QPushButton:hover { color:%s; background-color:%s; }
			`, theme.RGBA(t.ChipBG, 0.55), t.Muted, theme.RGBA(t.Border, 0.45), t.Text, theme.RGBA(t.PanelAlt, 0.65)))
		}
	}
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
		s.list.ScrollToItem(item)
		s.selectChat(jid)
		return
	}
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

func (s *Screen) rebuild() {
	scroll := s.list.VerticalScrollBar().Value()

	s.list.SetUpdatesEnabled(false)
	s.rebuilding = true
	s.list.Clear()
	s.rows = map[string]*rowWidget{}
	s.rebuilding = false

	// Monta apenas os itens (baratos). Os widgets de cada linha são criados
	// sob demanda conforme entram na área visível.
	for _, chat := range s.visibleChats(s.chats) {
		item := qt.NewQListWidgetItem2("")
		item.SetData(userRole, qt.NewQVariant11(chat.JID))
		item.SetSizeHint(qt.NewQSize2(1, rowHeight))

		s.rebuilding = true
		s.list.AddItemWithItem(item)
		s.rebuilding = false

		row := newRow(chat)
		row.selected = chat.JID == s.selected
		s.rows[chat.JID] = row

		if chat.JID == s.selected {
			s.rebuilding = true
			s.list.SetCurrentItem(item)
			s.rebuilding = false
		}
	}

	s.list.VerticalScrollBar().SetValue(scroll)
	s.list.SetUpdatesEnabled(true)

	if s.materialTimer != nil {
		s.materialTimer.Start(0)
	}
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
	// Estimativa segura do fim da área visível (ItemAt pode falhar nos espaçamentos).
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

	typingName  string
	typingTimer *qt.QTimer
}

// newRow cria apenas o modelo da linha; os widgets entram em mount().
func newRow(chat store.Chat) *rowWidget {
	return &rowWidget{chat: chat, selected: false}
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

	r.name = qt.NewQLabel3(truncate(chat.DisplayName(), 26))
	r.name.SetObjectName(*qt.NewQAnyStringView3("chatName"))

	r.ticksLabel = qt.NewQLabel3("")
	r.ticksLabel.SetFixedSize2(18, 12)
	r.ticksLabel.SetVisible(false)

	r.thumbLabel = qt.NewQLabel3("")
	r.thumbLabel.SetFixedSize2(16, 16)
	r.thumbLabel.SetVisible(false)

	r.senderLabel = qt.NewQLabel3("")
	r.senderLabel.SetStyleSheet("background:transparent;")
	r.senderLabel.SetVisible(false)

	r.preview = qt.NewQLabel3("")
	r.preview.SetObjectName(*qt.NewQAnyStringView3("chatPreview"))

	r.previewRow = qt.NewQWidget2()
	previewLayout := qt.NewQHBoxLayout2()
	previewLayout.SetContentsMargins(0, 0, 0, 0)
	previewLayout.SetSpacing(4)
	previewLayout.AddWidget(r.ticksLabel.QWidget)
	previewLayout.AddWidget(r.thumbLabel.QWidget)
	previewLayout.AddWidget(r.senderLabel.QWidget)
	previewLayout.AddWidget2(r.preview.QWidget, 1)
	r.previewRow.SetLayout(previewLayout.QLayout)

	r.time = qt.NewQLabel3(formatTime(chat.LastMessageAt))
	r.time.SetObjectName(*qt.NewQAnyStringView3("chatTime"))
	r.time.SetAlignment(qt.AlignRight | qt.AlignVCenter)

	r.badge = qt.NewQLabel3("")
	r.badge.SetObjectName(*qt.NewQAnyStringView3("unreadBadge"))
	r.badge.SetAlignment(qt.AlignCenter)
	r.badge.SetFixedHeight(18)
	r.badge.SetMinimumWidth(18)
	if chat.UnreadCount > 0 {
		r.badge.SetText(fmt.Sprintf("%d", chat.UnreadCount))
		r.badge.SetVisible(true)
	} else {
		r.badge.SetVisible(false)
	}

	meta := qt.NewQVBoxLayout2()
	meta.SetSpacing(4)
	meta.SetContentsMargins(0, 0, 0, 0)
	meta.AddWidget(r.time.QWidget)
	meta.AddStretch()
	meta.AddWidget3(r.badge.QWidget, 0, qt.AlignRight)

	text := qt.NewQVBoxLayout2()
	text.SetSpacing(3)
	text.SetContentsMargins(0, 0, 0, 0)
	text.AddWidget(r.name.QWidget)
	text.AddWidget(r.previewRow)

	layout := qt.NewQHBoxLayout2()
	layout.SetContentsMargins(8, 8, 8, 8)
	layout.SetSpacing(10)
	layout.AddWidget(r.avatar.QWidget)
	layout.AddLayout2(text.QLayout, 1)
	layout.AddLayout(meta.QLayout)
	r.root.SetLayout(layout.QLayout)
	r.root.SetFixedHeight(rowHeight)
	r.root.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))

	for _, w := range []*qt.QWidget{
		r.root, r.avatar.QWidget, r.name.QWidget, r.previewRow,
		r.ticksLabel.QWidget, r.thumbLabel.QWidget, r.senderLabel.QWidget,
		r.preview.QWidget, r.time.QWidget, r.badge.QWidget,
	} {
		w.SetAttribute(qt.WA_TransparentForMouseEvents)
	}

	r.refreshPreview()
	r.applySelected(r.selected)
}

func (r *rowWidget) Update(chat store.Chat) {
	r.chat = chat
	if !r.mounted {
		return
	}
	r.name.SetText(truncate(chat.DisplayName(), 26))
	r.refreshPreview()
	r.time.SetText(formatTime(chat.LastMessageAt))
	if chat.UnreadCount > 0 {
		r.badge.SetText(fmt.Sprintf("%d", chat.UnreadCount))
		r.badge.SetVisible(true)
	} else {
		r.badge.SetVisible(false)
	}
	if chat.AvatarPath != r.avatarPath {
		r.setFallbackAvatar(chat)
		r.loadAvatar()
	} else if !r.avatarLoaded && chat.AvatarPath != "" {
		r.loadAvatar()
	}
}

// SetTyping mostra "digitando…" na prévia por alguns segundos.
func (r *rowWidget) SetTyping(name string) {
	r.typingName = name
	if !r.mounted {
		return
	}
	if r.typingTimer == nil {
		r.typingTimer = qt.NewQTimer2(r.root.QObject)
		r.typingTimer.SetSingleShot(true)
		r.typingTimer.SetInterval(6000)
		r.typingTimer.OnTimeout(func() {
			r.typingName = ""
			r.refreshPreview()
		})
	}
	r.typingTimer.Start(6000)
	r.refreshPreview()
}

// ClearTyping remove o indicador de digitação.
func (r *rowWidget) ClearTyping() {
	r.typingName = ""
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

	if r.typingName != "" {
		r.ticksLabel.SetVisible(false)
		r.thumbLabel.SetVisible(false)
		r.senderLabel.SetVisible(false)
		r.preview.SetStyleSheet(fmt.Sprintf("color:%s;font-weight:600;", t.Accent))
		r.preview.SetText("digitando…")
		return
	}
	r.preview.SetStyleSheet("")

	chat := r.chat

	// Ticks (enviada/entregue/lida) como imagem.
	read := chat.PreviewStatus == "read" || chat.PreviewStatus == "played"
	doubled := chat.PreviewStatus != "sent" && chat.PreviewStatus != ""
	if chat.PreviewFromMe && chat.PreviewStatus != "" {
		color := t.Muted
		if read {
			color = "#8ed7ff"
		}
		if path := icons.TickImage(doubled, read, color); path != "" {
			if pixmap := qt.NewQPixmap4(path); !pixmap.IsNull() {
				r.ticksLabel.SetPixmap(pixmap.Scaled3(18, 12, qt.KeepAspectRatio, qt.SmoothTransformation))
				r.ticksLabel.SetVisible(true)
			}
		}
	} else {
		r.ticksLabel.SetVisible(false)
	}

	// Miniatura da última mídia (figurinha/imagem).
	body := store.PlainText(chat.Preview)
	body = strings.ReplaceAll(body, "\n", " ")
	hasThumb := false
	if chat.PreviewThumb != "" {
		if _, statErr := os.Stat(chat.PreviewThumb); statErr == nil {
			if pixmap := avatars.Scaled(chat.PreviewThumb, 16, 16); pixmap != nil {
				r.thumbLabel.SetPixmap(pixmap)
				r.thumbLabel.SetVisible(true)
				hasThumb = true
			}
		}
	}
	if !hasThumb {
		r.thumbLabel.SetVisible(false)
	}

	if strings.TrimSpace(chat.Draft) != "" {
		body = "Rascunho: " + chat.Draft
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
	if chat.Draft == "" {
		if chat.PreviewFromMe {
			sender = "Você:"
		} else if chat.Kind == "group" && strings.TrimSpace(chat.PreviewSender) != "" {
			sender = truncate(chat.PreviewSender, 20) + ":"
		}
	}
	if sender != "" {
		r.senderLabel.SetText(sender)
		r.senderLabel.SetStyleSheet(fmt.Sprintf(
			"color:%s;font-weight:600;background:transparent;", t.Muted,
		))
		r.senderLabel.SetVisible(true)
	} else {
		r.senderLabel.SetVisible(false)
	}

	if chat.MutedUntil > time.Now().UnixMilli() {
		body = "Silenciada · " + body
	}

	r.preview.SetText(truncate(body, 34))
}

func (r *rowWidget) setFallbackAvatar(chat store.Chat) {
	r.avatarPath = chat.AvatarPath
	r.avatarLoaded = false
	r.avatar.Clear()
	r.avatar.SetText(initials(chat.DisplayName()))
	r.avatar.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:24px;color:#ffffff;font-weight:700;font-size:15px;",
		avatarColor(theme.Current(), chat.JID),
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

func chatPreview(chat store.Chat) string {
	preview := store.PlainText(chat.Preview)
	if strings.TrimSpace(chat.Draft) != "" {
		preview = "Rascunho: " + chat.Draft
	}
	if chat.MutedUntil > time.Now().UnixMilli() {
		preview = "Silenciada · " + preview
	}
	return preview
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
	t := theme.Current()
	if selected {
		bg := fmt.Sprintf(
			"qlineargradient(x1:0,y1:0,x2:1,y2:0,stop:0 %s,stop:1 %s)",
			theme.RGBA(t.SelectionFrom, 0.75), theme.RGBA(t.SelectionTo, 0.55),
		)
		r.root.SetStyleSheet(fmt.Sprintf(
			"QWidget#chatRow { background:%s;border:1px solid %s;border-radius:%dpx; }",
			bg, theme.RGBA(t.Accent, 0.35), t.Radius,
		))
	} else {
		r.root.SetStyleSheet(fmt.Sprintf(
			"QWidget#chatRow { background:transparent;border:1px solid transparent;border-radius:%dpx; }"+
				"QWidget#chatRow:hover { background:rgba(255,255,255,0.05); }",
			t.Radius,
		))
	}
}

func initials(name string) string {
	name = strings.TrimPrefix(strings.TrimSpace(name), "~")
	fields := strings.Fields(strings.TrimSpace(name))
	if len(fields) == 0 {
		return "?"
	}
	if len(fields) == 1 {
		runes := []rune(fields[0])
		if len(runes) == 0 {
			return "?"
		}
		if len(runes) >= 2 && isDigits(fields[0]) {
			return string(runes[len(runes)-2:])
		}
		return strings.ToUpper(string(runes[0]))
	}
	first := []rune(fields[0])[0]
	second := []rune(fields[1])[0]
	return strings.ToUpper(string(first) + string(second))
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func avatarColor(t theme.Theme, seed string) string {
	return theme.AvatarColor(t, seed)
}

func truncate(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max-1]) + "…"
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
