// Package pairing é a tela de conexão do WhatsApp (QR e código por telefone).
package pairing

import (
	"context"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/wa"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
	"github.com/skip2/go-qrcode"
)

// Screen monta a tela de pareamento.
type Screen struct {
	root  *qt.QWidget
	qr    *qt.QLabel
	hint  *qt.QLabel
	err   *qt.QLabel
	code  *qt.QLabel
	phone *qt.QLineEdit
	pair  *qt.QPushButton
	retry *qt.QPushButton

	mgr *wa.Manager

	lastQR    string
	lastError string
}

// New cria a tela de pareamento.
func New(mgr *wa.Manager) *Screen {
	s := &Screen{root: qt.NewQWidget2(), mgr: mgr}

	title := qt.NewQLabel3("ZapGo")
	title.SetObjectName(*qt.NewQAnyStringView3("title"))
	title.SetAlignment(qt.AlignCenter)

	subtitle := qt.NewQLabel3("Conecte seu WhatsApp para começar")
	subtitle.SetObjectName(*qt.NewQAnyStringView3("subtitle"))
	subtitle.SetAlignment(qt.AlignCenter)

	s.qr = qt.NewQLabel3("Gerando QR…")
	s.qr.SetObjectName(*qt.NewQAnyStringView3("qr"))
	s.qr.SetAlignment(qt.AlignCenter)
	s.qr.SetFixedSize2(340, 340)

	s.hint = qt.NewQLabel3("Preparando a conexão…")
	s.hint.SetObjectName(*qt.NewQAnyStringView3("hint"))
	s.hint.SetAlignment(qt.AlignCenter)
	s.hint.SetWordWrap(true)

	s.err = qt.NewQLabel3("")
	s.err.SetObjectName(*qt.NewQAnyStringView3("error"))
	s.err.SetAlignment(qt.AlignCenter)
	s.err.SetWordWrap(true)
	s.err.SetVisible(false)

	s.code = qt.NewQLabel3("")
	s.code.SetObjectName(*qt.NewQAnyStringView3("code"))
	s.code.SetAlignment(qt.AlignCenter)
	s.code.SetTextInteractionFlags(qt.TextSelectableByMouse)
	s.code.SetVisible(false)

	s.phone = qt.NewQLineEdit2()
	s.phone.SetPlaceholderText("+55 11 99999-9999")
	s.phone.SetClearButtonEnabled(true)

	s.retry = qt.NewQPushButton3("Tentar novamente")
	s.retry.SetObjectName(*qt.NewQAnyStringView3("secondary"))
	s.retry.SetFixedHeight(36)
	s.retry.SetVisible(false)
	s.retry.OnClicked(func() {
		s.retry.SetVisible(false)
		s.SetError("")
		s.SetStatus("Reconectando…")
		go func() { _ = s.mgr.StartPairing() }()
	})

	s.pair = qt.NewQPushButton3("Gerar código")
	s.pair.SetObjectName(*qt.NewQAnyStringView3("secondary"))
	s.pair.SetFixedHeight(42)

	s.pair.OnClicked(func() { s.startPairPhone() })
	s.phone.OnReturnPressed(func() { s.startPairPhone() })

	phoneRow := qt.NewQHBoxLayout2()
	phoneRow.SetSpacing(8)
	phoneRow.AddWidget(s.phone.QWidget)
	phoneRow.AddWidget(s.pair.QWidget)

	note := qt.NewQLabel3(
		"No celular: WhatsApp → Configurações → Dispositivos conectados → " +
			"Conectar dispositivo. O ZapGo aparece como um dispositivo vinculado.",
	)
	note.SetObjectName(*qt.NewQAnyStringView3("note"))
	note.SetWordWrap(true)
	note.SetAlignment(qt.AlignCenter)

	col := qt.NewQWidget2()
	col.SetMaximumWidth(480)
	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(8, 8, 8, 8)
	layout.SetSpacing(14)
	layout.AddStretch()
	layout.AddWidget(title.QWidget)
	layout.AddWidget(subtitle.QWidget)
	layout.AddSpacing(8)
	layout.AddWidget3(s.qr.QWidget, 0, qt.AlignHCenter)
	layout.AddWidget(s.hint.QWidget)
	layout.AddWidget(s.err.QWidget)
	layout.AddWidget3(s.retry.QWidget, 0, qt.AlignHCenter)
	layout.AddWidget(s.code.QWidget)
	layout.AddSpacing(4)
	layout.AddLayout(phoneRow.QLayout)
	layout.AddSpacing(4)
	layout.AddWidget(note.QWidget)
	layout.AddStretch()
	col.SetLayout(layout.QLayout)

	outer := qt.NewQHBoxLayout2()
	outer.SetContentsMargins(32, 32, 32, 32)
	outer.AddStretch()
	outer.AddWidget(col)
	outer.AddStretch()
	s.root.SetLayout(outer.QLayout)

	return s
}

// Widget devolve o widget raiz.
func (s *Screen) Widget() *qt.QWidget { return s.root }

// SetStatus troca o texto de orientação.
func (s *Screen) SetStatus(text string) {
	s.hint.SetText(text)
}

// SetError mostra (ou esconde) a mensagem de erro.
func (s *Screen) SetError(text string) {
	if text == s.lastError {
		return
	}
	s.lastError = text
	if strings.TrimSpace(text) == "" {
		s.err.SetVisible(false)
		s.retry.SetVisible(false)
		return
	}
	s.err.SetText(text)
	s.err.SetVisible(true)
	s.retry.SetVisible(s.lastQR == "")
}

// SetQR desenha o QR code; string vazia volta para o placeholder.
func (s *Screen) SetQR(code string) {
	if code == s.lastQR {
		return
	}
	s.lastQR = code

	if strings.TrimSpace(code) != "" {
		s.retry.SetVisible(false)
	}

	if strings.TrimSpace(code) == "" {
		s.qr.Clear()
		s.qr.SetText("Gerando QR…")
		s.qr.SetAlignment(qt.AlignCenter)
		return
	}

	png, err := qrcode.Encode(code, qrcode.Medium, 320)
	if err != nil {
		s.qr.Clear()
		s.qr.SetText("Não foi possível desenhar o QR")
		s.qr.SetAlignment(qt.AlignCenter)
		return
	}

	pixmap := qt.NewQPixmap()
	if !pixmap.LoadFromDataWithData(png) {
		s.qr.Clear()
		s.qr.SetText("Não foi possível desenhar o QR")
		s.qr.SetAlignment(qt.AlignCenter)
		return
	}
	s.qr.SetPixmap(pixmap)
}

func (s *Screen) startPairPhone() {
	phone := strings.TrimSpace(s.phone.Text())
	if phone == "" {
		s.SetError("Digite o número com DDI e DDD.")
		return
	}

	s.pair.SetEnabled(false)
	s.SetError("")
	s.hint.SetText("Gerando código de pareamento…")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()

		code, err := s.mgr.PairPhone(ctx, phone)

		mainthread.Start(func() {
			s.pair.SetEnabled(true)
			if err != nil {
				s.SetError(err.Error())
				s.hint.SetText("Confira o número e tente novamente.")
				return
			}
			s.code.SetText(code)
			s.code.SetVisible(true)
			s.hint.SetText(
				"No celular: Dispositivos conectados → Conectar com número de telefone.",
			)
		})
	}()
}
