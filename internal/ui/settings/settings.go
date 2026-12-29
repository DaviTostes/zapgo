// Package settings implementa o diálogo de configurações do ZapGo.
package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
)

// Options configura o diálogo de ajustes.
type Options struct {
	Parent         *qt.QWidget
	ThemeID        string
	TrayIconID     string
	TrayCustomPath string
	WallpaperPath  string
	Overlay        int
	DeviceName     string
	Animations     string
	ReadReceipts   bool
	SendTyping     bool
	SendOnline     bool
	OnTheme        func(string)
	OnTrayIcon     func(string)
	OnTrayCustom   func(string)
	OnWallpaper    func(string)
	OnOverlay      func(int)
	OnDeviceName   func(string)
	OnAnimations   func(string)
	OnReadReceipts func(bool)
	OnSendTyping   func(bool)
	OnSendOnline   func(bool)
}

func repolish(w *qt.QWidget) {
	if style := w.Style(); style != nil {
		style.Unpolish(w)
		style.Polish(w)
	}
}

// toggleSwitch é um interruptor moderno em pílula desenhado com QPainter.
type toggleSwitch struct {
	widget  *qt.QWidget
	checked bool
	hovered bool
	onClick func(bool)
}

func newToggleSwitch(initial bool, onChange func(bool)) *toggleSwitch {
	w := qt.NewQWidget2()
	w.SetFixedSize2(44, 24)
	cur := qt.NewQCursor2(qt.PointingHandCursor)
	w.SetCursor(cur)
	cur.Delete()

	sw := &toggleSwitch{widget: w, checked: initial, onClick: onChange}
	w.OnEnterEvent(func(super func(event *qt.QEnterEvent), event *qt.QEnterEvent) {
		sw.hovered = true
		w.Update()
		super(event)
	})
	w.OnLeaveEvent(func(super func(event *qt.QEvent), event *qt.QEvent) {
		sw.hovered = false
		w.Update()
		super(event)
	})
	w.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton {
			sw.toggle()
			return
		}
		super(event)
	})
	w.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		sw.paint()
	})
	return sw
}

func (s *toggleSwitch) toggle() {
	s.checked = !s.checked
	s.widget.Update()
	if s.onClick != nil {
		s.onClick(s.checked)
	}
}

func (s *toggleSwitch) paint() {
	t := theme.Current()
	painter := qt.NewQPainter2(s.widget.QPaintDevice)
	defer func() {
		painter.End()
		painter.Delete()
	}()
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)

	trackColor := qt.NewQColor6(t.Muted)
	if s.checked {
		trackColor.Delete()
		if s.hovered {
			trackColor = qt.NewQColor6(t.Accent2)
		} else {
			trackColor = qt.NewQColor6(t.Accent)
		}
	} else {
		if s.hovered {
			trackColor.SetAlphaF(0.45)
		} else {
			trackColor.SetAlphaF(0.30)
		}
	}
	trackBrush := qt.NewQBrush3(trackColor)
	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(trackBrush)
	painter.DrawRoundedRect2(0, 0, 44, 24, 12, 12)
	trackBrush.Delete()
	trackColor.Delete()

	knobX := 3
	if s.checked {
		knobX = 23
	}
	knobColor := qt.NewQColor6("#ffffff")
	knobBrush := qt.NewQBrush3(knobColor)
	painter.SetBrush(knobBrush)
	painter.DrawEllipse2(knobX, 3, 18, 18)
	knobBrush.Delete()
	knobColor.Delete()
}

func newScrollPage(content *qt.QVBoxLayout) *qt.QScrollArea {
	body := qt.NewQWidget2()
	body.SetLayout(content.QLayout)
	scroll := qt.NewQScrollArea2()
	scroll.SetWidgetResizable(true)
	scroll.SetFrameShape(qt.QFrame__NoFrame)
	scroll.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	scroll.SetWidget(body)
	return scroll
}

func pageHeader(title, subtitle string) *qt.QVBoxLayout {
	col := qt.NewQVBoxLayout2()
	col.SetContentsMargins(0, 0, 0, 4)
	col.SetSpacing(3)
	h := qt.NewQLabel3(title)
	h.SetObjectName(*qt.NewQAnyStringView3("settingsPageTitle"))
	sub := modal.Hint(subtitle)
	sub.SetWordWrap(true)
	col.AddWidget(h.QWidget)
	col.AddWidget(sub.QWidget)
	return col
}

// Show abre o diálogo de configurações em duas colunas.
func Show(opts Options) {
	dialog := qt.NewQDialog(opts.Parent)
	defer dialog.DeleteLater()
	dialog.SetWindowTitle("Configurações")
	dialog.SetMinimumSize2(780, 540)
	dialog.Resize(840, 600)

	handCursor := qt.NewQCursor2(qt.PointingHandCursor)
	defer handCursor.Delete()

	activeTheme := opts.ThemeID
	var refreshTrayPreviews func(themeChanged bool)
	var refreshThemeCards func()
	var toggleSwitches []*toggleSwitch

	// --- Página 0: Privacidade ---
	privCard := qt.NewQFrame2()
	privCard.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	privCard.SetAttribute(qt.WA_StyledBackground)
	privCardLayout := qt.NewQVBoxLayout2()
	privCardLayout.SetContentsMargins(18, 8, 18, 8)
	privCardLayout.SetSpacing(0)

	addSwitchRow := func(title, desc string, initial bool, onChange func(bool), divider bool) {
		rowWidget := qt.NewQWidget2()
		rowWidget.SetCursor(handCursor)
		rowLayout := qt.NewQHBoxLayout2()
		rowLayout.SetContentsMargins(0, 12, 0, 12)
		rowLayout.SetSpacing(16)

		textCol := qt.NewQVBoxLayout2()
		textCol.SetContentsMargins(0, 0, 0, 0)
		textCol.SetSpacing(3)
		lbl := modal.Field(title)
		lbl.SetAttribute(qt.WA_TransparentForMouseEvents)
		hint := modal.Hint(desc)
		hint.SetWordWrap(true)
		hint.SetAttribute(qt.WA_TransparentForMouseEvents)
		textCol.AddWidget(lbl.QWidget)
		textCol.AddWidget(hint.QWidget)

		sw := newToggleSwitch(initial, onChange)
		toggleSwitches = append(toggleSwitches, sw)

		rowWidget.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
			if event.Button() == qt.LeftButton {
				sw.toggle()
				return
			}
			super(event)
		})

		rowLayout.AddLayout2(textCol.QLayout, 1)
		rowLayout.AddWidget3(sw.widget, 0, qt.AlignVCenter)
		rowWidget.SetLayout(rowLayout.QLayout)
		privCardLayout.AddWidget(rowWidget)
		if divider {
			privCardLayout.AddWidget(modal.Divider().QWidget)
		}
	}

	addSwitchRow(
		"Confirmações de leitura (✓✓ azul)",
		"Desative para ler mensagens no ZapGo sem enviar recibo de leitura aos contatos.",
		opts.ReadReceipts, opts.OnReadReceipts, true,
	)
	addSwitchRow(
		"Indicador “digitando…”",
		"Desative para não avisar quando você estiver escrevendo em uma conversa.",
		opts.SendTyping, opts.OnSendTyping, true,
	)
	addSwitchRow(
		"Status “online”",
		"Desative para não publicar presença online enquanto estiver com o ZapGo aberto.",
		opts.SendOnline, opts.OnSendOnline, false,
	)
	privCard.SetLayout(privCardLayout.QLayout)

	privNote := modal.Hint("Esses ajustes valem apenas para o ZapGo neste computador e não alteram as configurações da sua conta no celular.")
	privNote.SetWordWrap(true)

	privPageLayout := qt.NewQVBoxLayout2()
	privPageLayout.SetContentsMargins(28, 24, 28, 24)
	privPageLayout.SetSpacing(14)
	privPageLayout.AddLayout(pageHeader("Privacidade", "Controle o que seus contatos podem ver enquanto você usa o ZapGo.").QLayout)
	privPageLayout.AddWidget(privCard.QWidget)
	privPageLayout.AddWidget(privNote.QWidget)
	privPageLayout.AddStretch()
	privPage := newScrollPage(privPageLayout)

	// --- Página 1: Aparência ---
	const themeColumns = 3
	themeGrid := qt.NewQGridLayout2()
	themeGrid.SetSpacing(10)
	for col := 0; col < themeColumns; col++ {
		themeGrid.SetColumnStretch(col, 1)
	}

	type themeCardItem struct {
		id    string
		t     theme.Theme
		frame *qt.QFrame
	}
	var themeCards []themeCardItem

	styleThemeCard := func(item themeCardItem, active bool) {
		border := item.t.Border
		width := 1
		if active {
			border = item.t.Accent
			width = 2
		}
		item.frame.SetStyleSheet(fmt.Sprintf(`
			QFrame#themePreviewCard {
				background: qlineargradient(x1:0,y1:0,x2:1,y2:1,stop:0 %s,stop:1 %s);
				border: %dpx solid %s;
				border-radius: 12px;
			}
			QFrame#themePreviewCard:hover {
				border-color: %s;
			}
		`, item.t.Panel, item.t.Window, width, border, item.t.Accent))
	}

	refreshThemeCards = func() {
		for _, item := range themeCards {
			styleThemeCard(item, item.id == activeTheme)
		}
		for _, sw := range toggleSwitches {
			sw.widget.Update()
		}
	}

	makeSwatch := func(hex string) *qt.QLabel {
		dot := qt.NewQLabel3("")
		dot.SetFixedSize2(11, 11)
		dot.SetAttribute(qt.WA_TransparentForMouseEvents)
		dot.SetStyleSheet(fmt.Sprintf(
			"background-color:%s;border-radius:5px;border:1px solid rgba(255,255,255,0.22);",
			hex,
		))
		return dot
	}

	for i, t := range theme.All() {
		frame := qt.NewQFrame2()
		frame.SetObjectName(*qt.NewQAnyStringView3("themePreviewCard"))
		frame.SetAttribute(qt.WA_StyledBackground)
		frame.SetFixedHeight(58)
		frame.SetCursor(handCursor)

		nameLbl := qt.NewQLabel3(t.Name)
		nameLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
		nameLbl.SetStyleSheet(fmt.Sprintf("color:%s;font-size:13px;font-weight:700;background:transparent;border:none;", t.Text))

		kindText := "Escuro"
		if t.Light {
			kindText = "Claro"
		}
		kindLbl := qt.NewQLabel3(kindText)
		kindLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
		kindLbl.SetStyleSheet(fmt.Sprintf("color:%s;font-size:11px;font-weight:500;background:transparent;border:none;", t.Muted))

		swatchRow := qt.NewQHBoxLayout2()
		swatchRow.SetContentsMargins(0, 0, 0, 0)
		swatchRow.SetSpacing(4)
		swatchRow.AddWidget(makeSwatch(t.Accent).QWidget)
		swatchRow.AddWidget(makeSwatch(t.BubbleOutFrom).QWidget)
		swatchRow.AddWidget(makeSwatch(t.BubbleIn).QWidget)

		topRow := qt.NewQHBoxLayout2()
		topRow.SetContentsMargins(0, 0, 0, 0)
		topRow.SetSpacing(6)
		topRow.AddWidget2(nameLbl.QWidget, 1)
		topRow.AddLayout(swatchRow.QLayout)

		cardLayout := qt.NewQVBoxLayout2()
		cardLayout.SetContentsMargins(12, 9, 12, 9)
		cardLayout.SetSpacing(2)
		cardLayout.AddLayout(topRow.QLayout)
		cardLayout.AddWidget(kindLbl.QWidget)
		frame.SetLayout(cardLayout.QLayout)

		item := themeCardItem{id: t.ID, t: t, frame: frame}
		themeCards = append(themeCards, item)
		styleThemeCard(item, t.ID == activeTheme)

		themeID := t.ID
		frame.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
			if event.Button() == qt.LeftButton {
				if activeTheme != themeID {
					activeTheme = themeID
					if opts.OnTheme != nil {
						opts.OnTheme(themeID)
					}
					refreshThemeCards()
					if refreshTrayPreviews != nil {
						refreshTrayPreviews(true)
					}
				}
				return
			}
			super(event)
		})
		themeGrid.AddWidget2(frame.QWidget, i/themeColumns, i%themeColumns)
	}

	// Controle segmentado para Animações (imune a scroll acidental do mouse).
	activeAnim := opts.Animations
	if activeAnim != "reduced" && activeAnim != "off" {
		activeAnim = "full"
	}
	segTrack := qt.NewQFrame2()
	segTrack.SetObjectName(*qt.NewQAnyStringView3("segTrack"))
	segTrack.SetAttribute(qt.WA_StyledBackground)
	segLayout := qt.NewQHBoxLayout2()
	segLayout.SetContentsMargins(4, 4, 4, 4)
	segLayout.SetSpacing(4)

	type segItem struct {
		id  string
		btn *qt.QPushButton
	}
	segOptions := []struct {
		id    string
		label string
	}{
		{"full", "Completas"},
		{"reduced", "Reduzidas"},
		{"off", "Desligadas"},
	}
	var segItems []segItem
	refreshSeg := func() {
		for _, it := range segItems {
			obj := "segBtn"
			if it.id == activeAnim {
				obj = "segBtnActive"
			}
			if it.btn.ObjectName() != obj {
				it.btn.SetObjectName(*qt.NewQAnyStringView3(obj))
				repolish(it.btn.QWidget)
			}
		}
	}
	for _, opt := range segOptions {
		btn := qt.NewQPushButton3(opt.label)
		btn.SetCursor(handCursor)
		btn.SetMinimumHeight(32)
		id := opt.id
		btn.OnClicked(func() {
			if activeAnim == id {
				return
			}
			activeAnim = id
			refreshSeg()
			if opts.OnAnimations != nil {
				opts.OnAnimations(id)
			}
		})
		segItems = append(segItems, segItem{id: id, btn: btn})
		segLayout.AddWidget2(btn.QWidget, 1)
	}
	segTrack.SetLayout(segLayout.QLayout)
	refreshSeg()

	animCard := qt.NewQFrame2()
	animCard.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	animCard.SetAttribute(qt.WA_StyledBackground)
	animLayout := qt.NewQVBoxLayout2()
	animLayout.SetContentsMargins(16, 14, 16, 14)
	animLayout.SetSpacing(8)
	animHint := modal.Hint("“Reduzidas” mantém o app mais contido; “Desligadas” remove todo movimento.")
	animHint.SetWordWrap(true)
	animLayout.AddWidget(modal.Field("Animações").QWidget)
	animLayout.AddWidget(segTrack.QWidget)
	animLayout.AddWidget(animHint.QWidget)
	animCard.SetLayout(animLayout.QLayout)

	// Papel de parede + slider protegido contra scroll acidental.
	wallpaperPath := opts.WallpaperPath
	pathLabel := modal.Hint("")
	pathLabel.SetWordWrap(true)
	switch {
	case wallpaperPath == "":
		pathLabel.SetText("Nenhuma imagem selecionada — usando o gradiente do tema.")
	default:
		if _, err := os.Stat(wallpaperPath); err != nil {
			pathLabel.SetText("Imagem atual indisponível")
		} else {
			pathLabel.SetText(filepath.Base(wallpaperPath))
		}
	}

	preview := qt.NewQLabel3("")
	preview.SetFixedSize2(210, 118)
	preview.SetAlignment(qt.AlignCenter)
	preview.SetObjectName(*qt.NewQAnyStringView3("wallpaperPreview"))
	updatePreview := func() {
		if wallpaperPath == "" {
			preview.Clear()
			preview.SetText("Gradiente do tema")
			return
		}
		pixmap := avatars.LoadCapped(wallpaperPath, 210, 118)
		if pixmap == nil || pixmap.IsNull() {
			preview.Clear()
			preview.SetText("Imagem indisponível")
			return
		}
		scaled := pixmap.Scaled3(210, 118, qt.KeepAspectRatioByExpanding, qt.SmoothTransformation)
		preview.SetPixmap(scaled)
	}
	updatePreview()

	choose := modal.Secondary("Escolher imagem…")
	choose.OnClicked(func() {
		path := qt.QFileDialog_GetOpenFileName4(
			dialog.QWidget, "Escolher papel de parede", "",
			"Imagens (*.jpg *.jpeg *.png *.webp *.bmp)",
		)
		if path == "" {
			return
		}
		wallpaperPath = path
		pathLabel.SetText(filepath.Base(path))
		anim.Crossfade(preview.QWidget, 140, updatePreview)
		if opts.OnWallpaper != nil {
			opts.OnWallpaper(path)
		}
	})

	remove := modal.Secondary("Remover")
	remove.OnClicked(func() {
		wallpaperPath = ""
		pathLabel.SetText("Nenhuma imagem selecionada — usando o gradiente do tema.")
		anim.Crossfade(preview.QWidget, 140, updatePreview)
		if opts.OnWallpaper != nil {
			opts.OnWallpaper("")
		}
	})

	overlayValueBadge := qt.NewQLabel3(fmt.Sprintf("%d%%", opts.Overlay))
	overlayValueBadge.SetObjectName(*qt.NewQAnyStringView3("overlayBadge"))

	overlayHeader := qt.NewQHBoxLayout2()
	overlayHeader.SetContentsMargins(0, 0, 0, 0)
	overlayHeader.AddWidget(modal.Field("Escurecimento do fundo").QWidget)
	overlayHeader.AddStretch()
	overlayHeader.AddWidget(overlayValueBadge.QWidget)

	overlay := qt.NewQSlider3(qt.Horizontal)
	overlay.SetRange(0, 80)
	overlay.SetValue(opts.Overlay)
	overlay.SetFocusPolicy(qt.StrongFocus)
	overlay.SetCursor(handCursor)
	// Ignora roda do mouse para que rolar a página nunca altere o slider por engano.
	overlay.OnWheelEvent(func(super func(event *qt.QWheelEvent), event *qt.QWheelEvent) {
		event.Ignore()
	})
	overlay.OnValueChanged(func(value int) {
		overlayValueBadge.SetText(fmt.Sprintf("%d%%", value))
		if opts.OnOverlay != nil {
			opts.OnOverlay(value)
		}
	})

	previewRow := qt.NewQHBoxLayout2()
	previewRow.SetSpacing(14)
	previewRow.AddWidget3(preview.QWidget, 0, qt.AlignTop)
	actions := qt.NewQVBoxLayout2()
	actions.SetSpacing(8)
	actions.AddWidget(pathLabel.QWidget)
	actions.AddWidget(choose.QWidget)
	actions.AddWidget(remove.QWidget)
	actions.AddStretch()
	previewRow.AddLayout2(actions.QLayout, 1)

	wallpaperCard := qt.NewQFrame2()
	wallpaperCard.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	wallpaperCard.SetAttribute(qt.WA_StyledBackground)
	wallpaperLayout := qt.NewQVBoxLayout2()
	wallpaperLayout.SetContentsMargins(16, 14, 16, 16)
	wallpaperLayout.SetSpacing(10)
	wallpaperLayout.AddLayout(previewRow.QLayout)
	wallpaperLayout.AddWidget(modal.Divider().QWidget)
	wallpaperLayout.AddLayout(overlayHeader.QLayout)
	wallpaperLayout.AddWidget(overlay.QWidget)
	wallpaperCard.SetLayout(wallpaperLayout.QLayout)

	themesPageLayout := qt.NewQVBoxLayout2()
	themesPageLayout.SetContentsMargins(28, 24, 28, 24)
	themesPageLayout.SetSpacing(14)
	themesPageLayout.AddLayout(pageHeader("Temas", "Escolha a paleta de cores da interface e das bolhas.").QLayout)
	themesPageLayout.AddLayout(themeGrid.QLayout)
	themesPageLayout.AddStretch()
	themesPage := newScrollPage(themesPageLayout)

	wallPageLayout := qt.NewQVBoxLayout2()
	wallPageLayout.SetContentsMargins(28, 24, 28, 24)
	wallPageLayout.SetSpacing(14)
	wallPageLayout.AddLayout(pageHeader("Fundo e movimento", "Personalize o papel de parede das conversas e o nível de animações.").QLayout)
	wallPageLayout.AddWidget(modal.Section("PAPEL DE PAREDE").QWidget)
	wallPageLayout.AddWidget(wallpaperCard.QWidget)
	wallPageLayout.AddSpacing(4)
	wallPageLayout.AddWidget(modal.Section("MOVIMENTO").QWidget)
	wallPageLayout.AddWidget(animCard.QWidget)
	wallPageLayout.AddStretch()
	wallPage := newScrollPage(wallPageLayout)

	// --- Página 2: Bandeja ---
	activeTray := opts.TrayIconID
	if activeTray == "" {
		activeTray = "padrao"
	}
	trayPath := opts.TrayCustomPath

	trayGrid := qt.NewQGridLayout2()
	trayGrid.SetSpacing(10)
	for col := 0; col < 4; col++ {
		trayGrid.SetColumnStretch(col, 1)
	}

	iconSize := qt.NewQSize2(36, 36)
	defer iconSize.Delete()

	tInit := theme.ByID(activeTheme)
	trayCards := map[string]*qt.QToolButton{}
	for i, opt := range icons.TrayOptions() {
		card := qt.NewQToolButton2()
		card.SetText(opt.Name)
		card.SetToolTip(opt.Name)
		card.SetToolButtonStyle(qt.ToolButtonTextUnderIcon)
		card.SetIconSize(iconSize)
		card.SetIcon(icons.TrayPreview(opt.ID, tInit.Accent, tInit.Accent2, 36))
		card.SetMinimumHeight(88)
		card.SetSizePolicy2(qt.QSizePolicy__Expanding, qt.QSizePolicy__Fixed)
		card.SetCursor(handCursor)
		id := opt.ID
		card.OnClicked(func() {
			activeTray = id
			if opts.OnTrayIcon != nil {
				opts.OnTrayIcon(id)
			}
			refreshTrayPreviews(false)
		})
		trayCards[id] = card
		trayGrid.AddWidget2(card.QWidget, i/4, i%4)
	}

	trayPathLabel := modal.Hint("")
	trayPathLabel.SetWordWrap(true)
	customBtn := modal.Secondary("Escolher imagem personalizada…")

	updateTrayPathLabel := func() {
		switch {
		case activeTray == "custom" && trayPath != "":
			trayPathLabel.SetText("Em uso: " + filepath.Base(trayPath))
		case trayPath != "":
			trayPathLabel.SetText("Imagem personalizada disponível: " + filepath.Base(trayPath))
		default:
			trayPathLabel.SetText("Nenhuma imagem personalizada escolhida.")
		}
	}

	refreshTrayPreviews = func(themeChanged bool) {
		t := theme.ByID(activeTheme)
		for id, card := range trayCards {
			if themeChanged && id == "bolha" {
				card.SetIcon(icons.TrayPreview(id, t.Accent, t.Accent2, 36))
			}
			obj := "trayCard"
			if id == activeTray {
				obj = "trayCardActive"
			}
			if card.ObjectName() != obj {
				card.SetObjectName(*qt.NewQAnyStringView3(obj))
				repolish(card.QWidget)
			}
		}

		if activeTray == "custom" {
			customBtn.SetText("Imagem personalizada em uso")
			customBtn.SetObjectName(*qt.NewQAnyStringView3(""))
			repolish(customBtn.QWidget)
		} else {
			customBtn.SetText("Escolher imagem personalizada…")
			customBtn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
			repolish(customBtn.QWidget)
		}
		updateTrayPathLabel()
	}

	customBtn.OnClicked(func() {
		path := qt.QFileDialog_GetOpenFileName4(
			dialog.QWidget, "Escolher ícone da bandeja", "",
			"Imagens (*.png *.jpg *.jpeg *.webp *.bmp)",
		)
		if path == "" {
			return
		}
		testIcon := icons.IconFromFile(path)
		if testIcon == nil {
			modal.Warn(dialog.QWidget, "Ícone da bandeja", "Não foi possível carregar essa imagem. Escolha um arquivo PNG, JPG ou WebP válido.")
			return
		}
		testIcon.Delete()
		trayPath = path
		activeTray = "custom"
		if opts.OnTrayCustom != nil {
			opts.OnTrayCustom(path)
		}
		refreshTrayPreviews(false)
	})
	refreshTrayPreviews(false)

	customCard := qt.NewQFrame2()
	customCard.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	customCard.SetAttribute(qt.WA_StyledBackground)
	customLayout := qt.NewQVBoxLayout2()
	customLayout.SetContentsMargins(16, 14, 16, 14)
	customLayout.SetSpacing(8)
	customLayout.AddWidget(modal.Field("Ícone personalizado").QWidget)
	customLayout.AddWidget(trayPathLabel.QWidget)
	customLayout.AddWidget3(customBtn.QWidget, 0, qt.AlignLeft)
	customCard.SetLayout(customLayout.QLayout)

	trayPageLayout := qt.NewQVBoxLayout2()
	trayPageLayout.SetContentsMargins(28, 24, 28, 24)
	trayPageLayout.SetSpacing(14)
	trayPageLayout.AddLayout(pageHeader("Ícone da bandeja", "Escolha o ícone exibido na bandeja do sistema e nas notificações.").QLayout)
	trayPageLayout.AddLayout(trayGrid.QLayout)
	trayPageLayout.AddWidget(customCard.QWidget)
	trayPageLayout.AddStretch()
	trayPage := newScrollPage(trayPageLayout)

	// --- Página 3: Dispositivo ---
	deviceName := opts.DeviceName
	if deviceName == "" {
		deviceName = "ZapGo"
	}
	deviceInput := qt.NewQLineEdit2()
	deviceInput.SetText(deviceName)
	deviceInput.SetPlaceholderText("ZapGo")
	deviceInput.SetMaxLength(40)
	deviceInput.OnEditingFinished(func() {
		value := strings.TrimSpace(deviceInput.Text())
		if value == "" {
			value = "ZapGo"
			deviceInput.SetText(value)
		}
		if opts.OnDeviceName != nil {
			opts.OnDeviceName(value)
		}
	})

	deviceHint := modal.Hint("Aparece em “Dispositivos conectados” no celular ao vincular. Mudar o nome de um aparelho já vinculado exige parear novamente.")
	deviceHint.SetWordWrap(true)

	deviceCard := qt.NewQFrame2()
	deviceCard.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	deviceCard.SetAttribute(qt.WA_StyledBackground)
	deviceCardLayout := qt.NewQVBoxLayout2()
	deviceCardLayout.SetContentsMargins(16, 14, 16, 16)
	deviceCardLayout.SetSpacing(8)
	deviceCardLayout.AddWidget(modal.Field("Nome do dispositivo").QWidget)
	deviceCardLayout.AddWidget(deviceInput.QWidget)
	deviceCardLayout.AddWidget(deviceHint.QWidget)
	deviceCard.SetLayout(deviceCardLayout.QLayout)

	devicePageLayout := qt.NewQVBoxLayout2()
	devicePageLayout.SetContentsMargins(28, 24, 28, 24)
	devicePageLayout.SetSpacing(14)
	devicePageLayout.AddLayout(pageHeader("Dispositivo", "Identificação deste computador na sua conta do WhatsApp.").QLayout)
	devicePageLayout.AddWidget(deviceCard.QWidget)
	devicePageLayout.AddStretch()
	devicePage := newScrollPage(devicePageLayout)

	// --- Stack + Barra lateral de navegação ---
	stack := qt.NewQStackedWidget2()
	stack.AddWidget(themesPage.QWidget)
	stack.AddWidget(wallPage.QWidget)
	stack.AddWidget(privPage.QWidget)
	stack.AddWidget(trayPage.QWidget)
	stack.AddWidget(devicePage.QWidget)

	nav := qt.NewQFrame2()
	nav.SetObjectName(*qt.NewQAnyStringView3("settingsNav"))
	nav.SetAttribute(qt.WA_StyledBackground)
	nav.SetFixedWidth(196)

	navLayout := qt.NewQVBoxLayout2()
	navLayout.SetContentsMargins(14, 20, 14, 16)
	navLayout.SetSpacing(4)

	navTitle := modal.Heading("Configurações")
	navTitle.SetContentsMargins(10, 0, 0, 10)
	navLayout.AddWidget(navTitle.QWidget)

	navLabels := []string{"Temas", "Fundo e movimento", "Privacidade", "Bandeja", "Dispositivo"}
	navBtns := make([]*qt.QPushButton, len(navLabels))

	selectTab := func(idx int) {
		if idx < 0 || idx >= len(navBtns) {
			idx = 0
		}
		stack.SetCurrentIndex(idx)
		for i, btn := range navBtns {
			obj := "settingsNavBtn"
			if i == idx {
				obj = "settingsNavBtnActive"
			}
			if btn.ObjectName() != obj {
				btn.SetObjectName(*qt.NewQAnyStringView3(obj))
				repolish(btn.QWidget)
			}
		}
	}

	for i, label := range navLabels {
		btn := qt.NewQPushButton3(label)
		btn.SetCursor(handCursor)
		btn.SetMinimumHeight(36)
		idx := i
		btn.OnClicked(func() { selectTab(idx) })
		navBtns[i] = btn
		navLayout.AddWidget(btn.QWidget)
	}

	navLayout.AddStretch()
	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { dialog.Accept() })
	navLayout.AddWidget(closeBtn.QWidget)
	nav.SetLayout(navLayout.QLayout)

	initialTab := 0
	if raw := os.Getenv("ZAPGO_PREVIEW_SETTINGS_TAB"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			initialTab = parsed
		}
	}
	selectTab(initialTab)

	rootLayout := qt.NewQHBoxLayout2()
	rootLayout.SetContentsMargins(0, 0, 0, 0)
	rootLayout.SetSpacing(0)
	rootLayout.AddWidget(nav.QWidget)
	rootLayout.AddWidget2(stack.QWidget, 1)
	dialog.SetLayout(rootLayout.QLayout)

	dialog.Exec()
}
