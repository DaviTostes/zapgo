// Package search implementa a busca em mensagens (FTS5).
package search

import (
	"fmt"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	"github.com/davitostes/zapgo/internal/wa"
	qt "github.com/mappu/miqt/qt6"
)

const (
	roleJID = 257
	roleMsg = 258
)

// Options configura o diálogo de busca.
type Options struct {
	Parent  *qt.QWidget
	Manager *wa.Manager
	ChatJID string
	Title   string
	OnOpen  func(chatJID, messageID string)
}

// Show abre o diálogo modal de busca.
func Show(opts Options) {
	if opts.Manager == nil {
		return
	}
	title := opts.Title
	if title == "" {
		title = "Buscar mensagens"
	}

	t := theme.Current()
	shell := modal.NewShell(opts.Parent, title, "Digite para procurar no histórico de mensagens.")
	shell.SetMinimumWidth(720)
	shell.Resize(820, 620)

	input := qt.NewQLineEdit2()
	input.SetPlaceholderText("Digite para buscar…")
	input.SetClearButtonEnabled(true)
	if icon := icons.AssetColored("search", t.Muted, 16); icon != nil {
		input.AddAction2(icon, qt.QLineEdit__LeadingPosition)
	}

	countLabel := modal.Hint("")
	countLabel.SetAlignment(qt.AlignRight | qt.AlignVCenter)

	list := modal.List()

	openResult := func(item *qt.QListWidgetItem) {
		if item == nil {
			return
		}
		jidValue := item.Data(roleJID)
		msgValue := item.Data(roleMsg)
		if jidValue == nil || msgValue == nil {
			return
		}
		if opts.OnOpen != nil {
			opts.OnOpen(jidValue.ToString(), msgValue.ToString())
		}
		shell.Accept()
	}

	list.OnItemClicked(openResult)
	list.OnItemActivated(openResult)
	input.OnReturnPressed(func() {
		if list.Count() > 0 {
			openResult(list.Item(0))
		}
	})

	timer := qt.NewQTimer2(shell.QObject)
	timer.SetSingleShot(true)
	timer.SetInterval(250)
	timer.OnTimeout(func() {
		query := strings.TrimSpace(input.Text())
		list.Clear()
		if query == "" {
			countLabel.SetText("")
			return
		}

		results, err := opts.Manager.Search(query, opts.ChatJID, 60)
		if err != nil {
			countLabel.SetText("Falha na busca")
			return
		}

		if len(results) == 0 {
			countLabel.SetText("Nenhum resultado")
			return
		}
		countLabel.SetText(fmt.Sprintf("%d resultado(s)", len(results)))

		for _, result := range results {
			row := modal.Row(modal.RowOptions{
				Badge:    resultTitle(result),
				Title:    resultTitle(result),
				Subtitle: resultSnippet(result),
				Caption:  formatTime(result.Timestamp),
			})
			item := modal.AddRow(list, row)
			item.SetData(roleJID, qt.NewQVariant11(result.ChatJID))
			item.SetData(roleMsg, qt.NewQVariant11(result.ID))
		}
	})

	input.OnTextChanged(func(string) { timer.Start(250) })

	topRow := qt.NewQHBoxLayout2()
	topRow.SetSpacing(10)
	topRow.AddWidget2(input.QWidget, 1)
	topRow.AddWidget(countLabel.QWidget)

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { shell.Accept() })

	shell.AddLayout(topRow.QLayout)
	shell.AddExpanding(list.QWidget)
	shell.Footer(closeBtn)

	input.SetFocus()
	shell.Exec()
}

func resultTitle(m store.Message) string {
	name := strings.TrimSpace(m.ChatName)
	if name == "" {
		name = jidUser(m.ChatJID)
	}
	return name
}

func resultSnippet(m store.Message) string {
	content := strings.ReplaceAll(store.PlainText(m.Content()), "\n", " ")
	if runes := []rune(content); len(runes) > 90 {
		content = string(runes[:90]) + "…"
	}
	if strings.TrimSpace(content) == "" {
		return "Mensagem sem texto"
	}
	return content
}

func formatTime(ms int64) string {
	t := time.UnixMilli(ms)
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("02/01/06 15:04")
}

func jidUser(jid string) string {
	if i := strings.IndexByte(jid, '@'); i > 0 {
		return jid[:i]
	}
	return jid
}
