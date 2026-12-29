// Package conversation mostra as mensagens da conversa aberta e o compositor.
package conversation

import (
	"context"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/groupview"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/mediaview"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	"github.com/davitostes/zapgo/internal/wa"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
	"github.com/mappu/miqt/qt6/multimedia"
)

const pageSize = 50

// Screen é o painel de conversa.
type Screen struct {
	root  *qt.QWidget
	stack *qt.QStackedWidget
	page  *qt.QFrame

	avatar      *qt.QLabel
	presenceDot *qt.QLabel
	name        *qt.QLabel
	status      *qt.QLabel

	scroll    *qt.QScrollArea
	container *qt.QWidget
	layout    *qt.QVBoxLayout
	moreBtn   *qt.QPushButton

	input  *qt.QLineEdit
	attach *qt.QToolButton
	emoji  *qt.QToolButton
	image  *qt.QToolButton
	record *qt.QToolButton
	send   *qt.QToolButton

	replyTo *store.Message
	editTo  *store.Message

	banner      *qt.QFrame
	bannerIcon  *qt.QLabel
	bannerTitle *qt.QLabel
	bannerText  *qt.QLabel
	chatMenuBtn *qt.QToolButton
	callBtn     *qt.QToolButton
	searchBtn   *qt.QToolButton

	onSearchChat func(string)
	onCall       func(string)

	player      *multimedia.QMediaPlayer
	audioOut    *multimedia.QAudioOutput
	activeAudio *bubble

	recorder      *voiceRecorder
	recordSeconds int
	recordTimer   *qt.QTimer

	mgr  *wa.Manager
	chat store.Chat

	bubbles       map[string]*bubble
	mediaCache    map[string]store.Media
	reactionCache map[string][]store.Reaction
	mentionCache  map[string][]string
	oldestTS      int64
	oldestID      string

	presenceOnline bool
	lastSeen       int64
	typing         bool
	typingSender   string

	typingClear *qt.QTimer
	typingStop  *qt.QTimer
	noticeTimer *qt.QTimer
	notice      string
	connected   bool

	scrollBar      *qt.QScrollBar
	stickToBottom  bool
	suppressScroll bool

	wallpaper        *qt.QPixmap
	wallpaperScaled  *qt.QPixmap
	wallpaperScaledW int
	wallpaperScaledH int
	wallpaperPath    string
	wallpaperOverlay int
	lastDate         string
	lastSender       string
	lastMsgTS        int64

	styleIn       string
	styleOut      string
	styleSticker  string
	scrollTimer   *qt.QTimer
	scrollTicks   int
	jumpTimer     *qt.QTimer
	jumpTarget    *bubble
	loadTimer     *qt.QTimer
	loadBeforeMax int
	loadTicks     int
	downBtn       *qt.QToolButton
}

// New monta o painel.
func New(mgr *wa.Manager) *Screen {
	s := &Screen{
		root:          qt.NewQWidget2(),
		stack:         qt.NewQStackedWidget2(),
		mgr:           mgr,
		bubbles:       map[string]*bubble{},
		mediaCache:    map[string]store.Media{},
		reactionCache: map[string][]store.Reaction{},
		mentionCache:  map[string][]string{},
	}

	placeholder := qt.NewQWidget2()
	placeholderLabel := qt.NewQLabel3("Selecione uma conversa para começar")
	placeholderLabel.SetObjectName(*qt.NewQAnyStringView3("emptyState"))
	placeholderLabel.SetAlignment(qt.AlignCenter)
	phLayout := qt.NewQVBoxLayout2()
	phLayout.AddStretch()
	phLayout.AddWidget(placeholderLabel.QWidget)
	phLayout.AddStretch()
	placeholder.SetLayout(phLayout.QLayout)

	s.page = s.buildPage()

	s.stack.AddWidget(placeholder)
	s.stack.AddWidget(s.page.QWidget)
	s.stack.SetCurrentIndex(0)

	rootLayout := qt.NewQVBoxLayout2()
	rootLayout.SetContentsMargins(0, 0, 0, 0)
	rootLayout.SetSpacing(0)
	rootLayout.AddWidget(s.stack.QWidget)
	s.root.SetLayout(rootLayout.QLayout)

	s.typingClear = qt.NewQTimer2(s.root.QObject)
	s.typingClear.SetSingleShot(true)
	s.typingClear.OnTimeout(func() {
		s.typing = false
		s.refreshStatus()
	})

	s.typingStop = qt.NewQTimer2(s.root.QObject)
	s.typingStop.SetSingleShot(true)
	s.typingStop.OnTimeout(func() {
		if s.chat.JID != "" {
			s.mgr.SendTyping(context.Background(), s.chat.JID, false)
		}
	})

	s.noticeTimer = qt.NewQTimer2(s.root.QObject)
	s.noticeTimer.SetSingleShot(true)
	s.noticeTimer.OnTimeout(func() {
		s.notice = ""
		s.refreshStatus()
	})

	s.recordTimer = qt.NewQTimer2(s.root.QObject)
	s.recordTimer.SetInterval(1000)
	s.recordTimer.OnTimeout(func() {
		s.recordSeconds++
		s.record.SetToolTip(fmt.Sprintf("Parar gravação (%d:%02d)", s.recordSeconds/60, s.recordSeconds%60))
		s.refreshStatus()
	})

	s.scrollTimer = qt.NewQTimer2(s.root.QObject)
	s.scrollTimer.SetInterval(45)
	s.scrollTimer.SetSingleShot(false)
	s.scrollTimer.OnTimeout(func() {
		if !s.stickToBottom || s.scrollTicks <= 0 {
			s.scrollTimer.Stop()
			return
		}
		s.jumpToBottom()
		s.scrollTicks--
	})

	s.jumpTimer = qt.NewQTimer2(s.root.QObject)
	s.jumpTimer.SetSingleShot(true)
	s.jumpTimer.SetInterval(80)
	s.jumpTimer.OnTimeout(func() { s.applyJump() })

	s.loadTimer = qt.NewQTimer2(s.root.QObject)
	s.loadTimer.SetInterval(30)
	s.loadTimer.OnTimeout(func() {
		if s.scrollBar == nil || s.loadBeforeMax == 0 {
			s.loadTimer.Stop()
			return
		}
		maximum := s.scrollBar.Maximum()
		if maximum > s.loadBeforeMax {
			delta := maximum - s.loadBeforeMax
			s.suppressScroll = true
			s.scrollBar.SetValue(s.scrollBar.Value() + delta)
			s.suppressScroll = false
			s.loadBeforeMax = maximum
			s.loadTimer.Stop()
			return
		}
		s.loadTicks--
		if s.loadTicks <= 0 {
			s.loadTimer.Stop()
		}
	})

	s.updateBubbleStyles()
	s.enableDrops(s.root)
	s.applyIcons()

	return s
}

// updateBubbleStyles recalcula os estilos das bolhas uma única vez por troca de tema.
func (s *Screen) updateBubbleStyles() {
	t := theme.Current()
	s.styleIn = t.BubbleInStyle()
	s.styleOut = t.BubbleOutStyle()
	s.styleSticker = "QFrame { background:transparent; border:none; } QFrame QLabel { background:transparent; border:none; }"
}

func (s *Screen) buildPage() *qt.QFrame {
	page := qt.NewQFrame2()
	page.SetObjectName(*qt.NewQAnyStringView3("conversation"))
	page.OnResizeEvent(func(super func(event *qt.QResizeEvent), event *qt.QResizeEvent) {
		super(event)
		s.placeDownButton()
	})

	header := qt.NewQFrame2()
	header.SetObjectName(*qt.NewQAnyStringView3("chatHeader"))
	header.SetAttribute(qt.WA_StyledBackground)
	header.SetFixedHeight(64)

	s.avatar = qt.NewQLabel3("")
	s.avatar.SetFixedSize2(38, 38)
	s.avatar.SetAlignment(qt.AlignCenter)

	s.presenceDot = qt.NewQLabel3("")
	s.presenceDot.SetParent(s.avatar.QWidget)
	s.presenceDot.SetGeometry(25, 25, 12, 12)
	s.presenceDot.SetStyleSheet("background-color:#3ddc84;border-radius:6px;border:2px solid #100b1c;")
	s.presenceDot.SetVisible(false)
	s.presenceDot.Raise()

	s.name = qt.NewQLabel3("")
	s.name.SetObjectName(*qt.NewQAnyStringView3("chatTitle"))
	s.name.SetStyleSheet("font-size:16px;font-weight:700;")
	s.status = qt.NewQLabel3("")
	s.status.SetObjectName(*qt.NewQAnyStringView3("hint"))
	s.status.SetTextFormat(qt.RichText)

	nameCol := qt.NewQVBoxLayout2()
	nameCol.SetContentsMargins(0, 0, 0, 0)
	nameCol.SetSpacing(2)
	nameCol.AddWidget(s.name.QWidget)
	nameCol.AddWidget(s.status.QWidget)

	s.callBtn = qt.NewQToolButton2()
	s.callBtn.SetToolTip("Ligar")
	s.callBtn.SetIconSize(qt.NewQSize2(20, 20))
	s.callBtn.SetFixedSize2(32, 32)
	s.callBtn.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.callBtn.OnClicked(func() {
		if s.onCall != nil && s.chat.JID != "" {
			s.onCall(s.chat.JID)
		}
	})
	s.callBtn.SetVisible(false)

	s.searchBtn = qt.NewQToolButton2()
	s.searchBtn.SetToolTip("Buscar nesta conversa")
	s.searchBtn.SetIconSize(qt.NewQSize2(20, 20))
	s.searchBtn.SetFixedSize2(32, 32)
	s.searchBtn.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.searchBtn.OnClicked(func() {
		if s.onSearchChat != nil && s.chat.JID != "" {
			s.onSearchChat(s.chat.JID)
		}
	})

	s.chatMenuBtn = qt.NewQToolButton2()
	s.chatMenuBtn.SetToolTip("Mais opções")
	s.chatMenuBtn.SetIconSize(qt.NewQSize2(20, 20))
	s.chatMenuBtn.SetFixedSize2(32, 32)
	s.chatMenuBtn.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.chatMenuBtn.OnClicked(func() { s.showChatMenu() })

	headerLayout := qt.NewQHBoxLayout2()
	headerLayout.SetContentsMargins(16, 10, 16, 10)
	headerLayout.SetSpacing(4)
	headerLayout.AddWidget(s.avatar.QWidget)
	headerLayout.AddSpacing(8)
	headerLayout.AddLayout(nameCol.QLayout)
	headerLayout.AddStretch()
	headerLayout.AddWidget(s.callBtn.QWidget)
	headerLayout.AddWidget(s.searchBtn.QWidget)
	headerLayout.AddWidget(s.chatMenuBtn.QWidget)
	header.SetLayout(headerLayout.QLayout)

	s.scroll = qt.NewQScrollArea2()
	s.scroll.SetWidgetResizable(true)
	s.scroll.SetFrameShape(qt.QFrame__NoFrame)
	s.scroll.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	// Barra de rolagem oculta (a rolagem continua pelo mouse/trackpad).
	s.scroll.SetVerticalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	s.scroll.SetStyleSheet("QScrollArea{background:transparent;border:none;}")
	s.scroll.Viewport().SetStyleSheet("background:transparent;")

	s.scrollBar = s.scroll.VerticalScrollBar()
	s.scrollBar.OnRangeChanged(func(minimum, maximum int) {
		if s.stickToBottom {
			s.jumpToBottom()
		}
	})
	s.scrollBar.OnValueChanged(func(value int) {
		maximum := s.scrollBar.Maximum()
		showDown := maximum > 0 && value < maximum-40
		if s.downBtn != nil && showDown != s.downBtn.IsVisible() {
			s.downBtn.SetVisible(showDown)
			if showDown {
				s.placeDownButton()
			}
		}

		if s.suppressScroll {
			return
		}
		if value < maximum-6 {
			// O usuário assumiu o controle: não puxa mais para o fim.
			s.stickToBottom = false
			if s.scrollTimer != nil {
				s.scrollTimer.Stop()
			}
		} else if value >= maximum-2 && maximum > 0 {
			s.stickToBottom = true
		}
	})
	s.scrollBar.OnSliderPressed(func() {
		s.stickToBottom = false
		if s.scrollTimer != nil {
			s.scrollTimer.Stop()
		}
	})

	s.downBtn = qt.NewQToolButton2()
	s.downBtn.SetParent(page.QWidget)
	s.downBtn.SetObjectName(*qt.NewQAnyStringView3("scrollDownBtn"))
	s.downBtn.SetFixedSize2(38, 38)
	s.downBtn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.downBtn.SetToolTip("Ir para o fim da conversa")
	s.downBtn.SetIconSize(qt.NewQSize2(20, 20))
	s.downBtn.SetVisible(false)
	s.downBtn.OnClicked(func() {
		s.stickToBottom = true
		s.jumpToBottom()
		s.downBtn.SetVisible(false)
	})

	s.resetMessages()

	s.input = qt.NewQLineEdit2()
	s.input.SetObjectName(*qt.NewQAnyStringView3("composerInput"))
	s.input.SetPlaceholderText("Digite uma mensagem")
	s.input.SetClearButtonEnabled(true)
	s.input.OnReturnPressed(func() { s.sendCurrent() })
	s.input.OnTextChanged(func(text string) { s.onInputChanged(text) })

	s.attach = qt.NewQToolButton2()
	s.attach.SetIcon(icons.Asset("attach"))
	s.attach.SetIconSize(qt.NewQSize2(20, 20))
	s.attach.SetFixedSize2(36, 36)
	s.attach.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.attach.SetToolTip("Anexar arquivo ou emoji")
	s.attach.SetObjectName(*qt.NewQAnyStringView3("composerBtn"))
	s.attach.OnClicked(func() { s.showAttachMenu() })

	s.record = qt.NewQToolButton2()
	s.record.SetIcon(icons.Asset("mic"))
	s.record.SetIconSize(qt.NewQSize2(20, 20))
	s.record.SetFixedSize2(36, 36)
	s.record.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.record.SetToolTip("Gravar mensagem de voz")
	s.record.SetObjectName(*qt.NewQAnyStringView3("composerBtn"))
	s.record.OnClicked(func() { s.toggleRecording() })

	s.send = qt.NewQToolButton2()
	s.send.SetIcon(icons.Asset("send"))
	s.send.SetIconSize(qt.NewQSize2(20, 20))
	s.send.SetFixedSize2(38, 38)
	s.send.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.send.SetToolTip("Enviar mensagem")
	s.send.SetObjectName(*qt.NewQAnyStringView3("sendBtn"))
	s.send.OnClicked(func() { s.sendCurrent() })

	s.banner = qt.NewQFrame2()
	s.banner.SetObjectName(*qt.NewQAnyStringView3("replyBanner"))
	s.banner.SetVisible(false)

	accent := qt.NewQFrame2()
	accent.SetObjectName(*qt.NewQAnyStringView3("replyAccent"))
	accent.SetFixedWidth(3)

	s.bannerIcon = qt.NewQLabel3("")
	s.bannerIcon.SetFixedSize2(18, 18)
	s.bannerIcon.SetPixmap(icons.AssetColored("reply", theme.Current().Accent, 18).Pixmap2(18, 18))

	s.bannerTitle = qt.NewQLabel3("")
	s.bannerTitle.SetObjectName(*qt.NewQAnyStringView3("replyTitle"))
	s.bannerText = qt.NewQLabel3("")
	s.bannerText.SetObjectName(*qt.NewQAnyStringView3("replyText"))
	s.bannerText.SetWordWrap(false)

	bannerInfo := qt.NewQVBoxLayout2()
	bannerInfo.SetContentsMargins(0, 0, 0, 0)
	bannerInfo.SetSpacing(1)
	bannerInfo.AddWidget(s.bannerTitle.QWidget)
	bannerInfo.AddWidget(s.bannerText.QWidget)

	cancelMode := qt.NewQToolButton2()
	cancelMode.SetIcon(icons.AssetColored("close", theme.Current().Muted, 16))
	cancelMode.SetIconSize(qt.NewQSize2(16, 16))
	cancelMode.SetFixedSize2(28, 28)
	cancelMode.SetToolTip("Cancelar")
	cancelMode.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	cancelMode.OnClicked(func() { s.clearComposerMode() })

	bannerLayout := qt.NewQHBoxLayout2()
	bannerLayout.SetContentsMargins(10, 7, 8, 7)
	bannerLayout.SetSpacing(10)
	bannerLayout.AddWidget(accent.QWidget)
	bannerLayout.AddWidget(s.bannerIcon.QWidget)
	bannerLayout.AddLayout2(bannerInfo.QLayout, 1)
	bannerLayout.AddWidget(cancelMode.QWidget)
	s.banner.SetLayout(bannerLayout.QLayout)

	composer := qt.NewQFrame2()
	composer.SetObjectName(*qt.NewQAnyStringView3("composer"))
	composer.SetAttribute(qt.WA_StyledBackground)
	composerLayout := qt.NewQHBoxLayout2()
	composerLayout.SetContentsMargins(12, 6, 8, 6)
	composerLayout.SetSpacing(4)
	composerLayout.AddWidget2(s.input.QWidget, 1)
	composerLayout.AddWidget(s.attach.QWidget)
	composerLayout.AddWidget(s.record.QWidget)
	composerLayout.AddSpacing(2)
	composerLayout.AddWidget(s.send.QWidget)
	composer.SetLayout(composerLayout.QLayout)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetSpacing(0)
	composerWrap := qt.NewQWidget2()
	wrapLayout := qt.NewQHBoxLayout2()
	wrapLayout.SetContentsMargins(12, 10, 12, 12)
	wrapLayout.SetSpacing(0)
	wrapLayout.AddWidget(composer.QWidget)
	composerWrap.SetLayout(wrapLayout.QLayout)

	layout.AddWidget(header.QWidget)
	layout.AddWidget2(s.scroll.QWidget, 1)
	layout.AddWidget(s.banner.QWidget)
	layout.AddWidget(composerWrap)
	page.SetLayout(layout.QLayout)

	s.setComposerEnabled(false)
	return page
}

// Widget devolve o widget raiz.
func (s *Screen) Widget() *qt.QWidget { return s.root }

// ChatJID devolve o JID aberto.
func (s *Screen) ChatJID() string { return s.chat.JID }

// SetWallpaper define a imagem de fundo e o nível de escurecimento.
func (s *Screen) SetWallpaper(path string, overlay int) {
	s.wallpaperPath = path
	s.wallpaperOverlay = overlay
	s.wallpaper = nil
	s.wallpaperScaled = nil
	if path != "" {
		// Guarda no máximo 2560×1600 para não manter um wallpaper 4K (≈32 MB) na RAM.
		if pixmap := avatars.LoadCapped(path, 2560, 1600); pixmap != nil {
			s.wallpaper = pixmap
		}
	}
	if s.page != nil {
		s.page.Update()
	}
}

// RefreshTheme reaplica cores e ícones no painel aberto.
func (s *Screen) RefreshTheme() {
	s.updateBubbleStyles()
	s.applyIcons()
	for _, b := range s.bubbles {
		b.rebuild(s)
	}
	s.setHeaderAvatar(s.chat)
	s.refreshStatus()
	if s.page != nil {
		s.page.Update()
	}
}

func (s *Screen) placeDownButton() {
	if s.downBtn == nil || s.page == nil {
		return
	}
	width, height := s.page.Width(), s.page.Height()
	if width <= 0 || height <= 0 {
		return
	}
	banner := 0
	if s.banner != nil && s.banner.IsVisible() {
		banner = s.banner.Height()
	}
	x := width - 58
	y := height - 118 - banner
	if y < 72 {
		y = 72
	}
	s.downBtn.Move(x, y)
	s.downBtn.Raise()
}

func (s *Screen) applyIcons() {
	t := theme.Current()
	s.callBtn.SetIcon(icons.AssetColored("phone", t.Muted, 20))
	s.searchBtn.SetIcon(icons.AssetColored("search", t.Muted, 20))
	s.chatMenuBtn.SetIcon(icons.AssetColored("more", t.Muted, 20))
	if s.downBtn != nil {
		s.downBtn.SetIcon(icons.AssetColored("chevron-down", t.Text, 20))
	}
	s.attach.SetIcon(icons.AssetColored("attach", t.Muted, 22))
	s.send.SetIcon(icons.AssetColored("send", t.BubbleOutText, 22))
	s.presenceDot.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:6px;border:2px solid %s;",
		t.Online, t.Panel,
	))
	if s.recorder != nil {
		s.record.SetIcon(icons.AssetColored("stop", "#ffffff", 22))
	} else {
		s.record.SetIcon(icons.AssetColored("mic", t.Muted, 22))
	}
}

// PaintBackground desenha o papel de parede (ou gradiente do tema) e o escurecimento no widget alvo.
func (s *Screen) PaintBackground(target *qt.QWidget) {
	t := theme.Current()
	width, height := target.Width(), target.Height()
	if width <= 0 || height <= 0 {
		return
	}

	painter := qt.NewQPainter2(target.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)

	if s.wallpaper != nil {
		if s.wallpaperScaled == nil || s.wallpaperScaledW != width || s.wallpaperScaledH != height {
			s.wallpaperScaled = s.wallpaper.Scaled3(width, height, qt.KeepAspectRatioByExpanding, qt.SmoothTransformation)
			s.wallpaperScaledW = width
			s.wallpaperScaledH = height
		}
		scaled := s.wallpaperScaled
		painter.DrawPixmap9(-(scaled.Width()-width)/2, -(scaled.Height()-height)/2, scaled)
	} else {
		gradient := qt.NewQLinearGradient3(0, 0, float64(width), float64(height))
		gradient.SetColorAt(0, qt.NewQColor6(t.WallpaperFrom))
		gradient.SetColorAt(1, qt.NewQColor6(t.WallpaperTo))
		painter.FillRect3(target.Rect(), qt.NewQBrush10(gradient.QGradient))
	}

	if s.wallpaperOverlay > 0 {
		overlay := qt.NewQColor6("#000000")
		if !t.Light {
			overlay = qt.NewQColor6(t.WallpaperOverlay)
		}
		overlay.SetAlphaF(float32(s.wallpaperOverlay) / 100)
		painter.FillRect6(target.Rect(), overlay)
	}

	painter.End()
}

// SetConnected habilita o compositor quando há conexão e conversa aberta.
func (s *Screen) SetConnected(connected bool) {
	s.connected = connected
	s.setComposerEnabled(connected && s.chat.JID != "")
}

// Open troca a conversa exibida.
func (s *Screen) Open(chat store.Chat) {
	if s.chat.JID != "" && s.chat.JID != chat.JID {
		_ = s.mgr.SetDraft(s.chat.JID, s.input.Text())
	}

	s.stopAudio()
	s.clearComposerMode()
	avatars.TrimPreviews()
	s.chat = chat
	s.bubbles = map[string]*bubble{}
	s.mediaCache = map[string]store.Media{}
	s.reactionCache = map[string][]store.Reaction{}
	s.mentionCache = map[string][]string{}
	s.presenceOnline = false
	s.lastSeen = 0
	s.typing = false
	s.notice = ""

	s.name.SetText(chat.DisplayName())
	s.setHeaderAvatar(chat)
	if chat.Kind == "group" {
		s.status.SetText("grupo")
	} else {
		s.status.SetText("")
	}

	s.callBtn.SetVisible(chat.Kind != "group")
	s.stack.SetCurrentWidget(s.page.QWidget)
	s.resetMessages()
	s.scroll.SetUpdatesEnabled(false)
	s.container.SetUpdatesEnabled(false)
	s.loadInitial()
	s.container.SetUpdatesEnabled(true)
	s.scroll.SetUpdatesEnabled(true)
	s.setComposerEnabled(s.connected)
	if chat.Draft != "" {
		s.input.SetText(chat.Draft)
	}
	s.input.SetFocus()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s.mgr.OpenChat(ctx, chat.JID)
	}()
	go s.mgr.EnsureAvatar(chat.JID)
}

func (s *Screen) Reload(chatJID string) {
	if chatJID == "" || chatJID != s.chat.JID {
		return
	}
	s.stopAudio()
	s.bubbles = map[string]*bubble{}
	s.mediaCache = map[string]store.Media{}
	s.reactionCache = map[string][]store.Reaction{}
	s.mentionCache = map[string][]string{}
	s.scroll.SetUpdatesEnabled(false)
	s.container.SetUpdatesEnabled(false)
	s.resetMessages()
	s.loadInitial()
	s.container.SetUpdatesEnabled(true)
	s.scroll.SetUpdatesEnabled(true)
}

// OpenAt abre a conversa posicionada em uma mensagem específica.
func (s *Screen) OpenAt(chat store.Chat, messageID string) {
	target, err := s.mgr.Message(messageID)
	if err != nil || target.ChatJID != chat.JID {
		s.Open(chat)
		return
	}

	s.Open(chat)

	s.stopAudio()
	s.bubbles = map[string]*bubble{}
	s.mediaCache = map[string]store.Media{}
	s.reactionCache = map[string][]store.Reaction{}
	s.resetMessages()
	s.lastDate = ""
	s.scroll.SetUpdatesEnabled(false)
	s.container.SetUpdatesEnabled(false)
	defer func() {
		s.container.SetUpdatesEnabled(true)
		s.scroll.SetUpdatesEnabled(true)
	}()

	msgs, err := s.mgr.Messages(chat.JID, target.Timestamp+1, "", pageSize)
	if err != nil {
		return
	}
	s.prefetch(msgs)
	s.layout.SetEnabled(false)
	for _, m := range msgs {
		b := s.newBubble(m, s.chat.Kind == "group")
		s.layout.InsertWidget(s.layout.Count(), b.root)
		s.bubbles[m.ID] = b
	}
	s.layout.SetEnabled(true)
	if len(msgs) > 0 {
		s.oldestTS = msgs[0].Timestamp
		s.oldestID = msgs[0].ID
	}
	s.moreBtn.SetVisible(len(msgs) >= pageSize)
	s.scrollBottom()
	s.setNotice("Mensagem encontrada")
}

// Reset limpa o painel (desconexão ou desvínculo).
func (s *Screen) Reset() {
	if s.chat.JID != "" {
		_ = s.mgr.SetDraft(s.chat.JID, s.input.Text())
	}
	s.clearComposerMode()
	s.stopAudio()
	avatars.Trim()
	s.chat = store.Chat{}
	s.bubbles = map[string]*bubble{}
	s.name.SetText("")
	s.status.SetText("")
	if s.presenceDot != nil {
		s.presenceDot.SetVisible(false)
	}
	s.stack.SetCurrentIndex(0)
	s.setComposerEnabled(false)
}

// Append adiciona uma mensagem nova ao final.
func (s *Screen) Append(m store.Message) {
	if s.chat.JID == "" || m.ChatJID != s.chat.JID {
		return
	}
	if _, exists := s.bubbles[m.ID]; exists {
		return
	}
	atBottom := s.stickToBottom
	s.addDateSeparator(m.Timestamp)
	b := s.newBubble(m, s.chat.Kind == "group")
	s.layout.InsertWidget(s.layout.Count(), b.root)
	s.bubbles[m.ID] = b
	// Só puxa a conversa para o fim se o usuário já estava no fim (ou se a
	// mensagem é minha). Assim rolar o histórico não é interrompido.
	if atBottom || m.FromMe {
		s.scrollBottom()
	}
}

// UpdateStatus aplica recibos às bolhas visíveis.
func (s *Screen) UpdateStatus(ids []string, status string) {
	for _, id := range ids {
		if b := s.bubbles[id]; b != nil {
			b.message.Status = status
			b.refreshMeta()
		}
	}
}

// UpdateMedia aplica o resultado de um download a uma bolha.
func (s *Screen) UpdateMedia(media store.Media, errMsg string) {
	b := s.bubbles[media.MessageID]
	if b == nil {
		return
	}
	if errMsg != "" {
		s.setNotice("Falha ao baixar mídia: " + errMsg)
		return
	}

	b.media = media
	b.rebuild(s)
	if s.stickToBottom {
		s.scrollBottom()
	}

	if b.pendingOpen {
		b.pendingOpen = false
		s.openMedia(b)
	}
	if b.pendingPlay {
		b.pendingPlay = false
		s.playAudio(b)
	}
}

// SetPresence atualiza o "online/visto por último" do cabeçalho.
func (s *Screen) SetPresence(jid string, online bool, lastSeen int64) {
	if s.chat.JID == "" || jid != s.chat.JID {
		return
	}
	s.presenceOnline = online
	s.lastSeen = lastSeen
	s.refreshStatus()
}

// SetTyping mostra "digitando…" no cabeçalho.
func (s *Screen) SetTyping(chatJID, senderJID string, typing bool) {
	if s.chat.JID == "" || chatJID != s.chat.JID {
		return
	}
	s.typing = typing
	s.typingSender = senderJID
	if typing {
		s.typingClear.Start(4000)
	} else {
		s.typingClear.Stop()
	}
	s.refreshStatus()
}

func (s *Screen) resetMessages() {
	s.container = qt.NewQWidget2()
	s.container.SetStyleSheet("background:transparent;")

	s.layout = qt.NewQVBoxLayout2()
	s.layout.SetContentsMargins(12, 8, 12, 8)
	s.layout.SetSpacing(4)

	s.moreBtn = qt.NewQPushButton3("Carregar mensagens anteriores")
	s.moreBtn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
	s.moreBtn.SetFixedHeight(30)
	s.moreBtn.SetVisible(false)
	s.moreBtn.OnClicked(func() { s.loadOlder() })

	// Stretch no topo ancora as mensagens no rodapé quando há poucas.
	s.layout.AddStretch()
	s.layout.AddWidget3(s.moreBtn.QWidget, 0, qt.AlignHCenter)

	s.container.SetLayout(s.layout.QLayout)
	s.scroll.SetWidget(s.container)
}

func (s *Screen) prefetch(msgs []store.Message) {
	if len(msgs) == 0 {
		return
	}
	ids := make([]string, 0, len(msgs))
	quoted := make([]string, 0, 8)
	for _, m := range msgs {
		ids = append(ids, m.ID)
		s.mediaCache[m.ID] = store.Media{}
		s.reactionCache[m.ID] = nil
		if m.QuotedID != "" {
			quoted = append(quoted, m.QuotedID)
		}
	}
	if medias, err := s.mgr.MediasFor(ids); err == nil {
		for id, media := range medias {
			s.mediaCache[id] = media
		}
	}
	if reactions, err := s.mgr.ReactionsFor(ids); err == nil {
		for id, list := range reactions {
			s.reactionCache[id] = list
		}
	}
	if mentions, err := s.mgr.MentionsFor(ids); err == nil {
		for id, list := range mentions {
			s.mentionCache[id] = list
		}
	}
	if len(quoted) > 0 {
		if mentions, err := s.mgr.MentionsFor(quoted); err == nil {
			for id, list := range mentions {
				s.mentionCache[id] = list
			}
		}
	}
}

func (s *Screen) loadInitial() {
	msgs, err := s.mgr.Messages(s.chat.JID, 0, "", pageSize)
	if err != nil {
		return
	}
	s.prefetch(msgs)
	s.lastDate = ""
	s.lastSender = ""
	s.lastMsgTS = 0
	s.layout.SetEnabled(false)
	for _, m := range msgs {
		s.addDateSeparator(m.Timestamp)
		b := s.newBubble(m, s.chat.Kind == "group")
		s.layout.AddWidget(b.root)
		s.bubbles[m.ID] = b
	}
	s.layout.SetEnabled(true)
	if len(msgs) > 0 {
		s.oldestTS = msgs[0].Timestamp
		s.oldestID = msgs[0].ID
	}
	s.moreBtn.SetVisible(len(msgs) >= pageSize)
	s.scrollBottom()
}

func (s *Screen) loadOlder() {
	if s.chat.JID == "" || s.oldestTS == 0 {
		return
	}
	msgs, err := s.mgr.Messages(s.chat.JID, s.oldestTS, s.oldestID, pageSize)
	if err != nil {
		return
	}
	if len(msgs) == 0 {
		s.moreBtn.SetVisible(false)
		return
	}
	s.prefetch(msgs)
	s.container.SetUpdatesEnabled(false)
	defer s.container.SetUpdatesEnabled(true)

	beforeMax := 0
	if s.scrollBar != nil {
		beforeMax = s.scrollBar.Maximum()
	}
	s.stickToBottom = false

	index := 2 // depois do stretch e do botão "carregar anteriores"
	s.layout.SetEnabled(false)
	for _, m := range msgs {
		if _, exists := s.bubbles[m.ID]; exists {
			continue
		}
		b := s.newBubble(m, s.chat.Kind == "group")
		s.layout.InsertWidget(index, b.root)
		s.bubbles[m.ID] = b
		index++
	}
	s.layout.SetEnabled(true)
	s.oldestTS = msgs[0].Timestamp
	s.oldestID = msgs[0].ID
	if len(msgs) < pageSize {
		s.moreBtn.SetVisible(false)
	}
	if s.scrollBar != nil && s.loadTimer != nil {
		s.loadBeforeMax = beforeMax
		s.loadTicks = 20
		s.loadTimer.Start(30)
	}
}

func (s *Screen) newBubble(m store.Message, group bool) *bubble {
	inner := qt.NewQFrame2()
	inner.SetAttribute(qt.WA_StyledBackground)
	if m.FromMe {
		inner.SetObjectName(*qt.NewQAnyStringView3("bubbleOut"))
	} else {
		inner.SetObjectName(*qt.NewQAnyStringView3("bubbleIn"))
	}
	inner.SetMaximumWidth(560)

	content := qt.NewQVBoxLayout2()
	content.SetContentsMargins(10, 6, 10, 6)
	content.SetSpacing(2)
	inner.SetLayout(content.QLayout)

	root := qt.NewQWidget2()
	badge := qt.NewQLabel(root)
	badge.SetFixedSize2(28, 28)
	badge.SetAlignment(qt.AlignCenter)
	badge.SetAttribute(qt.WA_TransparentForMouseEvents)
	badge.SetVisible(false)

	compactSender := group && !m.FromMe && m.SenderJID != "" &&
		m.SenderJID == s.lastSender && (m.Timestamp-s.lastMsgTS) >= 0 && (m.Timestamp-s.lastMsgTS) < 180_000
	if m.FromMe {
		s.lastSender = "me"
	} else {
		s.lastSender = m.SenderJID
	}
	s.lastMsgTS = m.Timestamp

	b := &bubble{
		root:          root,
		inner:         inner,
		screen:        s,
		content:       content,
		replyBadge:    badge,
		message:       m,
		group:         group,
		compactSender: compactSender,
	}
	b.snapTimer = qt.NewQTimer2(root.QObject)
	b.snapTimer.SetInterval(16)
	b.snapTimer.OnTimeout(func() {
		if b.swipeOffset == 0 {
			b.snapTimer.Stop()
			b.replyBadge.SetVisible(false)
			return
		}
		b.swipeOffset = b.swipeOffset * 6 / 10
		if b.swipeOffset > -3 && b.swipeOffset < 3 {
			b.swipeOffset = 0
		}
		b.inner.Move(b.baseInnerX+b.swipeOffset, b.baseInnerY)
		if b.swipeOffset == 0 {
			b.snapTimer.Stop()
			b.replyBadge.SetVisible(false)
		}
	})

	if cached, ok := s.mediaCache[m.ID]; ok {
		b.media = cached
	} else if media, err := s.mgr.Media(m.ID); err == nil {
		b.media = media
	}
	if cached, ok := s.reactionCache[m.ID]; ok {
		b.reactions = cached
	} else if reactions, err := s.mgr.Reactions(m.ID); err == nil {
		b.reactions = reactions
	}
	if cached, ok := s.mentionCache[m.ID]; ok {
		b.mentions = cached
	}
	b.build(s)

	row := qt.NewQHBoxLayout2()
	row.SetContentsMargins(4, 0, 4, 0)
	row.SetSpacing(0)
	if m.FromMe {
		row.AddStretch()
		row.AddWidget(inner.QWidget)
	} else {
		row.AddWidget(inner.QWidget)
		row.AddStretch()
	}
	b.root.SetLayout(row.QLayout)

	b.root.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton {
			b.snapTimer.Stop()
			b.swipeTracking = true
			b.swipeReady = false
			b.swipeStartX = event.GlobalPos().X()
			b.baseInnerX = b.inner.X() - b.swipeOffset
			b.baseInnerY = b.inner.Y()
		}
		super(event)
	})
	b.root.OnMouseMoveEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if !b.swipeTracking {
			super(event)
			return
		}
		raw := event.GlobalPos().X() - b.swipeStartX
		// Amortecimento suave (rubber-band) até ±78px.
		sign := 1.0
		if raw < 0 {
			sign = -1.0
			raw = -raw
		}
		damped := int(sign * (78.0 * (1.0 - math.Exp(-float64(raw)/60.0))))
		b.swipeOffset = damped
		b.inner.Move(b.baseInnerX+damped, b.baseInnerY)

		abs := damped
		if abs < 0 {
			abs = -abs
		}
		ready := abs >= 42
		if ready != b.swipeReady || !b.replyBadge.IsVisible() {
			t := theme.Current()
			bg := theme.RGBA(t.PanelAlt, 0.85)
			iconColor := t.Muted
			if ready {
				bg = t.Accent
				iconColor = "#ffffff"
			}
			b.replyBadge.SetStyleSheet(fmt.Sprintf(
				"background-color:%s;border-radius:14px;border:1px solid %s;",
				bg, theme.RGBA(t.Border, 0.6),
			))
			if pm := icons.ColoredPixmap("reply", iconColor, 15); pm != nil {
				b.replyBadge.SetPixmap(pm)
			}
		}
		b.swipeReady = ready
		if abs > 10 {
			badgeY := b.baseInnerY + (b.inner.Height()-28)/2
			badgeX := b.baseInnerX - 34 + damped/2
			if damped < 0 {
				badgeX = b.baseInnerX + b.inner.Width() + 6 + damped/2
			}
			if badgeX < 4 {
				badgeX = 4
			}
			if maxX := b.root.Width() - 32; maxX > 4 && badgeX > maxX {
				badgeX = maxX
			}
			b.replyBadge.Move(badgeX, badgeY)
			b.replyBadge.SetVisible(true)
			b.replyBadge.Raise()
		} else {
			b.replyBadge.SetVisible(false)
		}
		super(event)
	})
	b.root.OnMouseReleaseEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if b.swipeTracking {
			if b.swipeReady {
				s.setReply(b.message)
			}
			b.snapTimer.Start(16)
		}
		b.swipeTracking = false
		b.swipeReady = false
		super(event)
	})
	b.root.OnMouseDoubleClickEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton {
			s.setReply(b.message)
			return
		}
		super(event)
	})
	b.root.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		s.showMessageMenu(b)
	})

	return b
}

func (s *Screen) addDateSeparator(ts int64) {
	label := dateLabel(ts)
	if label == s.lastDate {
		return
	}
	s.lastDate = label
	s.lastSender = ""
	s.lastMsgTS = 0

	chip := qt.NewQLabel3(label)
	chip.SetObjectName(*qt.NewQAnyStringView3("dateChip"))
	chip.SetAlignment(qt.AlignCenter)

	wrap := qt.NewQWidget2()
	layout := qt.NewQHBoxLayout2()
	layout.SetContentsMargins(0, 8, 0, 4)
	layout.AddStretch()
	layout.AddWidget(chip.QWidget)
	layout.AddStretch()
	wrap.SetLayout(layout.QLayout)
	s.layout.AddWidget(wrap)
}

func dateLabel(ms int64) string {
	t := time.UnixMilli(ms)
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return "Hoje"
	}
	yesterday := now.AddDate(0, 0, -1)
	if t.Year() == yesterday.Year() && t.YearDay() == yesterday.YearDay() {
		return "Ontem"
	}
	return t.Format("02/01/2006")
}

func (s *Screen) scrollBottom() {
	s.stickToBottom = true
	if s.downBtn != nil {
		s.downBtn.SetVisible(false)
	}
	s.jumpToBottom()
	s.scrollTicks = 8
	if s.scrollTimer != nil {
		s.scrollTimer.Start(45)
	}
}

func (s *Screen) jumpToBottom() {
	if s.scrollBar == nil {
		return
	}
	s.suppressScroll = true
	s.scrollBar.SetValue(s.scrollBar.Maximum())
	s.suppressScroll = false
}

func (s *Screen) onInputChanged(text string) {
	if s.chat.JID == "" {
		return
	}
	if strings.TrimSpace(text) == "" {
		s.typingStop.Stop()
		s.mgr.SendTyping(context.Background(), s.chat.JID, false)
		return
	}
	s.mgr.SendTyping(context.Background(), s.chat.JID, true)
	s.typingStop.Start(2500)
}

func (s *Screen) sendCurrent() {
	text := strings.TrimSpace(s.input.Text())
	if text == "" || s.chat.JID == "" || !s.connected {
		return
	}

	chatJID := s.chat.JID
	editID := ""
	if s.editTo != nil {
		editID = s.editTo.ID
	}
	replyID := ""
	if s.replyTo != nil {
		replyID = s.replyTo.ID
	}

	s.input.Clear()
	s.clearComposerMode()
	_ = s.mgr.SetDraft(chatJID, "")
	s.typingStop.Stop()
	s.mgr.SendTyping(context.Background(), chatJID, false)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		var err error
		if editID != "" {
			err = s.mgr.EditMessage(ctx, chatJID, editID, text)
		} else {
			_, err = s.mgr.SendTextQuoted(ctx, chatJID, text, replyID)
		}
		if err == nil {
			return
		}

		mainthread.Start(func() {
			if s.chat.JID != chatJID {
				return
			}
			s.setNotice("Falha ao enviar: " + err.Error())
			if s.input.Text() == "" {
				s.input.SetText(text)
			}
		})
	}()
}

// SetOnSearchChat registra a busca dentro da conversa.
func (s *Screen) SetOnSearchChat(fn func(string)) { s.onSearchChat = fn }

// SetOnCall registra a ação de ligar para a conversa.
func (s *Screen) SetOnCall(fn func(string)) { s.onCall = fn }

// SaveDraft persiste o texto atual do compositor.
func (s *Screen) SaveDraft() {
	if s.chat.JID != "" {
		_ = s.mgr.SetDraft(s.chat.JID, s.input.Text())
	}
}

func (s *Screen) setReply(m store.Message) {
	s.editTo = nil
	s.replyTo = &m
	snippet := m.Content()
	if runes := []rune(snippet); len(runes) > 70 {
		snippet = string(runes[:70]) + "…"
	}
	s.bannerTitle.SetText("Respondendo " + bubbleSender(m))
	s.bannerText.SetText(snippet)
	s.banner.SetVisible(true)
	s.input.SetFocus()
}

func (s *Screen) setEdit(m store.Message) {
	s.replyTo = nil
	s.editTo = &m
	s.bannerTitle.SetText("Editando mensagem")
	s.bannerText.SetText(m.Content())
	s.banner.SetVisible(true)
	s.input.SetText(m.Text)
	s.input.SetFocus()
}

func (s *Screen) clearComposerMode() {
	wasEdit := s.editTo != nil
	s.replyTo = nil
	s.editTo = nil
	if s.banner != nil {
		s.banner.SetVisible(false)
	}
	if wasEdit {
		s.input.Clear()
	}
}

func (s *Screen) showChatMenu() {
	if s.chat.JID == "" {
		return
	}
	chat := s.chat
	muted := chat.MutedUntil > time.Now().UnixMilli()

	menu := qt.NewQMenu(s.root)

	pinLabel := "Fixar conversa"
	if chat.Pinned {
		pinLabel = "Desafixar conversa"
	}
	pin := menu.AddActionWithText(pinLabel)
	pin.OnTriggered(func() {
		_ = s.mgr.SetChatPinned(chat.JID, !chat.Pinned)
		s.refreshChat()
		s.setNotice("Conversa fixada")
		if chat.Pinned {
			s.setNotice("Conversa desafixada")
		}
	})

	if muted {
		unmute := menu.AddActionWithText("Desmutar")
		unmute.OnTriggered(func() {
			_ = s.mgr.SetChatMuted(chat.JID, 0)
			s.refreshChat()
			s.setNotice("Conversa desmutada")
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

	archive := menu.AddActionWithText("Arquivar conversa")
	archive.OnTriggered(func() {
		_ = s.mgr.SetChatArchived(chat.JID, true)
		s.setNotice("Conversa arquivada")
	})

	if chat.Kind == "group" {
		info := menu.AddActionWithText("Informações do grupo")
		info.OnTriggered(func() { groupview.ShowInfo(s.root, s.mgr, chat) })
	} else {
		unblock := menu.AddActionWithText("Desbloquear contato")
		unblock.OnTriggered(func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := s.mgr.BlockContact(ctx, chat.JID, false); err != nil {
					mainthread.Start(func() { s.setNotice("Falha ao desbloquear: " + err.Error()) })
					return
				}
				mainthread.Start(func() { s.setNotice("Contato desbloqueado") })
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
					mainthread.Start(func() { s.setNotice("Falha ao bloquear: " + err.Error()) })
					return
				}
				mainthread.Start(func() { s.setNotice("Contato bloqueado") })
			}()
		})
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
					mainthread.Start(func() { s.setNotice("Falha: " + err.Error()) })
					return
				}
				mainthread.Start(func() { s.setNotice("Mensagens temporárias atualizadas") })
			}()
		})
	}

	if s.onSearchChat != nil {
		search := menu.AddActionWithText("Buscar nesta conversa")
		jid := chat.JID
		search.OnTriggered(func() { s.onSearchChat(jid) })
	}

	menu.ExecWithPos(qt.QCursor_Pos())
}

// RefreshChat atualiza nome/foto da conversa aberta.
func (s *Screen) RefreshChat(chat store.Chat) {
	if chat.JID == "" || chat.JID != s.chat.JID {
		return
	}
	s.chat = chat
	s.name.SetText(chat.DisplayName())
	s.setHeaderAvatar(chat)
}

var mentionTokenPattern = regexp.MustCompile(`@(\d{5,})`)

// mentionPairsFromText resolve menções antigas sem metadados, casando @número
// com o nome do contato.
func (s *Screen) mentionPairsFromText(text string) []MentionPair {
	if s.mgr == nil || !strings.Contains(text, "@") {
		return nil
	}
	matches := mentionTokenPattern.FindAllStringSubmatch(text, 12)
	if len(matches) == 0 {
		return nil
	}
	pairs := make([]MentionPair, 0, len(matches))
	seen := map[string]bool{}
	for _, match := range matches {
		part := match[1]
		if seen[part] {
			continue
		}
		seen[part] = true
		name := sanitizeMentionName(cleanSenderName(s.mgr.NameForUserPart(part)))
		for _, candidate := range s.mgr.MentionCandidates(part) {
			if candidate == "" || seen["u:"+candidate] {
				continue
			}
			seen["u:"+candidate] = true
			display := name
			if display == "" {
				display = "~" + part
			}
			pairs = append(pairs, MentionPair{User: candidate, Name: display})
		}
	}
	return pairs
}

// sanitizeMentionName evita "@@" quando o perfil já começa com @.
func sanitizeMentionName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimSpace(strings.TrimPrefix(name, "@"))
	return name
}

// mentionPairs resolve os nomes das pessoas marcadas com @.
func (s *Screen) mentionPairs(jids []string) []MentionPair {
	if s.mgr == nil {
		return nil
	}
	if len(jids) == 0 {
		return nil
	}
	pairs := make([]MentionPair, 0, len(jids))
	seen := map[string]bool{}
	for _, jid := range jids {
		name := sanitizeMentionName(cleanSenderName(s.mgr.SenderDisplayName(jid)))
		candidates := s.mgr.MentionCandidates(jid)
		if name == "" && len(candidates) > 0 {
			name = "~" + candidates[0]
		}
		for _, candidate := range candidates {
			if candidate == "" || seen[candidate] {
				continue
			}
			seen[candidate] = true
			pairs = append(pairs, MentionPair{User: candidate, Name: name})
		}
	}
	return pairs
}

func (s *Screen) setHeaderAvatar(chat store.Chat) {
	if pixmap := avatars.Rounded(chat.AvatarPath, 36); pixmap != nil {
		s.avatar.SetPixmap(pixmap)
		s.avatar.SetText("")
		s.avatar.SetStyleSheet("")
		return
	}

	label := strings.TrimPrefix(chat.DisplayName(), "~")
	initial := "?"
	for _, r := range label {
		initial = strings.ToUpper(string(r))
		break
	}
	s.avatar.Clear()
	s.avatar.SetText(initial)
	s.avatar.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:18px;color:#ffffff;font-weight:700;font-size:14px;",
		avatarColor(theme.Current(), chat.JID),
	))
}

func avatarColor(t theme.Theme, seed string) string {
	return theme.AvatarColor(t, seed)
}

func (s *Screen) refreshChat() {
	chat, err := s.mgr.Chat(s.chat.JID)
	if err != nil {
		return
	}
	s.chat = chat
}

func (s *Screen) showMessageMenu(b *bubble) {
	if b == nil {
		return
	}
	menu := qt.NewQMenu(s.root)

	reply := menu.AddActionWithText("Responder")
	reply.OnTriggered(func() { s.setReply(b.message) })

	reactAction := menu.AddActionWithText("Reagir…")
	reactAction.OnTriggered(func() { s.showReactionBar(b) })

	if !b.message.Revoked && b.message.Content() != "" {
		forward := menu.AddActionWithText("Encaminhar…")
		forward.OnTriggered(func() { s.forwardMessage(b.message) })
	}

	if b.message.FromMe && b.message.Kind == "text" && !b.message.Revoked {
		edit := menu.AddActionWithText("Editar")
		edit.OnTriggered(func() { s.setEdit(b.message) })
	}
	if b.message.FromMe && !b.message.Revoked {
		del := menu.AddActionWithText("Apagar para todos")
		del.OnTriggered(func() { s.revoke(b) })
	}

	if b.message.Content() != "" {
		copyAction := menu.AddActionWithText("Copiar texto")
		copyAction.OnTriggered(func() {
			qt.QGuiApplication_Clipboard().SetText(b.message.Content())
		})
	}

	starLabel := "Favoritar"
	if b.message.Starred {
		starLabel = "Desfavoritar"
	}
	star := menu.AddActionWithText(starLabel)
	star.OnTriggered(func() { s.toggleStar(b) })

	info := menu.AddActionWithText("Informações da mensagem")
	info.OnTriggered(func() { s.showMessageInfo(b) })

	menu.ExecWithPos(qt.QCursor_Pos())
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
	if b == nil {
		return
	}
	t := theme.Current()
	popup := qt.NewQDialog(s.root)
	popup.SetWindowFlags(qt.Popup | qt.FramelessWindowHint)
	popup.SetStyleSheet(fmt.Sprintf(
		"QDialog { background-color:%s; border:1px solid %s; border-radius:20px; }"+
			"QToolButton { background:transparent; border:none; border-radius:16px; font-size:20px; }"+
			"QToolButton:hover { background-color:%s; }",
		t.PanelAlt, theme.RGBA(t.Border, 0.7), theme.RGBA(t.Accent, 0.25),
	))

	row := qt.NewQHBoxLayout2()
	row.SetContentsMargins(8, 6, 8, 6)
	row.SetSpacing(4)
	for _, emoji := range []string{"👍", "❤️", "😂", "😮", "😢", "🙏", "🔥", "👏"} {
		value := emoji
		btn := qt.NewQToolButton2()
		btn.SetText(value)
		btn.SetFixedSize2(34, 34)
		btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		btn.OnClicked(func() {
			popup.Accept()
			s.react(b, value)
		})
		row.AddWidget(btn.QWidget)
	}
	popup.SetLayout(row.QLayout)
	popup.AdjustSize()

	pos := qt.QCursor_Pos()
	popup.Move(pos.X()-popup.Width()/2, pos.Y()-popup.Height()-8)
	popup.Exec()
}

func (s *Screen) react(b *bubble, emoji string) {
	chatJID := s.chat.JID
	messageID := b.message.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.mgr.SendReaction(ctx, chatJID, messageID, emoji); err != nil {
			mainthread.Start(func() { s.setNotice("Falha ao reagir: " + err.Error()) })
		}
	}()
}

func (s *Screen) revoke(b *bubble) {
	if b.message.ID == "" {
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
	chatJID := s.chat.JID
	messageID := b.message.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.mgr.RevokeMessage(ctx, chatJID, messageID); err != nil {
			mainthread.Start(func() { s.setNotice("Falha ao apagar: " + err.Error()) })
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

func (s *Screen) forwardMessage(m store.Message) {
	chats, err := s.mgr.Chats(100)
	if err != nil || len(chats) == 0 {
		return
	}

	shell := modal.NewShell(s.root, "Encaminhar mensagem", "Escolha a conversa que vai receber a mensagem.")
	shell.SetMinimumWidth(460)
	shell.Resize(480, 560)

	list := modal.List()
	for _, chat := range chats {
		preview := store.PlainText(chat.Preview)
		preview = strings.ReplaceAll(preview, "\n", " ")
		if strings.TrimSpace(preview) == "" {
			preview = "Sem mensagens ainda"
		}
		row := modal.Row(modal.RowOptions{
			Badge:    chat.DisplayName(),
			Title:    chat.DisplayName(),
			Subtitle: preview,
		})
		item := modal.AddRow(list, row)
		item.SetData(256, qt.NewQVariant11(chat.JID))
	}

	forwardBtn := modal.Primary("Encaminhar")
	forwardBtn.SetEnabled(false)

	sendTo := func(item *qt.QListWidgetItem) {
		if item == nil {
			return
		}
		v := item.Data(256)
		if v == nil {
			return
		}
		targetJID := v.ToString()
		shell.Accept()
		text := m.Content()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if _, err := s.mgr.SendTextQuoted(ctx, targetJID, text, ""); err != nil {
				mainthread.Start(func() { s.setNotice("Falha ao encaminhar: " + err.Error()) })
				return
			}
			mainthread.Start(func() { s.setNotice("Mensagem encaminhada") })
		}()
	}
	list.OnItemDoubleClicked(sendTo)
	list.OnItemActivated(sendTo)
	list.OnItemSelectionChanged(func() {
		forwardBtn.SetEnabled(list.CurrentItem() != nil)
	})
	forwardBtn.SetDefault(true)

	cancelBtn := modal.Secondary("Cancelar")
	cancelBtn.OnClicked(func() { shell.Reject() })
	forwardBtn.OnClicked(func() { sendTo(list.CurrentItem()) })
	shell.Footer(cancelBtn, forwardBtn)

	shell.AddExpanding(list.QWidget)
	shell.Exec()
}

// UpdateMessage aplica uma edição/revogação vinda do WhatsApp.
func (s *Screen) UpdateMessage(m store.Message) {
	b := s.bubbles[m.ID]
	if b == nil {
		return
	}
	if m.ChatJID != s.chat.JID {
		return
	}
	b.message = m
	b.rebuild(s)
}

// UpdateReactions aplica reações vindas do WhatsApp.
func (s *Screen) UpdateReactions(messageID string, reactions []store.Reaction) {
	b := s.bubbles[messageID]
	if b == nil {
		return
	}
	b.reactions = reactions
	b.rebuild(s)
}

func (s *Screen) showAttachMenu() {
	if s.chat.JID == "" || !s.connected {
		return
	}
	t := theme.Current()
	menu := qt.NewQMenu(s.root)

	fileAction := menu.AddAction2(icons.AssetColored("attach", t.Muted, 16), "Arquivo…")
	fileAction.OnTriggered(func() { s.attachFiles() })

	imageAction := menu.AddAction2(icons.AssetColored("image", t.Muted, 16), "Imagem…")
	imageAction.OnTriggered(func() { s.attachImages() })

	emojiAction := menu.AddAction2(icons.AssetColored("smile", t.Muted, 16), "Emoji…")
	emojiAction.OnTriggered(func() { s.showEmojiPicker() })

	stickersAction := menu.AddAction2(icons.AssetColored("sticker", t.Muted, 16), "Figurinhas…")
	stickersAction.OnTriggered(func() { s.showStickerPicker() })

	menu.ExecWithPos(qt.QCursor_Pos())
}

// jumpToMessage rola até a mensagem citada, carregando páginas antigas se preciso.
func (s *Screen) jumpToMessage(messageID string) {
	if messageID == "" {
		return
	}
	target := s.bubbles[messageID]
	for i := 0; target == nil && i < 20; i++ {
		if !s.moreBtn.IsVisible() || s.oldestTS == 0 {
			break
		}
		s.loadOlder()
		target = s.bubbles[messageID]
	}
	if target == nil {
		s.setNotice("Mensagem original não encontrada")
		return
	}

	s.stickToBottom = false
	if s.scrollTimer != nil {
		s.scrollTimer.Stop()
	}

	// Espera o layout recalcular (principalmente após carregar páginas antigas).
	s.jumpTarget = target
	if s.jumpTimer != nil {
		s.jumpTimer.Start(80)
	} else {
		s.applyJump()
	}
}

func (s *Screen) applyJump() {
	target := s.jumpTarget
	if target == nil {
		return
	}
	if s.scrollBar != nil && s.container != nil {
		pos := target.root.MapTo2(s.container, qt.NewQPoint2(0, 0)).Y()
		value := pos - 80
		if value < 0 {
			value = 0
		}
		if maximum := s.scrollBar.Maximum(); value > maximum {
			value = maximum
		}
		s.suppressScroll = true
		s.scrollBar.SetValue(value)
		s.suppressScroll = false
	}
	target.flash(s)
}

// JumpToLastQuoted salta para a mensagem citada mais recente (debug/preview).
func (s *Screen) JumpToLastQuoted() {
	var target *bubble
	for _, b := range s.bubbles {
		if b.message.QuotedID == "" {
			continue
		}
		if target == nil || b.message.Timestamp > target.message.Timestamp {
			target = b
		}
	}
	if target != nil {
		s.jumpToMessage(target.message.QuotedID)
	}
}

// ShowLastMessageInfo abre as informações da última mensagem enviada (debug/preview).
func (s *Screen) ShowLastMessageInfo() {
	var target *bubble
	for _, b := range s.bubbles {
		if !b.message.FromMe {
			continue
		}
		if target == nil || b.message.Timestamp > target.message.Timestamp {
			target = b
		}
	}
	if target != nil {
		s.showMessageInfo(target)
	}
}

// ShowStickerPicker abre o seletor de figurinhas favoritas.
func (s *Screen) ShowStickerPicker() { s.showStickerPicker() }

// showStickerPicker mostra as figurinhas favoritas sincronizadas do celular.
func (s *Screen) showStickerPicker() {
	if s.chat.JID == "" || !s.connected {
		return
	}
	stickers, err := s.mgr.StickerFavorites()
	if err != nil {
		s.setNotice("Falha ao carregar figurinhas: " + err.Error())
		return
	}

	t := theme.Current()
	popup := qt.NewQDialog(s.root)
	popup.SetWindowFlags(qt.Popup | qt.FramelessWindowHint)
	popup.SetStyleSheet(fmt.Sprintf(
		"QDialog { background-color:%s; border:1px solid %s; border-radius:16px; }"+
			"QToolButton { background:transparent; border:none; border-radius:12px; }"+
			"QToolButton:hover { background-color:%s; }"+
			"QLabel#hint { color:%s; }",
		t.PanelAlt, theme.RGBA(t.Border, 0.7), theme.RGBA(t.Accent, 0.22), t.Muted,
	))

	columns := 5
	const cell = 80
	const gap = 6

	content := qt.NewQVBoxLayout2()
	content.SetContentsMargins(12, 10, 12, 12)
	content.SetSpacing(8)

	title := qt.NewQLabel3("Figurinhas favoritas")
	title.SetObjectName(*qt.NewQAnyStringView3("hint"))
	content.AddWidget(title.QWidget)

	var rowLayout *qt.QHBoxLayout
	column := 0
	shown := 0
	flushRow := func() {
		if rowLayout == nil {
			return
		}
		rowLayout.AddStretch()
		content.AddLayout(rowLayout.QLayout)
		rowLayout = nil
	}

	for _, sticker := range stickers {
		if sticker.Path == "" || sticker.Lottie {
			continue
		}
		pixmap := avatars.Scaled(sticker.Path, cell, cell)
		if pixmap == nil {
			continue
		}

		if rowLayout == nil {
			rowLayout = qt.NewQHBoxLayout2()
			rowLayout.SetContentsMargins(0, 0, 0, 0)
			rowLayout.SetSpacing(gap)
		}

		hash := sticker.Hash
		btn := qt.NewQToolButton2()
		btn.SetIcon(qt.NewQIcon2(pixmap))
		btn.SetIconSize(pixmap.Size())
		btn.SetFixedSize2(cell, cell)
		btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		btn.SetToolTip("Enviar figurinha")
		btn.OnClicked(func() {
			popup.Accept()
			s.sendSticker(hash)
		})
		rowLayout.AddWidget(btn.QWidget)

		shown++
		column++
		if column == columns {
			flushRow()
			column = 0
		}
	}
	flushRow()

	if shown == 0 {
		empty := qt.NewQLabel3("Nenhuma figurinha favorita ainda.\nFavorite figurinhas no WhatsApp do celular\npara elas aparecerem aqui.")
		empty.SetObjectName(*qt.NewQAnyStringView3("hint"))
		empty.SetAlignment(qt.AlignCenter)
		empty.SetWordWrap(true)
		content.AddWidget(empty.QWidget)
	}

	popup.SetLayout(content.QLayout)
	popup.SetFixedWidth(12*2 + columns*cell + (columns-1)*gap)
	popup.AdjustSize()
	popup.SetFixedWidth(12*2 + columns*cell + (columns-1)*gap)

	popup.AdjustSize()

	if shot := os.Getenv("ZAPGO_PICKER_SHOT"); shot != "" {
		popup.Show()
		for i := 0; i < 10; i++ {
			qt.QCoreApplication_ProcessEvents()
		}
		popup.Grab().Save(shot)
		popup.Accept()
		return
	}

	pos := qt.QCursor_Pos()
	width := popup.SizeHint().Width()
	popup.Move(pos.X()-width/2, pos.Y()-popup.SizeHint().Height()-12)
	popup.Exec()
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
			mainthread.Start(func() { s.setNotice("Falha ao enviar figurinha: " + err.Error()) })
			return
		}
		mainthread.Start(func() { s.setNotice("") })
	}()
}

func (s *Screen) showEmojiPicker() {
	t := theme.Current()
	popup := qt.NewQDialog(s.root)
	popup.SetWindowFlags(qt.Popup | qt.FramelessWindowHint)
	popup.SetStyleSheet(fmt.Sprintf(
		"QDialog { background-color:%s; border:1px solid %s; border-radius:14px; }"+
			"QToolButton { background:transparent; border:none; border-radius:8px; font-size:20px; }"+
			"QToolButton:hover { background-color:%s; }",
		t.PanelAlt, theme.RGBA(t.Border, 0.7), theme.RGBA(t.Accent, 0.25),
	))

	grid := qt.NewQGridLayout2()
	grid.SetContentsMargins(10, 10, 10, 10)
	grid.SetSpacing(4)
	emojis := []string{
		"😀", "😁", "😂", "🤣", "😊", "😍",
		"😘", "😎", "🤔", "😅", "👍", "👎",
		"👏", "🙏", "❤️", "🔥", "🎉", "✅",
		"❌", "😢", "😭", "😮", "😴", "🤝",
	}
	for i, emoji := range emojis {
		value := emoji
		btn := qt.NewQToolButton2()
		btn.SetText(value)
		btn.SetFixedSize2(36, 36)
		btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		btn.OnClicked(func() {
			s.input.Insert(value)
			popup.Accept()
			s.input.SetFocus()
		})
		grid.AddWidget2(btn.QWidget, i/6, i%6)
	}
	popup.SetLayout(grid.QLayout)
	popup.AdjustSize()

	pos := qt.QCursor_Pos()
	popup.Move(pos.X()-popup.Width()/2, pos.Y()-popup.Height()-12)
	popup.Exec()
}

func (s *Screen) attachImages() {
	if s.chat.JID == "" || !s.connected {
		return
	}
	files := qt.QFileDialog_GetOpenFileNames4(
		s.root, "Enviar imagens", "",
		"Imagens (*.jpg *.jpeg *.png *.webp *.gif)",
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

	caption, ok := modal.Prompt(s.root, "Enviar arquivo", "Legenda (opcional):", "")
	if !ok {
		return
	}

	chatJID := s.chat.JID
	s.setNotice("Enviando arquivo…")

	go func() {
		var lastErr error
		for _, path := range paths {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			_, err := s.mgr.SendMedia(ctx, chatJID, path, caption, false)
			cancel()
			if err != nil {
				lastErr = err
				break
			}
		}

		mainthread.Start(func() {
			if lastErr != nil {
				s.setNotice("Falha ao enviar: " + lastErr.Error())
			} else {
				s.setNotice("")
			}
		})
	}()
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
	s.recordSeconds = 0
	s.record.SetIcon(icons.Asset("stop"))
	s.record.SetToolTip("Parar gravação (0:00)")
	s.record.SetStyleSheet("QToolButton{background:#8f2f4d;border-radius:10px;}")
	s.recordTimer.Start(1000)
	s.refreshStatus()
	s.attach.SetEnabled(false)
	s.send.SetEnabled(false)
	s.input.SetEnabled(false)
}

func (s *Screen) finishRecording() {
	rec := s.recorder
	s.recorder = nil
	s.recordTimer.Stop()
	s.record.SetIcon(icons.Asset("mic"))
	s.record.SetToolTip("Gravar mensagem de voz")
	s.record.SetStyleSheet("")
	s.attach.SetEnabled(s.connected && s.chat.JID != "")
	s.send.SetEnabled(s.connected && s.chat.JID != "")
	s.input.SetEnabled(s.connected && s.chat.JID != "")

	if rec == nil {
		return
	}

	path, err := rec.Stop()
	if err != nil {
		s.setNotice("Falha na gravação: " + err.Error())
		return
	}
	if info, statErr := os.Stat(path); statErr != nil || info.Size() == 0 {
		_ = os.Remove(path)
		s.setNotice("Gravação vazia")
		return
	}

	chatJID := s.chat.JID
	s.setNotice("Enviando áudio…")
	go func() {
		defer os.Remove(path)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, err := s.mgr.SendMedia(ctx, chatJID, path, "", true)

		mainthread.Start(func() {
			if err != nil {
				s.setNotice("Falha ao enviar áudio: " + err.Error())
				return
			}
			s.setNotice("")
		})
	}()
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
	s.record.SetEnabled(enabled)
	s.send.SetEnabled(enabled)
	if enabled {
		s.input.SetFocus()
	}
}

func (s *Screen) setNotice(text string) {
	s.notice = text
	if text == "" {
		s.noticeTimer.Stop()
		s.refreshStatus()
		return
	}
	s.status.SetText(text)
	s.noticeTimer.Start(5000)
}

func (s *Screen) refreshStatus() {
	if s.chat.JID == "" {
		s.status.SetText("")
		return
	}
	if s.notice != "" {
		s.status.SetText(s.notice)
		return
	}
	if s.recorder != nil {
		s.status.SetText(fmt.Sprintf("Gravando… %d:%02d", s.recordSeconds/60, s.recordSeconds%60))
		return
	}
	if s.presenceDot != nil {
		s.presenceDot.SetVisible(s.presenceOnline && !s.typing)
	}
	if s.typing {
		if s.chat.Kind == "group" && s.typingSender != "" {
			who := ""
			if s.mgr != nil {
				who = cleanSenderName(s.mgr.SenderDisplayName(s.typingSender))
			}
			if who == "" {
				if u := jidUser(s.typingSender); u != "" {
					who = "~" + u
				}
			}
			if who != "" {
				s.status.SetText(who + " digitando…")
			} else {
				s.status.SetText("digitando…")
			}
		} else {
			s.status.SetText("digitando…")
		}
		return
	}
	if s.chat.Kind == "group" {
		s.status.SetText("grupo")
		return
	}
	switch {
	case s.presenceOnline:
		s.status.SetText("online")
	case s.lastSeen > 0:
		s.status.SetText(lastSeenText(s.lastSeen))
	default:
		s.status.SetText("")
	}
}

type bubble struct {
	root          *qt.QWidget
	inner         *qt.QFrame
	content       *qt.QVBoxLayout
	replyBadge    *qt.QLabel
	flashTimer    *qt.QTimer
	quote         *qt.QFrame
	quoteText     *qt.QLabel
	quoteRaw      string
	snapTimer     *qt.QTimer
	screen        *Screen
	message       store.Message
	media         store.Media
	group         bool
	compactSender bool
	inlineMeta    bool
	mentions      []string

	text   *qt.QLabel
	meta   *qt.QLabel
	ticks  *tickMarks
	inline *qt.QWidget

	playBtn     *qt.QToolButton
	reactionLbl *qt.QLabel
	reactions   []store.Reaction

	pendingOpen   bool
	pendingPlay   bool
	downloadTried bool

	swipeTracking bool
	swipeReady    bool
	swipeStartX   int
	swipeOffset   int
	baseInnerX    int
	baseInnerY    int
}

func (b *bubble) build(s *Screen) {
	t := theme.Current()
	plainSticker := b.message.Kind == "sticker" && !b.message.Revoked && b.message.QuotedID == ""
	if plainSticker {
		b.inner.SetStyleSheet(s.styleSticker)
		b.content.SetContentsMargins(4, 2, 4, 2)
	} else if b.message.FromMe {
		b.inner.SetStyleSheet(s.styleOut)
		b.content.SetContentsMargins(11, 6, 11, 6)
	} else {
		b.inner.SetStyleSheet(s.styleIn)
		b.content.SetContentsMargins(11, 6, 11, 6)
	}

	b.text = nil
	b.meta = nil
	b.ticks = nil
	b.playBtn = nil
	b.reactionLbl = nil
	b.quote = nil
	b.inline = nil
	b.quoteText = nil
	b.quoteRaw = ""
	b.inlineMeta = false
	clearLayout(b.content.QLayout)

	if b.group && !b.message.FromMe && !b.compactSender && !plainSticker {
		if senderName := bubbleSender(b.message); senderName != "" {
			sender := qt.NewQLabel3(senderName)
			sender.SetObjectName(*qt.NewQAnyStringView3("bubbleSender"))
			sender.SetStyleSheet(fmt.Sprintf(
				"color:%s;font-size:12px;font-weight:700;background:transparent;border:none;",
				avatarColor(t, b.message.SenderJID),
			))
			sender.SetWordWrap(false)
			sender.SetAttribute(qt.WA_TransparentForMouseEvents)
			b.content.AddWidget(sender.QWidget)
		}
	}

	if b.message.Forwarded > 0 && !b.message.Revoked {
		fwText := "↪ Encaminhada"
		if b.message.Forwarded >= 2 {
			fwText = "↪↪ Encaminhada com frequência"
		}
		fw := qt.NewQLabel3(fwText)
		fw.SetObjectName(*qt.NewQAnyStringView3("forwardedLabel"))
		fw.SetAttribute(qt.WA_TransparentForMouseEvents)
		b.content.AddWidget(fw.QWidget)
	}

	if b.message.QuotedID != "" && !b.message.Revoked {
		quotePairs := s.mentionPairs(s.mentionCache[b.message.QuotedID])
		if len(quotePairs) == 0 && b.group {
			quotePairs = s.mentionPairsFromText(b.message.QuotedText)
		}
		quotedID := b.message.QuotedID
		if quote := quoteBlock(b.message, quotePairs, func() {
			s.jumpToMessage(quotedID)
		}); quote != nil {
			b.quote = quote.frame
			b.quoteText = quote.text
			b.quoteRaw = quote.text.Text()
			b.content.AddWidget(quote.frame.QWidget)
		}
	}

	if area := s.buildMedia(b); area != nil {
		b.content.AddWidget(area)
	}

	content := ""
	switch b.message.Kind {
	case "image", "video", "voice", "audio", "document", "sticker":
		content = strings.TrimSpace(b.message.Caption)
		if b.message.Revoked {
			content = b.message.Content()
		}
	default:
		content = b.message.Content()
	}

	b.meta = qt.NewQLabel3(metaText(b.message))
	b.meta.SetObjectName(*qt.NewQAnyStringView3("bubbleMeta"))
	b.meta.SetAlignment(qt.AlignRight | qt.AlignBottom)
	b.meta.SetAttribute(qt.WA_TransparentForMouseEvents)
	if b.message.FromMe {
		doubled, read := tickState(b.message.Status)
		b.ticks = newTickMarks(doubled, read)
	}
	if plainSticker {
		b.meta.SetStyleSheet(fmt.Sprintf(
			"background-color:%s;color:%s;border-radius:8px;padding:1px 6px;font-size:10px;",
			theme.RGBA(t.Panel, 0.72), t.Muted,
		))
	}

	pairs := s.mentionPairs(b.mentions)
	if b.group && !b.message.FromMe {
		// Completa com menções que não vieram nos metadados (mensagens antigas
		// ou JIDs que o WhatsApp não incluiu).
		pairs = append(pairs, s.mentionPairsFromText(content)...)
	}
	mentionHTML, hasMentions := renderMessageHTML(content, pairs)

	canInline := content != "" &&
		b.message.Kind == "text" &&
		b.message.QuotedID == "" &&
		b.message.Forwarded == 0 &&
		!hasMentions &&
		!strings.Contains(content, "\n") &&
		len([]rune(content)) <= 24

	if content != "" {
		b.text = qt.NewQLabel3("")
		b.text.SetWordWrap(!canInline)
		b.text.SetMaximumWidth(520)
		// Texto selecionável e links clicáveis (o slide continua valendo nas
		// áreas não textuais da bolha).
		b.text.SetOpenExternalLinks(true)
		b.text.SetTextInteractionFlags(qt.TextSelectableByMouse | qt.LinksAccessibleByMouse)
		b.text.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
			s.showMessageMenu(b)
		})
		b.text.OnMouseReleaseEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
			super(event)
			if event.Button() != qt.LeftButton || b.text == nil {
				return
			}
			if b.text.HasSelectedText() {
				selected := strings.TrimSpace(b.text.SelectedText())
				if selected != "" {
					qt.QGuiApplication_Clipboard().SetText(selected)
					s.setNotice("Texto selecionado copiado")
				}
			}
		})

		// Menções viram HTML com destaque; sem menções, texto puro quando possível.
		if hasMentions {
			b.text.SetTextFormat(qt.RichText)
			b.text.SetText(mentionHTML)
		} else if needsRichText(content) {
			b.text.SetTextFormat(qt.RichText)
			b.text.SetText(whatsappHTML(content))
		} else {
			b.text.SetTextFormat(qt.PlainText)
			b.text.SetText(content)
		}

		if b.message.Revoked {
			b.text.SetStyleSheet("font-style:italic;color:#9fb8b0;")
		}
	}

	if canInline {
		b.inlineMeta = true
		inlineRow := qt.NewQWidget2()
		inlineRow.SetAttribute(qt.WA_TransparentForMouseEvents)
		inlineLayout := qt.NewQHBoxLayout2()
		inlineLayout.SetContentsMargins(0, 1, 0, 1)
		inlineLayout.SetSpacing(10)
		inlineLayout.AddWidget2(b.text.QWidget, 1)
		inlineLayout.AddWidget3(b.meta.QWidget, 0, qt.AlignRight|qt.AlignBottom)
		if tickWidget := b.ticks.widgetOrNil(); tickWidget != nil {
			inlineLayout.AddWidget3(tickWidget, 0, qt.AlignRight|qt.AlignBottom)
		}
		inlineRow.SetLayout(inlineLayout.QLayout)
		b.inline = inlineRow
		b.content.AddWidget(inlineRow)
	} else {
		if b.text != nil {
			b.content.AddWidget(b.text.QWidget)
		}
		metaRow := qt.NewQWidget2()
		metaRow.SetAttribute(qt.WA_TransparentForMouseEvents)
		metaLayout := qt.NewQHBoxLayout2()
		metaLayout.SetContentsMargins(0, 0, 0, 0)
		metaLayout.SetSpacing(4)
		metaLayout.AddStretch()
		metaLayout.AddWidget(b.meta.QWidget)
		if tickWidget := b.ticks.widgetOrNil(); tickWidget != nil {
			metaLayout.AddWidget3(tickWidget, 0, qt.AlignVCenter)
		}
		metaRow.SetLayout(metaLayout.QLayout)
		b.content.AddWidget(metaRow)
	}

	if summary := reactionSummary(b.reactions); summary != "" {
		b.reactionLbl = qt.NewQLabel3(summary)
		b.reactionLbl.SetObjectName(*qt.NewQAnyStringView3("reactionPill"))
		b.reactionLbl.SetAlignment(qt.AlignLeft | qt.AlignVCenter)
		b.reactionLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
		b.content.AddWidget3(b.reactionLbl.QWidget, 0, qt.AlignLeft)
	}

	b.applyWidth()
}

func (b *bubble) applyWidth() {
	width := 0
	switch b.message.Kind {
	case "image":
		width = 300
		if b.media.Width > 0 && b.media.Height > 0 {
			scale := math.Min(320.0/float64(b.media.Width), 440.0/float64(b.media.Height))
			if scale > 1 {
				scale = 1
			}
			width = int(float64(b.media.Width)*scale) + 22
			if width < 180 {
				width = 180
			}
		}
	case "sticker":
		width = 178
	case "video":
		width = 320
	case "voice", "audio":
		width = 260
	case "document":
		width = 320
	}

	if content := b.message.Content(); content != "" && b.message.Kind == "text" {
		w := 0
		if b.text != nil {
			metrics := b.text.FontMetrics()
			if metrics != nil {
				w = metrics.HorizontalAdvance(strings.ReplaceAll(content, "\n", " "))
			}
		}
		if w <= 0 {
			w = bubbleWidth(content)
		} else {
			w += 26 // margens internas da bolha
		}

		if b.inlineMeta && b.inline != nil {
			// Deixa o layout dizer a largura real (texto + horário + ticks).
			if hint := b.inline.SizeHint(); hint != nil {
				w = hint.Width() + 26
			}
		}

		if b.group && !b.message.FromMe && !b.compactSender {
			sw := 0
			if b.text != nil {
				if metrics := b.text.FontMetrics(); metrics != nil {
					sw = metrics.HorizontalAdvance(bubbleSender(b.message)) + 28
				}
			}
			if sw > w {
				w = sw
			}
		}
		if b.message.Forwarded >= 2 && w < 220 {
			w = 220
		} else if b.message.Forwarded == 1 && w < 140 {
			w = 140
		}
		if w > width {
			width = w
		}
	} else if caption := strings.TrimSpace(b.message.Caption); caption != "" {
		if w := bubbleWidth(caption); w > width {
			width = w
		}
	}

	if b.message.QuotedID != "" && width < 190 {
		width = 190
	}
	if width < 92 {
		width = 92
	}
	if width > 520 {
		width = 520
	}
	if b.screen != nil && b.screen.scroll != nil {
		if available := b.screen.scroll.Viewport().Width() - 44; available > 140 && width > available {
			width = available
		}
	}

	if b.quote != nil {
		quoteWidth := width - 22
		if quoteWidth < 120 {
			quoteWidth = 120
		}
		b.quote.SetFixedWidth(quoteWidth)
		if b.quoteText != nil {
			inner := quoteWidth - 24
			if inner < 40 {
				inner = 40
			}
			chars := inner / 7
			if chars < 8 {
				chars = 8
			}
			b.quoteText.SetText(elideText(b.quoteRaw, chars))
			b.quoteText.SetFixedWidth(inner)
		}
	}

	b.inner.SetFixedWidth(width)
	if b.text != nil && !b.inlineMeta {
		b.text.SetMinimumWidth(0)
		b.text.SetMaximumWidth(width - 22)
		b.text.SetFixedWidth(width - 22)
	}
}

func (b *bubble) rebuild(s *Screen) {
	b.downloadTried = true
	b.build(s)
}

// flash destaca a bolha por alguns instantes ao pular para uma mensagem.
func (b *bubble) flash(s *Screen) {
	if b == nil || b.inner == nil {
		return
	}
	base := s.styleIn
	selector := "QFrame#bubbleIn"
	if b.message.FromMe {
		base = s.styleOut
		selector = "QFrame#bubbleOut"
	}
	b.inner.SetStyleSheet(base + fmt.Sprintf(
		"%s { border: 1.5px solid %s; }", selector, theme.Current().Accent,
	))
	if b.flashTimer == nil {
		b.flashTimer = qt.NewQTimer2(b.inner.QObject)
		b.flashTimer.SetSingleShot(true)
		b.flashTimer.OnTimeout(func() {
			base := s.styleIn
			if b.message.FromMe {
				base = s.styleOut
			}
			b.inner.SetStyleSheet(base)
		})
	}
	b.flashTimer.Start(1400)
}

func (b *bubble) refreshMeta() {
	if b.meta == nil {
		return
	}
	b.meta.SetText(metaText(b.message))
	if b.message.FromMe {
		doubled, read := tickState(b.message.Status)
		b.ticks.set(doubled, read)
	}
}

func (s *Screen) buildMedia(b *bubble) *qt.QWidget {
	if b.message.Revoked {
		return nil
	}
	switch b.message.Kind {
	case "image", "sticker", "video", "voice", "audio", "document":
	default:
		return nil
	}

	area := qt.NewQWidget2()
	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetSpacing(4)
	area.SetLayout(layout.QLayout)

	media := b.media
	downloaded := media.Downloaded && media.Path != ""

	if b.message.ViewOnce {
		label := "Abrir mídia de visualização única"
		if media.Downloaded {
			label = "Abrir mídia (visualização única)"
		}
		btn := qt.NewQPushButton3(label)
		btn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
		btn.OnClicked(func() {
			if downloaded {
				s.openMedia(b)
				return
			}
			s.downloadMedia(b, true, false)
		})
		layout.AddWidget(btn.QWidget)
		return area
	}

	switch b.message.Kind {
	case "image", "sticker":
		maxW := 320
		maxH := 440
		isSticker := b.message.Kind == "sticker"
		if isSticker {
			maxW = 170
			maxH = 170
		}
		showPath := ""
		if downloaded {
			showPath = media.Path
		} else if media.ThumbPath != "" {
			showPath = media.ThumbPath
		}
		if showPath != "" {
			title := "Imagem"
			if isSticker {
				title = "Figurinha"
			}
			if w := mediaPreviewWidget(showPath, maxW, maxH, isSticker, func() {
				if downloaded {
					mediaview.ShowImage(s.root, media.Path, title)
					return
				}
				s.downloadMedia(b, true, false)
			}); w != nil {
				layout.AddWidget(w)
			}
		}
		if !downloaded {
			if !b.downloadTried {
				b.downloadTried = true
				s.mgr.EnsureMedia(b.message.ID)
			} else {
				btn := qt.NewQPushButton3(downloadLabel(media, b.message.Kind))
				btn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
				btn.OnClicked(func() { s.downloadMedia(b, true, false) })
				layout.AddWidget(btn.QWidget)
			}
		}

	case "video":
		if media.ThumbPath != "" {
			if btn := imageButton(media.ThumbPath, 320, 220, func() {
				if downloaded {
					mediaview.ShowVideo(s.root, media.Path, "Vídeo")
					return
				}
				s.downloadMedia(b, true, false)
			}); btn != nil {
				layout.AddWidget(btn.QWidget)
			}
		}

		label := downloadLabel(media, "video")
		if downloaded {
			label = "Reproduzir vídeo"
			if media.DurationMs > 0 {
				label += " · " + formatDuration(media.DurationMs)
			}
		}
		btn := qt.NewQPushButton3(label)
		btn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
		btn.OnClicked(func() {
			if downloaded {
				mediaview.ShowVideo(s.root, media.Path, "Vídeo")
				return
			}
			s.downloadMedia(b, true, false)
		})
		layout.AddWidget(btn.QWidget)

	case "voice", "audio":
		row := qt.NewQWidget2()
		rowLayout := qt.NewQHBoxLayout2()
		rowLayout.SetContentsMargins(0, 0, 0, 0)
		rowLayout.SetSpacing(8)

		play := qt.NewQToolButton2()
		play.SetObjectName(*qt.NewQAnyStringView3("audioBtn"))
		play.SetIconSize(qt.NewQSize2(18, 18))
		play.SetFixedSize2(32, 32)
		audioColor := theme.Current().BubbleInText
		if b.message.FromMe {
			audioColor = theme.Current().BubbleOutText
		}
		if downloaded {
			play.SetIcon(icons.AssetColored("play", audioColor, 18))
			play.SetToolTip("Reproduzir")
			if s.activeAudio == b && s.player != nil && s.player.PlaybackState() == multimedia.QMediaPlayer__PlayingState {
				play.SetIcon(icons.AssetColored("pause", audioColor, 18))
				play.SetToolTip("Pausar")
			}
		} else {
			play.SetIcon(icons.AssetColored("download", audioColor, 18))
			play.SetToolTip(downloadLabel(media, "audio"))
		}
		play.OnClicked(func() {
			if downloaded {
				s.playAudio(b)
				return
			}
			s.downloadMedia(b, false, true)
		})
		b.playBtn = play

		wave := qt.NewQLabel3(shortWaveform(media.Waveform))
		wave.SetStyleSheet("color:#7fd1b0;font-size:13px;")
		wave.SetFixedWidth(118)

		duration := qt.NewQLabel3(formatDuration(media.DurationMs))
		duration.SetObjectName(*qt.NewQAnyStringView3("hint"))

		rowLayout.AddWidget(play.QWidget)
		rowLayout.AddWidget(wave.QWidget)
		rowLayout.AddWidget(duration.QWidget)
		rowLayout.AddStretch()
		row.SetLayout(rowLayout.QLayout)
		layout.AddWidget(row)

	case "document":
		name := media.FileName
		if strings.TrimSpace(name) == "" {
			name = "documento"
		}
		nameLabel := qt.NewQLabel3(name)
		nameLabel.SetStyleSheet("font-weight:600;")
		nameLabel.SetWordWrap(true)
		layout.AddWidget(nameLabel.QWidget)

		label := downloadLabel(media, "document")
		if downloaded {
			label = "Abrir documento"
		}
		btn := qt.NewQPushButton3(label)
		btn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
		btn.OnClicked(func() {
			if downloaded {
				if err := mediaview.OpenDocument(media.Path); err != nil {
					s.setNotice(err.Error())
				}
				return
			}
			s.downloadMedia(b, true, false)
		})
		layout.AddWidget(btn.QWidget)
	}

	return area
}

func (s *Screen) downloadMedia(b *bubble, openAfter, playAfter bool) {
	if b.message.ID == "" {
		return
	}
	b.pendingOpen = openAfter
	b.pendingPlay = playAfter
	s.setNotice("Baixando mídia…")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, err := s.mgr.DownloadMedia(ctx, b.message.ID)
		if err != nil {
			mainthread.Start(func() {
				s.setNotice("Falha ao baixar: " + err.Error())
			})
		}
	}()
}

func (s *Screen) openMedia(b *bubble) {
	media := b.media
	switch b.message.Kind {
	case "image", "sticker":
		if media.Path != "" {
			mediaview.ShowImage(s.root, media.Path, "Imagem")
		}
	case "video":
		if media.Path != "" {
			mediaview.ShowVideo(s.root, media.Path, "Vídeo")
		}
	case "document":
		if media.Path != "" {
			if err := mediaview.OpenDocument(media.Path); err != nil {
				s.setNotice(err.Error())
			}
		}
	}
}

// ensurePlayer cria o player de áudio sob demanda (evita carregar o backend de
// mídia do Qt na inicialização, economizando memória).
func (s *Screen) ensurePlayer() {
	if s.player != nil {
		return
	}
	s.audioOut = multimedia.NewQAudioOutput3(s.root.QObject)
	s.player = multimedia.NewQMediaPlayer2(s.root.QObject)
	s.player.SetAudioOutput(s.audioOut)
	s.player.OnPlaybackStateChanged(func(state multimedia.QMediaPlayer__PlaybackState) {
		if s.activeAudio == nil || s.activeAudio.playBtn == nil {
			return
		}
		color := theme.Current().BubbleInText
		if s.activeAudio.message.FromMe {
			color = theme.Current().BubbleOutText
		}
		if state == multimedia.QMediaPlayer__PlayingState {
			s.activeAudio.playBtn.SetIcon(icons.AssetColored("pause", color, 18))
			s.activeAudio.playBtn.SetToolTip("Pausar")
		} else {
			s.activeAudio.playBtn.SetIcon(icons.AssetColored("play", color, 18))
			s.activeAudio.playBtn.SetToolTip("Reproduzir")
		}
	})
}

func (s *Screen) playAudio(b *bubble) {
	if b.media.Path == "" {
		s.downloadMedia(b, false, true)
		return
	}
	s.ensurePlayer()

	playing := s.player.PlaybackState() == multimedia.QMediaPlayer__PlayingState
	if s.activeAudio == b {
		if playing {
			s.player.Pause()
		} else {
			s.player.Play()
		}
		return
	}

	if s.activeAudio != nil && s.activeAudio.playBtn != nil {
		color := theme.Current().BubbleInText
		if s.activeAudio.message.FromMe {
			color = theme.Current().BubbleOutText
		}
		s.activeAudio.playBtn.SetIcon(icons.AssetColored("play", color, 18))
		s.activeAudio.playBtn.SetToolTip("Reproduzir")
	}
	s.player.Stop()
	s.activeAudio = b
	s.player.SetSource(qt.QUrl_FromLocalFile(b.media.Path))
	s.player.Play()
}

func (s *Screen) stopAudio() {
	if s.player == nil {
		return
	}
	s.player.Stop()
	if s.activeAudio != nil && s.activeAudio.playBtn != nil {
		color := theme.Current().BubbleInText
		if s.activeAudio.message.FromMe {
			color = theme.Current().BubbleOutText
		}
		s.activeAudio.playBtn.SetIcon(icons.AssetColored("play", color, 18))
		s.activeAudio.playBtn.SetToolTip("Reproduzir")
	}
	s.activeAudio = nil
}

func imageButton(path string, maxWidth, maxHeight int, onClick func()) *qt.QToolButton {
	scaled := avatars.Scaled(path, maxWidth, maxHeight)
	if scaled == nil {
		return nil
	}

	btn := qt.NewQToolButton2()
	btn.SetIcon(qt.NewQIcon2(scaled))
	btn.SetIconSize(scaled.Size())
	btn.SetFixedSize2(scaled.Width(), scaled.Height())
	btn.SetAutoRaise(true)
	btn.SetObjectName(*qt.NewQAnyStringView3("mediaImage"))
	btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	btn.OnClicked(onClick)
	return btn
}

func mediaPreviewWidget(path string, maxWidth, maxHeight int, isSticker bool, onClick func()) *qt.QWidget {
	if imageWidth, imageHeight := avatars.Size(path); imageWidth > 0 && imageHeight > 0 {
		scale := math.Min(float64(maxWidth)/float64(imageWidth), float64(maxHeight)/float64(imageHeight))
		if scale > 1 {
			scale = 1
		}
		previewW := int(float64(imageWidth) * scale)
		previewH := int(float64(imageHeight) * scale)
		if previewW < 32 {
			previewW = 32
		}
		if previewH < 32 {
			previewH = 32
		}

		if isAnimatedFile(path) {
			label := qt.NewQLabel3("")
			label.SetFixedSize2(previewW, previewH)
			label.SetAlignment(qt.AlignCenter)
			label.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
			if !isSticker {
				label.SetObjectName(*qt.NewQAnyStringView3("mediaImage"))
			} else {
				label.SetStyleSheet("background:transparent;border:none;")
			}

			movie := qt.NewQMovie8(path, nil, label.QObject)
			if movie.IsValid() {
				movie.SetCacheMode(qt.QMovie__CacheNone)
				movie.SetScaledSize(qt.NewQSize2(previewW, previewH))
				label.SetMovie(movie)
				movie.Start()
				label.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
					if event.Button() == qt.LeftButton && onClick != nil {
						onClick()
						return
					}
					super(event)
				})
				return label.QWidget
			}
			label.DeleteLater()
		}
	}

	scaled := avatars.Scaled(path, maxWidth, maxHeight)
	if scaled == nil {
		return nil
	}

	btn := qt.NewQToolButton2()
	btn.SetIcon(qt.NewQIcon2(scaled))
	btn.SetIconSize(scaled.Size())
	btn.SetFixedSize2(scaled.Width(), scaled.Height())
	btn.SetAutoRaise(true)
	btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	if isSticker {
		btn.SetStyleSheet("QToolButton { background:transparent; border:none; }")
	} else {
		btn.SetObjectName(*qt.NewQAnyStringView3("mediaImage"))
	}
	btn.OnClicked(onClick)
	return btn.QWidget
}

func isAnimatedFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	var header [64]byte
	n, _ := f.Read(header[:])
	data := string(header[:n])
	if strings.HasPrefix(data, "GIF8") {
		return true
	}
	if strings.HasPrefix(data, "RIFF") && strings.Contains(data, "WEBP") && strings.Contains(data, "ANIM") {
		return true
	}
	return false
}

func downloadLabel(media store.Media, kind string) string {
	label := "Baixar mídia"
	switch kind {
	case "image":
		label = "Baixar imagem"
	case "sticker":
		label = "Baixar figurinha"
	case "video":
		label = "Baixar vídeo"
	case "voice":
		label = "Baixar áudio"
	case "audio":
		label = "Baixar áudio"
	case "document":
		label = "Baixar documento"
	}
	if media.Size > 0 {
		label += " · " + formatSize(media.Size)
	}
	return label
}

func formatSize(bytes int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
	)
	switch {
	case bytes >= mb:
		return fmt.Sprintf("%.1f MB", float64(bytes)/mb)
	case bytes >= kb:
		return fmt.Sprintf("%.0f KB", float64(bytes)/kb)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func formatDuration(ms int64) string {
	total := ms / 1000
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func shortWaveform(waveform []byte) string {
	text := []rune(waveformText(waveform))
	if len(text) > 22 {
		text = text[:22]
	}
	return string(text)
}

func waveformText(waveform []byte) string {
	blocks := []rune("▁▂▃▄▅▆▇█")
	if len(waveform) == 0 {
		return "▁▂▄▆▄▂▁▃▅▃▁"
	}
	step := len(waveform) / 32
	if step < 1 {
		step = 1
	}
	var out []rune
	for i := 0; i < len(waveform) && len(out) < 32; i += step {
		value := int(waveform[i])
		if value > 100 {
			value = 100
		}
		index := value * (len(blocks) - 1) / 100
		out = append(out, blocks[index])
	}
	if len(out) == 0 {
		return "▁▂▄▆▄▂▁"
	}
	return string(out)
}

func clearLayout(layout *qt.QLayout) {
	for layout.Count() > 0 {
		item := layout.TakeAt(0)
		if item == nil {
			continue
		}
		if widget := item.Widget(); widget != nil {
			widget.DeleteLater()
		}
	}
}

type quoteWidget struct {
	frame *qt.QFrame
	text  *qt.QLabel
}

func quoteBlock(m store.Message, pairs []MentionPair, onJump func()) *quoteWidget {
	frame := qt.NewQFrame2()
	frame.SetObjectName(*qt.NewQAnyStringView3("quoteBlock"))
	frame.SetAttribute(qt.WA_StyledBackground)
	frame.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	frame.SetToolTip("Ir para a mensagem original")
	frame.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton && onJump != nil {
			onJump()
			return
		}
		super(event)
	})
	frame.SetMaximumWidth(490)

	sender := m.QuotedSender
	if strings.TrimSpace(sender) == "" {
		sender = "Mensagem citada"
	}
	if runes := []rune(sender); len(runes) > 26 {
		sender = string(runes[:26]) + "…"
	}
	text := store.PlainText(m.QuotedText)
	if strings.TrimSpace(text) == "" {
		switch m.QuotedKind {
		case "image":
			text = "[imagem]"
		case "video":
			text = "[vídeo]"
		case "voice", "audio":
			text = "[áudio]"
		case "document":
			text = "[documento]"
		case "sticker":
			text = "[figurinha]"
		default:
			text = "[mídia]"
		}
	}
	text = strings.ReplaceAll(text, "\n", " ")
	if runes := []rune(text); len(runes) > 110 {
		text = string(runes[:110]) + "…"
	}

	senderLabel := qt.NewQLabel3(sender)
	senderLabel.SetObjectName(*qt.NewQAnyStringView3("quoteSender"))
	senderLabel.SetWordWrap(false)
	senderLabel.SetAttribute(qt.WA_TransparentForMouseEvents)

	textLabel := qt.NewQLabel3(text)
	textLabel.SetObjectName(*qt.NewQAnyStringView3("bubbleMeta"))
	textLabel.SetWordWrap(false)
	textLabel.SetMaximumWidth(320)
	textLabel.SetAttribute(qt.WA_TransparentForMouseEvents)
	if htmlText, ok := renderMessageHTML(text, pairs); ok && htmlText != "" {
		textLabel.SetTextFormat(qt.RichText)
		textLabel.SetText(htmlText)
	}

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(10, 5, 10, 5)
	layout.SetSpacing(2)
	layout.AddWidget(senderLabel.QWidget)
	layout.AddWidget(textLabel.QWidget)
	frame.SetLayout(layout.QLayout)
	return &quoteWidget{frame: frame, text: textLabel}
}

func reactionSummary(reactions []store.Reaction) string {
	if len(reactions) == 0 {
		return ""
	}
	counts := map[string]int{}
	var order []string
	for _, r := range reactions {
		if r.Emoji == "" {
			continue
		}
		if counts[r.Emoji] == 0 {
			order = append(order, r.Emoji)
		}
		counts[r.Emoji]++
	}
	var parts []string
	for _, emoji := range order {
		if counts[emoji] > 1 {
			parts = append(parts, fmt.Sprintf("%s %d", emoji, counts[emoji]))
		} else {
			parts = append(parts, emoji)
		}
	}
	return strings.Join(parts, "  ")
}

func cleanSenderName(name string) string {
	if store.MeaningfulName(name) {
		return strings.TrimSpace(name)
	}
	return ""
}

func bubbleSender(m store.Message) string {
	if name := cleanSenderName(m.SenderName); name != "" {
		return name
	}
	if m.SenderJID == "" {
		return ""
	}
	user := jidUser(m.SenderJID)
	if user == "" {
		return ""
	}
	// Número que não está nos contatos: ~5511...
	return "~" + user
}

func elideText(text string, max int) string {
	runes := []rune(strings.TrimSpace(text))
	if max <= 1 {
		return ""
	}
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max-1]) + "…"
}

func jidUser(jid string) string {
	if i := strings.IndexByte(jid, '@'); i > 0 {
		return jid[:i]
	}
	return jid
}

func metaText(m store.Message) string {
	base := time.UnixMilli(m.Timestamp).Format("15:04")
	if m.Starred {
		base = "★ " + base
	}
	return base
}

// tickState devolve (duplo, lido) de acordo com o status.
func tickState(status string) (bool, bool) {
	switch status {
	case "delivered":
		return true, false
	case "read", "played":
		return true, true
	case "sent":
		return false, false
	default:
		return false, false
	}
}

// tickMarks desenha os checks de enviado/entregue/lido.
type tickMarks struct {
	widget  *qt.QWidget
	doubled bool
	read    bool
}

func newTickMarks(doubled, read bool) *tickMarks {
	widget := qt.NewQWidget2()
	widget.SetFixedSize2(20, 12)
	widget.SetAttribute(qt.WA_TransparentForMouseEvents)
	ticks := &tickMarks{widget: widget, doubled: doubled, read: read}
	widget.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		ticks.paint()
	})
	return ticks
}

func (t *tickMarks) paint() {
	tm := theme.Current()
	color := tm.MetaOut
	if t.read {
		color = "#8ed7ff"
	}

	painter := qt.NewQPainter2(t.widget.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	pen := qt.NewQPen3(qt.NewQColor6(color))
	pen.SetWidthF(1.5)
	pen.SetCapStyle(qt.RoundCap)
	pen.SetJoinStyle(qt.RoundJoin)
	painter.SetPenWithPen(pen)

	drawCheck := func(offsetX float64) {
		painter.DrawLine2(int(offsetX+1), 6, int(offsetX+4), 10)
		painter.DrawLine2(int(offsetX+4), 10, int(offsetX+10), 2)
	}
	if t.doubled {
		drawCheck(0)
		drawCheck(7)
	} else {
		drawCheck(2)
	}
	painter.End()
}

func (t *tickMarks) set(doubled, read bool) {
	if t == nil {
		return
	}
	if t.doubled == doubled && t.read == read {
		return
	}
	t.doubled = doubled
	t.read = read
	t.widget.Update()
}

func (t *tickMarks) widgetOrNil() *qt.QWidget {
	if t == nil {
		return nil
	}
	return t.widget
}

func lastSeenText(ms int64) string {
	t := time.UnixMilli(ms)
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return fmt.Sprintf("visto por último hoje às %s", t.Format("15:04"))
	}
	return fmt.Sprintf("visto por último em %s às %s", t.Format("02/01"), t.Format("15:04"))
}

func bubbleWidth(content string) int {
	longest := 0
	for _, line := range strings.Split(content, "\n") {
		if n := len([]rune(line)); n > longest {
			longest = n
		}
	}
	width := longest*8 + 26
	if width < 96 {
		return 96
	}
	if width > 500 {
		return 500
	}
	return width
}
