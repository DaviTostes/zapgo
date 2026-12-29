// Package ui monta a janela principal e liga a interface ao Manager.
package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/davitostes/zapgo/internal/config"
	"github.com/davitostes/zapgo/internal/memtrim"
	"github.com/davitostes/zapgo/internal/notify"
	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/callui"
	"github.com/davitostes/zapgo/internal/ui/chatlist"
	"github.com/davitostes/zapgo/internal/ui/conversation"
	"github.com/davitostes/zapgo/internal/ui/groupview"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/loading"
	"github.com/davitostes/zapgo/internal/ui/mediaview"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/pairing"
	"github.com/davitostes/zapgo/internal/ui/search"
	"github.com/davitostes/zapgo/internal/ui/settings"
	"github.com/davitostes/zapgo/internal/ui/theme"
	"github.com/davitostes/zapgo/internal/wa"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

// App é a aplicação Qt.
type App struct {
	cfg    *config.Config
	mgr    *wa.Manager
	cancel context.CancelFunc

	qtApp *qt.QApplication
	win   *qt.QMainWindow
	stack *qt.QStackedWidget

	loading      *loading.Screen
	pairing      *pairing.Screen
	chatlist     *chatlist.Screen
	conversation *conversation.Screen
	workspace    *qt.QWidget
	calls        *callui.Controller

	notifier      *notify.Notifier
	notifyMu      sync.Mutex
	notifyTargets map[uint32]string

	tray                 *qt.QSystemTrayIcon
	trayVisible          bool
	trayIconID           string
	trayCustomPath       string
	trayGlyph            *qt.QIcon
	quitting             bool
	connectedOnce        bool
	wasConnected         bool
	notificationsReadyAt time.Time
	lastNotifyAt         time.Time
	lastNotifyChat       string
	lastNotifyJID        string
	searchShortcut     *qt.QShortcut
	listSearchShortcut *qt.QShortcut
	prevChatShortcut   *qt.QShortcut
	nextChatShortcut   *qt.QShortcut
	searchOpen         bool
	eventQueue           []wa.Event
	eventTimer           *qt.QTimer
	overlaySaveTimer     *qt.QTimer

	themeID          string
	animations       string
	wallpaperPath    string
	wallpaperOverlay int
}

// New cria a aplicação. Run deve ser chamado na thread principal.
func New(cfg *config.Config, mgr *wa.Manager, cancel context.CancelFunc) *App {
	return &App{cfg: cfg, mgr: mgr, cancel: cancel}
}

// Run monta a UI, inicia o event loop e só retorna quando o app fecha.
// start é chamado depois que a janela está visível.
func (a *App) Run(start func()) {
	a.qtApp = qt.NewQApplication(os.Args)
	qt.QCoreApplication_SetApplicationName("ZapGo")
	qt.QCoreApplication_SetApplicationVersion("0.1.0")
	qt.QGuiApplication_SetDesktopFileName("zapgo")
	qt.QGuiApplication_SetQuitOnLastWindowClosed(false)
	a.loadAppearance()
	if icon := icons.App(); icon != nil {
		qt.QGuiApplication_SetWindowIcon(icon)
	}

	a.buildWindow()
	a.buildTray()
	a.buildNotifier()
	a.conversation.SetWallpaper(a.wallpaperPath, a.wallpaperOverlay)
	if a.workspace != nil {
		a.workspace.Update()
	}
	// Evita que o Qt acumule ícones/pixmaps rasterizados além do necessário.
	qt.QPixmapCache_SetCacheLimit(4 * 1024)

	preview := os.Getenv("ZAPGO_PREVIEW") == "1"
	if preview {
		a.connectedOnce = true
		a.chatlist.RefreshNow()
		a.chatlist.OpenFirst()
		a.chatlist.SetAccount("5511999999999")
		a.setStackPage(a.workspace)
		a.conversation.SetConnected(true)
	} else {
		a.mgr.SetOnChange(func(st wa.Status) {
			mainthread.Start(func() { a.applyStatus(st) })
		})
		a.mgr.SetOnEvent(func(ev wa.Event) {
			mainthread.Start(func() { a.handleEvent(ev) })
		})
		a.applyStatus(a.mgr.Status())
	}

	if os.Getenv("ZAPGO_PREVIEW_LOADING") == "1" {
		a.loading.SetState("Conectando ao WhatsApp…", "", "5511999999999")
		a.stack.SetCurrentWidget(a.loading.Widget())
	}

	a.win.Show()
	a.mgr.SetUIVisible(true)
	a.win.OnChangeEvent(func(super func(event *qt.QEvent), event *qt.QEvent) {
		if event.Type() == qt.QEvent__WindowStateChange {
			visible := !a.win.IsMinimized() && a.win.IsVisible()
			a.mgr.SetUIVisible(visible)
			a.conversation.SetAnimationsActive(visible)
			if !visible {
				a.trimIdleMemory()
			}
		} else if event.Type() == qt.QEvent__ActivationChange {
			visible := a.win.IsVisible() && !a.win.IsMinimized() && a.win.IsActiveWindow()
			a.mgr.SetUIVisible(visible)
			if visible {
				a.conversation.SetAnimationsActive(true)
				if jid := a.conversation.ChatJID(); jid != "" {
					go func() {
						ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
						defer cancel()
						a.mgr.OpenChat(ctx, jid)
					}()
				}
			}
		}
		super(event)
	})

	a.previewHook("ZAPGO_PREVIEW_TOAST", 700*time.Millisecond, func() { a.conversation.ShowToast("Texto copiado") })
	a.previewHook("ZAPGO_PREVIEW_JUMP", 700*time.Millisecond, func() { a.conversation.JumpToLastQuoted() })
	a.previewHook("ZAPGO_PREVIEW_TYPING", 700*time.Millisecond, func() {
		jid := a.conversation.ChatJID()
		a.chatlist.SetTyping(jid, "Gustavo", true)
		a.conversation.SetTyping(jid, "5511888888881@s.whatsapp.net", true)
	})
	a.previewHook("ZAPGO_PREVIEW_INFO", 500*time.Millisecond, func() { a.conversation.ShowLastMessageInfo() })
	for i := 0; i < 3; i++ {
		idx := i
		a.previewHook(fmt.Sprintf("ZAPGO_PREVIEW_PANEL_%d", i), 700*time.Millisecond, func() {
			a.conversation.ShowMediaPanel(idx)
		})
	}
	a.previewHook("ZAPGO_PREVIEW_STICKERS", 400*time.Millisecond, func() { a.conversation.ShowStickerPicker() })
	a.previewHook("ZAPGO_PREVIEW_SETTINGS", 300*time.Millisecond, func() { a.openSettings() })
	a.previewHook("ZAPGO_PREVIEW_MARK_ALL", 900*time.Millisecond, func() { a.markAllRead() })
	if id := os.Getenv("ZAPGO_PREVIEW_THEME"); id != "" {
		go func() {
			time.Sleep(500 * time.Millisecond)
			mainthread.Start(func() { a.applyTheme(id) })
		}()
	}
	for i := 0; i < 5; i++ {
		a.previewHook("ZAPGO_PREVIEW_SCROLL_TOP", time.Duration(700+i*450)*time.Millisecond, func() { a.conversation.ScrollTop() })
	}
	a.previewHook("ZAPGO_PREVIEW_MENTION", 700*time.Millisecond, func() { a.conversation.PreviewMention() })
	a.previewHook("ZAPGO_PREVIEW_APPEND", 700*time.Millisecond, func() {
		a.conversation.PreviewAppend("Mensagem de teste com animação de entrada", false)
	})
	if text := os.Getenv("ZAPGO_PREVIEW_COMPOSER"); text != "" {
		go func() {
			time.Sleep(600 * time.Millisecond)
			mainthread.Start(func() { a.conversation.PreviewComposer(text) })
		}()
	}
	if query := os.Getenv("ZAPGO_PREVIEW_SEARCH"); query != "" {
		go func() {
			time.Sleep(600 * time.Millisecond)
			mainthread.Start(func() { a.chatlist.SetSearch(query) })
		}()
	}

	if start != nil {
		go start()
	}
	go func() {
		time.Sleep(1500 * time.Millisecond)
		a.mgr.ShrinkMemory()
		memtrim.Trim()
	}()

	if os.Getenv("ZAPGO_SMOKE") == "1" {
		delay := 600
		if os.Getenv("ZAPGO_SMOKE_PAIR") == "1" {
			delay = 5000
		}
		if raw := os.Getenv("ZAPGO_SMOKE_DELAY_MS"); raw != "" {
			if value, err := strconv.Atoi(raw); err == nil && value >= 0 {
				delay = value
			}
		}
		timer := qt.NewQTimer()
		timer.SetSingleShot(true)
		timer.OnTimeout(func() {
			if shot := os.Getenv("ZAPGO_SMOKE_SHOT"); shot != "" {
				if os.Getenv("ZAPGO_SMOKE_SCREEN") == "1" {
					if screen := qt.QGuiApplication_PrimaryScreen(); screen != nil {
						screen.GrabWindow().Save(shot)
					}
				} else if active := qt.QApplication_ActiveModalWidget(); active != nil {
					active.Grab().Save(shot)
				} else {
					a.win.Grab().Save(shot)
				}
			}
			a.quit()
		})
		timer.Start(delay)
	}

	qt.QApplication_Exec()
}

func (a *App) buildWindow() {
	a.win = qt.NewQMainWindow2()
	a.win.SetWindowTitle("ZapGo")
	a.win.Resize(1120, 760)
	a.win.SetMinimumSize2(900, 620)

	if icon := icons.App(); icon != nil {
		a.win.SetWindowIcon(icon)
	}

	a.stack = qt.NewQStackedWidget2()
	a.loading = loading.New()
	a.loading.SetOnRetry(func() {
		go func() { _ = a.mgr.Retry() }()
	})
	a.pairing = pairing.New(a.mgr)
	a.workspace = a.buildWorkspace()

	a.calls = callui.New(a.mgr)
	a.calls.SetParent(a.win.QWidget)

	a.stack.AddWidget(a.loading.Widget())
	a.stack.AddWidget(a.pairing.Widget())
	a.stack.AddWidget(a.workspace)
	a.stack.SetCurrentWidget(a.loading.Widget())
	a.stack.OnCurrentChanged(func(int) {
		a.loading.SetActive(a.stack.CurrentWidget() == a.loading.Widget())
	})
	a.win.SetCentralWidget(a.stack.QWidget)

	a.searchShortcut = qt.NewQShortcut2(qt.NewQKeySequence2("Ctrl+K"), a.win.QObject)
	a.searchShortcut.SetContext(qt.ApplicationShortcut)
	a.searchShortcut.OnActivated(func() {
		if a.stack.CurrentWidget() == a.workspace && !a.searchOpen {
			a.openSearch("")
		}
	})

	a.listSearchShortcut = qt.NewQShortcut2(qt.NewQKeySequence2("Ctrl+F"), a.win.QObject)
	a.listSearchShortcut.SetContext(qt.ApplicationShortcut)
	a.listSearchShortcut.OnActivated(func() {
		if a.stack.CurrentWidget() == a.workspace && !a.searchOpen {
			a.chatlist.FocusSearch()
		}
	})

	a.prevChatShortcut = qt.NewQShortcut2(qt.NewQKeySequence2("Alt+Up"), a.win.QObject)
	a.prevChatShortcut.SetContext(qt.ApplicationShortcut)
	a.prevChatShortcut.OnActivated(func() {
		if a.stack.CurrentWidget() == a.workspace && !a.searchOpen {
			a.chatlist.SelectRelative(-1)
		}
	})

	a.nextChatShortcut = qt.NewQShortcut2(qt.NewQKeySequence2("Alt+Down"), a.win.QObject)
	a.nextChatShortcut.SetContext(qt.ApplicationShortcut)
	a.nextChatShortcut.OnActivated(func() {
		if a.stack.CurrentWidget() == a.workspace && !a.searchOpen {
			a.chatlist.SelectRelative(1)
		}
	})

	// Agrupa eventos que chegam no mesmo ciclo (rajadas de mensagens, recibos
	// e progresso de sync) para atualizar a UI uma vez só.
	a.eventTimer = qt.NewQTimer2(a.win.QObject)
	a.eventTimer.SetSingleShot(true)
	a.eventTimer.SetInterval(0)
	a.eventTimer.OnTimeout(func() { a.flushEvents() })

	a.overlaySaveTimer = qt.NewQTimer2(a.win.QObject)
	a.overlaySaveTimer.SetSingleShot(true)
	a.overlaySaveTimer.SetInterval(250)
	a.overlaySaveTimer.OnTimeout(func() {
		val := strconv.Itoa(a.wallpaperOverlay)
		go func() { _ = a.mgr.SetSetting("wallpaper.overlay", val) }()
	})

	a.win.OnCloseEvent(func(super func(event *qt.QCloseEvent), event *qt.QCloseEvent) {
		if a.quitting {
			super(event)
			return
		}
		if !a.trayVisible {
			super(event)
			a.quit()
			return
		}
		event.SetAccepted(false)
		a.mgr.SetUIVisible(false)
		a.loading.SetActive(false)
		if a.conversation != nil {
			a.conversation.SetAnimationsActive(false)
		}
		a.trimIdleMemory()
		a.win.Hide()
	})
}

// trimIdleMemory devolve buffers de cache e páginas ociosas ao sistema quando a
// janela é minimizada ou recolhida na bandeja, mantendo avatares prontos.
func (a *App) trimIdleMemory() {
	avatars.TrimPreviews()
	mediaview.TrimCaches()
	if a.conversation != nil {
		a.conversation.TrimMemory()
	}
	qt.QPixmapCache_Clear()
	go func() {
		a.mgr.ShrinkMemory()
		memtrim.Trim()
	}()
}

func (a *App) buildWorkspace() *qt.QWidget {
	a.chatlist = chatlist.New(a.mgr)
	a.conversation = conversation.New(a.mgr)

	a.chatlist.SetOnOpen(func(chat store.Chat) { a.conversation.Open(chat) })
	a.chatlist.SetOnUnlink(a.unlink)
	a.chatlist.SetOnSearch(func() { a.openSearch("") })
	a.chatlist.SetOnStarred(func() { a.openStarred("") })
	a.chatlist.SetOnNewChat(a.newChat)
	a.chatlist.SetOnCalls(func() { callui.ShowLog(a.win.QWidget, a.mgr) })
	a.chatlist.SetOnBackup(a.exportBackup)
	a.chatlist.SetOnSettings(a.openSettings)
	a.chatlist.SetOnMarkAllRead(a.markAllRead)
	a.chatlist.SetOnCleared(func(chat store.Chat) {
		if a.conversation.ChatJID() != chat.JID {
			return
		}
		if fresh, err := a.mgr.Chat(chat.JID); err == nil {
			chat = fresh
		}
		a.conversation.Open(chat)
	})
	a.chatlist.SetOnNewGroup(func() {
		groupview.Create(a.win.QWidget, a.mgr, func(chat store.Chat) {
			a.chatlist.Refresh()
			a.chatlist.Select(chat.JID)
		})
	})
	a.conversation.SetOnSearchChat(func(jid string) { a.openSearch(jid) })
	a.conversation.SetOnStarredChat(func(jid string) { a.openStarred(jid) })
	a.conversation.SetOnCall(func(jid string) {
		if chat, err := a.mgr.Chat(jid); err == nil {
			a.calls.StartOutgoing(chat)
		}
	})
	a.conversation.SetOnOpenChat(a.openOrStartChat)

	workspace := qt.NewQWidget2()
	workspace.SetObjectName(*qt.NewQAnyStringView3("windowRoot"))
	workspace.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		a.conversation.PaintBackground(workspace)
	})
	layout := qt.NewQHBoxLayout2()
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetSpacing(0)
	layout.AddWidget(a.chatlist.Widget())
	layout.AddWidget2(a.conversation.Widget(), 1)
	workspace.SetLayout(layout.QLayout)

	return workspace
}

// previewHook agenda um gancho de teste sem depender de QTimer local.
func (a *App) previewHook(env string, delay time.Duration, fn func()) {
	if os.Getenv(env) != "1" {
		return
	}
	go func() {
		time.Sleep(delay)
		mainthread.Start(fn)
	}()
}

func (a *App) applyQSS(t theme.Theme) {
	check, chevronDown, chevronRight := icons.WriteQSSIndicators(t.AccentText(), t.Muted)
	a.qtApp.SetStyleSheet(t.QSS(check, chevronDown, chevronRight))
}

func (a *App) loadAppearance() {
	themeID, _ := a.mgr.GetSetting("theme.id")
	if themeID == "" {
		themeID = "aurora"
	}
	t := theme.ByID(themeID)
	theme.SetCurrent(t)
	a.themeID = t.ID
	a.applyQSS(t)

	a.animations, _ = a.mgr.GetSetting("animations.mode")
	a.applyAnimations(a.animations)

	a.wallpaperPath, _ = a.mgr.GetSetting("wallpaper.path")
	a.wallpaperOverlay = 35
	if t.Light {
		a.wallpaperOverlay = 12
	}
	if raw, err := a.mgr.GetSetting("wallpaper.overlay"); err == nil && raw != "" {
		if value, err := strconv.Atoi(raw); err == nil {
			a.wallpaperOverlay = value
		}
	}

	a.trayIconID, _ = a.mgr.GetSetting("tray.icon")
	if a.trayIconID == "" {
		a.trayIconID = "padrao"
	}
	a.trayCustomPath, _ = a.mgr.GetSetting("tray.icon.path")
	if a.trayIconID == "custom" {
		if _, err := os.Stat(a.trayCustomPath); err != nil {
			a.trayIconID = "padrao"
		}
	}
	a.refreshTrayIcon()
}

// applyAnimations define a intensidade global de movimento.
func (a *App) applyAnimations(mode string) {
	if mode == "" {
		mode = "full"
	}
	envMode := os.Getenv("ZAPGO_ANIMATIONS")
	if os.Getenv("ZAPGO_REDUCED_MOTION") == "1" {
		envMode = "reduced"
	}
	if envMode != "" {
		a.animations = envMode
		switch envMode {
		case "off":
			anim.SetMode(anim.Off)
		case "reduced":
			anim.SetMode(anim.Reduced)
		default:
			anim.SetMode(anim.Full)
		}
		return
	}
	a.animations = mode
	switch mode {
	case "off":
		anim.SetMode(anim.Off)
	case "reduced":
		anim.SetMode(anim.Reduced)
	default:
		anim.SetMode(anim.Full)
	}
	_ = a.mgr.SetSetting("animations.mode", mode)
}

// applyTheme troca o tema ao vivo e persiste a escolha.
func (a *App) applyTheme(id string) {
	t := theme.ByID(id)
	anim.Crossfade(a.win.QWidget, anim.Slow, func() {
		theme.SetCurrent(t)
		a.themeID = t.ID
		a.applyQSS(t)
		a.refreshTrayIcon()
		a.chatlist.RefreshTheme()
		a.conversation.RefreshTheme()
		if a.workspace != nil {
			a.workspace.Update()
		}
	})
	_ = a.mgr.SetSetting("theme.id", t.ID)
}

// setWallpaper copia a imagem para um nome único no diretório de dados e aplica.
func (a *App) setWallpaper(path string) {
	prevPath := a.wallpaperPath
	if path != "" {
		ext := strings.ToLower(filepath.Ext(path))
		if ext == "" {
			ext = ".jpg"
		}
		dest := filepath.Join(a.cfg.MediaDir, fmt.Sprintf("wallpaper-%d%s", time.Now().UnixNano(), ext))
		if data, err := os.ReadFile(path); err == nil {
			if err := os.WriteFile(dest, data, 0o600); err == nil {
				path = dest
			}
		}
	}

	// Remove papéis de parede antigos salvos em MediaDir para não acumular arquivos órfãos.
	if prevPath != "" && prevPath != path && filepath.Dir(prevPath) == a.cfg.MediaDir && strings.HasPrefix(filepath.Base(prevPath), "wallpaper") {
		_ = os.Remove(prevPath)
	}

	a.wallpaperPath = path
	if a.workspace != nil {
		anim.Crossfade(a.workspace, anim.Slow, func() {
			a.conversation.SetWallpaper(path, a.wallpaperOverlay)
			a.workspace.Update()
		})
	} else {
		a.conversation.SetWallpaper(path, a.wallpaperOverlay)
	}
	go func(saved string) { _ = a.mgr.SetSetting("wallpaper.path", saved) }(path)
}

func (a *App) setOverlay(value int) {
	a.wallpaperOverlay = value
	a.conversation.SetOverlay(value)
	if a.workspace != nil {
		a.workspace.Update()
	}
	if a.overlaySaveTimer != nil {
		a.overlaySaveTimer.Start(250)
	}
}

func (a *App) openSettings() {
	settings.Show(settings.Options{
		Parent:         a.win.QWidget,
		ThemeID:        a.themeID,
		TrayIconID:     a.trayIconID,
		TrayCustomPath: a.trayCustomPath,
		WallpaperPath:  a.wallpaperPath,
		Overlay:        a.wallpaperOverlay,
		DeviceName:     a.mgr.DeviceName(),
		Animations:     a.animations,
		ReadReceipts:   a.mgr.ReadReceiptsEnabled(),
		SendTyping:     a.mgr.TypingPresenceEnabled(),
		SendOnline:     a.mgr.OnlinePresenceEnabled(),
		OnTheme:        a.applyTheme,
		OnAnimations:   a.applyAnimations,
		OnTrayIcon:     a.applyTrayIcon,
		OnTrayCustom:   a.setTrayCustom,
		OnWallpaper:    a.setWallpaper,
		OnOverlay:      a.setOverlay,
		OnDeviceName:   func(name string) { _ = a.mgr.SetDeviceName(name) },
		OnReadReceipts: func(on bool) { _ = a.mgr.SetReadReceiptsEnabled(on) },
		OnSendTyping:   func(on bool) { _ = a.mgr.SetTypingPresenceEnabled(on) },
		OnSendOnline:   func(on bool) { _ = a.mgr.SetOnlinePresenceEnabled(on) },
	})
}

// refreshTrayIcon reconstrói o ícone (que depende do tema atual) e o aplica
// à bandeja. Chamado ao iniciar, ao trocar de tema e ao escolher outro ícone.
func (a *App) refreshTrayIcon() {
	a.trayGlyph = a.renderTrayIcon()
	if a.tray != nil && a.trayGlyph != nil {
		a.tray.SetIcon(a.trayGlyph)
	}
}

func (a *App) renderTrayIcon() *qt.QIcon {
	if a.trayIconID == "custom" && a.trayCustomPath != "" {
		if icon := icons.IconFromFile(a.trayCustomPath); icon != nil {
			return icon
		}
	}
	t := theme.Current()
	if icon := icons.TrayIcon(a.trayIconID, t.Accent, t.Accent2); icon != nil {
		return icon
	}
	return icons.App()
}

// applyTrayIcon troca o ícone da bandeja ao vivo e persiste a escolha.
func (a *App) applyTrayIcon(id string) {
	if id == "" {
		id = "padrao"
	}
	a.trayIconID = id
	a.refreshTrayIcon()
	_ = a.mgr.SetSetting("tray.icon", id)
}

// setTrayCustom copia a imagem escolhida para o diretório de dados e a usa
// como ícone da bandeja até que outro preset seja selecionado.
func (a *App) setTrayCustom(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	prevPath := a.trayCustomPath
	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" {
		ext = ".png"
	}
	dest := filepath.Join(a.cfg.MediaDir, fmt.Sprintf("tray-icon-%d%s", time.Now().UnixNano(), ext))
	if data, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(dest, data, 0o600); err == nil {
			path = dest
		}
	}
	if prevPath != "" && prevPath != path && filepath.Dir(prevPath) == a.cfg.MediaDir && strings.HasPrefix(filepath.Base(prevPath), "tray-icon") {
		_ = os.Remove(prevPath)
	}

	a.trayCustomPath = path
	a.trayIconID = "custom"
	a.refreshTrayIcon()
	go func(saved string) {
		_ = a.mgr.SetSetting("tray.icon.path", saved)
		_ = a.mgr.SetSetting("tray.icon", "custom")
	}(path)
}

// buildNotifier cria o envio de notificações via D-Bus (empilham e abrem o chat).
func (a *App) buildNotifier() {
	a.notifier = notify.New()
	if a.notifier == nil {
		return
	}
	a.notifyTargets = map[uint32]string{}
	a.notifier.SetOnClick(func(id uint32) {
		mainthread.Start(func() {
			a.notifyMu.Lock()
			jid := a.notifyTargets[id]
			delete(a.notifyTargets, id)
			a.notifyMu.Unlock()
			if jid != "" {
				a.openChat(jid)
				return
			}
			a.showWindow()
		})
	})
	a.notifier.SetOnClose(func(id uint32) {
		a.notifyMu.Lock()
		delete(a.notifyTargets, id)
		a.notifyMu.Unlock()
	})
}

// pushNotify envia uma notificação nativa com alvo de clique. A chamada D-Bus
// fica fora do thread da interface para um daemon lento não travar o app.
func (a *App) pushNotify(title, body, chatJID string) {
	if a.notifier == nil {
		a.notifyTray(title, body)
		return
	}
	go func() {
		id, err := a.notifier.Show(title, body, chatJID)
		if err != nil {
			mainthread.Start(func() { a.notifyTray(title, body) })
			return
		}
		a.notifyMu.Lock()
		if a.notifyTargets == nil {
			a.notifyTargets = map[uint32]string{}
		}
		a.notifyTargets[id] = chatJID
		a.notifyMu.Unlock()
	}()
}

func (a *App) buildTray() {
	if !qt.QSystemTrayIcon_IsSystemTrayAvailable() {
		return
	}

	icon := a.trayGlyph
	if icon == nil {
		icon = icons.App()
	}
	if icon == nil {
		icon = a.win.Style().StandardIcon(qt.QStyle__SP_ComputerIcon, nil, nil)
	}
	a.tray = qt.NewQSystemTrayIcon3(a.win.QObject)
	a.tray.SetIcon(icon)
	a.tray.SetToolTip("ZapGo")

	menu := qt.NewQMenu(a.win.QWidget)
	showAction := qt.NewQAction5("Mostrar ZapGo", a.win.QObject)
	showAction.OnTriggered(func() { a.showWindow() })
	backupAction := qt.NewQAction5("Exportar backup…", a.win.QObject)
	backupAction.OnTriggered(func() { a.exportBackup() })
	quitAction := qt.NewQAction5("Sair", a.win.QObject)
	quitAction.OnTriggered(func() { a.quit() })

	menu.AddAction(showAction)
	menu.AddAction(backupAction)
	menu.AddSeparator()
	menu.AddAction(quitAction)

	a.tray.SetContextMenu(menu)
	a.tray.OnMessageClicked(func() {
		if a.lastNotifyJID != "" {
			a.openChat(a.lastNotifyJID)
		}
	})
	a.tray.OnActivated(func(reason qt.QSystemTrayIcon__ActivationReason) {
		if reason == qt.QSystemTrayIcon__Trigger || reason == qt.QSystemTrayIcon__DoubleClick {
			a.showWindow()
		}
	})
	a.tray.Show()
	a.trayVisible = true
}

// setStackPage troca a tela principal com um crossfade curto.
func (a *App) setStackPage(page *qt.QWidget) {
	if page == nil || a.stack == nil || a.stack.CurrentWidget() == page {
		return
	}
	anim.Crossfade(a.stack.QWidget, anim.Base, func() {
		a.stack.SetCurrentWidget(page)
	})
}

func (a *App) applyStatus(st wa.Status) {
	if st.Connected && st.Paired {
		if !a.wasConnected {
			a.wasConnected = true
			a.notificationsReadyAt = time.Now().Add(8 * time.Second)
		}
		a.setStackPage(a.workspace)
		a.chatlist.SetAccount(st.Phone)
		a.conversation.SetConnected(true)
		if !a.connectedOnce {
			a.connectedOnce = true
			a.chatlist.RefreshNow()
			a.chatlist.OpenFirst()
		}
		if a.tray != nil {
			a.tray.SetToolTip("ZapGo — conectado")
		}
		a.pairing.SetError("")
		return
	}

	a.connectedOnce = false
	a.wasConnected = false
	a.conversation.SetConnected(false)
	a.conversation.Reset()
	a.chatlist.ClearSelection()
	if a.tray != nil {
		a.tray.SetToolTip("ZapGo")
	}

	if st.Paired {
		status := "Conectando ao WhatsApp…"
		if st.LastError != "" {
			status = "Reconectando…"
		}
		a.loading.SetState(status, st.LastError, st.Phone)
		a.setStackPage(a.loading.Widget())
		return
	}

	if st.QR != "" {
		a.setStackPage(a.pairing.Widget())
		a.pairing.SetQR(st.QR)
		a.pairing.SetError(st.LastError)
		a.pairing.SetStatus("Escaneie o QR com o WhatsApp")
		return
	}

	status := "Preparando a conexão…"
	if st.LastError != "" {
		status = "Sem conexão com o WhatsApp"
	}
	a.loading.SetState(status, st.LastError, "")
	a.setStackPage(a.loading.Widget())
}

func (a *App) handleEvent(ev wa.Event) {
	a.eventQueue = append(a.eventQueue, ev)
	if a.eventTimer != nil && !a.eventTimer.IsActive() {
		a.eventTimer.Start(0)
	}
}

func (a *App) flushEvents() {
	if len(a.eventQueue) == 0 {
		return
	}
	const maxPerTick = 24
	var batch []wa.Event
	if len(a.eventQueue) > maxPerTick {
		batch = append([]wa.Event(nil), a.eventQueue[:maxPerTick]...)
		a.eventQueue = a.eventQueue[maxPerTick:]
		if a.eventTimer != nil {
			a.eventTimer.Start(0)
		}
	} else {
		batch = a.eventQueue
		a.eventQueue = nil
	}

	// Coalesce rajadas de EventRefresh / EventSync / EventChat / EventPresence no mesmo tick.
	needRefresh := false
	var lastSync *wa.Event
	lastChat := map[string]wa.Event{}
	var chatOrder []string
	lastPresence := map[string]wa.Event{}
	var presenceOrder []string

	for i := range batch {
		ev := batch[i]
		switch ev.Type {
		case wa.EventRefresh:
			needRefresh = true
		case wa.EventSync:
			cp := ev
			lastSync = &cp
		case wa.EventChat:
			if ev.Chat.JID != "" {
				if _, ok := lastChat[ev.Chat.JID]; !ok {
					chatOrder = append(chatOrder, ev.Chat.JID)
				}
				lastChat[ev.Chat.JID] = ev
			}
		case wa.EventPresence:
			if ev.JID != "" {
				if _, ok := lastPresence[ev.JID]; !ok {
					presenceOrder = append(presenceOrder, ev.JID)
				}
				lastPresence[ev.JID] = ev
			}
		default:
			a.handleEventNow(ev)
		}
	}
	for _, jid := range chatOrder {
		a.handleEventNow(lastChat[jid])
	}
	for _, jid := range presenceOrder {
		a.handleEventNow(lastPresence[jid])
	}
	if lastSync != nil {
		a.handleEventNow(*lastSync)
	}
	if needRefresh {
		a.handleEventNow(wa.Event{Type: wa.EventRefresh})
	}
}

func (a *App) handleEventNow(ev wa.Event) {
	switch ev.Type {
	case wa.EventMessage:
		if ev.Chat.JID != "" {
			a.chatlist.Touch(ev.Chat)
		} else {
			a.chatlist.Refresh()
		}
		if ev.Message.ChatJID == a.conversation.ChatJID() {
			a.conversation.Append(ev.Message)
		}
		if !ev.Message.FromMe {
			a.maybeNotify(ev)
		}
	case wa.EventMessageUpdated:
		a.chatlist.Refresh()
		a.conversation.UpdateMessage(ev.Message)
	case wa.EventMessageDeleted:
		a.conversation.RemoveMessages(ev.ChatJID, ev.MessageIDs)
	case wa.EventChatCleared:
		a.conversation.HandleChatCleared(ev.ChatJID)
		a.chatlist.Refresh()
	case wa.EventChatDeleted:
		if ev.ChatJID != "" && ev.ChatJID == a.conversation.ChatJID() {
			a.conversation.Reset()
			a.chatlist.ClearSelection()
		}
		a.chatlist.Refresh()
	case wa.EventReaction:
		if len(ev.MessageIDs) > 0 {
			a.conversation.UpdateReactions(ev.MessageIDs[0], ev.Reactions)
		}
	case wa.EventIncomingCall:
		a.calls.HandleIncoming(ev)
		a.lastNotifyJID = ev.ChatJID
		a.pushNotify("Chamada de "+displayNameFor(a.mgr, ev.PeerJID), "Clique para abrir o ZapGo", ev.ChatJID)
	case wa.EventCallState:
		a.calls.HandleState(ev)
	case wa.EventChat:
		a.chatlist.Touch(ev.Chat)
		if ev.Chat.JID == a.conversation.ChatJID() {
			a.conversation.RefreshChat(ev.Chat)
		}
		if ev.Chat.Archived && ev.Chat.JID == a.conversation.ChatJID() {
			a.conversation.Reset()
			a.chatlist.ClearSelection()
		}
	case wa.EventReceipt:
		a.conversation.UpdateStatus(ev.MessageIDs, ev.Status)
	case wa.EventMedia:
		a.conversation.UpdateMedia(ev.Media, ev.Error)
	case wa.EventStickers:
		a.conversation.RefreshStickers()
	case wa.EventPresence:
		a.conversation.SetPresence(ev.JID, ev.Online, ev.LastSeen)
	case wa.EventTyping:
		a.conversation.SetPresenceTyping(ev.ChatJID, ev.SenderJID, ev.Typing, ev.Recording)
		name := ev.SenderName
		if ev.Typing && name == "" && ev.SenderJID != "" {
			name = displayNameFor(a.mgr, ev.SenderJID)
		}
		a.chatlist.SetTyping(ev.ChatJID, name, ev.Typing, ev.Recording)
	case wa.EventSync:
		a.chatlist.SetSync(ev.Progress, ev.Label)
		if ev.Progress >= 100 {
			a.chatlist.Refresh()
		}
	case wa.EventHistory:
		a.chatlist.Refresh()
		a.conversation.Reload(ev.ChatJID)
	case wa.EventRefresh:
		a.chatlist.Refresh()
		if jid := a.conversation.ChatJID(); jid != "" {
			go func(target string) {
				if chat, err := a.mgr.Chat(target); err == nil {
					mainthread.Start(func() { a.conversation.RefreshChat(chat) })
				}
			}(jid)
		}
	}
}

func displayNameFor(mgr *wa.Manager, jid string) string {
	if chat, err := mgr.Chat(jid); err == nil {
		return chat.DisplayName()
	}
	if i := strings.IndexByte(jid, '@'); i > 0 {
		return jid[:i]
	}
	return jid
}

func (a *App) maybeNotify(ev wa.Event) {
	if a.notifier == nil && a.tray == nil {
		return
	}
	if time.Now().Before(a.notificationsReadyAt) {
		return
	}
	if ev.Message.Timestamp > 0 && time.Since(time.UnixMilli(ev.Message.Timestamp)) > 3*time.Minute {
		return
	}
	if a.lastNotifyChat == ev.Message.ChatJID && time.Since(a.lastNotifyAt) < 10*time.Second {
		return
	}
	if time.Since(a.lastNotifyAt) < 800*time.Millisecond {
		return
	}
	chat := ev.Chat
	if chat.JID == "" {
		if loaded, err := a.mgr.Chat(ev.Message.ChatJID); err == nil {
			chat = loaded
		}
	}
	if chat.MutedUntil > time.Now().UnixMilli() {
		return
	}
	if a.win.IsActiveWindow() && a.conversation.ChatJID() == ev.Message.ChatJID {
		return
	}

	text := a.mgr.ResolveMentionsText(ev.Message.Content())
	if runes := []rune(text); len(runes) > 120 {
		text = string(runes[:120]) + "…"
	}
	name := chat.DisplayName()
	if ev.Message.FromMe {
		return
	}
	if ev.Message.SenderName != "" && chat.Kind == "group" {
		name = chat.DisplayName() + " · " + ev.Message.SenderName
	}

	a.lastNotifyAt = time.Now()
	a.lastNotifyChat = ev.Message.ChatJID
	a.lastNotifyJID = ev.Message.ChatJID
	a.pushNotify(name, text, ev.Message.ChatJID)
}

func (a *App) notifyTray(title, text string) {
	if a.tray == nil {
		return
	}
	icon := a.trayGlyph
	if icon == nil {
		icon = icons.App()
	}
	if icon != nil {
		a.tray.ShowMessage(title, text, icon)
		return
	}
	a.tray.ShowMessage4(title, text, qt.QSystemTrayIcon__NoIcon)
}

// markAllRead marca todas as conversas como lidas e atualiza a lista.
func (a *App) markAllRead() {
	if a.chatlist == nil {
		return
	}
	go func() {
		if err := a.mgr.MarkAllRead(); err != nil {
			mainthread.Start(func() {
				modal.Error(a.win.QWidget, "Marcar como lida", err.Error())
			})
			return
		}
		mainthread.Start(func() {
			a.chatlist.RefreshNow()
			a.chatlist.ShowStatus("Todas as conversas marcadas como lidas")
			a.conversation.ClearUnread()
		})
	}()
}

func (a *App) exportBackup() {
	home, _ := os.UserHomeDir()
	defaultPath := home + "/zapgo-backup-" + time.Now().Format("20060102-1504") + ".db"
	path := qt.QFileDialog_GetSaveFileName4(
		a.win.QWidget, "Exportar backup", defaultPath, "Banco SQLite (*.db)",
	)
	if path == "" {
		return
	}

	go func() {
		err := a.mgr.Backup(path)
		mainthread.Start(func() {
			if err != nil {
				modal.Error(a.win.QWidget, "Backup", err.Error())
				return
			}
			modal.Info(a.win.QWidget, "Backup concluído", "Backup salvo em:\n"+path)
		})
	}()
}

func (a *App) openSearch(chatJID string) {
	if a.searchOpen {
		return
	}
	a.searchOpen = true
	defer func() { a.searchOpen = false }()

	title := "Buscar em todas as mensagens"
	if chatJID != "" {
		title = "Buscar nesta conversa"
	}
	search.Show(search.Options{
		Parent:  a.win.QWidget,
		Manager: a.mgr,
		ChatJID: chatJID,
		Title:   title,
		OnOpen:  a.openSearchResult,
	})
}

func (a *App) openStarred(chatJID string) {
	if a.searchOpen {
		return
	}
	a.searchOpen = true
	defer func() { a.searchOpen = false }()

	title := "Mensagens favoritas"
	if chatJID != "" {
		title = "Favoritas nesta conversa"
	}
	search.ShowStarred(search.Options{
		Parent:  a.win.QWidget,
		Manager: a.mgr,
		ChatJID: chatJID,
		Title:   title,
		OnOpen:  a.openSearchResult,
	})
}

func (a *App) openSearchResult(chatJID, messageID string) {
	chat, err := a.mgr.Chat(chatJID)
	if err != nil {
		chat = store.Chat{JID: chatJID, Kind: "dm", Name: chatJID}
	}
	a.showWindow()
	if a.chatlist.Reveal(chatJID) {
		a.conversation.JumpToMessage(messageID)
		return
	}
	a.conversation.OpenAt(chat, messageID)
}

// newChat inicia uma conversa direta a partir do número de telefone.
func (a *App) newChat() {
	phone, ok := modal.PromptWithPlaceholder(
		a.win.QWidget,
		"Nova conversa",
		"Telefone com DDI:",
		"",
		"5511999999999",
	)
	if !ok {
		return
	}
	var digits strings.Builder
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	number := digits.String()
	if len(number) < 8 {
		modal.Warn(a.win.QWidget, "Nova conversa", "Informe um número válido com DDI.")
		return
	}
	jid := number + "@s.whatsapp.net"
	chat, err := a.mgr.Chat(jid)
	if err != nil {
		chat = store.Chat{JID: jid, Kind: "dm"}
	}
	a.showWindow()
	a.conversation.Open(chat)
}

func (a *App) openChat(chatJID string) {
	chat, err := a.mgr.Chat(chatJID)
	if err != nil {
		return
	}
	a.showWindow()
	if a.chatlist.Reveal(chatJID) {
		if a.conversation.ChatJID() != chatJID {
			a.conversation.Open(chat)
		}
		return
	}
	// Conversa fora dos filtros (arquivada, por exemplo): abre direto.
	a.conversation.Open(chat)
}

func (a *App) openOrStartChat(chat store.Chat) {
	if chat.JID == "" {
		return
	}
	a.showWindow()
	if a.chatlist.Reveal(chat.JID) {
		if a.conversation.ChatJID() != chat.JID {
			a.conversation.Open(chat)
		}
		return
	}
	a.conversation.Open(chat)
}

// NotifyShow traz a janela para frente quando outra instância tenta abrir.
// Pode ser chamado de qualquer goroutine.
func (a *App) NotifyShow() {
	mainthread.Start(func() {
		if a.quitting {
			return
		}
		a.showWindow()
	})
}

func (a *App) showWindow() {
	a.win.ShowNormal()
	a.win.Raise()
	a.win.ActivateWindow()
	a.mgr.SetUIVisible(true)
	if a.conversation != nil {
		a.conversation.SetAnimationsActive(true)
	}
	if a.stack != nil && a.loading != nil {
		a.loading.SetActive(a.stack.CurrentWidget() == a.loading.Widget())
	}
}

func (a *App) unlink() {
	if a.pairing != nil {
		a.pairing.Reset()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = a.mgr.Unlink(ctx)
	}()
}

func (a *App) quit() {
	if a.quitting {
		return
	}
	a.quitting = true
	if a.calls != nil {
		a.calls.Close()
	}
	if a.conversation != nil {
		a.conversation.Shutdown()
	}
	if a.tray != nil {
		a.tray.Hide()
	}
	if a.notifier != nil {
		a.notifier.Stop()
	}
	if a.cancel != nil {
		a.cancel()
	}
	qt.QCoreApplication_Quit()
}
