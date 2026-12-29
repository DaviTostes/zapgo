package modal

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
)

// RowOptions descreve uma linha de lista em um diálogo.
type RowOptions struct {
	Badge        string
	BadgeColor   string
	AvatarPath   string
	Title        string
	Subtitle     string
	Caption      string
	CaptionColor string
}

// List devolve uma lista pronta para linhas estilizadas.
func List() *qt.QListWidget {
	list := qt.NewQListWidget2()
	list.SetFrameShape(qt.QFrame__NoFrame)
	list.SetSpacing(0)
	list.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	list.SetVerticalScrollMode(qt.QAbstractItemView__ScrollPerPixel)
	list.SetObjectName(*qt.NewQAnyStringView3("modalList"))
	return list
}

// AddRow acrescenta uma linha (widget) à lista e devolve o item criado.
func AddRow(list *qt.QListWidget, row *qt.QWidget) *qt.QListWidgetItem {
	item := qt.NewQListWidgetItem2("")
	sz := qt.NewQSize2(10, 58)
	item.SetSizeHint(sz)
	sz.Delete()
	list.AddItemWithItem(item)
	list.SetItemWidget(item, row)
	return item
}

// AddRowWidget acrescenta uma RowWidget e devolve o item criado.
func AddRowWidget(list *qt.QListWidget, row *RowWidget) *qt.QListWidgetItem {
	return AddRow(list, row.Root)
}

// RowWidget é uma linha de lista com referências para atualização posterior.
type RowWidget struct {
	Root     *qt.QWidget
	Avatar   *qt.QLabel
	Title    *qt.QLabel
	Subtitle *qt.QLabel
	Caption  *qt.QLabel
}

// Row monta uma linha com avatar/badge, título, subtítulo e legenda.
func Row(opts RowOptions) *qt.QWidget {
	return NewRow(opts).Root
}

// NewRow monta uma linha e expõe seus widgets.
func NewRow(opts RowOptions) *RowWidget {
	t := theme.Current()

	root := qt.NewQWidget2()
	root.SetFixedHeight(58)

	row := qt.NewQHBoxLayout2()
	row.SetContentsMargins(8, 4, 10, 4)
	row.SetSpacing(10)

	badgeColor := opts.BadgeColor
	if badgeColor == "" {
		badgeColor = theme.AvatarColor(t, opts.Title)
	}
	avatar := AvatarLabel(opts.AvatarPath, opts.Badge, badgeColor, 38)
	row.AddWidget3(avatar.QWidget, 0, qt.AlignVCenter)

	labels := qt.NewQVBoxLayout2()
	labels.SetSpacing(1)
	labels.SetContentsMargins(0, 0, 0, 0)

	title := qt.NewQLabel3(clip(opts.Title, 46))
	title.SetObjectName(*qt.NewQAnyStringView3("modalRowTitle"))
	labels.AddWidget(title.QWidget)

	var subtitle *qt.QLabel
	if strings.TrimSpace(opts.Subtitle) != "" {
		subtitle = qt.NewQLabel3(clip(opts.Subtitle, 90))
		subtitle.SetObjectName(*qt.NewQAnyStringView3("modalRowSub"))
		labels.AddWidget(subtitle.QWidget)
	}

	row.AddLayout2(labels.QLayout, 1)

	var caption *qt.QLabel
	if strings.TrimSpace(opts.Caption) != "" {
		caption = qt.NewQLabel3(opts.Caption)
		caption.SetObjectName(*qt.NewQAnyStringView3("modalRowCaption"))
		if opts.CaptionColor != "" {
			caption.SetStyleSheet(fmt.Sprintf("color:%s;", opts.CaptionColor))
		}
		row.AddWidget3(caption.QWidget, 0, qt.AlignTop|qt.AlignRight)
	}

	// Deixa o clique chegar ao QListWidget (seleção/duplo clique).
	for _, w := range []*qt.QWidget{avatar.QWidget, title.QWidget} {
		w.SetAttribute(qt.WA_TransparentForMouseEvents)
	}
	if subtitle != nil {
		subtitle.SetAttribute(qt.WA_TransparentForMouseEvents)
	}
	if caption != nil {
		caption.SetAttribute(qt.WA_TransparentForMouseEvents)
	}
	root.SetAttribute(qt.WA_TransparentForMouseEvents)

	root.SetLayout(row.QLayout)
	return &RowWidget{Root: root, Avatar: avatar, Title: title, Subtitle: subtitle, Caption: caption}
}

// SetAvatar troca o avatar da linha (por exemplo, quando a foto termina de baixar).
func (r *RowWidget) SetAvatar(path, name, color string) {
	if r == nil || r.Avatar == nil {
		return
	}
	fillAvatar(r.Avatar, path, name, color, 38)
}

// AvatarLabel devolve um avatar circular com foto ou iniciais.
func AvatarLabel(path, name, color string, size int) *qt.QLabel {
	label := qt.NewQLabel3("")
	label.SetFixedSize2(size, size)
	label.SetAlignment(qt.AlignCenter)
	fillAvatar(label, path, name, color, size)
	return label
}

func fillAvatar(label *qt.QLabel, path, name, color string, size int) {
	label.Clear()
	label.SetStyleSheet("")

	if path != "" {
		if pixmap := avatars.Rounded(path, size); pixmap != nil {
			label.SetPixmap(pixmap)
			return
		}
	}

	fontSize := size / 3
	if fontSize < 12 {
		fontSize = 12
	}
	label.SetText(Initials(name))
	label.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:%dpx;color:%s;font-weight:700;font-size:%dpx;",
		color, size/2, contrastText(color), fontSize,
	))
}

// Initials devolve até duas letras para representar um nome.
func Initials(name string) string {
	name = strings.TrimSpace(name)
	name = strings.TrimLeft(name, "~+")
	rawFields := strings.Fields(name)
	fields := make([]string, 0, len(rawFields))
	for _, f := range rawFields {
		for _, r := range f {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				fields = append(fields, f)
				break
			}
		}
	}
	if len(fields) == 0 {
		fields = rawFields
	}
	if len(fields) == 0 {
		return "?"
	}
	firstLetter := func(s string) string {
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return strings.ToUpper(string(r))
			}
		}
		for _, r := range s {
			return strings.ToUpper(string(r))
		}
		return ""
	}
	if len(fields) == 1 {
		runes := []rune(fields[0])
		if len(runes) == 0 {
			return "?"
		}
		if len(runes) >= 2 && isDigits(fields[0]) {
			return string(runes[len(runes)-2:])
		}
		if ch := firstLetter(fields[0]); ch != "" {
			return ch
		}
		return "?"
	}
	a, b := firstLetter(fields[0]), firstLetter(fields[1])
	if a == "" || b == "" {
		return "?"
	}
	return a + b
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func clip(text string, max int) string {
	runes := []rune(strings.ReplaceAll(text, "\n", " "))
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return string(runes)
}

// contrastText escolhe preto ou branco para manter o texto legível sobre a cor.
func contrastText(hex string) string {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return "#ffffff"
	}
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b); err != nil {
		return "#ffffff"
	}
	luminance := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 255
	if luminance > 0.62 {
		return "#111113"
	}
	return "#ffffff"
}
