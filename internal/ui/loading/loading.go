// Package loading mostra a tela de inicialização/conexão do ZapGo.
package loading

import (
	"strings"

	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
)

// Screen é a tela de carregamento.
type Screen struct {
	root    *qt.QWidget
	icon    *qt.QLabel
	status  *qt.QLabel
	err     *qt.QLabel
	account *qt.QLabel
	retry   *qt.QPushButton
	spinner *spinner

	onRetry func()
}

// New monta a tela de loading.
func New() *Screen {
	s := &Screen{root: qt.NewQWidget2()}

	card := qt.NewQFrame2()
	card.SetObjectName(*qt.NewQAnyStringView3("loadingCard"))
	card.SetMaximumWidth(440)
	card.SetMinimumWidth(360)

	s.icon = qt.NewQLabel3("")
	s.icon.SetFixedSize2(72, 72)
	s.icon.SetAlignment(qt.AlignCenter)
	if icon := icons.App(); icon != nil {
		pix := icon.Pixmap2(72, 72)
		s.icon.SetPixmap(pix)
	}

	title := qt.NewQLabel3("ZapGo")
	title.SetObjectName(*qt.NewQAnyStringView3("loadingTitle"))
	title.SetAlignment(qt.AlignCenter)

	subtitle := qt.NewQLabel3("WhatsApp para Linux")
	subtitle.SetObjectName(*qt.NewQAnyStringView3("hint"))
	subtitle.SetAlignment(qt.AlignCenter)

	s.spinner = newSpinner()

	s.status = qt.NewQLabel3("Preparando a conexão…")
	s.status.SetObjectName(*qt.NewQAnyStringView3("hint"))
	s.status.SetAlignment(qt.AlignCenter)
	s.status.SetWordWrap(true)

	s.err = qt.NewQLabel3("")
	s.err.SetObjectName(*qt.NewQAnyStringView3("error"))
	s.err.SetAlignment(qt.AlignCenter)
	s.err.SetWordWrap(true)
	s.err.SetVisible(false)

	s.retry = qt.NewQPushButton3("Tentar novamente")
	s.retry.SetObjectName(*qt.NewQAnyStringView3("secondary"))
	s.retry.SetMinimumHeight(36)
	cursor := qt.NewQCursor2(qt.PointingHandCursor)
	s.retry.SetCursor(cursor)
	cursor.Delete()
	s.retry.SetVisible(false)
	s.retry.OnClicked(func() {
		s.err.SetVisible(false)
		s.retry.SetVisible(false)
		s.status.SetText("Reconectando…")
		if s.onRetry != nil {
			s.onRetry()
		}
	})

	s.account = qt.NewQLabel3("")
	s.account.SetObjectName(*qt.NewQAnyStringView3("note"))
	s.account.SetAlignment(qt.AlignCenter)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(36, 32, 36, 32)
	layout.SetSpacing(10)
	layout.AddWidget3(s.icon.QWidget, 0, qt.AlignHCenter)
	layout.AddWidget(title.QWidget)
	layout.AddWidget(subtitle.QWidget)
	layout.AddSpacing(10)
	layout.AddWidget3(s.spinner.Widget(), 0, qt.AlignHCenter)
	layout.AddSpacing(6)
	layout.AddWidget(s.status.QWidget)
	layout.AddWidget(s.err.QWidget)
	layout.AddWidget3(s.retry.QWidget, 0, qt.AlignHCenter)
	layout.AddSpacing(4)
	layout.AddWidget(s.account.QWidget)
	card.SetLayout(layout.QLayout)

	outer := qt.NewQVBoxLayout2()
	outer.AddStretch()
	outer.AddWidget3(card.QWidget, 0, qt.AlignHCenter)
	outer.AddStretch()
	s.root.SetLayout(outer.QLayout)

	return s
}

// Widget devolve o widget raiz.
func (s *Screen) Widget() *qt.QWidget { return s.root }

// SetOnRetry registra a ação do botão de tentar novamente.
func (s *Screen) SetOnRetry(fn func()) { s.onRetry = fn }

// SetActive liga/desliga a animação do spinner quando a tela sai de cena.
func (s *Screen) SetActive(active bool) {
	if s.spinner == nil {
		return
	}
	if active && anim.Enabled() {
		s.spinner.timer.Start(60)
	} else {
		s.spinner.timer.Stop()
	}
}

// SetState atualiza os textos da tela.
func (s *Screen) SetState(status, errMsg, phone string) {
	if status == "" {
		status = "Preparando a conexão…"
	}
	s.status.SetText(status)
	if errMsg != "" {
		s.err.SetText(errMsg)
		s.err.SetVisible(true)
		s.retry.SetVisible(true)
	} else {
		s.err.SetVisible(false)
		s.retry.SetVisible(false)
	}
	phone = strings.TrimSpace(strings.TrimPrefix(phone, "+"))
	if phone != "" {
		s.account.SetText("Sessão vinculada · +" + phone)
	} else {
		s.account.SetText("")
	}
}

type spinner struct {
	widget *qt.QWidget
	angle  int
	timer  *qt.QTimer
}

func newSpinner() *spinner {
	w := qt.NewQWidget2()
	w.SetFixedSize2(46, 46)

	s := &spinner{widget: w}
	w.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		s.paint()
	})

	s.timer = qt.NewQTimer2(w.QObject)
	s.timer.SetInterval(60)
	s.timer.OnTimeout(func() {
		if !anim.Enabled() {
			s.timer.Stop()
			return
		}
		s.angle = (s.angle + 30) % 360
		w.Update()
	})
	if anim.Enabled() {
		s.timer.Start(60)
	}

	return s
}

func (s *spinner) Widget() *qt.QWidget { return s.widget }

func (s *spinner) paint() {
	t := theme.Current()
	rect := qt.NewQRectF4(5, 5, 36, 36)
	defer rect.Delete()

	painter := qt.NewQPainter2(s.widget.QPaintDevice)
	defer painter.Delete()
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)

	borderColor := qt.NewQColor6(t.Border)
	track := qt.NewQPen3(borderColor)
	track.SetWidthF(3)
	painter.SetPenWithPen(track)
	painter.DrawEllipse(rect)
	track.Delete()
	borderColor.Delete()

	accentColor := qt.NewQColor6(t.Accent)
	arc := qt.NewQPen3(accentColor)
	arc.SetWidthF(3)
	arc.SetCapStyle(qt.RoundCap)
	painter.SetPenWithPen(arc)
	painter.DrawArc(rect, s.angle*16, 270*16)
	arc.Delete()
	accentColor.Delete()

	painter.End()
}
