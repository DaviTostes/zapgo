// Package modal fornece diálogos e componentes visuais consistentes com o tema.
package modal

import (
	"fmt"
	"strings"

	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
)

// Shell é um diálogo com cabeçalho, corpo e rodapé no estilo do ZapGo.
type Shell struct {
	*qt.QDialog
	Body *qt.QVBoxLayout
}

// NewShell cria um diálogo com título e subtítulo opcionais.
func NewShell(parent *qt.QWidget, title, subtitle string) *Shell {
	dialog := qt.NewQDialog(parent)
	dialog.SetWindowTitle(title)
	dialog.SetMinimumWidth(440)

	body := qt.NewQVBoxLayout2()
	body.SetContentsMargins(22, 20, 22, 18)
	body.SetSpacing(12)

	if strings.TrimSpace(title) != "" {
		heading := Heading(title)
		heading.SetWordWrap(true)
		body.AddWidget(heading.QWidget)
	}
	if strings.TrimSpace(subtitle) != "" {
		hint := Hint(subtitle)
		hint.SetWordWrap(true)
		body.AddWidget(hint.QWidget)
	}

	dialog.SetLayout(body.QLayout)
	return &Shell{QDialog: dialog, Body: body}
}

// Add acrescenta um widget ao corpo.
func (s *Shell) Add(widget *qt.QWidget) *Shell {
	s.Body.AddWidget(widget)
	return s
}

// AddExpanding acrescenta um widget que ocupa o espaço restante.
func (s *Shell) AddExpanding(widget *qt.QWidget) *Shell {
	s.Body.AddWidget2(widget, 1)
	return s
}

// AddLayout acrescenta um layout ao corpo.
func (s *Shell) AddLayout(layout *qt.QLayout) *Shell {
	s.Body.AddLayout(layout)
	return s
}

// AddSpacing acrescenta um espaço vertical.
func (s *Shell) AddSpacing(space int) *Shell {
	s.Body.AddSpacing(space)
	return s
}

// AddStretch acrescenta um espaço flexível.
func (s *Shell) AddStretch() *Shell {
	s.Body.AddStretch()
	return s
}

// Footer acrescenta uma linha de botões alinhados à direita.
func (s *Shell) Footer(buttons ...*qt.QPushButton) *Shell {
	return s.FooterWith(nil, buttons)
}

// FooterWith acrescenta botões à esquerda e à direita do rodapé.
func (s *Shell) FooterWith(left, right []*qt.QPushButton) *Shell {
	s.Body.AddSpacing(2)
	s.Body.AddWidget(Divider().QWidget)

	row := qt.NewQHBoxLayout2()
	row.SetSpacing(8)
	row.SetContentsMargins(0, 2, 0, 0)
	for _, button := range left {
		row.AddWidget(button.QWidget)
	}
	row.AddStretch()
	for _, button := range right {
		row.AddWidget(button.QWidget)
	}
	s.Body.AddLayout(row.QLayout)
	return s
}

// Heading devolve um título de diálogo.
func Heading(text string) *qt.QLabel {
	label := qt.NewQLabel3(text)
	label.SetObjectName(*qt.NewQAnyStringView3("sideTitle"))
	return label
}

// Hint devolve um texto secundário.
func Hint(text string) *qt.QLabel {
	label := qt.NewQLabel3(text)
	label.SetObjectName(*qt.NewQAnyStringView3("hint"))
	return label
}

// Field devolve o rótulo de um campo de formulário.
func Field(text string) *qt.QLabel {
	label := qt.NewQLabel3(text)
	label.SetObjectName(*qt.NewQAnyStringView3("modalField"))
	return label
}

// Section devolve o título de uma seção.
func Section(text string) *qt.QLabel {
	label := qt.NewQLabel3(text)
	label.SetObjectName(*qt.NewQAnyStringView3("modalSection"))
	return label
}

// Message devolve um texto de corpo com quebra de linha.
func Message(text string) *qt.QLabel {
	label := qt.NewQLabel3(text)
	label.SetObjectName(*qt.NewQAnyStringView3("modalMessage"))
	label.SetWordWrap(true)
	label.SetMaximumWidth(420)
	return label
}

// Empty devolve um estado vazio centralizado.
func Empty(text string) *qt.QLabel {
	label := qt.NewQLabel3(text)
	label.SetObjectName(*qt.NewQAnyStringView3("modalEmpty"))
	label.SetWordWrap(true)
	label.SetAlignment(qt.AlignCenter)
	return label
}

// Divider devolve uma linha horizontal sutil.
func Divider() *qt.QFrame {
	line := qt.NewQFrame2()
	line.SetFixedHeight(1)
	line.SetObjectName(*qt.NewQAnyStringView3("modalDivider"))
	return line
}

// Primary devolve um botão de ação principal.
func Primary(text string) *qt.QPushButton {
	return button(text, "")
}

// Secondary devolve um botão de ação neutra.
func Secondary(text string) *qt.QPushButton {
	return button(text, "secondary")
}

// Danger devolve um botão de ação destrutiva.
func Danger(text string) *qt.QPushButton {
	return button(text, "danger")
}

func button(text, objectName string) *qt.QPushButton {
	btn := qt.NewQPushButton3(text)
	if objectName != "" {
		btn.SetObjectName(*qt.NewQAnyStringView3(objectName))
	}
	btn.SetMinimumHeight(36)
	cursor := qt.NewQCursor2(qt.PointingHandCursor)
	btn.SetCursor(cursor)
	cursor.Delete()
	return btn
}

// Confirm descreve uma pergunta de confirmação.
type Confirm struct {
	Title   string
	Message string
	Confirm string
	Cancel  string
	Danger  bool
}

// Ask mostra uma confirmação estilizada e devolve true se o usuário confirmar.
func Ask(parent *qt.QWidget, opts Confirm) bool {
	if strings.TrimSpace(opts.Confirm) == "" {
		opts.Confirm = "Confirmar"
	}
	if strings.TrimSpace(opts.Cancel) == "" {
		opts.Cancel = "Cancelar"
	}

	tone := toneQuestion
	if opts.Danger {
		tone = toneDanger
	}
	dialog, layout := messageShell(parent, opts.Title, opts.Message, tone)
	defer dialog.DeleteLater()

	cancel := Secondary(opts.Cancel)
	var confirm *qt.QPushButton
	if opts.Danger {
		confirm = Danger(opts.Confirm)
		cancel.SetDefault(true)
	} else {
		confirm = Primary(opts.Confirm)
		confirm.SetDefault(true)
	}
	cancel.OnClicked(func() { dialog.Reject() })
	confirm.OnClicked(func() { dialog.Accept() })

	footer := qt.NewQHBoxLayout2()
	footer.SetSpacing(8)
	footer.AddStretch()
	footer.AddWidget(cancel.QWidget)
	footer.AddWidget(confirm.QWidget)
	layout.AddLayout(footer.QLayout)

	dialog.AdjustSize()
	return dialog.Exec() == int(qt.QDialog__Accepted)
}

// Info mostra um aviso informativo.
func Info(parent *qt.QWidget, title, message string) {
	notify(parent, title, message, toneInfo)
}

// Warn mostra um aviso de atenção.
func Warn(parent *qt.QWidget, title, message string) {
	notify(parent, title, message, toneWarn)
}

// Error mostra um erro.
func Error(parent *qt.QWidget, title, message string) {
	notify(parent, title, message, toneDanger)
}

// Prompt pede um texto de uma linha ao usuário.
func Prompt(parent *qt.QWidget, title, label, value string) (string, bool) {
	return PromptWithPlaceholder(parent, title, label, value, "Digite aqui…")
}

// PromptWithPlaceholder pede um texto de uma linha com placeholder específico.
func PromptWithPlaceholder(parent *qt.QWidget, title, label, value, placeholder string) (string, bool) {
	shell := NewShell(parent, title, label)
	defer shell.DeleteLater()
	shell.SetMinimumWidth(460)

	input := qt.NewQLineEdit2()
	input.SetText(value)
	input.SetClearButtonEnabled(true)
	if placeholder != "" {
		input.SetPlaceholderText(placeholder)
	}
	shell.Add(input.QWidget)

	cancel := Secondary("Cancelar")
	ok := Primary("Confirmar")
	ok.SetDefault(true)
	cancel.OnClicked(func() { shell.Reject() })
	ok.OnClicked(func() { shell.Accept() })
	shell.Footer(cancel, ok)

	input.SetFocus()
	input.SelectAll()

	if shell.Exec() != int(qt.QDialog__Accepted) {
		return "", false
	}
	return strings.TrimSpace(input.Text()), true
}

type dialogTone int

const (
	toneInfo dialogTone = iota
	toneWarn
	toneDanger
	toneQuestion
)

func notify(parent *qt.QWidget, title, message string, tone dialogTone) {
	dialog, layout := messageShell(parent, title, message, tone)
	defer dialog.DeleteLater()

	ok := Primary("Entendi")
	ok.SetDefault(true)
	ok.OnClicked(func() { dialog.Accept() })

	footer := qt.NewQHBoxLayout2()
	footer.AddStretch()
	footer.AddWidget(ok.QWidget)
	layout.AddLayout(footer.QLayout)

	dialog.AdjustSize()
	dialog.Exec()
}

func messageShell(parent *qt.QWidget, title, message string, tone dialogTone) (*qt.QDialog, *qt.QVBoxLayout) {
	t := theme.Current()

	dialog := qt.NewQDialog(parent)
	dialog.SetWindowTitle(title)
	dialog.SetMinimumWidth(430)

	outer := qt.NewQVBoxLayout2()
	outer.SetContentsMargins(22, 20, 22, 18)
	outer.SetSpacing(14)

	symbol, color := "i", t.Accent
	switch tone {
	case toneWarn:
		symbol, color = "!", t.Warning()
	case toneDanger:
		symbol, color = "!", t.Danger
	case toneQuestion:
		symbol = "?"
	}

	emblem := qt.NewQLabel3(symbol)
	emblem.SetFixedSize2(38, 38)
	emblem.SetAlignment(qt.AlignCenter)
	emblem.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:19px;color:%s;font-size:18px;font-weight:700;",
		theme.RGBA(color, 0.16), color,
	))

	text := qt.NewQVBoxLayout2()
	text.SetSpacing(6)

	heading := qt.NewQLabel3(title)
	heading.SetObjectName(*qt.NewQAnyStringView3("modalHeading"))
	heading.SetWordWrap(true)
	text.AddWidget(heading.QWidget)
	text.AddWidget(Message(message).QWidget)

	row := qt.NewQHBoxLayout2()
	row.SetSpacing(14)
	row.AddWidget3(emblem.QWidget, 0, qt.AlignTop)
	row.AddLayout2(text.QLayout, 1)
	outer.AddLayout(row.QLayout)
	outer.AddWidget(Divider().QWidget)

	dialog.SetLayout(outer.QLayout)
	return dialog, outer
}
