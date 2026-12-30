// Package conversation mostra as mensagens da conversa aberta e o compositor.
package conversation

import (
	"context"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/memtrim"
	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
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

	input  *qt.QPlainTextEdit
	attach *qt.QToolButton
	emoji  *qt.QToolButton
	record *qt.QToolButton
	send   *qt.QToolButton

	replyTo       *store.Message
	editTo        *store.Message
	savedDraft    string
	hasSavedDraft bool

	banner      *qt.QFrame
	bannerIcon  *qt.QLabel
	bannerTitle *qt.QLabel
	bannerText  *qt.QLabel
	cancelMode  *qt.QToolButton
	chatMenuBtn *qt.QToolButton
	callBtn     *qt.QToolButton
	searchBtn   *qt.QToolButton

	onSearchChat  func(string)
	onStarredChat func(string)
	onCall        func(string)
	onOpenChat    func(store.Chat)

	player          *multimedia.QMediaPlayer
	audioOut        *multimedia.QAudioOutput
	activeAudio     *bubble
	pendingSeekFrac float64

	recorder      *voiceRecorder
	recordChatJID string
	recordSeconds int
	recordTimer   *qt.QTimer

	mgr  *wa.Manager
	chat store.Chat

	bubbles       map[string]*bubble
	mediaCache    map[string]store.Media
	reactionCache map[string][]store.Reaction
	mentionCache  map[string][]string
	shownSigs     map[string]bool
	pendingSends  map[string]string
	pendingSentAt map[string]int64
	oldestTS      int64
	oldestID      string

	presenceOnline bool
	lastSeen       int64
	typing         bool
	recordingAudio bool
	typingSender   string

	typingClear  *qt.QTimer
	typingStop   *qt.QTimer
	typingBubble *qt.QFrame
	typingWrap   *qt.QWidget
	typingDots   *typingIndicator
	typingWho    *qt.QLabel
	noticeTimer  *qt.QTimer
	notice       string
	connected    bool
	typingSent   time.Time
	fillingInput bool
	silentLoad   bool
	composerAnim *qt.QVariantAnimation

	scrollBar         *qt.QScrollBar
	stickToBottom     bool
	suppressScroll    bool
	autoScrollingDown bool

	wallpaper        *qt.QPixmap
	wallpaperScaled  *qt.QPixmap
	wallpaperScaledW int
	wallpaperScaledH int
	wallpaperSmooth  bool
	wallpaperTimer   *qt.QTimer
	wallpaperPath    string
	wallpaperOverlay int

	openGen         int
	loadingInitial  bool
	animsActive     bool
	firstDateLabel  string
	firstDateWidget *qt.QWidget
	lastDate        string
	lastSender      string
	lastMsgTS       int64
	unreadDividerID string
	unreadCount     int
	unreadWidget    *qt.QWidget

	scrollTimer      *qt.QTimer
	jumpTimer        *qt.QTimer
	jumpTarget       *bubble
	loadChunk        *qt.QTimer
	loadQueue        []store.Message
	loadInsertAt     int
	loadOldestTS     int64
	loadOldestID     string
	loadPageMore     bool
	loadDate         string
	loadFirstDate    string
	loadFirstWidget  *qt.QWidget
	loadSender       string
	loadSenderTS     int64
	loadingOlder     bool
	lastAutoLoad     time.Time
	pendingJumpID    string
	jumpPages        int
	downBtn          *qt.QToolButton
	downShown        bool
	downGen          int
	toast            *qt.QLabel
	toastTimer       *qt.QTimer
	toastGen         int
	composerWrap     *qt.QWidget
	composerTimer    *qt.QTimer
	placeTimer       *qt.QTimer
	resizeTimer      *qt.QTimer
	lastViewportW    int
	shareOverlay     *qt.QWidget
	sharePanel       *qt.QFrame
	shareGen         int
	stickersRefresh  func()
	stickersTimer    *qt.QTimer
	shareIsReaction  bool
	reactionBubbleID string
	mentionPopup     *qt.QListWidget
	mentionPeople    []store.Participant
	mentionFor       string
	mentionPicks     map[string]string // nome inserido -> JID escolhido
	mentionPicksFor  string
	animTimer        *qt.QTimer

	selectMode        bool
	selected          map[string]bool
	selectionWrap     *qt.QWidget
	selectCloseBtn    *qt.QToolButton
	selectCountLbl    *qt.QLabel
	selectCopyBtn     *qt.QPushButton
	selectForwardBtn  *qt.QPushButton
	selectStarBtn     *qt.QPushButton
	selectDeleteBtn   *qt.QPushButton
	longPressTimer    *qt.QTimer
	longPressBubble   *bubble
	longPressStartX   int
	longPressStartY   int
	dragSelecting     bool
	dragSelectValue   bool
	dragMoved         bool
	dragStartX        int
	dragStartY        int
	dragAnchorID      string
	dragBaseSelected  map[string]bool
	dragViewportX     int
	dragViewportY     int
	dragScrollTimer   *qt.QTimer
	suppressNextClick bool
	selectEscSC       *qt.QShortcut
	selectCopySC      *qt.QShortcut
	selectDelSC       *qt.QShortcut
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
		shownSigs:     map[string]bool{},
		pendingSends:  map[string]string{},
		pendingSentAt: map[string]int64{},
		selected:      map[string]bool{},
		animsActive:   true,
	}

	placeholder := qt.NewQWidget2()
	emptyIcon := qt.NewQLabel3("")
	emptyIcon.SetAlignment(qt.AlignCenter)
	if ic := icons.Asset("zapgo"); ic != nil {
		emptyIcon.SetPixmap(ic.Pixmap2(72, 72))
	}
	emptyTitle := qt.NewQLabel3("Selecione uma conversa")
	emptyTitle.SetObjectName(*qt.NewQAnyStringView3("emptyTitle"))
	emptyTitle.SetAlignment(qt.AlignCenter)
	emptyHint := qt.NewQLabel3("Ctrl+K busca mensagens · botão direito fixa, silencia ou arquiva")
	emptyHint.SetObjectName(*qt.NewQAnyStringView3("emptyState"))
	emptyHint.SetAlignment(qt.AlignCenter)
	emptyHint.SetWordWrap(true)
	phLayout := qt.NewQVBoxLayout2()
	phLayout.AddStretch()
	phLayout.AddWidget3(emptyIcon.QWidget, 0, qt.AlignHCenter)
	phLayout.AddSpacing(8)
	phLayout.AddWidget(emptyTitle.QWidget)
	phLayout.AddWidget(emptyHint.QWidget)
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
		s.recordingAudio = false
		if s.typingDots != nil {
			s.typingDots.Stop()
		}
		if s.typingWrap != nil {
			anim.FadeOut(s.typingWrap, 100, true, nil)
		}
		s.refreshStatus()
	})

	s.typingStop = qt.NewQTimer2(s.root.QObject)
	s.typingStop.SetSingleShot(true)
	s.typingStop.OnTimeout(func() {
		s.typingSent = time.Time{}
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
		s.record.SetToolTip(fmt.Sprintf("Parar e enviar (%d:%02d) · Esc cancela", s.recordSeconds/60, s.recordSeconds%60))
		s.refreshStatus()
	})

	s.scrollTimer = qt.NewQTimer2(s.root.QObject)
	s.scrollTimer.SetInterval(0)
	s.scrollTimer.SetSingleShot(true)
	s.scrollTimer.OnTimeout(func() {
		if s.stickToBottom {
			s.jumpToBottom()
		}
	})

	s.jumpTimer = qt.NewQTimer2(s.root.QObject)
	s.jumpTimer.SetSingleShot(true)
	s.jumpTimer.SetInterval(60)
	s.jumpTimer.OnTimeout(func() { s.applyJump() })

	s.loadChunk = qt.NewQTimer2(s.root.QObject)
	s.loadChunk.SetSingleShot(true)
	s.loadChunk.SetInterval(8)
	s.loadChunk.OnTimeout(func() { s.processLoadChunk() })

	s.animTimer = qt.NewQTimer2(s.root.QObject)
	s.animTimer.SetSingleShot(true)
	s.animTimer.SetInterval(0)
	s.animTimer.OnTimeout(func() { s.updateAnimatedVisibility() })

	s.placeTimer = qt.NewQTimer2(s.root.QObject)
	s.placeTimer.SetSingleShot(true)
	s.placeTimer.SetInterval(0)
	s.placeTimer.OnTimeout(func() {
		s.placeDownButton()
		s.placeToast()
		s.placeSharePanel()
	})

	s.composerTimer = qt.NewQTimer2(s.root.QObject)
	s.composerTimer.SetSingleShot(true)
	s.composerTimer.SetInterval(0)
	s.composerTimer.OnTimeout(func() { s.resizeComposer() })

	s.resizeTimer = qt.NewQTimer2(s.root.QObject)
	s.resizeTimer.SetSingleShot(true)
	s.resizeTimer.SetInterval(80)
	s.resizeTimer.OnTimeout(func() { s.reflowBubbleWidths() })

	s.wallpaperTimer = qt.NewQTimer2(s.root.QObject)
	s.wallpaperTimer.SetSingleShot(true)
	s.wallpaperTimer.SetInterval(140)
	s.wallpaperTimer.OnTimeout(func() {
		s.wallpaperSmooth = true
		if s.page != nil {
			s.page.Update()
		}
	})

	s.stickersTimer = qt.NewQTimer2(s.root.QObject)
	s.stickersTimer.SetSingleShot(true)
	s.stickersTimer.SetInterval(150)
	s.stickersTimer.OnTimeout(func() {
		if s.stickersRefresh != nil {
			s.stickersRefresh()
		}
	})

	s.initSelectionTimers()
	s.enableDrops(s.root)
	s.applyIcons()

	return s
}

func (s *Screen) buildPage() *qt.QFrame {
	page := qt.NewQFrame2()
	page.SetObjectName(*qt.NewQAnyStringView3("conversation"))
	page.OnKeyPressEvent(func(super func(event *qt.QKeyEvent), event *qt.QKeyEvent) {
		key := qt.Key(event.Key())
		if key == qt.Key_Escape && s.selectMode {
			s.exitSelectMode()
			return
		}
		if key == qt.Key_Escape && s.recorder != nil {
			s.cancelRecording()
			s.showToast("Gravação cancelada")
			return
		}
		super(event)
	})

	escSeq := qt.NewQKeySequence2("Escape")
	s.selectEscSC = qt.NewQShortcut2(escSeq, page.QObject)
	escSeq.Delete()
	s.selectEscSC.SetContext(qt.WidgetWithChildrenShortcut)
	s.selectEscSC.SetEnabled(false)
	s.selectEscSC.OnActivated(func() {
		if s.selectMode {
			s.exitSelectMode()
		}
	})

	copySeq := qt.NewQKeySequence2("Ctrl+C")
	s.selectCopySC = qt.NewQShortcut2(copySeq, page.QObject)
	copySeq.Delete()
	s.selectCopySC.SetContext(qt.WidgetWithChildrenShortcut)
	s.selectCopySC.SetEnabled(false)
	s.selectCopySC.OnActivated(func() {
		if s.selectMode {
			s.copySelected()
		}
	})

	delSeq := qt.NewQKeySequence2("Delete")
	s.selectDelSC = qt.NewQShortcut2(delSeq, page.QObject)
	delSeq.Delete()
	s.selectDelSC.SetContext(qt.WidgetWithChildrenShortcut)
	s.selectDelSC.SetEnabled(false)
	s.selectDelSC.OnActivated(func() {
		if s.selectMode {
			s.deleteSelected()
		}
	})
	page.OnResizeEvent(func(super func(event *qt.QResizeEvent), event *qt.QResizeEvent) {
		super(event)
		s.placeDownButton()
		s.placeToast()
		s.placeSharePanel()
		s.schedulePlace()
		if s.chat.JID != "" {
			s.name.SetText(elideLabel(s.name, s.chat.DisplayName(), 280))
		}
		if s.input != nil {
			s.scheduleResizeComposer()
		}
		if s.scroll != nil && s.resizeTimer != nil {
			vw := s.scroll.Viewport().Width()
			if s.lastViewportW == 0 {
				s.lastViewportW = vw
			} else if diff := vw - s.lastViewportW; diff >= 16 || diff <= -16 {
				s.resizeTimer.Start(80)
			}
		}
	})

	header := qt.NewQFrame2()
	header.SetObjectName(*qt.NewQAnyStringView3("chatHeader"))
	header.SetAttribute(qt.WA_StyledBackground)
	header.SetFixedHeight(64)

	s.avatar = qt.NewQLabel3("")
	s.avatar.SetFixedSize2(40, 40)
	s.avatar.SetAlignment(qt.AlignCenter)
	s.avatar.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton && s.chat.AvatarPath != "" {
			mediaview.ShowImage(s.root, s.chat.AvatarPath, s.chat.DisplayName())
			return
		}
		super(event)
	})

	s.presenceDot = qt.NewQLabel3("")
	s.presenceDot.SetParent(s.avatar.QWidget)
	s.presenceDot.SetGeometry(27, 27, 12, 12)
	s.presenceDot.SetVisible(false)
	s.presenceDot.Raise()

	s.name = qt.NewQLabel3("")
	s.name.SetObjectName(*qt.NewQAnyStringView3("chatTitle"))
	s.name.SetSizePolicy2(qt.QSizePolicy__Ignored, qt.QSizePolicy__Preferred)
	s.name.SetMinimumWidth(0)
	s.name.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton && s.chat.Kind == "group" && s.chat.JID != "" {
			groupview.ShowInfo(s.root, s.mgr, s.chat)
			return
		}
		super(event)
	})
	s.name.OnResizeEvent(func(super func(event *qt.QResizeEvent), event *qt.QResizeEvent) {
		super(event)
		if s.chat.JID == "" {
			return
		}
		if text := elideLabel(s.name, s.chat.DisplayName(), 280); text != s.name.Text() {
			s.name.SetText(text)
		}
	})
	s.status = qt.NewQLabel3("")
	s.status.SetObjectName(*qt.NewQAnyStringView3("hint"))
	s.status.SetTextFormat(qt.PlainText)
	s.status.SetVisible(false)

	nameCol := qt.NewQVBoxLayout2()
	nameCol.SetContentsMargins(0, 0, 0, 0)
	nameCol.SetSpacing(2)
	nameCol.AddStretch()
	nameCol.AddWidget(s.name.QWidget)
	nameCol.AddWidget(s.status.QWidget)
	nameCol.AddStretch()

	s.callBtn = qt.NewQToolButton2()
	s.callBtn.SetToolTip("Ligar")
	s.callBtn.SetIconSize(qt.NewQSize2(20, 20))
	s.callBtn.SetFixedSize2(34, 34)
	s.callBtn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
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
	s.searchBtn.SetFixedSize2(34, 34)
	s.searchBtn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.searchBtn.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.searchBtn.OnClicked(func() {
		if s.onSearchChat != nil && s.chat.JID != "" {
			s.onSearchChat(s.chat.JID)
		}
	})

	s.chatMenuBtn = qt.NewQToolButton2()
	s.chatMenuBtn.SetToolTip("Mais opções")
	s.chatMenuBtn.SetIconSize(qt.NewQSize2(20, 20))
	s.chatMenuBtn.SetFixedSize2(34, 34)
	s.chatMenuBtn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.chatMenuBtn.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.chatMenuBtn.OnClicked(func() { s.showChatMenu() })

	headerLayout := qt.NewQHBoxLayout2()
	headerLayout.SetContentsMargins(16, 10, 16, 10)
	headerLayout.SetSpacing(4)
	headerLayout.AddWidget(s.avatar.QWidget)
	headerLayout.AddSpacing(8)
	headerLayout.AddLayout2(nameCol.QLayout, 1)
	headerLayout.AddWidget(s.callBtn.QWidget)
	headerLayout.AddWidget(s.searchBtn.QWidget)
	headerLayout.AddWidget(s.chatMenuBtn.QWidget)
	header.SetLayout(headerLayout.QLayout)

	s.scroll = qt.NewQScrollArea2()
	s.scroll.SetWidgetResizable(true)
	s.scroll.SetFrameShape(qt.QFrame__NoFrame)
	s.scroll.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	s.scroll.SetVerticalScrollBarPolicy(qt.ScrollBarAsNeeded)
	s.scroll.SetStyleSheet("QScrollArea{background:transparent;border:none;}")
	s.scroll.Viewport().SetObjectName(*qt.NewQAnyStringView3("messagesViewport"))
	s.scroll.Viewport().SetStyleSheet("QWidget#messagesViewport { background: transparent; }")
	s.scroll.OnWheelEvent(func(super func(event *qt.QWheelEvent), event *qt.QWheelEvent) {
		s.autoScrollingDown = false
		anim.CancelScroll(s.scrollBar)
		super(event)
	})

	s.scrollBar = s.scroll.VerticalScrollBar()
	s.scrollBar.OnRangeChanged(func(minimum, maximum int) {
		if s.stickToBottom && !s.autoScrollingDown {
			s.jumpToBottom()
		}
		if s.animTimer != nil {
			s.animTimer.Start(0)
		}
	})
	s.scrollBar.OnValueChanged(func(value int) {
		if s.animTimer != nil {
			s.animTimer.Start(0)
		}
		maximum := s.scrollBar.Maximum()
		showDown := maximum > 0 && value < maximum-40 && !s.autoScrollingDown
		if s.downBtn != nil && showDown != s.downShown {
			if showDown {
				s.downShown = true
				s.downGen++
				s.downBtn.SetVisible(true)
				s.placeDownButton()
				s.schedulePlace()
				anim.SlideFadeIn(s.downBtn.QWidget, 0, 8, anim.Fast)
			} else {
				s.downShown = false
				s.downGen++
				gen := s.downGen
				anim.FadeOut(s.downBtn.QWidget, 80, false, func() {
					if gen == s.downGen && !s.downShown {
						s.downBtn.SetVisible(false)
					}
				})
			}
		}

		if s.suppressScroll {
			return
		}
		if value >= maximum-2 && maximum > 0 {
			s.autoScrollingDown = false
			s.stickToBottom = true
		} else if s.autoScrollingDown {
			return
		} else if value < maximum-6 {
			// O usuário assumiu o controle: não puxa mais para o fim.
			s.stickToBottom = false
			if s.scrollTimer != nil {
				s.scrollTimer.Stop()
			}
		}
		if value <= 1 && maximum > 0 && !s.loadingOlder && s.moreBtn != nil && s.moreBtn.IsVisible() {
			if time.Since(s.lastAutoLoad) > 800*time.Millisecond {
				s.lastAutoLoad = time.Now()
				s.loadOlder()
			}
		}
	})
	s.scrollBar.OnSliderPressed(func() {
		s.autoScrollingDown = false
		s.stickToBottom = false
		anim.CancelScroll(s.scrollBar)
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
		s.autoScrollingDown = true
		s.downShown = false
		s.downGen++
		gen := s.downGen
		anim.SmoothScrollToBottom(s.scrollBar, anim.Base)
		anim.FadeOut(s.downBtn.QWidget, 90, false, func() {
			if gen == s.downGen && !s.downShown {
				s.downBtn.SetVisible(false)
			}
		})
	})

	s.toast = qt.NewQLabel3("")
	s.toast.SetParent(page.QWidget)
	s.toast.SetObjectName(*qt.NewQAnyStringView3("toast"))
	s.toast.SetAlignment(qt.AlignCenter)
	s.toast.SetAttribute(qt.WA_TransparentForMouseEvents)
	s.toast.SetVisible(false)

	s.toastTimer = qt.NewQTimer2(s.root.QObject)
	s.toastTimer.SetSingleShot(true)
	s.toastTimer.SetInterval(1600)
	s.toastTimer.OnTimeout(func() {
		if s.toast != nil {
			s.toastGen++
			gen := s.toastGen
			anim.FadeOut(s.toast.QWidget, 120, false, func() {
				if gen == s.toastGen {
					s.toast.SetVisible(false)
				}
			})
		}
	})

	s.resetMessages()

	s.input = qt.NewQPlainTextEdit2()
	s.input.SetObjectName(*qt.NewQAnyStringView3("composerInput"))
	s.input.SetPlaceholderText("Digite uma mensagem")
	s.input.SetTabChangesFocus(true)
	s.input.SetVerticalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	s.input.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	s.input.SetFixedHeight(46)
	s.input.OnTextChanged(func() {
		s.scheduleResizeComposer()
		if s.fillingInput {
			return
		}
		s.onInputChanged(s.input.ToPlainText())
		s.updateMentionPopup()
	})
	s.input.OnKeyPressEvent(func(super func(event *qt.QKeyEvent), event *qt.QKeyEvent) {
		key := qt.Key(event.Key())
		if s.mentionPopup != nil && s.mentionPopup.IsVisible() {
			switch key {
			case qt.Key_Down:
				if count := s.mentionPopup.Count(); count > 0 {
					s.mentionPopup.SetCurrentRow((s.mentionPopup.CurrentRow() + 1) % count)
				}
				return
			case qt.Key_Up:
				if count := s.mentionPopup.Count(); count > 0 {
					s.mentionPopup.SetCurrentRow((s.mentionPopup.CurrentRow() - 1 + count) % count)
				}
				return
			case qt.Key_Escape:
				s.closeMentionPopup()
				return
			case qt.Key_Tab, qt.Key_Return, qt.Key_Enter:
				s.applyMentionItem(s.mentionPopup.CurrentItem())
				return
			}
		}
		if key == qt.Key_Escape && (s.replyTo != nil || s.editTo != nil) {
			s.clearComposerMode()
			return
		}
		if key == qt.Key_Up && event.Modifiers() == qt.NoModifier &&
			s.editTo == nil && s.replyTo == nil && strings.TrimSpace(s.input.ToPlainText()) == "" {
			if s.editLastSent() {
				return
			}
		}
		if key == qt.Key_V && event.Modifiers()&qt.ControlModifier != 0 {
			if s.pasteClipboardImage() {
				return
			}
		}
		if (key == qt.Key_Return || key == qt.Key_Enter) &&
			event.Modifiers()&qt.ShiftModifier == 0 {
			s.sendCurrent()
			return
		}
		super(event)
	})

	s.attach = qt.NewQToolButton2()
	s.attach.SetIconSize(qt.NewQSize2(20, 20))
	s.attach.SetFixedSize2(36, 36)
	s.attach.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.attach.SetToolTip("Anexar arquivo")
	s.attach.SetObjectName(*qt.NewQAnyStringView3("composerBtn"))
	s.attach.OnClicked(func() { s.showAttachMenu() })

	s.emoji = qt.NewQToolButton2()
	s.emoji.SetIconSize(qt.NewQSize2(20, 20))
	s.emoji.SetFixedSize2(36, 36)
	s.emoji.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.emoji.SetToolTip("Emojis e figurinhas")
	s.emoji.SetObjectName(*qt.NewQAnyStringView3("composerBtn"))
	s.emoji.OnClicked(func() { s.showMediaPanel(2) })

	s.record = qt.NewQToolButton2()
	s.record.SetIconSize(qt.NewQSize2(20, 20))
	s.record.SetFixedSize2(36, 36)
	s.record.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.record.SetToolTip("Gravar mensagem de voz")
	s.record.SetObjectName(*qt.NewQAnyStringView3("composerBtn"))
	s.record.OnClicked(func() { s.toggleRecording() })
	s.record.OnKeyPressEvent(func(super func(event *qt.QKeyEvent), event *qt.QKeyEvent) {
		if qt.Key(event.Key()) == qt.Key_Escape && s.recorder != nil {
			s.cancelRecording()
			s.showToast("Gravação cancelada")
			return
		}
		super(event)
	})

	s.send = qt.NewQToolButton2()
	s.send.SetIconSize(qt.NewQSize2(20, 20))
	s.send.SetFixedSize2(40, 40)
	s.send.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.send.SetToolTip("Enviar mensagem")
	s.send.SetObjectName(*qt.NewQAnyStringView3("sendBtn"))
	s.send.OnClicked(func() { s.sendCurrent() })

	for _, button := range []*qt.QToolButton{
		s.attach, s.emoji, s.record, s.send,
		s.callBtn, s.searchBtn, s.chatMenuBtn,
	} {
		animateHoverIcon(button)
	}

	s.banner = qt.NewQFrame2()
	s.banner.SetObjectName(*qt.NewQAnyStringView3("replyBanner"))
	s.banner.SetVisible(false)

	accent := qt.NewQFrame2()
	accent.SetObjectName(*qt.NewQAnyStringView3("replyAccent"))
	accent.SetFixedWidth(3)

	s.bannerIcon = qt.NewQLabel3("")
	s.bannerIcon.SetFixedSize2(18, 18)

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

	s.cancelMode = qt.NewQToolButton2()
	s.cancelMode.SetIconSize(qt.NewQSize2(16, 16))
	s.cancelMode.SetFixedSize2(28, 28)
	s.cancelMode.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.cancelMode.SetToolTip("Cancelar")
	s.cancelMode.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	s.cancelMode.OnClicked(func() { s.clearComposerMode() })

	bannerLayout := qt.NewQHBoxLayout2()
	bannerLayout.SetContentsMargins(10, 7, 8, 7)
	bannerLayout.SetSpacing(10)
	bannerLayout.AddWidget(accent.QWidget)
	bannerLayout.AddWidget(s.bannerIcon.QWidget)
	bannerLayout.AddLayout2(bannerInfo.QLayout, 1)
	bannerLayout.AddWidget(s.cancelMode.QWidget)
	s.banner.SetLayout(bannerLayout.QLayout)

	composer := qt.NewQFrame2()
	composer.SetObjectName(*qt.NewQAnyStringView3("composer"))
	composer.SetAttribute(qt.WA_StyledBackground)
	composerLayout := qt.NewQHBoxLayout2()
	composerLayout.SetContentsMargins(14, 6, 8, 6)
	composerLayout.SetSpacing(4)
	composerLayout.AddWidget2(s.input.QWidget, 1)
	composerLayout.AddWidget(s.attach.QWidget)
	composerLayout.AddWidget(s.emoji.QWidget)
	composerLayout.AddWidget(s.record.QWidget)
	composerLayout.AddSpacing(4)
	composerLayout.AddWidget(s.send.QWidget)
	composer.SetLayout(composerLayout.QLayout)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetSpacing(0)
	composerWrap := qt.NewQWidget2()
	s.composerWrap = composerWrap
	wrapLayout := qt.NewQHBoxLayout2()
	wrapLayout.SetContentsMargins(14, 8, 14, 14)
	wrapLayout.SetSpacing(0)
	wrapLayout.AddWidget(composer.QWidget)
	composerWrap.SetLayout(wrapLayout.QLayout)

	layout.AddWidget(header.QWidget)
	layout.AddWidget2(s.scroll.QWidget, 1)
	layout.AddWidget(s.banner.QWidget)
	layout.AddWidget(composerWrap)
	layout.AddWidget(s.buildSelectionBar())
	page.SetLayout(layout.QLayout)

	s.setComposerEnabled(false)
	return page
}

// Widget devolve o widget raiz.
func (s *Screen) Widget() *qt.QWidget { return s.root }

// ChatJID devolve o JID aberto.
func (s *Screen) ChatJID() string { return s.chat.JID }

func freePixmap(p **qt.QPixmap) {
	if p == nil || *p == nil {
		return
	}
	runtime.SetFinalizer(*p, nil)
	(*p).Delete()
	*p = nil
}

// SetWallpaper define a imagem de fundo e o nível de escurecimento.
func (s *Screen) SetWallpaper(path string, overlay int) {
	if path != s.wallpaperPath || (path != "" && s.wallpaper == nil) {
		s.wallpaperPath = path
		freePixmap(&s.wallpaper)
		freePixmap(&s.wallpaperScaled)
		s.wallpaperScaledW = 0
		s.wallpaperScaledH = 0
		if path != "" {
			if pixmap := avatars.LoadCapped(path, 1600, 1000); pixmap != nil {
				s.wallpaper = pixmap
			}
		}
	}
	s.wallpaperOverlay = overlay
	if s.page != nil {
		s.page.Update()
	}
}

// SetOverlay atualiza só o escurecimento, sem recarregar o arquivo de imagem.
func (s *Screen) SetOverlay(overlay int) {
	s.wallpaperOverlay = overlay
	if s.page != nil {
		s.page.Update()
	}
}

// RefreshTheme reaplica cores e ícones no painel aberto sem recriar as bolhas.
func (s *Screen) RefreshTheme() {
	s.closeSharePanel()
	s.applyIcons()
	t := theme.Current()
	if s.typingWho != nil {
		s.typingWho.SetStyleSheet(fmt.Sprintf(
			"color:%s;font-size:11px;font-weight:700;background:transparent;", t.Link,
		))
	}
	for _, b := range s.bubbles {
		b.restyle(s)
		if s.selectMode {
			b.applySelectionVisual(s.selected[b.message.ID], true)
		}
	}
	if s.chat.JID != "" {
		s.setHeaderAvatar(s.chat)
	}
	s.refreshStatus()
	if s.page != nil {
		s.page.Update()
	}
}

// ShowToast expõe o aviso flutuante (usado em testes de UI).
func (s *Screen) ShowToast(text string) { s.showToast(text) }

// showToast mostra um aviso flutuante curto sobre a conversa.
func (s *Screen) showToast(text string) {
	if s.toast == nil || s.page == nil || text == "" {
		return
	}
	wasVisible := s.toast.IsVisible()
	s.toastGen++
	s.toast.SetText(text)
	s.toast.AdjustSize()
	s.placeToast()
	s.toast.Raise()
	if wasVisible {
		anim.Pulse(s.toast.QWidget, 160)
	} else {
		anim.SlideFadeIn(s.toast.QWidget, 0, 12, anim.Base)
	}
	if s.toastTimer != nil {
		s.toastTimer.Start(1600)
	}
}

func (s *Screen) bottomBarWidget() *qt.QWidget {
	if s.selectMode && s.selectionWrap != nil && s.selectionWrap.IsVisible() {
		return s.selectionWrap
	}
	return s.composerWrap
}

func (s *Screen) placeToast() {
	if s.toast == nil || s.page == nil {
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
	x := (width - s.toast.Width()) / 2
	if x < 12 {
		x = 12
	}
	composerHeight := 118
	if bar := s.bottomBarWidget(); bar != nil && bar.Height() > 0 {
		composerHeight = bar.Height() + 8
	}
	y := height - composerHeight - banner - s.toast.Height() - 8
	if y < 72 {
		y = 72
	}
	s.toast.Move(x, y)
}

// placeSharePanel mantém o painel de anexos/emojis ou barra de reações
// posicionado corretamente ao redimensionar a janela.
func (s *Screen) placeSharePanel() {
	if s.shareOverlay == nil || s.sharePanel == nil || s.page == nil {
		return
	}
	width, height := s.page.Width(), s.page.Height()
	if width <= 0 || height <= 0 {
		return
	}
	s.shareOverlay.SetGeometry(0, 0, width, height)

	if s.shareIsReaction {
		b := s.bubbles[s.reactionBubbleID]
		if b == nil || b.inner == nil {
			s.closeSharePanel()
			return
		}
		pos := b.inner.MapTo2(s.page.QWidget, qt.NewQPoint2(0, 0))
		x := pos.X() + (b.inner.Width()-s.sharePanel.Width())/2
		y := pos.Y() - s.sharePanel.Height() - 8
		if x < 12 {
			x = 12
		}
		if maximum := width - s.sharePanel.Width() - 12; x > maximum {
			x = maximum
		}
		if y < 70 {
			y = pos.Y() + b.inner.Height() + 8
		}
		s.sharePanel.Move(x, y)
		s.sharePanel.Raise()
		return
	}

	panelW, panelH := s.sharePanel.Width(), s.sharePanel.Height()
	if panelW <= 0 {
		panelW = 430
	}
	if panelH <= 0 {
		panelH = 300
	}
	composerHeight := 118
	if s.composerWrap != nil && s.composerWrap.Height() > 0 {
		composerHeight = s.composerWrap.Height() + 8
	}
	x := width - panelW - 18
	y := height - panelH - composerHeight - 14
	if x < 12 {
		x = 12
	}
	if y < 72 {
		y = 72
	}
	s.sharePanel.Move(x, y)
	s.sharePanel.Raise()
}

func (s *Screen) closeSharePanel() { s.hideSharePanel(false) }

// closeSharePanelAnimated desvanece o painel antes de destruí-lo.
func (s *Screen) closeSharePanelAnimated() { s.hideSharePanel(true) }

// RefreshStickers atualiza o painel de figurinhas caso esteja aberto.
func (s *Screen) RefreshStickers() {
	if s.stickersRefresh != nil && s.stickersTimer != nil {
		s.stickersTimer.Start(150)
	}
}

func (s *Screen) hideSharePanel(animated bool) {
	s.shareGen++
	s.stickersRefresh = nil
	if s.stickersTimer != nil {
		s.stickersTimer.Stop()
	}
	panel, overlay := s.sharePanel, s.shareOverlay
	s.sharePanel = nil
	s.shareOverlay = nil
	s.shareIsReaction = false
	s.reactionBubbleID = ""
	if panel == nil && overlay == nil {
		return
	}
	if !animated || !anim.Enabled() {
		if panel != nil {
			panel.SetVisible(false)
			panel.DeleteLater()
		}
		if overlay != nil {
			overlay.SetVisible(false)
			overlay.DeleteLater()
		}
		return
	}
	if panel != nil {
		anim.SlideOut(panel.QWidget, 0, 10, 100, func() {
			panel.SetVisible(false)
			panel.DeleteLater()
		})
	}
	if overlay != nil {
		anim.FadeOut(overlay, 100, true, func() { overlay.DeleteLater() })
	}
	if s.input != nil && s.chat.JID != "" {
		s.input.SetFocus()
	}
}

func (s *Screen) schedulePlace() {
	if s.placeTimer != nil {
		s.placeTimer.Start(0)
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
	if bar := s.bottomBarWidget(); bar != nil {
		origin := qt.NewQPoint2(0, 0)
		top := bar.MapTo2(s.page.QWidget, origin).Y()
		origin.Delete()
		if top > 0 {
			y = top - banner - s.downBtn.Height() - 8
		} else {
			y = height - bar.Height() - banner - s.downBtn.Height() - 8
		}
	}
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
	s.emoji.SetIcon(icons.AssetColored("smile", t.Muted, 22))
	s.send.SetIcon(icons.AssetColored("send", t.AccentText(), 22))
	if s.bannerIcon != nil {
		s.bannerIcon.SetPixmap(icons.AssetColored("reply", t.Accent, 18).Pixmap2(18, 18))
	}
	if s.cancelMode != nil {
		s.cancelMode.SetIcon(icons.AssetColored("close", t.Muted, 16))
	}
	if s.selectCloseBtn != nil {
		s.selectCloseBtn.SetIcon(icons.AssetColored("close", t.Muted, 18))
	}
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

// animateHoverIcon dá um leve crescimento no ícone ao passar o mouse sem
// sobrepor animações quando o cursor entra e sai rapidamente.
func animateHoverIcon(button *qt.QToolButton) {
	if button == nil {
		return
	}
	base := button.IconSize()
	if base == nil {
		return
	}
	grow := qt.NewQSize2(base.Width()+2, base.Height()+2)
	var active *qt.QPropertyAnimation
	animate := func(target *qt.QSize) {
		if active != nil {
			active.Stop()
			active.DeleteLater()
			active = nil
		}
		if !anim.Enabled() {
			button.SetIconSize(target)
			return
		}
		current := button.IconSize()
		if current == nil {
			current = base
		}
		animation := qt.NewQPropertyAnimation4(button.QObject, []byte("iconSize"), button.QObject)
		animation.SetDuration(anim.Fast)
		animation.SetStartValue(qt.NewQVariant22(current))
		animation.SetEndValue(qt.NewQVariant22(target))
		animation.SetEasingCurve(qt.NewQEasingCurve3(qt.QEasingCurve__OutCubic))
		animation.OnFinished(func() {
			if active == animation {
				active = nil
			}
			animation.DeleteLater()
		})
		active = animation
		animation.Start()
	}
	button.OnEnterEvent(func(super func(event *qt.QEnterEvent), event *qt.QEnterEvent) {
		animate(grow)
		super(event)
	})
	button.OnLeaveEvent(func(super func(event *qt.QEvent), event *qt.QEvent) {
		animate(base)
		super(event)
	})
}

// PaintBackground desenha o papel de parede (ou gradiente do tema) e o escurecimento no widget alvo.
func (s *Screen) PaintBackground(target *qt.QWidget) {
	t := theme.Current()
	width, height := target.Width(), target.Height()
	if width <= 0 || height <= 0 {
		return
	}

	painter := qt.NewQPainter2(target.QPaintDevice)
	defer func() {
		painter.End()
		painter.Delete()
	}()
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)

	rect := target.Rect()

	if s.wallpaper != nil {
		needRescale := s.wallpaperScaled == nil || s.wallpaperScaledW != width || s.wallpaperScaledH != height
		if needRescale {
			freePixmap(&s.wallpaperScaled)
			mode := qt.FastTransformation
			if s.wallpaperSmooth || s.wallpaperScaledW == 0 {
				mode = qt.SmoothTransformation
				s.wallpaperSmooth = false
			} else if s.wallpaperTimer != nil {
				s.wallpaperTimer.Start(140)
			}
			s.wallpaperScaled = s.wallpaper.Scaled3(width, height, qt.KeepAspectRatioByExpanding, mode)
			s.wallpaperScaledW = width
			s.wallpaperScaledH = height
		} else if s.wallpaperSmooth {
			s.wallpaperSmooth = false
			freePixmap(&s.wallpaperScaled)
			s.wallpaperScaled = s.wallpaper.Scaled3(width, height, qt.KeepAspectRatioByExpanding, qt.SmoothTransformation)
		}
		scaled := s.wallpaperScaled
		painter.DrawPixmap9(-(scaled.Width()-width)/2, -(scaled.Height()-height)/2, scaled)
	} else {
		gradient := qt.NewQLinearGradient3(0, 0, float64(width), float64(height))
		cFrom := qt.NewQColor6(t.WallpaperFrom)
		cTo := qt.NewQColor6(t.WallpaperTo)
		gradient.SetColorAt(0, cFrom)
		gradient.SetColorAt(1, cTo)
		brush := qt.NewQBrush10(gradient.QGradient)
		painter.FillRect3(rect, brush)
		brush.Delete()
		cFrom.Delete()
		cTo.Delete()
		gradient.Delete()
	}

	if s.wallpaperOverlay > 0 {
		overlayHex := t.WallpaperOverlay
		if !t.Light && overlayHex == "" {
			overlayHex = "#000000"
		}
		overlay := qt.NewQColor6(overlayHex)
		overlay.SetAlphaF(float32(s.wallpaperOverlay) / 100)
		painter.FillRect6(rect, overlay)
		overlay.Delete()
	}
}

// SetConnected habilita o compositor quando há conexão e conversa aberta.
func (s *Screen) SetConnected(connected bool) {
	s.connected = connected
	if s.selectMode {
		s.refreshSelectionBar()
	}
	if s.recorder != nil {
		return
	}
	s.setComposerEnabled(connected && s.chat.JID != "")
}

// clearMessagesState zera o estado das bolhas em memória e interrompe cargas/áudio/animações.
func (s *Screen) clearMessagesState() {
	s.exitSelectMode()
	s.stopAudio()
	s.cancelLoad()
	s.loadingInitial = false
	for _, b := range s.bubbles {
		for _, entry := range b.movies {
			if entry != nil && entry.movie != nil {
				entry.movie.Stop()
			}
		}
	}
	s.bubbles = map[string]*bubble{}
	s.mediaCache = map[string]store.Media{}
	s.reactionCache = map[string][]store.Reaction{}
	s.mentionCache = map[string][]string{}
	s.shownSigs = map[string]bool{}
	s.pendingSends = map[string]string{}
	s.pendingSentAt = map[string]int64{}
	s.oldestTS = 0
	s.oldestID = ""
	s.firstDateLabel = ""
	s.firstDateWidget = nil
	s.unreadWidget = nil
	s.lastDate = ""
	s.lastSender = ""
	s.lastMsgTS = 0
}

// TrimMemory libera buffers re-criáveis (como o wallpaper redimensionado) quando
// a janela vai para segundo plano ou bandeja.
func (s *Screen) TrimMemory() {
	freePixmap(&s.wallpaperScaled)
	s.wallpaperScaledW = 0
	s.wallpaperScaledH = 0
}

// SetAnimationsActive pausa ou retoma GIFs/figurinhas animadas quando a janela
// é minimizada ou recolhida na bandeja, economizando CPU em segundo plano.
func (s *Screen) SetAnimationsActive(active bool) {
	if s.animsActive == active {
		return
	}
	s.animsActive = active
	if !active {
		for _, b := range s.bubbles {
			for _, entry := range b.movies {
				if entry != nil && entry.movie != nil && entry.movie.State() == qt.QMovie__Running {
					entry.movie.Stop()
				}
			}
		}
		return
	}
	if s.animTimer != nil {
		s.animTimer.Start(0)
	}
}

type pagePayload struct {
	unreadIDs    []string
	msgs         []store.Message
	medias       map[string]store.Media
	reactions    map[string][]store.Reaction
	mentions     map[string][]string
	participants []store.Participant
}

func (s *Screen) fetchPagePayload(chatJID string, isGroup bool, beforeTS int64, beforeID string, withUnread bool) (pagePayload, error) {
	var out pagePayload
	if withUnread {
		if ids, err := s.mgr.UnreadIDs(chatJID); err == nil {
			out.unreadIDs = ids
		}
		if isGroup {
			if people, err := s.mgr.ChatParticipants(chatJID); err == nil {
				out.participants = people
			}
		}
	}
	msgs, err := s.mgr.Messages(chatJID, beforeTS, beforeID, pageSize)
	if err != nil {
		return out, err
	}
	out.msgs = msgs
	if len(msgs) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(msgs))
	quoted := make([]string, 0, 8)
	for _, m := range msgs {
		ids = append(ids, m.ID)
		if m.QuotedID != "" {
			quoted = append(quoted, m.QuotedID)
		}
	}
	if medias, err := s.mgr.MediasFor(ids); err == nil {
		out.medias = medias
	}
	if reactions, err := s.mgr.ReactionsFor(ids); err == nil {
		out.reactions = reactions
	}
	out.mentions = map[string][]string{}
	if mentions, err := s.mgr.MentionsFor(ids); err == nil {
		for id, list := range mentions {
			out.mentions[id] = list
		}
	}
	if len(quoted) > 0 {
		if mentions, err := s.mgr.MentionsFor(quoted); err == nil {
			for id, list := range mentions {
				out.mentions[id] = list
			}
		}
	}
	return out, nil
}

func (s *Screen) mergePayloadCaches(p pagePayload) {
	for _, m := range p.msgs {
		s.mediaCache[m.ID] = store.Media{}
		s.reactionCache[m.ID] = nil
	}
	for id, media := range p.medias {
		s.mediaCache[id] = media
	}
	for id, list := range p.reactions {
		s.reactionCache[id] = list
	}
	for id, list := range p.mentions {
		s.mentionCache[id] = list
	}
	if len(p.participants) > 0 {
		s.mentionPeople = p.participants
		s.mentionFor = s.chat.JID
	}
}

// Open troca a conversa exibida.
func (s *Screen) Open(chat store.Chat) {
	if s.chat.JID != "" && s.chat.JID != chat.JID {
		s.SaveDraft()
		if s.recorder != nil {
			s.cancelRecording()
		}
		avatars.TrimPreviews()
		mediaview.TrimCaches()
		memtrim.TrimC()
	}

	s.openGen++
	gen := s.openGen

	s.typingClear.Stop()
	s.typingStop.Stop()
	s.noticeTimer.Stop()
	s.closeSharePanel()
	s.closeMentionPopup()
	s.clearComposerMode()
	s.clearMessagesState()

	s.unreadDividerID = ""
	s.unreadCount = 0
	s.chat = chat
	s.presenceOnline = false
	s.lastSeen = 0
	s.typing = false
	s.recordingAudio = false
	s.typingSender = ""
	s.typingSent = time.Time{}
	s.notice = ""
	s.autoScrollingDown = false

	s.name.SetText(elideLabel(s.name, chat.DisplayName(), 280))
	s.setHeaderAvatar(chat)
	if chat.Kind == "group" {
		s.setStatusText("grupo")
		s.name.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		s.name.SetToolTip("Ver informações do grupo")
	} else {
		s.setStatusText("")
		s.name.SetCursor(qt.NewQCursor2(qt.ArrowCursor))
		s.name.SetToolTip("")
	}

	s.callBtn.SetVisible(chat.Kind != "group")
	s.stack.SetCurrentWidget(s.page.QWidget)
	s.resetMessages()
	s.setComposerEnabled(s.connected)

	s.fillingInput = true
	if chat.Draft != "" {
		s.input.SetPlainText(chat.Draft)
	} else {
		s.input.Clear()
	}
	s.fillingInput = false
	s.resizeComposer()
	s.input.SetFocus()

	if os.Getenv("ZAPGO_PREVIEW") == "1" {
		if payload, err := s.fetchPagePayload(chat.JID, chat.Kind == "group", 0, "", true); err == nil {
			s.applyInitialPayload(payload)
		}
	} else {
		s.loadingInitial = true
		chatJID := chat.JID
		isGroup := chat.Kind == "group"
		go func() {
			payload, err := s.fetchPagePayload(chatJID, isGroup, 0, "", true)
			mainthread.Start(func() {
				if gen != s.openGen || s.chat.JID != chatJID {
					return
				}
				if err != nil {
					s.loadingInitial = false
					return
				}
				s.applyInitialPayload(payload)
			})
		}()
	}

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
	// Descarta cargas em andamento, que duplicariam a página recarregada.
	s.openGen++
	s.clearMessagesState()
	s.resetMessages()
	s.loadInitial()
}

// OpenAt abre a conversa posicionada em uma mensagem específica.
func (s *Screen) OpenAt(chat store.Chat, messageID string) {
	s.Open(chat)
	s.pendingJumpID = messageID
	s.jumpPages = 0
	if b := s.bubbles[messageID]; b != nil {
		s.pendingJumpID = ""
		s.jumpTarget = b
		s.jumpTimer.Start(20)
		s.setNotice("Mensagem encontrada")
	}
}

// Reset limpa o painel (desconexão ou desvínculo).
func (s *Screen) Reset() {
	s.SaveDraft()
	s.cancelRecording()
	s.typingClear.Stop()
	s.typingStop.Stop()
	s.noticeTimer.Stop()
	s.closeSharePanel()
	s.closeMentionPopup()
	s.clearComposerMode()
	s.clearMessagesState()
	avatars.Trim()
	s.chat = store.Chat{}
	s.presenceOnline = false
	s.lastSeen = 0
	s.typing = false
	s.recordingAudio = false
	s.typingSender = ""
	s.notice = ""
	s.name.SetText("")
	s.setStatusText("")
	if s.presenceDot != nil {
		s.presenceDot.SetVisible(false)
	}
	s.resetMessages()
	s.stack.SetCurrentIndex(0)
	s.fillingInput = true
	s.input.Clear()
	s.fillingInput = false
	s.setComposerEnabled(false)
}

// Shutdown encerra recursos ativos (gravação, áudio, timers, pixmaps) ao sair do app.
func (s *Screen) Shutdown() {
	s.exitSelectMode()
	s.saveDraftSync()
	s.cancelRecording()
	s.stopAudio()
	for _, timer := range []*qt.QTimer{
		s.typingClear, s.typingStop, s.noticeTimer, s.recordTimer,
		s.scrollTimer, s.jumpTimer, s.loadChunk, s.animTimer,
		s.placeTimer, s.composerTimer, s.toastTimer, s.resizeTimer, s.wallpaperTimer,
		s.stickersTimer, s.longPressTimer, s.dragScrollTimer,
	} {
		if timer != nil {
			timer.Stop()
		}
	}
	freePixmap(&s.wallpaper)
	freePixmap(&s.wallpaperScaled)
}

// Append adiciona uma mensagem nova ao final.
func (s *Screen) Append(m store.Message) {
	if s.chat.JID == "" || m.ChatJID != s.chat.JID {
		return
	}
	s.confirmOptimistic(m)
	if _, exists := s.bubbles[m.ID]; exists {
		return
	}
	if s.isDuplicateBubble(m) {
		return
	}
	s.appendBubble(m)
}

// appendBubble insere a bolha sem as verificações de deduplicação.
func (s *Screen) appendBubble(m store.Message) *bubble {
	if m.FromMe && m.Kind == "text" && strings.Contains(m.Text, "@") {
		if ids := s.mgr.MentionJIDs(m.ChatJID, m.Text); len(ids) > 0 {
			s.mentionCache[m.ID] = ids
		}
	}
	atBottom := s.stickToBottom
	s.addDateSeparator(m.Timestamp)
	b := s.newBubble(m, s.chat.Kind == "group", s.trackSender(m))
	s.insertBeforeTyping(b.root)
	s.bubbles[m.ID] = b
	if atBottom || m.FromMe {
		s.scrollBottom()
	} else if !m.FromMe && s.downBtn != nil && !s.downShown {
		s.downShown = true
		s.downGen++
		s.downBtn.SetVisible(true)
		s.placeDownButton()
		s.schedulePlace()
		anim.Pulse(s.downBtn.QWidget, 260)
	}
	anim.FadeIn(b.root, 0, anim.Base)
	if s.animTimer != nil {
		s.animTimer.Start(0)
	}
	return b
}

// UpdateStatus aplica recibos às bolhas visíveis sem nunca rebaixar o status
// (ex.: um "delivered" tardio de outro membro no grupo não volta "read" para cinza).
func (s *Screen) UpdateStatus(ids []string, status string) {
	nextRank := messageStatusRank(status)
	for _, id := range ids {
		b := s.bubbles[id]
		if b == nil || !b.message.FromMe {
			continue
		}
		if nextRank <= messageStatusRank(b.message.Status) {
			continue
		}
		b.message.Status = status
		b.refreshMeta()
	}
}

func messageStatusRank(status string) int {
	switch status {
	case "sending":
		return 0
	case "sent":
		return 1
	case "delivered":
		return 2
	case "read":
		return 3
	case "played":
		return 4
	default:
		return 0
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
	anim.FadeIn(b.inner.QWidget, 0.45, anim.Base)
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

// UpdateMessage aplica uma edição/revogação vinda do WhatsApp.
func (s *Screen) UpdateMessage(m store.Message) {
	b := s.bubbles[m.ID]
	if b == nil || m.ChatJID != s.chat.JID {
		return
	}
	if m.Revoked && s.activeAudio == b {
		s.stopAudio()
	}
	b.message = m
	b.rebuild(s)
	anim.FadeIn(b.inner.QWidget, 0.45, anim.Fast)
}

// UpdateReactions aplica reações vindas do WhatsApp.
func (s *Screen) UpdateReactions(messageID string, reactions []store.Reaction) {
	b := s.bubbles[messageID]
	if b == nil {
		return
	}
	b.reactions = reactions
	summary := reactionSummary(reactions)
	if summary == "" {
		if b.reactionLbl != nil {
			b.reactionLbl.DeleteLater()
			b.reactionLbl = nil
		}
		return
	}
	if b.reactionLbl == nil {
		label := qt.NewQLabel3(summary)
		label.SetObjectName(*qt.NewQAnyStringView3("reactionPill"))
		label.SetAttribute(qt.WA_StyledBackground)
		label.SetAlignment(qt.AlignLeft | qt.AlignVCenter)
		label.SetAttribute(qt.WA_TransparentForMouseEvents)
		b.reactionLbl = label
		b.content.AddWidget3(label.QWidget, 0, qt.AlignLeft)
		anim.FadeIn(label.QWidget, 0, 140)
		return
	}
	b.reactionLbl.SetText(summary)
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
	s.SetPresenceTyping(chatJID, senderJID, typing, false)
}

// SetPresenceTyping mostra digitação ou gravação de áudio.
func (s *Screen) SetPresenceTyping(chatJID, senderJID string, typing, recording bool) {
	if s.chat.JID == "" || chatJID != s.chat.JID {
		return
	}
	s.typing = typing
	s.recordingAudio = recording
	s.typingSender = senderJID
	if typing {
		s.typingClear.Start(4000)
		s.updateTypingBubble()
		if s.stickToBottom {
			s.scrollBottom()
		}
	} else {
		s.typingClear.Stop()
		if s.typingDots != nil {
			s.typingDots.Stop()
		}
		if s.typingWrap != nil {
			anim.FadeOut(s.typingWrap, 100, true, nil)
		}
	}
	s.refreshStatus()
}

// RefreshChat atualiza nome/foto da conversa aberta.
func (s *Screen) RefreshChat(chat store.Chat) {
	if chat.JID == "" || chat.JID != s.chat.JID {
		return
	}
	s.chat = chat
	s.name.SetText(elideLabel(s.name, chat.DisplayName(), 280))
	s.setHeaderAvatar(chat)
	if chat.Kind == "group" {
		s.name.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		s.name.SetToolTip("Ver informações do grupo")
	} else {
		s.name.SetCursor(qt.NewQCursor2(qt.ArrowCursor))
		s.name.SetToolTip("")
	}
}

// SetOnSearchChat registra a busca dentro da conversa.
func (s *Screen) SetOnSearchChat(fn func(string)) { s.onSearchChat = fn }

// SetOnStarredChat registra a visualização de mensagens favoritas da conversa.
func (s *Screen) SetOnStarredChat(fn func(string)) { s.onStarredChat = fn }

// SetOnCall registra a ação de ligar para a conversa.
func (s *Screen) SetOnCall(fn func(string)) { s.onCall = fn }

// SetOnOpenChat registra a abertura de outra conversa (ex.: a partir de um cartão de contato).
func (s *Screen) SetOnOpenChat(fn func(store.Chat)) { s.onOpenChat = fn }

// RemoveMessages remove bolhas apagadas localmente (inclusive por sincronização do celular).
func (s *Screen) RemoveMessages(chatJID string, ids []string) {
	if chatJID != "" && chatJID != s.chat.JID {
		return
	}
	for _, id := range ids {
		s.removeBubble(id)
	}
}

// HandleChatCleared limpa a conversa aberta quando ela é limpa em outro dispositivo.
func (s *Screen) HandleChatCleared(chatJID string) {
	if chatJID == "" || chatJID != s.chat.JID {
		return
	}
	s.clearMessagesState()
	s.resetMessages()
}

// removeBubble remove uma bolha específica da conversa (ex.: "Apagar para mim").
func (s *Screen) removeBubble(msgID string) {
	b := s.bubbles[msgID]
	if b == nil {
		return
	}
	if s.activeAudio == b {
		s.stopAudio()
	}
	for _, entry := range b.movies {
		if entry != nil && entry.movie != nil {
			entry.movie.Stop()
		}
	}
	if s.layout != nil {
		s.layout.RemoveWidget(b.root)
	}
	b.root.DeleteLater()
	delete(s.bubbles, msgID)
}

// editLastSent entra em modo de edição na última mensagem de texto enviada por mim.
func (s *Screen) editLastSent() bool {
	if s.chat.JID == "" || !s.connected {
		return false
	}
	var latest *bubble
	for _, b := range s.bubbles {
		if b == nil || !b.message.FromMe || b.message.Revoked || b.message.Kind != "text" {
			continue
		}
		if strings.HasPrefix(b.message.ID, "local-") {
			continue
		}
		if latest == nil || b.message.Timestamp > latest.message.Timestamp {
			latest = b
		}
	}
	if latest == nil {
		return false
	}
	s.setEdit(latest.message)
	return true
}

func (s *Screen) resetMessages() {
	s.container = qt.NewQWidget2()
	s.container.SetObjectName(*qt.NewQAnyStringView3("messagesContainer"))
	s.container.SetStyleSheet("QWidget#messagesContainer { background: transparent; }")

	s.layout = qt.NewQVBoxLayout2()
	s.layout.SetContentsMargins(12, 8, 12, 8)
	s.layout.SetSpacing(4)

	s.moreBtn = qt.NewQPushButton3("Carregar mensagens anteriores")
	s.moreBtn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
	s.moreBtn.SetFixedHeight(30)
	s.moreBtn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	s.moreBtn.SetVisible(false)
	s.moreBtn.OnClicked(func() { s.loadOlder() })

	s.layout.AddStretch()
	s.layout.AddWidget3(s.moreBtn.QWidget, 0, qt.AlignHCenter)
	s.typingBubble = nil
	s.typingWrap = nil
	s.typingDots = nil
	s.typingWho = nil
	s.addTypingBubble()

	s.container.SetLayout(s.layout.QLayout)
	s.scroll.SetWidget(s.container)
}

func (s *Screen) applyInitialPayload(p pagePayload) {
	s.loadingInitial = false
	if len(p.unreadIDs) > 0 {
		s.unreadDividerID = p.unreadIDs[0]
		s.unreadCount = len(p.unreadIDs)
	}
	s.mergePayloadCaches(p)

	s.firstDateLabel = ""
	s.firstDateWidget = nil
	s.lastDate = ""
	s.lastSender = ""
	s.lastMsgTS = 0

	s.scroll.SetUpdatesEnabled(false)
	s.container.SetUpdatesEnabled(false)
	s.silentLoad = true
	s.layout.SetEnabled(false)
	for _, m := range p.msgs {
		if _, exists := s.bubbles[m.ID]; exists {
			continue
		}
		if s.isDuplicateBubble(m) {
			continue
		}
		s.addDateSeparator(m.Timestamp)
		if m.ID == s.unreadDividerID {
			s.addUnreadDivider()
			s.lastSender = ""
			s.lastMsgTS = 0
		}
		b := s.newBubble(m, s.chat.Kind == "group", s.trackSender(m))
		s.insertBeforeTyping(b.root)
		s.bubbles[m.ID] = b
	}
	s.layout.SetEnabled(true)
	s.silentLoad = false
	s.container.SetUpdatesEnabled(true)
	s.scroll.SetUpdatesEnabled(true)

	if len(p.msgs) > 0 {
		s.oldestTS = p.msgs[0].Timestamp
		s.oldestID = p.msgs[0].ID
	}
	s.moreBtn.SetVisible(len(p.msgs) >= pageSize)
	if s.pendingJumpID != "" {
		s.resumePendingJump()
	} else {
		s.stickToBottom = true
		s.scrollBottom()
	}
	if s.animTimer != nil {
		s.animTimer.Start(0)
	}
	if os.Getenv("ZAPGO_PREVIEW_SELECT") == "1" {
		ordered := s.orderedSelectableBubbles()
		start := len(ordered) - 3
		if start < 0 {
			start = 0
		}
		for i := start; i < len(ordered); i++ {
			s.enterSelectMode(ordered[i])
		}
	}
}

func (s *Screen) loadInitial() {
	if s.chat.JID == "" {
		return
	}
	payload, err := s.fetchPagePayload(s.chat.JID, s.chat.Kind == "group", 0, "", false)
	if err != nil {
		return
	}
	s.applyInitialPayload(payload)
}

func (s *Screen) loadOlder() {
	if s.chat.JID == "" || s.oldestTS == 0 || s.loadingOlder {
		return
	}
	s.loadingOlder = true
	s.stickToBottom = false
	s.autoScrollingDown = false
	s.moreBtn.SetEnabled(false)
	s.moreBtn.SetText("Carregando mensagens anteriores…")

	chatJID := s.chat.JID
	isGroup := s.chat.Kind == "group"
	beforeTS := s.oldestTS
	beforeID := s.oldestID
	gen := s.openGen

	go func() {
		payload, err := s.fetchPagePayload(chatJID, isGroup, beforeTS, beforeID, false)
		mainthread.Start(func() {
			if gen != s.openGen || s.chat.JID != chatJID {
				return
			}
			if err != nil || len(payload.msgs) == 0 {
				s.loadingOlder = false
				s.moreBtn.SetEnabled(true)
				s.moreBtn.SetText("Carregar mensagens anteriores")
				if err == nil {
					s.moreBtn.SetVisible(false)
					if s.pendingJumpID != "" {
						s.pendingJumpID = ""
						s.setNotice("Mensagem original não encontrada")
					}
				}
				return
			}
			s.mergePayloadCaches(payload)
			s.loadQueue = append(s.loadQueue[:0], payload.msgs...)
			s.loadInsertAt = 2 // depois do stretch e do botão "carregar anteriores"
			s.loadOldestTS = payload.msgs[0].Timestamp
			s.loadOldestID = payload.msgs[0].ID
			s.loadPageMore = len(payload.msgs) >= pageSize
			s.loadDate = ""
			s.loadFirstDate = ""
			s.loadFirstWidget = nil
			s.loadSender = ""
			s.loadSenderTS = 0
			s.loadChunk.Start(0)
		})
	}()
}

func (s *Screen) cancelLoad() {
	if s.loadChunk != nil {
		s.loadChunk.Stop()
	}
	if s.jumpTimer != nil {
		s.jumpTimer.Stop()
	}
	s.jumpTarget = nil
	s.loadQueue = nil
	s.loadingOlder = false
	s.pendingJumpID = ""
	s.jumpPages = 0
	s.loadFirstDate = ""
	s.loadFirstWidget = nil
}

func (s *Screen) processLoadChunk() {
	if s.chat.JID == "" {
		s.cancelLoad()
		return
	}
	beforeMax, beforeValue := 0, 0
	if s.scrollBar != nil {
		beforeMax = s.scrollBar.Maximum()
		beforeValue = s.scrollBar.Value()
	}

	group := s.chat.Kind == "group"
	s.silentLoad = true
	s.layout.SetEnabled(false)
	inserted := 0
	for inserted < 10 && len(s.loadQueue) > 0 {
		m := s.loadQueue[0]
		s.loadQueue = s.loadQueue[1:]
		if _, exists := s.bubbles[m.ID]; exists {
			continue
		}
		if s.isDuplicateBubble(m) {
			continue
		}
		if label := dateLabel(m.Timestamp); label != s.loadDate {
			s.loadDate = label
			s.loadSender = ""
			s.loadSenderTS = 0
			sep := newDateSeparator(m.Timestamp)
			s.layout.InsertWidget(s.loadInsertAt, sep)
			s.loadInsertAt++
			if s.loadFirstDate == "" {
				s.loadFirstDate = label
				s.loadFirstWidget = sep
			}
		}
		compact := group && !m.FromMe && m.SenderJID != "" &&
			m.SenderJID == s.loadSender && (m.Timestamp-s.loadSenderTS) >= 0 && (m.Timestamp-s.loadSenderTS) < 180_000
		if m.FromMe {
			s.loadSender = "me"
		} else {
			s.loadSender = m.SenderJID
		}
		s.loadSenderTS = m.Timestamp
		b := s.newBubble(m, group, compact)
		s.layout.InsertWidget(s.loadInsertAt, b.root)
		s.loadInsertAt++
		s.bubbles[m.ID] = b
		inserted++
	}
	s.layout.SetEnabled(true)
	s.silentLoad = false

	// Se o fim da página carregada termina no mesmo dia do primeiro separador
	// já existente, remove o separador duplicado da fronteira.
	if len(s.loadQueue) == 0 && s.loadDate != "" && s.loadDate == s.firstDateLabel && s.firstDateWidget != nil {
		s.layout.RemoveWidget(s.firstDateWidget)
		s.firstDateWidget.DeleteLater()
		s.firstDateWidget = nil
	}

	// Força o layout a recalcular a altura antes de reancorar a rolagem.
	s.layout.Activate()
	s.container.AdjustSize()
	if s.scrollBar != nil && beforeMax > 0 {
		if delta := s.scrollBar.Maximum() - beforeMax; delta > 0 {
			s.suppressScroll = true
			s.scrollBar.SetValue(beforeValue + delta)
			s.suppressScroll = false
		}
	}

	if len(s.loadQueue) > 0 {
		s.loadChunk.Start(0)
		return
	}

	if s.loadFirstDate != "" {
		s.firstDateLabel = s.loadFirstDate
		s.firstDateWidget = s.loadFirstWidget
	}
	s.loadFirstDate = ""
	s.loadFirstWidget = nil

	s.loadingOlder = false
	s.oldestTS = s.loadOldestTS
	s.oldestID = s.loadOldestID
	s.moreBtn.SetEnabled(true)
	s.moreBtn.SetText("Carregar mensagens anteriores")
	s.moreBtn.SetVisible(s.loadPageMore)
	if s.animTimer != nil {
		s.animTimer.Start(0)
	}
	s.resumePendingJump()
}

func (s *Screen) resumePendingJump() {
	if s.pendingJumpID == "" {
		return
	}
	if b := s.bubbles[s.pendingJumpID]; b != nil {
		s.jumpTarget = b
		s.pendingJumpID = ""
		s.jumpTimer.Start(0)
		return
	}
	if s.jumpPages < 20 && s.moreBtn.IsVisible() && s.oldestTS != 0 {
		s.jumpPages++
		s.loadOlder()
		return
	}
	s.pendingJumpID = ""
	s.setNotice("Mensagem original não encontrada")
}

func (s *Screen) reflowBubbleWidths() {
	if s.scroll == nil {
		return
	}
	vw := s.scroll.Viewport().Width()
	if vw <= 0 {
		return
	}
	s.lastViewportW = vw
	for _, b := range s.bubbles {
		b.applyWidth()
	}
}

func (s *Screen) trackSender(m store.Message) bool {
	if m.Kind == "system" {
		s.lastSender = ""
		s.lastMsgTS = 0
		return false
	}
	compact := s.chat.Kind == "group" && !m.FromMe && m.SenderJID != "" &&
		m.SenderJID == s.lastSender && (m.Timestamp-s.lastMsgTS) >= 0 && (m.Timestamp-s.lastMsgTS) < 180_000
	if m.FromMe {
		s.lastSender = "me"
	} else {
		s.lastSender = m.SenderJID
	}
	s.lastMsgTS = m.Timestamp
	return compact
}

func (s *Screen) isDuplicateBubble(m store.Message) bool {
	content := strings.TrimSpace(m.Text)
	if content == "" {
		content = strings.TrimSpace(m.Caption)
	}
	if len([]rune(content)) < 6 {
		return false
	}
	key := fmt.Sprintf("%s|%s|%s|%s|%d", m.SenderJID, m.Kind, m.Text, m.Caption, m.Timestamp/1500)
	if s.shownSigs[key] {
		return true
	}
	s.shownSigs[key] = true
	return false
}

func (s *Screen) insertBeforeTyping(widget *qt.QWidget) {
	if s.layout == nil || widget == nil {
		return
	}
	index := s.layout.Count()
	if s.typingWrap != nil {
		index--
	}
	if index < 0 {
		index = 0
	}
	s.layout.InsertWidget(index, widget)
}

func (s *Screen) addTypingBubble() {
	if s.layout == nil {
		return
	}

	bubble := qt.NewQFrame2()
	bubble.SetObjectName(*qt.NewQAnyStringView3("typingBubble"))
	bubble.SetAttribute(qt.WA_StyledBackground)

	s.typingWho = qt.NewQLabel3("")
	s.typingWho.SetStyleSheet(fmt.Sprintf(
		"color:%s;font-size:11px;font-weight:700;background:transparent;", theme.Current().Link,
	))
	s.typingWho.SetVisible(false)

	s.typingDots = newTypingIndicator()

	bubbleLayout := qt.NewQHBoxLayout2()
	bubbleLayout.SetContentsMargins(11, 7, 12, 7)
	bubbleLayout.SetSpacing(8)
	bubbleLayout.AddWidget(s.typingWho.QWidget)
	bubbleLayout.AddWidget(s.typingDots.Widget())
	bubble.SetLayout(bubbleLayout.QLayout)

	wrap := qt.NewQWidget2()
	wrapLayout := qt.NewQHBoxLayout2()
	wrapLayout.SetContentsMargins(4, 2, 4, 2)
	wrapLayout.AddWidget(bubble.QWidget)
	wrapLayout.AddStretch()
	wrap.SetLayout(wrapLayout.QLayout)
	bubble.Show()

	s.typingBubble = bubble
	s.typingWrap = wrap
	wrap.SetVisible(false)
	s.layout.AddWidget(wrap)
}

func (s *Screen) updateTypingBubble() {
	if s.typingBubble == nil || s.typingWrap == nil {
		return
	}
	name := ""
	if s.chat.Kind == "group" && s.typingSender != "" {
		if s.mgr != nil {
			name = cleanSenderName(s.mgr.SenderDisplayName(s.typingSender))
		}
		if name == "" {
			if user := jidUser(s.typingSender); user != "" {
				name = "~" + user
			}
		}
	}
	if s.recordingAudio {
		if s.typingWho != nil {
			label := "gravando áudio…"
			if name != "" {
				label = name + " gravando áudio…"
			}
			s.typingWho.SetText(label)
			s.typingWho.SetVisible(true)
		}
		if s.typingDots != nil {
			s.typingDots.Stop()
			s.typingDots.Widget().SetVisible(false)
		}
	} else {
		if s.typingWho != nil {
			s.typingWho.SetText(name)
			s.typingWho.SetVisible(name != "")
		}
		if s.typingDots != nil {
			s.typingDots.Widget().SetVisible(true)
			s.typingDots.Start()
		}
	}
	wasVisible := s.typingWrap.IsVisible()
	s.typingWrap.SetVisible(true)
	s.typingWrap.UpdateGeometry()
	if !wasVisible {
		anim.FadeIn(s.typingWrap, 0, anim.Fast)
	}
	s.typingBubble.SetVisible(true)
	if s.stickToBottom {
		s.scrollBottom()
	}
}

type typingIndicator struct {
	widget *qt.QWidget
	timer  *qt.QTimer
	phase  int
}

func newTypingIndicator() *typingIndicator {
	widget := qt.NewQWidget2()
	widget.SetFixedSize2(34, 18)
	widget.SetStyleSheet("background:transparent;")

	indicator := &typingIndicator{widget: widget}
	widget.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		indicator.paint()
	})

	indicator.timer = qt.NewQTimer2(widget.QObject)
	indicator.timer.SetInterval(90)
	indicator.timer.OnTimeout(func() {
		indicator.phase = (indicator.phase + 1) % 12
		widget.Update()
	})
	return indicator
}

func (t *typingIndicator) Widget() *qt.QWidget { return t.widget }

func (t *typingIndicator) Start() {
	if anim.Enabled() {
		t.timer.Start(90)
	}
}

func (t *typingIndicator) Stop() { t.timer.Stop() }

func (t *typingIndicator) paint() {
	color := qt.NewQColor6(theme.Current().Muted)
	brush := qt.NewQBrush3(color)
	painter := qt.NewQPainter2(t.widget.QPaintDevice)
	defer func() {
		painter.End()
		painter.Delete()
		brush.Delete()
		color.Delete()
	}()
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(brush)
	for i := 0; i < 3; i++ {
		offset := 0.0
		if anim.Enabled() {
			offset = math.Sin(float64(t.phase)/12.0*2*math.Pi+float64(i)*0.9) * 2.2
		}
		pt := qt.NewQPointF3(float64(5+i*12), 9.0+offset)
		painter.DrawEllipse3(pt, 3.0, 3.0)
		pt.Delete()
	}
}

func (s *Screen) addUnreadDivider() {
	if s.unreadDividerID == "" {
		return
	}
	text := "1 mensagem não lida"
	if s.unreadCount > 1 {
		text = fmt.Sprintf("%d mensagens não lidas", s.unreadCount)
	}
	chip := qt.NewQLabel3(text)
	chip.SetObjectName(*qt.NewQAnyStringView3("unreadDivider"))
	chip.SetAlignment(qt.AlignCenter)

	wrap := qt.NewQWidget2()
	layout := qt.NewQHBoxLayout2()
	layout.SetContentsMargins(0, 6, 0, 6)
	layout.AddStretch()
	layout.AddWidget(chip.QWidget)
	layout.AddStretch()
	wrap.SetLayout(layout.QLayout)
	s.insertBeforeTyping(wrap)
	s.unreadWidget = wrap
	s.unreadDividerID = ""
}

// ClearUnread remove o marcador de mensagens não lidas da conversa aberta.
func (s *Screen) ClearUnread() {
	s.unreadCount = 0
	s.unreadDividerID = ""
	if s.unreadWidget == nil {
		return
	}
	if s.layout != nil {
		s.layout.RemoveWidget(s.unreadWidget)
	}
	s.unreadWidget.DeleteLater()
	s.unreadWidget = nil
}

func newDateSeparator(ts int64) *qt.QWidget {
	chip := qt.NewQLabel3(dateLabel(ts))
	chip.SetObjectName(*qt.NewQAnyStringView3("dateChip"))
	chip.SetAlignment(qt.AlignCenter)

	wrap := qt.NewQWidget2()
	layout := qt.NewQHBoxLayout2()
	layout.SetContentsMargins(0, 8, 0, 4)
	layout.AddStretch()
	layout.AddWidget(chip.QWidget)
	layout.AddStretch()
	wrap.SetLayout(layout.QLayout)
	return wrap
}

func (s *Screen) addDateSeparator(ts int64) {
	label := dateLabel(ts)
	if label == s.lastDate {
		return
	}
	s.lastDate = label
	s.lastSender = ""
	s.lastMsgTS = 0
	wrap := newDateSeparator(ts)
	if s.firstDateLabel == "" {
		s.firstDateLabel = label
		s.firstDateWidget = wrap
	}
	s.insertBeforeTyping(wrap)
	if !s.silentLoad {
		anim.FadeIn(wrap, 0, anim.Fast)
	}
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
	s.autoScrollingDown = false
	if s.downBtn != nil {
		s.downShown = false
		s.downGen++
		s.downBtn.SetVisible(false)
	}
	s.jumpToBottom()
	if s.scrollTimer != nil {
		s.scrollTimer.Start(0)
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

func (s *Screen) setHeaderAvatar(chat store.Chat) {
	if pixmap := avatars.Rounded(chat.AvatarPath, 40); pixmap != nil {
		s.avatar.SetPixmap(pixmap)
		s.avatar.SetText("")
		s.avatar.SetStyleSheet("")
		c := qt.NewQCursor2(qt.PointingHandCursor)
		s.avatar.SetCursor(c)
		c.Delete()
		s.avatar.SetToolTip("Ver foto")
		return
	}

	s.avatar.Clear()
	s.avatar.SetText(modal.Initials(chat.DisplayName()))
	s.avatar.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:20px;color:#ffffff;font-weight:700;font-size:14px;",
		avatarColor(theme.Current(), chat.JID),
	))
	c := qt.NewQCursor2(qt.ArrowCursor)
	s.avatar.SetCursor(c)
	c.Delete()
	s.avatar.SetToolTip("")
}

func (s *Screen) refreshChat() {
	if s.chat.JID == "" {
		return
	}
	chat, err := s.mgr.Chat(s.chat.JID)
	if err != nil {
		return
	}
	s.chat = chat
}

func (s *Screen) setStatusText(text string) {
	if s.status == nil {
		return
	}
	s.status.SetText(text)
	s.status.SetVisible(text != "")
}

func (s *Screen) setNotice(text string) {
	s.notice = text
	if text == "" {
		s.noticeTimer.Stop()
		s.refreshStatus()
		return
	}
	s.setStatusText(text)
	s.noticeTimer.Start(5000)
}

func (s *Screen) refreshStatus() {
	if s.chat.JID == "" {
		s.setStatusText("")
		return
	}
	if s.notice != "" {
		s.setStatusText(s.notice)
		return
	}
	if s.recorder != nil {
		s.setStatusText(fmt.Sprintf("Gravando… %d:%02d (Esc cancela)", s.recordSeconds/60, s.recordSeconds%60))
		return
	}
	if s.presenceDot != nil {
		s.presenceDot.SetVisible(s.presenceOnline && !s.typing)
	}
	if s.typing && s.recordingAudio {
		who := s.typingDisplayName()
		if who != "" {
			s.setStatusText(who + " gravando áudio…")
		} else {
			s.setStatusText("gravando áudio…")
		}
		return
	}
	if s.typing {
		who := s.typingDisplayName()
		if who != "" {
			s.setStatusText(who + " digitando…")
		} else {
			s.setStatusText("digitando…")
		}
		return
	}
	if s.chat.Kind == "group" {
		s.setStatusText("grupo")
		return
	}
	switch {
	case s.presenceOnline:
		s.setStatusText("online")
	case s.lastSeen > 0:
		s.setStatusText(lastSeenText(s.lastSeen))
	default:
		s.setStatusText("")
	}
}

func (s *Screen) typingDisplayName() string {
	if s.chat.Kind != "group" || s.typingSender == "" {
		return ""
	}
	if s.mgr != nil {
		if who := cleanSenderName(s.mgr.SenderDisplayName(s.typingSender)); who != "" {
			return who
		}
	}
	if u := jidUser(s.typingSender); u != "" {
		return "~" + u
	}
	return ""
}

// jumpToMessage rola até a mensagem citada, carregando páginas antigas se preciso.
func (s *Screen) jumpToMessage(messageID string) {
	if messageID == "" {
		return
	}
	s.stickToBottom = false
	s.autoScrollingDown = false
	if s.scrollTimer != nil {
		s.scrollTimer.Stop()
	}

	target := s.bubbles[messageID]
	if target != nil {
		s.jumpTarget = target
		s.jumpTimer.Start(20)
		return
	}

	s.pendingJumpID = messageID
	s.jumpPages = 0
	if s.loadingInitial {
		s.setNotice("Procurando mensagem…")
		return
	}
	if s.moreBtn.IsVisible() && s.oldestTS != 0 {
		s.setNotice("Procurando mensagem…")
		s.loadOlder()
		return
	}
	s.pendingJumpID = ""
	s.setNotice("Mensagem original não encontrada")
}

func (s *Screen) applyJump() {
	if s.jumpTarget == nil {
		return
	}
	if s.layout != nil {
		s.layout.Activate()
	}
	if s.scrollBar != nil && s.container != nil {
		pos := s.jumpTarget.root.MapTo2(s.container, qt.NewQPoint2(0, 0)).Y()
		value := pos - 80
		if value < 0 {
			value = 0
		}
		if maximum := s.scrollBar.Maximum(); value > maximum {
			value = maximum
		}
		anim.AnimateScroll(s.scrollBar, value, anim.Slow)
	}
	s.jumpTarget.flash(s)
	s.jumpTarget = nil
	if s.notice == "Procurando mensagem…" {
		s.notice = ""
		s.refreshStatus()
	}
}

// JumpToMessage salta para uma mensagem já carregada (ou carrega páginas).
func (s *Screen) JumpToMessage(messageID string) { s.jumpToMessage(messageID) }

// PreviewMention abre a sugestão de menções (usado por testes/preview).
func (s *Screen) PreviewMention() {
	if s.input == nil {
		return
	}
	s.input.SetPlainText("@")
	s.input.SetFocus()
}

// ScrollTop posiciona a conversa no topo (usado por testes/preview).
func (s *Screen) ScrollTop() {
	if s.scrollBar == nil {
		return
	}
	s.stickToBottom = false
	s.autoScrollingDown = false
	s.suppressScroll = true
	s.scrollBar.SetValue(0)
	s.suppressScroll = false
	s.loadOlder()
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

// ShowMediaPanel abre o painel de compartilhamento em uma aba (testes de UI).
func (s *Screen) ShowMediaPanel(tab int) { s.showMediaPanel(tab) }

// ShowStickerPicker abre o seletor de figurinhas favoritas.
func (s *Screen) ShowStickerPicker() { s.showMediaPanel(1) }

// PreviewAppend adiciona uma mensagem local para inspecionar animações em testes/preview.
func (s *Screen) PreviewAppend(text string, fromMe bool) {
	if s.chat.JID == "" {
		return
	}
	m := store.Message{
		ID:        "preview-" + fmt.Sprint(time.Now().UnixNano()),
		ChatJID:   s.chat.JID,
		FromMe:    fromMe,
		Timestamp: time.Now().UnixMilli(),
		Kind:      "text",
		Text:      text,
	}
	s.Append(m)
}

// PreviewComposer preenche o campo com texto multilinha (testes/preview).
func (s *Screen) PreviewComposer(text string) {
	if s.input == nil {
		return
	}
	s.fillingInput = true
	s.input.SetPlainText(text)
	s.fillingInput = false
	s.resizeComposer()
	s.input.SetFocus()
}

func elideLabel(label *qt.QLabel, text string, fallback int) string {
	if label == nil {
		return text
	}
	width := label.Width()
	if width < 60 {
		width = fallback
	}
	if metrics := label.FontMetrics(); metrics != nil {
		return metrics.ElidedText(text, qt.ElideRight, width)
	}
	return text
}
