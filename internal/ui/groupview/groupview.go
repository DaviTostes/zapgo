// Package groupview contém os diálogos de criação e informações de grupo.
package groupview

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

// Create abre o fluxo de criação de grupo.
func Create(parent *qt.QWidget, mgr *wa.Manager, onCreated func(store.Chat)) {
	shell := modal.NewShell(parent, "Novo grupo", "Dê um nome ao grupo e informe os telefones dos participantes.")
	shell.SetMinimumWidth(500)

	nameInput := qt.NewQLineEdit2()
	nameInput.SetPlaceholderText("Nome do grupo")

	phonesInput := qt.NewQLineEdit2()
	phonesInput.SetPlaceholderText("5511999999999, 5511888888888")

	errLabel := qt.NewQLabel3("")
	errLabel.SetObjectName(*qt.NewQAnyStringView3("error"))
	errLabel.SetWordWrap(true)
	errLabel.SetVisible(false)

	shell.Add(modal.Field("Nome").QWidget)
	shell.Add(nameInput.QWidget)
	shell.Add(modal.Field("Participantes").QWidget)
	shell.Add(phonesInput.QWidget)
	shell.Add(modal.Hint("Telefones com DDI, separados por vírgula.").QWidget)
	shell.Add(errLabel.QWidget)

	cancel := modal.Secondary("Cancelar")
	create := modal.Primary("Criar grupo")
	create.SetDefault(true)

	fail := func(message string) {
		errLabel.SetText(message)
		errLabel.SetVisible(true)
	}

	submit := func() {
		name := strings.TrimSpace(nameInput.Text())
		var phones []string
		for _, phone := range strings.Split(phonesInput.Text(), ",") {
			if trimmed := strings.TrimSpace(phone); trimmed != "" {
				phones = append(phones, trimmed)
			}
		}

		errLabel.SetVisible(false)
		if name == "" {
			fail("Informe o nome do grupo.")
			nameInput.SetFocus()
			return
		}
		if len(phones) == 0 {
			fail("Informe ao menos um participante.")
			phonesInput.SetFocus()
			return
		}

		shell.Accept()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			chat, err := mgr.CreateGroup(ctx, name, phones)

			mainthread.Start(func() {
				if err != nil {
					modal.Error(parent, "Novo grupo", err.Error())
					return
				}
				if onCreated != nil {
					onCreated(chat)
				}
			})
		}()
	}

	cancel.OnClicked(func() { shell.Reject() })
	create.OnClicked(submit)
	nameInput.OnReturnPressed(func() { phonesInput.SetFocus() })
	phonesInput.OnReturnPressed(submit)
	shell.Footer(cancel, create)

	nameInput.SetFocus()
	shell.Exec()
}

// ShowInfo abre a janela de informações do grupo.
func ShowInfo(parent *qt.QWidget, mgr *wa.Manager, chat store.Chat) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		details, err := mgr.GroupDetails(ctx, chat.JID)

		mainthread.Start(func() {
			if err != nil {
				modal.Error(parent, "Grupo", err.Error())
				return
			}
			showDetails(parent, mgr, chat, details)
		})
	}()
}

func showDetails(parent *qt.QWidget, mgr *wa.Manager, chat store.Chat, details wa.GroupDetails) {
	t := theme.Current()

	shell := modal.NewShell(parent, "Informações do grupo", "Participantes, link de convite e administração.")
	shell.SetMinimumWidth(660)
	shell.Resize(700, 640)

	header := qt.NewQHBoxLayout2()
	header.SetSpacing(14)
	header.AddWidget3(modal.AvatarLabel(chat.AvatarPath, details.Name, theme.AvatarColor(t, chat.JID), 64).QWidget, 0, qt.AlignTop)

	headerText := qt.NewQVBoxLayout2()
	headerText.SetSpacing(4)
	groupName := qt.NewQLabel3(details.Name)
	groupName.SetStyleSheet("font-size:18px;font-weight:700;")
	groupName.SetWordWrap(true)
	headerText.AddWidget(groupName.QWidget)
	headerText.AddWidget(modal.Hint(fmt.Sprintf("Grupo · %d participantes", len(details.Participants))).QWidget)
	header.AddLayout2(headerText.QLayout, 1)
	shell.AddLayout(header.QLayout)

	topicText := strings.TrimSpace(details.Topic)
	if topicText == "" {
		topicText = "Sem descrição"
	}
	topic := qt.NewQLabel3(topicText)
	topic.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	topic.SetWordWrap(true)
	shell.Add(topic.QWidget)

	link := qt.NewQLineEdit2()
	link.SetReadOnly(true)
	link.SetText(details.InviteLink)
	link.SetPlaceholderText("Link de convite indisponível")

	copyLink := modal.Secondary("Copiar link")
	copyLink.OnClicked(func() {
		if details.InviteLink == "" {
			return
		}
		qt.QGuiApplication_Clipboard().SetText(details.InviteLink)
		copyLink.SetText("Copiado!")
		copyTimer := qt.NewQTimer2(shell.QObject)
		copyTimer.SetSingleShot(true)
		copyTimer.OnTimeout(func() { copyLink.SetText("Copiar link") })
		copyTimer.Start(1500)
	})

	linkRow := qt.NewQHBoxLayout2()
	linkRow.SetSpacing(8)
	linkRow.AddWidget2(link.QWidget, 1)
	linkRow.AddWidget(copyLink.QWidget)

	shell.Add(modal.Section("Link de convite").QWidget)
	shell.AddLayout(linkRow.QLayout)

	participants := modal.List()
	removeBtn := modal.Secondary("Remover")
	removeBtn.SetEnabled(false)

	type avatarTarget struct {
		row   *modal.RowWidget
		jid   string
		name  string
		color string
	}
	var avatarTargets []avatarTarget
	var avatarJIDs []string

	for _, participant := range details.Participants {
		phoneLabel := formatPhone(participant.Phone)
		name := strings.TrimSpace(participant.Name)
		if name == "" || name == participant.Phone {
			name = phoneLabel
		}
		if name == "" {
			name = participant.JID
			if i := strings.IndexByte(name, '@'); i > 0 {
				name = name[:i]
			}
		}
		subtitle := ""
		if phoneLabel != "" && name != phoneLabel {
			subtitle = phoneLabel
		}
		caption := ""
		if participant.IsSuperAdmin {
			caption = "criador"
		} else if participant.IsAdmin {
			caption = "admin"
		}
		avatarJID := participant.AvatarJID
		if avatarJID == "" {
			avatarJID = participant.JID
		}
		color := theme.AvatarColor(t, participant.JID)
		row := modal.NewRow(modal.RowOptions{
			AvatarPath: mgr.CachedAvatarPath(avatarJID),
			Badge:      name,
			Title:      name,
			Subtitle:   subtitle,
			Caption:    caption,
			BadgeColor: color,
		})
		item := modal.AddRowWidget(participants, row)
		item.SetData(300, qt.NewQVariant11(participant.JID))
		avatarTargets = append(avatarTargets, avatarTarget{row: row, jid: avatarJID, name: name, color: color})
		avatarJIDs = append(avatarJIDs, avatarJID)
	}

	participants.OnItemSelectionChanged(func() {
		removeBtn.SetEnabled(participants.CurrentItem() != nil)
	})

	shell.Add(modal.Section(fmt.Sprintf("Participantes (%d)", len(details.Participants))).QWidget)
	shell.AddExpanding(participants.QWidget)

	addBtn := modal.Secondary("Adicionar")
	addBtn.OnClicked(func() {
		phone, ok := modal.Prompt(shell.QWidget, "Adicionar participante", "Telefone com DDI:", "")
		if !ok || phone == "" {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			err := mgr.GroupAdd(ctx, chat.JID, phone)
			mainthread.Start(func() {
				if err != nil {
					modal.Error(shell.QWidget, "Adicionar participante", err.Error())
					return
				}
				shell.Accept()
				ShowInfo(parent, mgr, chat)
			})
		}()
	})

	removeBtn.OnClicked(func() {
		item := participants.CurrentItem()
		if item == nil {
			return
		}
		value := item.Data(300)
		if value == nil {
			return
		}
		participantJID := value.ToString()
		if !modal.Ask(shell.QWidget, modal.Confirm{
			Title:   "Remover participante",
			Message: "Remover este participante do grupo?",
			Confirm: "Remover",
			Danger:  true,
		}) {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			err := mgr.GroupRemove(ctx, chat.JID, participantJID)
			mainthread.Start(func() {
				if err != nil {
					modal.Error(shell.QWidget, "Remover participante", err.Error())
					return
				}
				shell.Accept()
				ShowInfo(parent, mgr, chat)
			})
		}()
	})

	leaveBtn := modal.Danger("Sair do grupo")
	leaveBtn.OnClicked(func() {
		if !modal.Ask(shell.QWidget, modal.Confirm{
			Title:   "Sair do grupo",
			Message: "Tem certeza que deseja sair deste grupo?",
			Confirm: "Sair",
			Danger:  true,
		}) {
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			err := mgr.GroupLeave(ctx, chat.JID)
			mainthread.Start(func() {
				if err != nil {
					modal.Error(shell.QWidget, "Sair do grupo", err.Error())
					return
				}
				shell.Accept()
			})
		}()
	})

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { shell.Accept() })

	shell.FooterWith(
		[]*qt.QPushButton{addBtn, removeBtn},
		[]*qt.QPushButton{leaveBtn, closeBtn},
	)

	// As fotos dos participantes são baixadas em segundo plano e aplicadas
	// nas linhas sem fechar o diálogo.
	closed := false
	avatarCtx, cancelAvatars := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelAvatars()
	if len(avatarJIDs) > 0 {
		go func() {
			paths := mgr.FetchParticipantAvatars(avatarCtx, avatarJIDs)
			if len(paths) == 0 {
				return
			}
			mainthread.Start(func() {
				if closed {
					return
				}
				for _, target := range avatarTargets {
					if path := paths[target.jid]; path != "" {
						target.row.SetAvatar(path, target.name, target.color)
					}
				}
			})
		}()
	}

	shell.Exec()
	closed = true
}

// formatPhone exibe um telefone com o prefixo internacional.
func formatPhone(phone string) string {
	phone = strings.TrimSpace(strings.TrimPrefix(phone, "+"))
	if phone == "" {
		return ""
	}
	return "+" + phone
}
