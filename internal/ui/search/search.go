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
	"github.com/mappu/miqt/qt6/mainthread"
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
	defer shell.DeleteLater()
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
	emptyLabel := modal.Empty("Digite palavras-chave para pesquisar no histórico.")

	stack := qt.NewQStackedWidget2()
	stack.AddWidget(emptyLabel.QWidget)
	stack.AddWidget(list.QWidget)
	stack.SetCurrentWidget(emptyLabel.QWidget)

	opened := false
	var chosenJID, chosenMsg string
	openResult := func(item *qt.QListWidgetItem) {
		if opened || item == nil {
			return
		}
		jidValue := item.Data(roleJID)
		msgValue := item.Data(roleMsg)
		if jidValue == nil || msgValue == nil {
			return
		}
		chosenJID = jidValue.ToString()
		chosenMsg = msgValue.ToString()
		if chosenJID == "" || chosenMsg == "" {
			return
		}
		opened = true
		shell.Accept()
	}

	list.OnItemClicked(openResult)
	list.OnItemActivated(openResult)
	input.OnReturnPressed(func() {
		if list.Count() > 0 {
			openResult(list.Item(0))
		}
	})

	closed := false
	searchGen := 0
	timer := qt.NewQTimer2(shell.QObject)
	timer.SetSingleShot(true)
	timer.SetInterval(220)
	timer.OnTimeout(func() {
		query := strings.TrimSpace(input.Text())
		searchGen++
		gen := searchGen

		if query == "" {
			list.Clear()
			countLabel.SetText("")
			emptyLabel.SetText("Digite palavras-chave para pesquisar no histórico.")
			stack.SetCurrentWidget(emptyLabel.QWidget)
			return
		}

		countLabel.SetText("Buscando…")
		go func() {
			results, err := opts.Manager.Search(query, opts.ChatJID, 60)
			avatars := make([]string, len(results))
			if err == nil {
				for i, r := range results {
					avatars[i] = opts.Manager.CachedAvatarPath(r.ChatJID)
				}
			}
			mainthread.Start(func() {
				if closed || gen != searchGen {
					return
				}
				list.Clear()
				if err != nil {
					countLabel.SetText("Falha na busca")
					emptyLabel.SetText("Não foi possível concluir a busca.")
					stack.SetCurrentWidget(emptyLabel.QWidget)
					return
				}
				if len(results) == 0 {
					countLabel.SetText("Nenhum resultado")
					emptyLabel.SetText("Nenhuma mensagem encontrada para “" + query + "”.")
					stack.SetCurrentWidget(emptyLabel.QWidget)
					return
				}
				if len(results) == 1 {
					countLabel.SetText("1 resultado")
				} else {
					countLabel.SetText(fmt.Sprintf("%d resultados", len(results)))
				}

				for i, result := range results {
					row := modal.Row(modal.RowOptions{
						AvatarPath: avatars[i],
						Badge:      resultTitle(result),
						Title:      resultTitle(result),
						Subtitle:   resultSnippet(opts.Manager, result),
						Caption:    formatTime(result.Timestamp),
					})
					item := modal.AddRow(list, row)
					vJID := qt.NewQVariant11(result.ChatJID)
					vMsg := qt.NewQVariant11(result.ID)
					item.SetData(roleJID, vJID)
					item.SetData(roleMsg, vMsg)
					vJID.Delete()
					vMsg.Delete()
				}
				stack.SetCurrentWidget(list.QWidget)
			})
		}()
	})

	input.OnTextChanged(func(string) { timer.Start(220) })

	topRow := qt.NewQHBoxLayout2()
	topRow.SetSpacing(10)
	topRow.AddWidget2(input.QWidget, 1)
	topRow.AddWidget(countLabel.QWidget)

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { shell.Accept() })

	shell.AddLayout(topRow.QLayout)
	shell.AddExpanding(stack.QWidget)
	shell.Footer(closeBtn)

	input.SetFocus()
	shell.Exec()
	closed = true
	timer.Stop()

	if opened && opts.OnOpen != nil {
		opts.OnOpen(chosenJID, chosenMsg)
	}
}

// ShowStarred abre o diálogo modal listando mensagens favoritadas (globais ou da conversa).
func ShowStarred(opts Options) {
	if opts.Manager == nil {
		return
	}
	title := opts.Title
	if title == "" {
		title = "Mensagens favoritas"
	}

	t := theme.Current()
	shell := modal.NewShell(opts.Parent, title, "Clique em uma mensagem para abrir na conversa.")
	defer shell.DeleteLater()
	shell.SetMinimumWidth(720)
	shell.Resize(820, 620)

	input := qt.NewQLineEdit2()
	input.SetPlaceholderText("Filtrar favoritas…")
	input.SetClearButtonEnabled(true)
	if icon := icons.AssetColored("search", t.Muted, 16); icon != nil {
		input.AddAction2(icon, qt.QLineEdit__LeadingPosition)
	}

	countLabel := modal.Hint("Carregando…")
	countLabel.SetAlignment(qt.AlignRight | qt.AlignVCenter)

	list := modal.List()
	emptyLabel := modal.Empty("Carregando mensagens favoritas…")

	stack := qt.NewQStackedWidget2()
	stack.AddWidget(emptyLabel.QWidget)
	stack.AddWidget(list.QWidget)
	stack.SetCurrentWidget(emptyLabel.QWidget)

	opened := false
	var chosenJID, chosenMsg string
	openResult := func(item *qt.QListWidgetItem) {
		if opened || item == nil {
			return
		}
		jidValue := item.Data(roleJID)
		msgValue := item.Data(roleMsg)
		if jidValue == nil || msgValue == nil {
			return
		}
		chosenJID = jidValue.ToString()
		chosenMsg = msgValue.ToString()
		if chosenJID == "" || chosenMsg == "" {
			return
		}
		opened = true
		shell.Accept()
	}

	list.OnItemClicked(openResult)
	list.OnItemActivated(openResult)
	input.OnReturnPressed(func() {
		if list.Count() > 0 {
			openResult(list.Item(0))
		}
	})

	var allResults []store.Message
	var allAvatars []string

	render := func(filter string) {
		list.Clear()
		needle := strings.ToLower(strings.TrimSpace(filter))
		shown := 0
		for i, result := range allResults {
			titleStr := resultTitle(result)
			snippet := resultSnippet(opts.Manager, result)
			if needle != "" &&
				!strings.Contains(strings.ToLower(titleStr), needle) &&
				!strings.Contains(strings.ToLower(snippet), needle) {
				continue
			}
			row := modal.Row(modal.RowOptions{
				AvatarPath: allAvatars[i],
				Badge:      titleStr,
				Title:      titleStr,
				Subtitle:   "★ " + snippet,
				Caption:    formatTime(result.Timestamp),
			})
			item := modal.AddRow(list, row)
			vJID := qt.NewQVariant11(result.ChatJID)
			vMsg := qt.NewQVariant11(result.ID)
			item.SetData(roleJID, vJID)
			item.SetData(roleMsg, vMsg)
			vJID.Delete()
			vMsg.Delete()
			shown++
		}
		if shown == 0 {
			if len(allResults) == 0 {
				countLabel.SetText("Nenhuma favorita")
				emptyLabel.SetText("Você ainda não favoritou nenhuma mensagem.\nClique com o botão direito em uma mensagem para favoritá-la.")
			} else {
				countLabel.SetText("Nenhum resultado")
				emptyLabel.SetText("Nenhuma mensagem favorita corresponde ao filtro.")
			}
			stack.SetCurrentWidget(emptyLabel.QWidget)
			return
		}
		if shown == 1 {
			countLabel.SetText("1 mensagem")
		} else {
			countLabel.SetText(fmt.Sprintf("%d mensagens", shown))
		}
		stack.SetCurrentWidget(list.QWidget)
	}

	closed := false
	input.OnTextChanged(func(text string) { render(text) })

	go func() {
		results, err := opts.Manager.StarredMessages(opts.ChatJID, 200)
		avatarPaths := make([]string, len(results))
		if err == nil {
			for i, r := range results {
				avatarPaths[i] = opts.Manager.CachedAvatarPath(r.ChatJID)
			}
		}
		mainthread.Start(func() {
			if closed {
				return
			}
			if err != nil {
				countLabel.SetText("Falha ao carregar")
				emptyLabel.SetText("Não foi possível carregar as mensagens favoritas.")
				stack.SetCurrentWidget(emptyLabel.QWidget)
				return
			}
			allResults = results
			allAvatars = avatarPaths
			render(input.Text())
		})
	}()

	topRow := qt.NewQHBoxLayout2()
	topRow.SetSpacing(10)
	topRow.AddWidget2(input.QWidget, 1)
	topRow.AddWidget(countLabel.QWidget)

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { shell.Accept() })

	shell.AddLayout(topRow.QLayout)
	shell.AddExpanding(stack.QWidget)
	shell.Footer(closeBtn)

	input.SetFocus()
	shell.Exec()
	closed = true

	if opened && opts.OnOpen != nil {
		opts.OnOpen(chosenJID, chosenMsg)
	}
}

func resultTitle(m store.Message) string {
	name := strings.TrimSpace(m.ChatName)
	if name == "" {
		name = jidUser(m.ChatJID)
	}
	return name
}

func resultSnippet(mgr *wa.Manager, m store.Message) string {
	content := store.PlainText(m.Content())
	if mgr != nil {
		content = mgr.ResolveMentionsText(content)
	}
	content = strings.ReplaceAll(content, "\n", " ")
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
