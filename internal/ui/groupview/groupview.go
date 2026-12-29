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
	defer shell.DeleteLater()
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
	cancel.SetAutoDefault(false)
	create := modal.Primary("Criar grupo")
	create.SetAutoDefault(false)
	create.SetDefault(false)

	fail := func(message string) {
		errLabel.SetText(message)
		errLabel.SetVisible(true)
	}

	submitted := false
	submit := func() {
		if submitted {
			return
		}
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

		submitted = true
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

var infoLoading = map[string]bool{}

// ShowInfo abre a janela de informações do grupo.
func ShowInfo(parent *qt.QWidget, mgr *wa.Manager, chat store.Chat) {
	if infoLoading[chat.JID] {
		return
	}
	infoLoading[chat.JID] = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		details, err := mgr.GroupDetails(ctx, chat.JID)

		mainthread.Start(func() {
			delete(infoLoading, chat.JID)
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
	defer shell.DeleteLater()
	shell.SetMinimumWidth(660)
	shell.Resize(700, 640)

	header := qt.NewQHBoxLayout2()
	header.SetSpacing(14)
	header.AddWidget3(modal.AvatarLabel(chat.AvatarPath, details.Name, theme.AvatarColor(t, chat.JID), 64).QWidget, 0, qt.AlignTop)

	headerText := qt.NewQVBoxLayout2()
	headerText.SetSpacing(4)
	groupName := qt.NewQLabel3(details.Name)
	groupName.SetObjectName(*qt.NewQAnyStringView3("modalHeading"))
	groupName.SetWordWrap(true)
	headerText.AddWidget(groupName.QWidget)
	partText := fmt.Sprintf("Grupo · %d participantes", len(details.Participants))
	if len(details.Participants) == 1 {
		partText = "Grupo · 1 participante"
	}
	headerText.AddWidget(modal.Hint(partText).QWidget)
	header.AddLayout2(headerText.QLayout, 1)

	editNameBtn := modal.Secondary("Renomear")
	editTopicBtn := modal.Secondary("Descrição")
	headerActions := qt.NewQHBoxLayout2()
	headerActions.SetSpacing(6)
	headerActions.AddWidget(editNameBtn.QWidget)
	headerActions.AddWidget(editTopicBtn.QWidget)
	header.AddLayout(headerActions.QLayout)
	shell.AddLayout(header.QLayout)

	topicText := strings.TrimSpace(details.Topic)
	if topicText == "" {
		topicText = "Sem descrição"
	}
	topicCard := qt.NewQFrame2()
	topicCard.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	topicLayout := qt.NewQVBoxLayout2()
	topicLayout.SetContentsMargins(14, 10, 14, 10)
	topic := qt.NewQLabel3(topicText)
	topic.SetWordWrap(true)
	topicLayout.AddWidget(topic.QWidget)
	topicCard.SetLayout(topicLayout.QLayout)
	shell.Add(topicCard.QWidget)

	link := qt.NewQLineEdit2()
	link.SetReadOnly(true)
	link.SetText(details.InviteLink)
	link.SetPlaceholderText("Link de convite indisponível")

	copyTimer := qt.NewQTimer2(shell.QObject)
	copyTimer.SetSingleShot(true)

	copyLink := modal.Secondary("Copiar link")
	copyLink.SetEnabled(details.InviteLink != "")
	copyTimer.OnTimeout(func() { copyLink.SetText("Copiar link") })
	copyLink.OnClicked(func() {
		if details.InviteLink == "" {
			return
		}
		qt.QGuiApplication_Clipboard().SetText(details.InviteLink)
		copyLink.SetText("Copiado!")
		copyTimer.Start(1500)
	})

	resetLink := modal.Secondary("Redefinir")
	resetLink.SetEnabled(details.InviteLink != "")

	linkRow := qt.NewQHBoxLayout2()
	linkRow.SetSpacing(8)
	linkRow.AddWidget2(link.QWidget, 1)
	linkRow.AddWidget(copyLink.QWidget)
	linkRow.AddWidget(resetLink.QWidget)

	shell.Add(modal.Section("Link de convite").QWidget)
	shell.AddLayout(linkRow.QLayout)

	participants := modal.List()
	adminBtn := modal.Secondary("Admin")
	adminBtn.SetEnabled(false)
	removeBtn := modal.Secondary("Remover")
	removeBtn.SetEnabled(false)

	participantAdmin := map[string]bool{}
	for _, p := range details.Participants {
		participantAdmin[p.JID] = p.IsAdmin || p.IsSuperAdmin
	}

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
			caption = "Criador"
		} else if participant.IsAdmin {
			caption = "Admin"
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
		v := qt.NewQVariant11(participant.JID)
		item.SetData(300, v)
		v.Delete()
		avatarTargets = append(avatarTargets, avatarTarget{row: row, jid: avatarJID, name: name, color: color})
		avatarJIDs = append(avatarJIDs, avatarJID)
	}

	closed := false
	busy := false

	selectedJID := func() string {
		item := participants.CurrentItem()
		if item == nil {
			return ""
		}
		if v := item.Data(300); v != nil {
			return v.ToString()
		}
		return ""
	}
	refreshAdminBtn := func() {
		jid := selectedJID()
		if jid == "" {
			adminBtn.SetText("Admin")
			adminBtn.SetEnabled(false)
			return
		}
		if participantAdmin[jid] {
			adminBtn.SetText("Tirar admin")
		} else {
			adminBtn.SetText("Tornar admin")
		}
		adminBtn.SetEnabled(!busy)
	}

	participants.OnItemSelectionChanged(func() {
		removeBtn.SetEnabled(!busy && participants.CurrentItem() != nil)
		refreshAdminBtn()
	})

	shell.Add(modal.Section(fmt.Sprintf("Participantes (%d)", len(details.Participants))).QWidget)
	shell.AddExpanding(participants.QWidget)

	addBtn := modal.Secondary("Adicionar")
	leaveBtn := modal.Danger("Sair do grupo")

	setBusy := func(state bool) {
		busy = state
		addBtn.SetEnabled(!state)
		leaveBtn.SetEnabled(!state)
		editNameBtn.SetEnabled(!state)
		editTopicBtn.SetEnabled(!state)
		resetLink.SetEnabled(!state && details.InviteLink != "")
		removeBtn.SetEnabled(!state && participants.CurrentItem() != nil)
		refreshAdminBtn()
	}

	editNameBtn.OnClicked(func() {
		if busy {
			return
		}
		newName, ok := modal.PromptWithPlaceholder(shell.QWidget, "Renomear grupo", "Novo nome do grupo:", details.Name, "Nome do grupo")
		if !ok || strings.TrimSpace(newName) == "" || strings.TrimSpace(newName) == details.Name {
			return
		}
		setBusy(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := mgr.SetGroupName(ctx, chat.JID, newName)
			mainthread.Start(func() {
				if closed {
					return
				}
				setBusy(false)
				if err != nil {
					modal.Error(shell.QWidget, "Renomear grupo", err.Error())
					return
				}
				details.Name = strings.TrimSpace(newName)
				groupName.SetText(details.Name)
			})
		}()
	})

	editTopicBtn.OnClicked(func() {
		if busy {
			return
		}
		newTopic, ok := modal.PromptWithPlaceholder(shell.QWidget, "Descrição do grupo", "Nova descrição (vazio remove):", details.Topic, "Descrição do grupo")
		if !ok {
			return
		}
		setBusy(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := mgr.SetGroupTopic(ctx, chat.JID, newTopic)
			mainthread.Start(func() {
				if closed {
					return
				}
				setBusy(false)
				if err != nil {
					modal.Error(shell.QWidget, "Descrição do grupo", err.Error())
					return
				}
				details.Topic = strings.TrimSpace(newTopic)
				if details.Topic == "" {
					topic.SetText("Sem descrição")
				} else {
					topic.SetText(details.Topic)
				}
			})
		}()
	})

	resetLink.OnClicked(func() {
		if busy {
			return
		}
		if !modal.Ask(shell.QWidget, modal.Confirm{
			Title:   "Redefinir link de convite",
			Message: "O link anterior deixará de funcionar. Deseja gerar um novo link?",
			Confirm: "Redefinir",
		}) {
			return
		}
		setBusy(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			newLink, err := mgr.GroupInviteLink(ctx, chat.JID, true)
			mainthread.Start(func() {
				if closed {
					return
				}
				setBusy(false)
				if err != nil {
					modal.Error(shell.QWidget, "Redefinir link", err.Error())
					return
				}
				details.InviteLink = newLink
				link.SetText(newLink)
				copyLink.SetEnabled(newLink != "")
				resetLink.SetEnabled(newLink != "")
			})
		}()
	})

	adminBtn.OnClicked(func() {
		if busy {
			return
		}
		participantJID := selectedJID()
		if participantJID == "" {
			return
		}
		demote := participantAdmin[participantJID]
		setBusy(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			var err error
			if demote {
				err = mgr.GroupDemote(ctx, chat.JID, participantJID)
			} else {
				err = mgr.GroupPromote(ctx, chat.JID, participantJID)
			}
			mainthread.Start(func() {
				if closed {
					return
				}
				setBusy(false)
				if err != nil {
					modal.Error(shell.QWidget, "Permissão de admin", err.Error())
					return
				}
				shell.Accept()
				ShowInfo(parent, mgr, chat)
			})
		}()
	})

	addBtn.OnClicked(func() {
		if busy {
			return
		}
		phone, ok := modal.PromptWithPlaceholder(shell.QWidget, "Adicionar participante", "Telefone com DDI:", "", "5511999999999")
		if !ok || phone == "" {
			return
		}
		setBusy(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			err := mgr.GroupAdd(ctx, chat.JID, phone)
			mainthread.Start(func() {
				if closed {
					return
				}
				setBusy(false)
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
		if busy {
			return
		}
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
		setBusy(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			err := mgr.GroupRemove(ctx, chat.JID, participantJID)
			mainthread.Start(func() {
				if closed {
					return
				}
				setBusy(false)
				if err != nil {
					modal.Error(shell.QWidget, "Remover participante", err.Error())
					return
				}
				shell.Accept()
				ShowInfo(parent, mgr, chat)
			})
		}()
	})

	leaveBtn.OnClicked(func() {
		if busy {
			return
		}
		if !modal.Ask(shell.QWidget, modal.Confirm{
			Title:   "Sair do grupo",
			Message: "Tem certeza que deseja sair deste grupo?",
			Confirm: "Sair",
			Danger:  true,
		}) {
			return
		}
		setBusy(true)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			err := mgr.GroupLeave(ctx, chat.JID)
			mainthread.Start(func() {
				if closed {
					return
				}
				setBusy(false)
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
		[]*qt.QPushButton{addBtn, adminBtn, removeBtn},
		[]*qt.QPushButton{leaveBtn, closeBtn},
	)

	// As fotos dos participantes são baixadas em segundo plano e aplicadas
	// nas linhas sem fechar o diálogo.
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
	copyTimer.Stop()
}

// formatPhone exibe um telefone com o prefixo internacional.
func formatPhone(phone string) string {
	phone = strings.TrimSpace(strings.TrimPrefix(phone, "+"))
	if phone == "" {
		return ""
	}
	return "+" + phone
}
