// Package ui monta a janela principal e liga a interface ao Manager.
package ui

import (
	"context"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/config"
	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/callui"
	"github.com/davitostes/zapgo/internal/ui/chatlist"
	"github.com/davitostes/zapgo/internal/ui/conversation"
	"github.com/davitostes/zapgo/internal/ui/groupview"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/loading"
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
	searchShortcut       *qt.QShortcut

	themeID          string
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
	a.conversation.SetWallpaper(a.wallpaperPath, a.wallpaperOverlay)
	if a.workspace != nil {
		a.workspace.Update()
	}
	// Evita que o Qt acumule ícones/pixmaps rasterizados além do necessário.
	qt.QPixmapCache_SetCacheLimit(12 * 1024)

	preview := os.Getenv("ZAPGO_PREVIEW") == "1"
	if preview {
		a.connectedOnce = true
		a.chatlist.RefreshNow()
		a.chatlist.OpenFirst()
		a.chatlist.SetAccount("5511999999999")
		a.stack.SetCurrentWidget(a.workspace)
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
			a.mgr.SetUIVisible(!a.win.IsMinimized() && a.win.IsVisible())
		} else if event.Type() == qt.QEvent__ActivationChange {
			visible := a.win.IsVisible() && !a.win.IsMinimized() && a.win.IsActiveWindow()
			a.mgr.SetUIVisible(visible)
			if visible {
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

	a.previewHook("ZAPGO_PREVIEW_JUMP", 700*time.Millisecond, func() { a.conversation.JumpToLastQuoted() })
	a.previewHook("ZAPGO_PREVIEW_TYPING", 700*time.Millisecond, func() {
		jid := a.conversation.ChatJID()
		a.chatlist.SetTyping(jid, "Gustavo", true)
		a.conversation.SetTyping(jid, "5511888888881@s.whatsapp.net", true)
	})
	a.previewHook("ZAPGO_PREVIEW_INFO", 500*time.Millisecond, func() { a.conversation.ShowLastMessageInfo() })
	a.previewHook("ZAPGO_PREVIEW_STICKERS", 400*time.Millisecond, func() { a.conversation.ShowStickerPicker() })
	a.previewHook("ZAPGO_PREVIEW_SETTINGS", 300*time.Millisecond, func() { a.openSettings() })

	if start != nil {
		go start()
	}

	if os.Getenv("ZAPGO_SMOKE") == "1" {
		delay := 600
		if os.Getenv("ZAPGO_SMOKE_PAIR") == "1" {
			delay = 5000
		}
		timer := qt.NewQTimer()
		timer.SetSingleShot(true)
		timer.OnTimeout(func() {
			if shot := os.Getenv("ZAPGO_SMOKE_SHOT"); shot != "" {
				if os.Getenv("ZAPGO_SMOKE_SCREEN") == "1" {
					if screen := qt.QGuiApplication_PrimaryScreen(); screen != nil {
						screen.GrabWindow().Save(shot)
					}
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
	a.win.SetCentralWidget(a.stack.QWidget)

	a.searchShortcut = qt.NewQShortcut2(qt.NewQKeySequence2("Ctrl+K"), a.win.QObject)
	a.searchShortcut.SetContext(qt.ApplicationShortcut)
	a.searchShortcut.OnActivated(func() { a.openSearch("") })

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
		a.win.Hide()
	})
}

func (a *App) buildWorkspace() *qt.QWidget {
	a.chatlist = chatlist.New(a.mgr)
	a.conversation = conversation.New(a.mgr)

	a.chatlist.SetOnOpen(func(chat store.Chat) { a.conversation.Open(chat) })
	a.chatlist.SetOnUnlink(a.unlink)
	a.chatlist.SetOnSearch(func() { a.openSearch("") })
	a.chatlist.SetOnCalls(func() { callui.ShowLog(a.win.QWidget, a.mgr) })
	a.chatlist.SetOnBackup(a.exportBackup)
	a.chatlist.SetOnSettings(a.openSettings)
	a.chatlist.SetOnNewGroup(func() {
		groupview.Create(a.win.QWidget, a.mgr, func(chat store.Chat) {
			a.chatlist.Refresh()
			a.chatlist.Select(chat.JID)
		})
	})
	a.conversation.SetOnSearchChat(func(jid string) { a.openSearch(jid) })
	a.conversation.SetOnCall(func(jid string) {
		if chat, err := a.mgr.Chat(jid); err == nil {
			a.calls.StartOutgoing(chat)
		}
	})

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
	check, chevronDown, chevronRight := icons.WriteQSSIndicators()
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

	a.wallpaperPath, _ = a.mgr.GetSetting("wallpaper.path")
	a.wallpaperOverlay = 35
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

// applyTheme troca o tema ao vivo e persiste a escolha.
func (a *App) applyTheme(id string) {
	t := theme.ByID(id)
	theme.SetCurrent(t)
	a.themeID = t.ID
	a.applyQSS(t)
	a.refreshTrayIcon()
	a.chatlist.RefreshTheme()
	a.conversation.RefreshTheme()
	if a.workspace != nil {
		a.workspace.Update()
	}
	_ = a.mgr.SetSetting("theme.id", t.ID)
}

// setWallpaper copia a imagem para o diretório de dados e aplica.
func (a *App) setWallpaper(path string) {
	if path != "" {
		ext := strings.ToLower(filepath.Ext(path))
		if ext == "" {
			ext = ".jpg"
		}
		dest := filepath.Join(a.cfg.MediaDir, "wallpaper"+ext)
		if path != dest {
			if data, err := os.ReadFile(path); err == nil {
				if err := os.WriteFile(dest, data, 0o600); err == nil {
					path = dest
				}
			}
		}
	}

	a.wallpaperPath = path
	a.conversation.SetWallpaper(path, a.wallpaperOverlay)
	if a.workspace != nil {
		a.workspace.Update()
	}
	_ = a.mgr.SetSetting("wallpaper.path", path)
}

func (a *App) setOverlay(value int) {
	a.wallpaperOverlay = value
	a.conversation.SetWallpaper(a.wallpaperPath, value)
	if a.workspace != nil {
		a.workspace.Update()
	}
	_ = a.mgr.SetSetting("wallpaper.overlay", strconv.Itoa(value))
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
		OnTheme:        a.applyTheme,
		OnTrayIcon:     a.applyTrayIcon,
		OnTrayCustom:   a.setTrayCustom,
		OnWallpaper:    a.setWallpaper,
		OnOverlay:      a.setOverlay,
		OnDeviceName:   func(name string) { _ = a.mgr.SetDeviceName(name) },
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
	ext := strings.ToLower(filepath.Ext(path))
	if ext == "" {
		ext = ".png"
	}
	dest := filepath.Join(a.cfg.MediaDir, "tray-icon"+ext)
	if path != dest {
		if data, err := os.ReadFile(path); err == nil {
			if err := os.WriteFile(dest, data, 0o600); err == nil {
				path = dest
			}
		}
	}

	a.trayCustomPath = path
	a.trayIconID = "custom"
	a.refreshTrayIcon()
	_ = a.mgr.SetSetting("tray.icon.path", path)
	_ = a.mgr.SetSetting("tray.icon", "custom")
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
	a.tray = qt.NewQSystemTrayIcon2(icon)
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

func (a *App) applyStatus(st wa.Status) {
	if st.Connected && st.Paired {
		if !a.wasConnected {
			a.wasConnected = true
			a.notificationsReadyAt = time.Now().Add(8 * time.Second)
		}
		a.stack.SetCurrentWidget(a.workspace)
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
	if a.tray != nil {
		a.tray.SetToolTip("ZapGo")
	}

	if st.Paired {
		status := "Conectando ao WhatsApp…"
		if st.LastError != "" {
			status = "Reconectando…"
		}
		a.loading.SetState(status, st.LastError, st.Phone)
		a.stack.SetCurrentWidget(a.loading.Widget())
		return
	}

	if st.QR != "" {
		a.stack.SetCurrentWidget(a.pairing.Widget())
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
	a.stack.SetCurrentWidget(a.loading.Widget())
}

func (a *App) handleEvent(ev wa.Event) {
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
	case wa.EventReaction:
		if len(ev.MessageIDs) > 0 {
			a.conversation.UpdateReactions(ev.MessageIDs[0], ev.Reactions)
		}
	case wa.EventIncomingCall:
		a.calls.HandleIncoming(ev)
		a.notifyTray("Chamada de "+displayNameFor(a.mgr, ev.PeerJID), "Clique para abrir o ZapGo")
	case wa.EventCallState:
		a.calls.HandleState(ev)
	case wa.EventChat:
		a.chatlist.Touch(ev.Chat)
		if ev.Chat.JID == a.conversation.ChatJID() {
			a.conversation.RefreshChat(ev.Chat)
		}
		if ev.Chat.Archived && ev.Chat.JID == a.conversation.ChatJID() {
			a.conversation.Reset()
		}
	case wa.EventReceipt:
		a.conversation.UpdateStatus(ev.MessageIDs, ev.Status)
	case wa.EventMedia:
		a.conversation.UpdateMedia(ev.Media, ev.Error)
	case wa.EventPresence:
		a.conversation.SetPresence(ev.JID, ev.Online, ev.LastSeen)
	case wa.EventTyping:
		a.conversation.SetTyping(ev.ChatJID, ev.SenderJID, ev.Typing)
		name := ev.SenderName
		if ev.Typing && name == "" && ev.SenderJID != "" {
			name = displayNameFor(a.mgr, ev.SenderJID)
		}
		a.chatlist.SetTyping(ev.ChatJID, name, ev.Typing)
	case wa.EventSync:
		a.chatlist.SetSync(ev.Progress, ev.Label)
		if ev.Progress >= 100 {
			a.chatlist.Refresh()
			// Depois de uma sincronização grande, devolve a memória ociosa ao SO.
			go func() {
				time.Sleep(3 * time.Second)
				debug.FreeOSMemory()
			}()
		}
	case wa.EventHistory:
		a.chatlist.Refresh()
		a.conversation.Reload(ev.ChatJID)
	case wa.EventRefresh:
		a.chatlist.Refresh()
		if jid := a.conversation.ChatJID(); jid != "" {
			if chat, err := a.mgr.Chat(jid); err == nil {
				a.conversation.RefreshChat(chat)
			}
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
	if a.tray == nil {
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

	text := ev.Message.Content()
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
	a.notifyTray(name, text)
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

func (a *App) openSearchResult(chatJID, messageID string) {
	chat, err := a.mgr.Chat(chatJID)
	if err != nil {
		chat = store.Chat{JID: chatJID, Kind: "dm", Name: chatJID}
	}
	a.showWindow()
	a.chatlist.Select(chatJID)
	a.conversation.OpenAt(chat, messageID)
}

func (a *App) openChat(chatJID string) {
	a.showWindow()
	a.chatlist.Select(chatJID)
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
}

func (a *App) unlink() {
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
	if a.conversation != nil {
		a.conversation.SaveDraft()
	}
	if a.cancel != nil {
		a.cancel()
	}
	qt.QCoreApplication_Quit()
}
