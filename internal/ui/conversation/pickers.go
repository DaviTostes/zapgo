package conversation

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

func (s *Screen) showAttachMenu() {
	s.showMediaPanel(0)
}

// showMediaPanel abre o painel de compartilhamento (anexos, figurinhas e emojis).
// As abas de figurinhas e emojis são construídas sob demanda para não travar a
// abertura do menu de anexos nem decodificar dezenas de imagens sem necessidade.
func (s *Screen) showMediaPanel(initialTab int) {
	if s.chat.JID == "" || !s.connected {
		return
	}
	t := theme.Current()
	s.closeMentionPopup()
	s.closeSharePanel()
	gen := s.shareGen

	overlay := qt.NewQWidget(s.page.QWidget)
	overlay.SetObjectName(*qt.NewQAnyStringView3("shareOverlay"))
	overlay.SetAttribute(qt.WA_StyledBackground)
	overlay.SetGeometry(0, 0, s.page.Width(), s.page.Height())
	overlay.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		s.closeSharePanelAnimated()
	})
	overlay.SetFocusPolicy(qt.StrongFocus)
	overlay.OnKeyPressEvent(func(super func(event *qt.QKeyEvent), event *qt.QKeyEvent) {
		if qt.Key(event.Key()) == qt.Key_Escape {
			s.closeSharePanelAnimated()
			return
		}
		super(event)
	})
	overlay.Show()
	overlay.Raise()
	overlay.SetFocus()
	s.shareOverlay = overlay

	panel := qt.NewQFrame(s.page.QWidget)
	panel.SetObjectName(*qt.NewQAnyStringView3("sharePanel"))
	panel.SetAttribute(qt.WA_StyledBackground)
	s.sharePanel = panel
	s.shareIsReaction = false

	title := "Compartilhar"
	if initialTab != 0 {
		title = "Emojis e figurinhas"
	}
	header := qt.NewQLabel3(title)
	header.SetObjectName(*qt.NewQAnyStringView3("modalHeading"))

	closeBtn := qt.NewQToolButton2()
	closeBtn.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	closeBtn.SetIcon(icons.AssetColored("close", t.Muted, 16))
	closeBtn.SetIconSize(qt.NewQSize2(16, 16))
	closeBtn.SetFixedSize2(26, 26)
	closeBtn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	closeBtn.OnClicked(func() { s.closeSharePanelAnimated() })

	headerRow := qt.NewQHBoxLayout2()
	headerRow.SetContentsMargins(14, 12, 8, 0)
	headerRow.AddWidget(header.QWidget)
	headerRow.AddStretch()
	headerRow.AddWidget(closeBtn.QWidget)

	showTabs := initialTab != 0
	tabLabels := []string{"Emojis", "Figurinhas"}
	tabPages := []int{2, 1}
	tabs := make([]*qt.QPushButton, len(tabLabels))
	tabRow := qt.NewQHBoxLayout2()
	tabRow.SetContentsMargins(10, 6, 10, 0)
	tabRow.SetSpacing(4)

	stack := qt.NewQStackedWidget2()

	// Anexos (leve, sempre pronto).
	attachPage := qt.NewQWidget2()
	attachLayout := qt.NewQVBoxLayout2()
	attachLayout.SetContentsMargins(14, 12, 14, 14)
	attachLayout.SetSpacing(6)
	addAction := func(iconName, label, description string, action func()) {
		btn := qt.NewQPushButton3("  " + label)
		btn.SetObjectName(*qt.NewQAnyStringView3("shareAction"))
		btn.SetIcon(icons.AssetColored(iconName, t.Text, 18))
		btn.SetIconSize(qt.NewQSize2(18, 18))
		btn.SetFixedHeight(42)
		btn.SetToolTip(description)
		btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		btn.OnClicked(func() {
			if gen != s.shareGen {
				return
			}
			s.closeSharePanel()
			action()
		})
		attachLayout.AddWidget(btn.QWidget)
	}
	addAction("attach", "Arquivo", "Enviar documento", func() { s.attachFiles() })
	addAction("image", "Imagem ou vídeo", "Enviar mídia", func() { s.attachImages() })
	addAction("poll", "Enquete", "Criar enquete", func() { s.showPollDialog() })
	attachLayout.AddStretch()
	attachPage.SetLayout(attachLayout.QLayout)

	// Figurinhas favoritas do celular (construída sob demanda e atualizada em tempo real).
	stickerPage := qt.NewQWidget2()
	stickerLayout := qt.NewQVBoxLayout2()
	stickerLayout.SetContentsMargins(12, 10, 12, 12)
	stickerLayout.SetSpacing(6)
	stickerPage.SetLayout(stickerLayout.QLayout)
	stickersBuilt := false
	buildStickersTab := func() {
		if stickersBuilt {
			return
		}
		stickersBuilt = true

		stickerScroll := qt.NewQScrollArea2()
		stickerScroll.SetWidgetResizable(true)
		stickerScroll.SetFrameShape(qt.QFrame__NoFrame)
		stickerScroll.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
		stickerScroll.SetStyleSheet("QScrollArea{background:transparent;border:none;}QScrollArea>QWidget>QWidget{background:transparent;}")
		stickerHost := qt.NewQWidget2()
		stickerGrid := qt.NewQGridLayout2()
		stickerGrid.SetContentsMargins(0, 4, 0, 0)
		stickerGrid.SetSpacing(6)
		stickerHost.SetLayout(stickerGrid.QLayout)
		stickerScroll.SetWidget(stickerHost)
		stickerLayout.AddWidget2(stickerScroll.QWidget, 1)

		type stickerItem struct {
			hash string
			path string
		}
		populateStickers := func() {
			for stickerGrid.Count() > 0 {
				item := stickerGrid.TakeAt(0)
				if widget := item.Widget(); widget != nil {
					widget.DeleteLater()
				}
			}

			const cell = 78
			row := 0
			addSection := func(label string) {
				sec := qt.NewQLabel3(label)
				sec.SetObjectName(*qt.NewQAnyStringView3("modalSection"))
				stickerGrid.AddWidget3(sec.QWidget, row, 0, 1, 5)
				row++
			}
			addGrid := func(entries []stickerItem) {
				column := 0
				for _, entry := range entries {
					pixmap := avatars.Scaled(entry.path, cell, cell)
					if pixmap == nil {
						continue
					}
					hash := entry.hash
					btn := qt.NewQToolButton2()
					ic := qt.NewQIcon2(pixmap)
					btn.SetIcon(ic)
					ic.Delete()
					btn.SetIconSize(pixmap.Size())
					btn.SetFixedSize2(cell, cell)
					cur := qt.NewQCursor2(qt.PointingHandCursor)
					btn.SetCursor(cur)
					cur.Delete()
					btn.SetToolTip("Enviar figurinha · botão direito para remover")
					btn.OnClicked(func() {
						if gen != s.shareGen {
							return
						}
						s.closeSharePanel()
						s.sendSticker(hash)
					})
					btn.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
						if gen != s.shareGen || hash == "" {
							return
						}
						event.Accept()
						menu := qt.NewQMenu(s.root)
						defer menu.DeleteLater()
						remove := menu.AddActionWithText("Remover das favoritas")
						remove.OnTriggered(func() {
							go func() {
								ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
								defer cancel()
								if err := s.mgr.RemoveStickerFavorite(ctx, hash); err != nil {
									mainthread.Start(func() {
										s.setNotice("Falha ao remover figurinha: " + err.Error())
									})
								}
							}()
						})
						menu.ExecWithPos(qt.QCursor_Pos())
					})
					stickerGrid.AddWidget2(btn.QWidget, row, column)
					column++
					if column == 5 {
						column = 0
						row++
					}
				}
				if column != 0 {
					row++
				}
			}

			var favorites []stickerItem
			pending := 0
			if stickers, err := s.mgr.StickerFavorites(); err == nil {
				for _, sticker := range stickers {
					if sticker.Lottie {
						continue
					}
					if sticker.Path == "" {
						pending++
						continue
					}
					favorites = append(favorites, stickerItem{sticker.Hash, sticker.Path})
				}
			}

			if len(favorites) > 0 {
				label := fmt.Sprintf("Favoritas (%d)", len(favorites))
				if pending > 0 {
					label = fmt.Sprintf("Favoritas (%d) · baixando mais %d…", len(favorites), pending)
				}
				addSection(label)
				addGrid(favorites)
			} else {
				msg := "Nenhuma figurinha favorita ainda.\n\nFavorite figurinhas no celular ou clique com o botão\ndireito em uma figurinha nas conversas."
				if pending > 0 {
					msg = fmt.Sprintf("Baixando %d figurinhas favoritas do celular…", pending)
				} else if s.mgr.StickersSyncing() {
					msg = "Sincronizando suas figurinhas favoritas do celular…"
				} else if !s.connected {
					msg = "Nenhuma figurinha favorita sincronizada ainda."
				}
				empty := qt.NewQLabel3(msg)
				empty.SetObjectName(*qt.NewQAnyStringView3("hint"))
				empty.SetAlignment(qt.AlignCenter)
				empty.SetWordWrap(true)
				stickerGrid.AddWidget3(empty.QWidget, row, 0, 1, 5)
				row++
			}
			stickerGrid.SetRowStretch(row, 1)
		}

		s.stickersRefresh = func() {
			if gen == s.shareGen && s.sharePanel != nil {
				populateStickers()
			}
		}
		populateStickers()
		s.mgr.EnsureStickersSynced()
	}

	// Emojis (construída sob demanda, botões pré-criados reutilizados no filtro).
	emojiPage := qt.NewQWidget2()
	emojiLayout := qt.NewQVBoxLayout2()
	emojiLayout.SetContentsMargins(10, 8, 10, 10)
	emojiLayout.SetSpacing(6)
	emojiPage.SetLayout(emojiLayout.QLayout)
	emojisBuilt := false
	buildEmojisTab := func() {
		if emojisBuilt {
			return
		}
		emojisBuilt = true

		emojiSearch := qt.NewQLineEdit2()
		emojiSearch.SetPlaceholderText("Buscar emoji por nome…")
		emojiSearch.SetClearButtonEnabled(true)
		emojiLayout.AddWidget(emojiSearch.QWidget)

		emojiScroll := qt.NewQScrollArea2()
		emojiScroll.SetWidgetResizable(true)
		emojiScroll.SetFrameShape(qt.QFrame__NoFrame)
		emojiScroll.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
		emojiScroll.SetStyleSheet("QScrollArea{background:transparent;border:none;}QScrollArea>QWidget>QWidget{background:transparent;}")
		emojiHost := qt.NewQWidget2()
		emojiGrid := qt.NewQGridLayout2()
		emojiGrid.SetContentsMargins(0, 0, 0, 0)
		emojiGrid.SetSpacing(2)
		emojiHost.SetLayout(emojiGrid.QLayout)
		emojiScroll.SetWidget(emojiHost)
		emojiLayout.AddWidget2(emojiScroll.QWidget, 1)

		emptyLbl := qt.NewQLabel3("Nenhum emoji encontrado.")
		emptyLbl.SetObjectName(*qt.NewQAnyStringView3("hint"))
		emptyLbl.SetAlignment(qt.AlignCenter)
		emptyLbl.SetVisible(false)

		type emojiButton struct {
			entry emojiEntry
			btn   *qt.QToolButton
		}
		buttons := make([]emojiButton, 0, len(emojiCatalog))
		for _, entry := range emojiCatalog {
			value := entry.char
			btn := qt.NewQToolButton2()
			btn.SetObjectName(*qt.NewQAnyStringView3("emojiBtn"))
			btn.SetText(value)
			btn.SetToolTip(entry.name)
			btn.SetFixedSize2(36, 36)
			btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
			btn.OnClicked(func() {
				if gen != s.shareGen {
					return
				}
				s.input.InsertPlainText(value)
				s.closeSharePanel()
				s.input.SetFocus()
			})
			buttons = append(buttons, emojiButton{entry: entry, btn: btn})
		}

		renderEmojis := func(filter string) {
			for emojiGrid.Count() > 0 {
				emojiGrid.TakeAt(0)
			}
			column, row, shown := 0, 0, 0
			for _, item := range buttons {
				if !emojiMatches(item.entry, filter) {
					item.btn.SetVisible(false)
					continue
				}
				item.btn.SetVisible(true)
				emojiGrid.AddWidget2(item.btn.QWidget, row, column)
				shown++
				column++
				if column == 8 {
					column = 0
					row++
				}
			}
			if shown == 0 {
				emptyLbl.SetVisible(true)
				emojiGrid.AddWidget3(emptyLbl.QWidget, 0, 0, 1, 8)
				row = 1
			} else {
				emptyLbl.SetVisible(false)
			}
			emojiGrid.SetRowStretch(row+1, 1)
		}
		emojiSearch.OnTextChanged(func(text string) { renderEmojis(text) })
		renderEmojis("")
	}

	var styleTabs func(active int)
	styleTabs = func(active int) {
		for i, tab := range tabs {
			if tabPages[i] == active {
				tab.SetObjectName(*qt.NewQAnyStringView3("panelTabActive"))
			} else {
				tab.SetObjectName(*qt.NewQAnyStringView3("panelTab"))
			}
			tab.Style().Unpolish(tab.QWidget)
			tab.Style().Polish(tab.QWidget)
		}
	}

	openTab := func(index int) {
		switch index {
		case 1:
			buildStickersTab()
		case 2:
			buildEmojisTab()
		}
		stack.SetCurrentIndex(index)
		if showTabs {
			styleTabs(index)
		}
	}

	for i, label := range tabLabels {
		index := tabPages[i]
		tab := qt.NewQPushButton3(label)
		tab.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		tab.SetFixedHeight(28)
		tab.OnClicked(func() { openTab(index) })
		tabs[i] = tab
		tabRow.AddWidget(tab.QWidget)
	}
	tabRow.AddStretch()

	stack.AddWidget(attachPage)
	stack.AddWidget(stickerPage)
	stack.AddWidget(emojiPage)
	openTab(initialTab)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetSpacing(0)
	layout.AddLayout(headerRow.QLayout)
	if showTabs {
		layout.AddLayout(tabRow.QLayout)
	}
	layout.AddWidget2(stack.QWidget, 1)
	panel.SetLayout(layout.QLayout)
	if initialTab == 0 {
		panel.SetFixedSize2(430, 260)
	} else {
		panel.SetFixedSize2(430, 440)
	}

	if shot := os.Getenv("ZAPGO_PICKER_SHOT"); shot != "" {
		panel.Show()
		panel.Grab().Save(shot)
		s.closeSharePanel()
		return
	}

	panel.Show()
	s.placeSharePanel()
	anim.FadeIn(overlay, 0, anim.Fast)
	anim.SlideIn(panel.QWidget, 0, 16, anim.Base)
}

type emojiEntry struct {
	char     string
	name     string
	keywords string
}

// foldDiacritics normaliza acentos comuns do português para busca tolerante.
func foldDiacritics(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä':
			b.WriteByte('a')
		case 'é', 'è', 'ê', 'ë':
			b.WriteByte('e')
		case 'í', 'ì', 'î', 'ï':
			b.WriteByte('i')
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			b.WriteByte('o')
		case 'ú', 'ù', 'û', 'ü':
			b.WriteByte('u')
		case 'ç':
			b.WriteByte('c')
		case 'ñ':
			b.WriteByte('n')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func emojiMatches(entry emojiEntry, filter string) bool {
	needle := foldDiacritics(strings.TrimSpace(filter))
	if needle == "" {
		return true
	}
	return strings.Contains(foldDiacritics(entry.name), needle) ||
		strings.Contains(foldDiacritics(entry.keywords), needle)
}

var emojiCatalog = []emojiEntry{
	{"😀", "sorriso", "feliz alegre"},
	{"😁", "sorriso aberto", "feliz dentes"},
	{"😂", "chorando de rir", "risada"},
	{"🤣", "rolando de rir", "risada"},
	{"😊", "sorriso tímido", "feliz"},
	{"😍", "apaixonado", "amor coração olhos"},
	{"😘", "beijo", "amor"},
	{"😎", "óculos escuros", "estiloso"},
	{"🤔", "pensando", "dúvida"},
	{"😅", "sorriso nervoso", "suor"},
	{"😢", "triste", "choro"},
	{"😭", "chorando", "triste"},
	{"😮", "surpreso", "espanto"},
	{"😴", "dormindo", "sono"},
	{"🥳", "festa", "aniversário"},
	{"🤯", "mente explodindo", "chocado"},
	{"😡", "bravo", "raiva"},
	{"🥺", "carinha pidona", "fofo"},
	{"😇", "anjo", "santo"},
	{"🤗", "abraço", "carinho"},
	{"👍", "joinha", "positivo"},
	{"👎", "negativo", "não"},
	{"👏", "palmas", "parabéns"},
	{"🙏", "obrigado", "por favor"},
	{"🤝", "aperto de mão", "acordo"},
	{"💪", "força", "músculo"},
	{"👀", "olhos", "olhando"},
	{"🫶", "coração com mãos", "amor"},
	{"❤️", "coração", "amor"},
	{"🧡", "coração laranja", "amor"},
	{"💛", "coração amarelo", "amor"},
	{"💚", "coração verde", "amor"},
	{"💙", "coração azul", "amor"},
	{"💜", "coração roxo", "amor"},
	{"🖤", "coração preto", "amor"},
	{"🔥", "fogo", "quente"},
	{"🎉", "festa", "confete"},
	{"✅", "check", "ok certo"},
	{"❌", "xis", "errado"},
	{"⭐", "estrela", "favorito"},
	{"💡", "ideia", "lâmpada"},
	{"⚡", "raio", "energia"},
	{"🚀", "foguete", "rápido"},
	{"🎯", "alvo", "meta"},
	{"📌", "alfinete", "fixar"},
	{"📎", "clipe", "anexo"},
	{"📷", "câmera", "foto"},
	{"🎵", "música", "nota"},
	{"🎧", "fone", "música"},
	{"📱", "celular", "telefone"},
	{"💻", "notebook", "computador"},
	{"💰", "dinheiro", "grana"},
	{"💸", "dinheiro voando", "grana"},
	{"🛒", "carrinho", "compras"},
	{"🍕", "pizza", "comida"},
	{"🍔", "hambúrguer", "comida"},
	{"☕", "café", "bebida"},
	{"🍻", "cerveja", "brinde"},
	{"🎂", "bolo", "aniversário"},
	{"🏆", "troféu", "vitória"},
	{"⚽", "futebol", "bola"},
	{"🐶", "cachorro", "pet"},
	{"🐱", "gato", "pet"},
	{"🌙", "lua", "noite"},
	{"☀️", "sol", "dia"},
	{"🌧️", "chuva", "tempo"},
	{"✨", "brilho", "magia"},
	{"💤", "sono", "zzz"},
	{"👋", "tchau", "oi"},
	{"🤙", "call me", "telefone"},
	{"✌️", "paz", "vitória"},
	{"🤞", "dedos cruzados", "sorte"},
	{"🙌", "mãos para cima", "vitória"},
	{"👊", "soquinho", "força"},
	{"🤷", "não sei", "dúvida"},
	{"🤦", "mão na cara", "vergonha"},
	{"🙈", "macaco cego", "vergonha"},
	{"💔", "coração partido", "triste"},
	{"💯", "cem", "perfeito"},
	{"📈", "gráfico subindo", "lucro"},
	{"📉", "gráfico caindo", "prejuízo"},
	{"⏰", "despertador", "hora"},
	{"📅", "calendário", "data"},
	{"🔒", "cadeado", "seguro"},
	{"🔑", "chave", "acesso"},
	{"❓", "interrogação", "dúvida"},
	{"❗", "exclamação", "atenção"},
	{"🆗", "ok", "certo"},
	{"🆒", "cool", "legal"},
}
