package callui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	"github.com/davitostes/zapgo/internal/wa"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

// Controller mantém no máximo uma chamada ativa por vez.
type Controller struct {
	wa     *wa.Manager
	parent *qt.QWidget

	dlg      *qt.QDialog
	callID   string
	chatJID  string
	title    string
	incoming bool
	dialing  bool
	status   *qt.QLabel
	timer    *qt.QLabel
	accept   *qt.QPushButton
	reject   *qt.QPushButton
	mute     *qt.QPushButton
	hangup   *qt.QPushButton
	audio    *audioSession
	ring     *pulseRing
	answered bool
	muted    bool
	closing  bool

	startedAt time.Time
	tick      *qt.QTimer
	closeTim  *qt.QTimer
}

// New cria o controlador de chamadas.
func New(mgr *wa.Manager) *Controller {
	return &Controller{wa: mgr}
}

// SetParent define a janela usada como pai dos diálogos.
func (c *Controller) SetParent(parent *qt.QWidget) { c.parent = parent }

// Close encerra qualquer chamada ativa (usado ao fechar o aplicativo).
func (c *Controller) Close() {
	if c == nil {
		return
	}
	if c.callID != "" {
		id := c.callID
		go func() { _ = c.wa.HangupCall(id) }()
	}
	c.closeWindow()
}

// StartOutgoing inicia uma chamada para a conversa.
func (c *Controller) StartOutgoing(chat store.Chat) {
	if c.callID != "" || c.dialing || chat.JID == "" {
		return
	}

	c.dialing = true
	c.incoming = false
	c.chatJID = chat.JID
	c.title = chat.DisplayName()
	c.answered = false
	c.openWindow(false)
	if c.status != nil {
		c.status.SetText("Chamando…")
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		callID, err := c.wa.StartCall(ctx, chat.JID)

		mainthread.Start(func() {
			c.dialing = false
			if err != nil {
				c.closeWindow()
				modal.Error(c.parent, "Chamada", err.Error())
				return
			}
			if c.dlg == nil {
				// O usuário fechou a janela enquanto discava.
				go func() { _ = c.wa.HangupCall(callID) }()
				return
			}
			c.callID = callID
			c.startAudio()
		})
	}()
}

// HandleIncoming mostra a janela de chamada recebida.
func (c *Controller) HandleIncoming(ev wa.Event) {
	if c.callID != "" || c.dialing {
		return
	}

	c.callID = ev.CallID
	c.chatJID = ev.ChatJID
	c.incoming = true
	c.answered = false
	c.title = c.displayName(ev.PeerJID)
	c.openWindow(true)

	if c.status != nil {
		if ev.CallVideo {
			c.status.SetText("Chamada de vídeo recebida (áudio apenas)")
		} else {
			c.status.SetText("Chamada recebida")
		}
	}
}

// HandleState atualiza a janela conforme a fase da chamada.
func (c *Controller) HandleState(ev wa.Event) {
	if ev.CallID == "" {
		return
	}
	// Aceita eventos precoces que chegam antes de StartOutgoing receber o callID.
	if c.dialing && c.callID == "" && ev.ChatJID == c.chatJID {
		c.callID = ev.CallID
	}
	if ev.CallID != c.callID {
		return
	}

	switch ev.CallPhase {
	case "ringing":
		if c.dlg == nil {
			c.openWindow(c.incoming)
		}
		if c.status != nil {
			c.status.SetText("Tocando…")
		}
		if c.ring != nil {
			c.ring.Start()
		}
		if c.incoming {
			c.showIncomingButtons(true)
			c.showInCallButtons(false)
		} else {
			c.showIncomingButtons(false)
			c.showInCallButtons(true)
		}

	case "connecting":
		if c.dlg == nil {
			return
		}
		if c.ring != nil {
			c.ring.Stop()
		}
		if c.status != nil {
			c.status.SetText("Conectando…")
		}
		c.showIncomingButtons(false)
		c.showInCallButtons(false)

	case "active":
		if c.dlg == nil {
			return
		}
		if c.ring != nil {
			c.ring.Stop()
		}
		c.answered = true
		c.startedAt = time.Now()
		if c.tick != nil {
			c.tick.Start(1000)
		}
		c.startAudio()
		if c.status != nil {
			c.status.SetText("Em chamada")
		}
		if c.timer != nil {
			c.timer.SetText("0:00")
			c.timer.SetVisible(true)
		}
		c.showIncomingButtons(false)
		c.showInCallButtons(true)

	case "ended":
		c.finish(ev.CallStatus)
	}
}

func (c *Controller) openWindow(incoming bool) {
	if c.dlg != nil {
		return
	}
	c.closing = false
	t := theme.Current()

	dialog := qt.NewQDialog(c.parent)
	dialog.SetWindowTitle("Chamada")
	dialog.SetWindowModality(qt.NonModal)
	dialog.SetMinimumWidth(400)
	dialog.Resize(400, 430)

	// Evita desligar acidentalmente uma chamada ativa ao apertar Esc.
	dialog.OnKeyPressEvent(func(super func(e *qt.QKeyEvent), e *qt.QKeyEvent) {
		if e.Key() == int(qt.Key_Escape) && !c.closing {
			e.Ignore()
			return
		}
		super(e)
	})

	avatarPath := ""
	if chat, err := c.wa.Chat(c.chatJID); err == nil {
		avatarPath = chat.AvatarPath
	}
	avatar := modal.AvatarLabel(avatarPath, c.title, theme.AvatarColor(t, c.chatJID), 88)

	avatarWrap := qt.NewQWidget2()
	avatarWrap.SetFixedSize2(140, 140)
	ring := newPulseRing(avatarWrap)
	ring.widget.SetGeometry(0, 0, 140, 140)
	avatar.QWidget.SetParent(avatarWrap)
	avatar.QWidget.SetGeometry(26, 26, 88, 88)
	c.ring = ring

	title := qt.NewQLabel3(c.title)
	title.SetObjectName(*qt.NewQAnyStringView3("callName"))
	title.SetAlignment(qt.AlignCenter)
	title.SetWordWrap(true)

	c.status = qt.NewQLabel3("")
	c.status.SetObjectName(*qt.NewQAnyStringView3("hint"))
	c.status.SetAlignment(qt.AlignCenter)

	c.timer = qt.NewQLabel3("0:00")
	c.timer.SetObjectName(*qt.NewQAnyStringView3("callTimer"))
	c.timer.SetAlignment(qt.AlignCenter)
	c.timer.SetVisible(false)

	callButton := func(text, objectName string) *qt.QPushButton {
		btn := modal.Primary(text)
		if objectName != "" {
			btn.SetObjectName(*qt.NewQAnyStringView3(objectName))
		}
		btn.SetFixedHeight(42)
		btn.SetMinimumWidth(110)
		return btn
	}

	c.accept = callButton("Aceitar", "callAccept")
	c.accept.OnClicked(func() { c.acceptCall() })

	c.reject = callButton("Recusar", "callDanger")
	c.reject.OnClicked(func() { c.rejectCall() })

	c.mute = callButton("Mudo", "secondary")
	c.mute.OnClicked(func() { c.toggleMute() })

	c.hangup = callButton("Desligar", "callDanger")
	c.hangup.OnClicked(func() { c.hangupCall() })

	buttons := qt.NewQHBoxLayout2()
	buttons.SetSpacing(10)
	buttons.AddStretch()
	buttons.AddWidget(c.accept.QWidget)
	buttons.AddWidget(c.reject.QWidget)
	buttons.AddWidget(c.mute.QWidget)
	buttons.AddWidget(c.hangup.QWidget)
	buttons.AddStretch()

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(28, 26, 28, 24)
	layout.SetSpacing(10)
	layout.AddWidget3(avatarWrap, 0, qt.AlignHCenter)
	layout.AddSpacing(4)
	layout.AddWidget(title.QWidget)
	layout.AddWidget(c.status.QWidget)
	layout.AddWidget(c.timer.QWidget)
	layout.AddStretch()
	layout.AddLayout(buttons.QLayout)
	dialog.SetLayout(layout.QLayout)

	c.tick = qt.NewQTimer2(dialog.QObject)
	c.tick.SetInterval(1000)
	c.tick.OnTimeout(func() {
		if c.answered && c.timer != nil {
			duration := time.Since(c.startedAt)
			c.timer.SetText(fmt.Sprintf("%d:%02d", int(duration.Minutes()), int(duration.Seconds())%60))
		}
	})

	c.closeTim = qt.NewQTimer2(dialog.QObject)
	c.closeTim.SetSingleShot(true)
	c.closeTim.OnTimeout(func() { c.closeWindow() })

	dialog.OnRejected(func() { c.windowClosed() })

	c.dlg = dialog
	c.showIncomingButtons(incoming)
	c.showInCallButtons(!incoming)
	if incoming && c.ring != nil {
		c.ring.Start()
	}
	dialog.Show()
}

func (c *Controller) acceptCall() {
	if c.callID == "" || c.dlg == nil {
		return
	}
	callID := c.callID
	if c.status != nil {
		c.status.SetText("Conectando…")
	}
	c.showIncomingButtons(false)
	c.showInCallButtons(false)
	c.startAudio()
	go func() {
		if err := c.wa.AnswerCall(callID); err != nil {
			mainthread.Start(func() {
				if c.dlg != nil && c.callID == callID && c.status != nil {
					c.status.SetText("Falha ao atender: " + err.Error())
				}
			})
		}
	}()
}

func (c *Controller) rejectCall() {
	if c.callID != "" {
		id := c.callID
		go func() { _ = c.wa.RejectCall(id) }()
	}
	if c.status != nil {
		c.status.SetText("Chamada recusada")
	}
	c.showIncomingButtons(false)
	c.showInCallButtons(false)
	if c.closeTim != nil {
		c.closeTim.Start(800)
	}
}

func (c *Controller) hangupCall() {
	if c.callID != "" {
		id := c.callID
		go func() { _ = c.wa.HangupCall(id) }()
	}
	if c.status != nil {
		c.status.SetText("Encerrando…")
	}
	if c.closeTim != nil {
		c.closeTim.Start(1500)
	}
}

func (c *Controller) toggleMute() {
	c.muted = !c.muted
	if c.audio != nil {
		c.audio.setMuted(c.muted)
	}
	if c.mute != nil {
		if c.muted {
			c.mute.SetText("Ativar som")
		} else {
			c.mute.SetText("Mudo")
		}
	}
}

func (c *Controller) startAudio() {
	if c.audio != nil || c.callID == "" || c.dlg == nil {
		return
	}
	call := c.wa.CallByID(c.callID)
	if call == nil {
		return
	}
	audio, err := newAudioSession(call, c.dlg.QObject)
	if err != nil {
		if c.status != nil {
			c.status.SetText("Áudio indisponível: " + err.Error())
		}
		return
	}
	c.audio = audio
	if c.muted {
		audio.setMuted(true)
	}
}

func (c *Controller) finish(status string) {
	if c.ring != nil {
		c.ring.Stop()
	}
	if c.audio != nil {
		c.audio.close()
		c.audio = nil
	}
	if c.tick != nil {
		c.tick.Stop()
	}

	label := "Chamada encerrada"
	switch status {
	case "missed":
		label = "Chamada perdida"
	case "rejected":
		label = "Chamada recusada"
	case "cancelled":
		label = "Chamada cancelada"
	}
	if c.status != nil {
		c.status.SetText(label)
	}
	c.showIncomingButtons(false)
	c.showInCallButtons(false)
	if c.closeTim != nil {
		c.closeTim.Start(1600)
	}
}

func (c *Controller) showIncomingButtons(visible bool) {
	if c.accept == nil || c.reject == nil {
		return
	}
	c.accept.SetVisible(visible)
	c.reject.SetVisible(visible)
}

func (c *Controller) showInCallButtons(visible bool) {
	if c.mute == nil || c.hangup == nil {
		return
	}
	c.mute.SetVisible(visible)
	c.hangup.SetVisible(visible)
}

func (c *Controller) closeWindow() {
	if c.dlg == nil {
		return
	}
	c.closing = true
	c.dlg.Reject()
}

func (c *Controller) windowClosed() {
	if !c.closing && c.callID != "" {
		id := c.callID
		go func() { _ = c.wa.HangupCall(id) }()
	}
	if c.audio != nil {
		c.audio.close()
		c.audio = nil
	}
	if c.tick != nil {
		c.tick.Stop()
	}
	if c.ring != nil {
		c.ring.Stop()
		c.ring = nil
	}
	if c.closeTim != nil {
		c.closeTim.Stop()
	}
	if c.dlg != nil {
		c.dlg.DeleteLater()
	}

	c.dlg = nil
	c.status = nil
	c.timer = nil
	c.accept = nil
	c.reject = nil
	c.mute = nil
	c.hangup = nil
	c.tick = nil
	c.closeTim = nil
	c.callID = ""
	c.chatJID = ""
	c.incoming = false
	c.dialing = false
	c.answered = false
	c.muted = false
	c.closing = false
}

func (c *Controller) displayName(peerJID string) string {
	if chat, err := c.wa.Chat(peerJID); err == nil {
		return chat.DisplayName()
	}
	if i := strings.IndexByte(peerJID, '@'); i > 0 {
		return peerJID[:i]
	}
	return peerJID
}

// ShowLog exibe o histórico de chamadas (carregamento em segundo plano sem consultas N+1).
func ShowLog(parent *qt.QWidget, mgr *wa.Manager) {
	go func() {
		calls, err := mgr.CallLog(100)
		chatMap := map[string]store.Chat{}
		if err == nil && len(calls) > 0 {
			if chats, cerr := mgr.Chats(500); cerr == nil {
				for _, ch := range chats {
					chatMap[ch.JID] = ch
				}
			}
		}
		mainthread.Start(func() {
			if err != nil {
				modal.Error(parent, "Chamadas", err.Error())
				return
			}
			renderCallLog(parent, calls, chatMap)
		})
	}()
}

func renderCallLog(parent *qt.QWidget, calls []store.Call, chatMap map[string]store.Chat) {
	t := theme.Current()
	shell := modal.NewShell(parent, "Chamadas", "Histórico das últimas chamadas recebidas e efetuadas.")
	defer shell.DeleteLater()
	shell.SetMinimumWidth(560)
	shell.Resize(620, 520)

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { shell.Accept() })

	if len(calls) == 0 {
		shell.AddStretch()
		shell.Add(modal.Empty("Nenhuma chamada registrada ainda.").QWidget)
		shell.AddStretch()
		shell.Footer(closeBtn)
		shell.Exec()
		return
	}

	list := modal.List()
	for _, call := range calls {
		name := call.PeerJID
		avatarPath := ""
		if chat, ok := chatMap[call.PeerJID]; ok {
			name = chat.DisplayName()
			avatarPath = chat.AvatarPath
		} else if i := strings.IndexByte(name, '@'); i > 0 {
			name = name[:i]
		}

		direction := "Recebida"
		if call.Direction == "out" {
			direction = "Efetuada"
		}

		status := callStatusLabel(call.Status)
		caption := status
		captionColor := t.Muted
		switch call.Status {
		case "missed", "rejected", "cancelled":
			captionColor = t.Danger
		case "ended", "answered":
			captionColor = t.Online
		}
		if call.DurationMs > 0 {
			total := call.DurationMs / 1000
			caption = fmt.Sprintf("%s · %d:%02d", status, total/60, total%60)
		}

		row := modal.Row(modal.RowOptions{
			AvatarPath:   avatarPath,
			Badge:        name,
			BadgeColor:   theme.AvatarColor(t, call.PeerJID),
			Title:        name,
			Subtitle:     direction + " · " + time.UnixMilli(call.StartedAt).Format("02/01 às 15:04"),
			Caption:      caption,
			CaptionColor: captionColor,
		})
		modal.AddRow(list, row)
	}

	shell.AddExpanding(list.QWidget)
	shell.Footer(closeBtn)
	shell.Exec()
}

func callStatusLabel(status string) string {
	switch status {
	case "ended", "answered":
		return "Atendida"
	case "missed":
		return "Perdida"
	case "rejected":
		return "Recusada"
	case "cancelled":
		return "Cancelada"
	case "ringing":
		return "Tocando"
	case "calling":
		return "Chamando"
	case "connecting":
		return "Conectando"
	case "waiting":
		return "Aguardando"
	case "idle", "":
		return "Finalizada"
	default:
		return "Finalizada"
	}
}

// pulseRing desenha ondas suaves ao redor do avatar durante o toque.
type pulseRing struct {
	widget *qt.QWidget
	timer  *qt.QTimer
	phase  float64
	active bool
}

func newPulseRing(parent *qt.QWidget) *pulseRing {
	widget := qt.NewQWidget(parent)
	widget.SetAttribute(qt.WA_TransparentForMouseEvents)
	ring := &pulseRing{widget: widget}
	widget.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		ring.paint()
	})
	ring.timer = qt.NewQTimer2(widget.QObject)
	ring.timer.SetInterval(40)
	ring.timer.OnTimeout(func() {
		if !anim.Enabled() {
			ring.timer.Stop()
			return
		}
		ring.phase += 0.035
		if ring.phase > 1 {
			ring.phase -= 1
		}
		widget.Update()
	})
	return ring
}

func (r *pulseRing) Start() {
	if r == nil || r.active {
		return
	}
	r.active = true
	if anim.Enabled() {
		r.timer.Start(40)
	}
	r.widget.Update()
}

func (r *pulseRing) Stop() {
	if r == nil {
		return
	}
	r.active = false
	r.timer.Stop()
	r.widget.Update()
}

func (r *pulseRing) paint() {
	if r == nil || !r.active || !anim.Enabled() {
		return
	}
	t := theme.Current()
	width, height := r.widget.Width(), r.widget.Height()
	if width <= 0 || height <= 0 {
		return
	}
	painter := qt.NewQPainter2(r.widget.QPaintDevice)
	defer painter.Delete()
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetBrushWithStyle(qt.NoBrush)
	center := qt.NewQPointF3(float64(width)/2, float64(height)/2)
	defer center.Delete()
	// Raio máximo de 67 px mantém o anel totalmente dentro do widget 140×140.
	for i := 0; i < 3; i++ {
		progress := r.phase + float64(i)/3
		if progress > 1 {
			progress -= 1
		}
		radius := 45 + progress*22
		color := qt.NewQColor6(t.Accent)
		color.SetAlphaF(float32(0.22 * (1 - progress)))
		pen := qt.NewQPen3(color)
		pen.SetWidthF(2)
		painter.SetPenWithPen(pen)
		painter.DrawEllipse3(center, radius, radius)
		pen.Delete()
		color.Delete()
	}
	painter.End()
}
