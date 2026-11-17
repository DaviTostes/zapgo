package callui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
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
	status   *qt.QLabel
	timer    *qt.QLabel
	accept   *qt.QPushButton
	reject   *qt.QPushButton
	mute     *qt.QPushButton
	hangup   *qt.QPushButton
	audio    *audioSession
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

// StartOutgoing inicia uma chamada para a conversa.
func (c *Controller) StartOutgoing(chat store.Chat) {
	if c.callID != "" || chat.JID == "" {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		callID, err := c.wa.StartCall(ctx, chat.JID)

		mainthread.Start(func() {
			if err != nil {
				modal.Error(c.parent, "Chamada", err.Error())
				return
			}
			c.callID = callID
			c.chatJID = chat.JID
			c.title = chat.DisplayName()
			c.answered = false
			c.openWindow(false)
			c.status.SetText("Chamando…")
			c.startAudio()
		})
	}()
}

// HandleIncoming mostra a janela de chamada recebida.
func (c *Controller) HandleIncoming(ev wa.Event) {
	if c.callID != "" {
		return
	}

	c.callID = ev.CallID
	c.chatJID = ev.ChatJID
	c.answered = false
	c.title = c.displayName(ev.PeerJID)
	c.openWindow(true)

	if ev.CallVideo {
		c.status.SetText("Chamada de vídeo recebida (áudio apenas)")
	} else {
		c.status.SetText("Chamada recebida")
	}
}

// HandleState atualiza a janela conforme a fase da chamada.
func (c *Controller) HandleState(ev wa.Event) {
	if ev.CallID == "" || ev.CallID != c.callID {
		return
	}

	switch ev.CallPhase {
	case "ringing":
		if c.dlg == nil {
			c.openWindow(true)
		}
		c.status.SetText("Tocando…")
		c.showIncomingButtons(true)

	case "connecting":
		c.status.SetText("Conectando…")
		c.showIncomingButtons(false)
		c.showInCallButtons(false)

	case "active":
		c.answered = true
		c.startedAt = time.Now()
		c.tick.Start(1000)
		c.startAudio()
		c.status.SetText("Em chamada")
		c.timer.SetText("0:00")
		c.timer.SetVisible(true)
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
	dialog.SetWindowModality(qt.ApplicationModal)
	dialog.SetMinimumWidth(400)
	dialog.Resize(400, 430)

	avatarPath := ""
	if chat, err := c.wa.Chat(c.chatJID); err == nil {
		avatarPath = chat.AvatarPath
	}
	avatar := modal.AvatarLabel(avatarPath, c.title, theme.AvatarColor(t, c.chatJID), 88)

	title := qt.NewQLabel3(c.title)
	title.SetStyleSheet("font-size:19px;font-weight:700;")
	title.SetAlignment(qt.AlignCenter)
	title.SetWordWrap(true)

	c.status = qt.NewQLabel3("")
	c.status.SetObjectName(*qt.NewQAnyStringView3("hint"))
	c.status.SetAlignment(qt.AlignCenter)

	c.timer = qt.NewQLabel3("0:00")
	c.timer.SetStyleSheet("font-size:26px;font-weight:600;")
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
	layout.AddWidget3(avatar.QWidget, 0, qt.AlignHCenter)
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
		if c.answered {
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
	dialog.Show()
}

func (c *Controller) acceptCall() {
	if c.callID == "" {
		return
	}
	c.status.SetText("Conectando…")
	c.showIncomingButtons(false)
	c.showInCallButtons(false)
	c.startAudio()
	go func() {
		if err := c.wa.AnswerCall(c.callID); err != nil {
			mainthread.Start(func() { c.status.SetText("Falha ao atender: " + err.Error()) })
		}
	}()
}

func (c *Controller) rejectCall() {
	if c.callID != "" {
		_ = c.wa.RejectCall(c.callID)
	}
	c.status.SetText("Chamada recusada")
	c.showIncomingButtons(false)
	c.showInCallButtons(false)
	c.closeTim.Start(800)
}

func (c *Controller) hangupCall() {
	if c.callID != "" {
		_ = c.wa.HangupCall(c.callID)
	}
	c.status.SetText("Encerrando…")
	c.closeTim.Start(1500)
}

func (c *Controller) toggleMute() {
	c.muted = !c.muted
	if c.audio != nil {
		c.audio.setMuted(c.muted)
	}
	if c.muted {
		c.mute.SetText("Ativar som")
	} else {
		c.mute.SetText("Mudo")
	}
}

func (c *Controller) startAudio() {
	if c.audio != nil || c.callID == "" {
		return
	}
	call := c.wa.CallByID(c.callID)
	if call == nil {
		return
	}
	audio, err := newAudioSession(call, c.dlg.QObject)
	if err != nil {
		c.status.SetText("Áudio indisponível: " + err.Error())
		return
	}
	c.audio = audio
	if c.muted {
		audio.setMuted(true)
	}
}

func (c *Controller) finish(status string) {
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
	c.closeTim.Start(1600)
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
		_ = c.wa.HangupCall(c.callID)
	}
	if c.audio != nil {
		c.audio.close()
		c.audio = nil
	}
	if c.tick != nil {
		c.tick.Stop()
	}
	if c.closeTim != nil {
		c.closeTim.Stop()
	}

	c.dlg = nil
	c.callID = ""
	c.chatJID = ""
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

// ShowLog exibe o histórico de chamadas.
func ShowLog(parent *qt.QWidget, mgr *wa.Manager) {
	calls, err := mgr.CallLog(100)
	if err != nil {
		modal.Error(parent, "Chamadas", err.Error())
		return
	}

	t := theme.Current()
	shell := modal.NewShell(parent, "Chamadas", "Histórico das últimas chamadas recebidas e efetuadas.")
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
		if chat, err := mgr.Chat(call.PeerJID); err == nil {
			name = chat.DisplayName()
		}

		direction := "Recebida"
		badge := "↙"
		if call.Direction == "out" {
			direction = "Efetuada"
			badge = "↗"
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
			Badge:        badge,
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
	default:
		return status
	}
}
