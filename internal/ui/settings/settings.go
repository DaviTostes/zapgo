// Package settings implementa o diálogo de aparência do ZapGo.
package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
	OnTheme        func(string)
	OnTrayIcon     func(string)
	OnTrayCustom   func(string)
	OnWallpaper    func(string)
	OnOverlay      func(int)
	OnDeviceName   func(string)
}

// Show abre o diálogo de aparência.
func Show(opts Options) {
	dialog := qt.NewQDialog(opts.Parent)
	dialog.SetWindowTitle("Aparência")
	dialog.SetMinimumWidth(760)
	dialog.Resize(780, 640)

	title := modal.Heading("Aparência")
	subtitle := modal.Hint("Escolha um tema, o ícone da bandeja, o papel de parede e o nome do dispositivo.")

	const themeColumns = 4
	themeGrid := qt.NewQGridLayout2()
	themeGrid.SetSpacing(10)
	for col := 0; col < themeColumns; col++ {
		themeGrid.SetColumnStretch(col, 1)
	}

	activeTheme := opts.ThemeID
	cards := map[string]*qt.QPushButton{}
	var refreshTrayPreviews func()

	var styleCards func()
	styleCards = func() {
		for id, card := range cards {
			t := theme.ByID(id)
			border := t.Border
			width := 1
			if id == activeTheme {
				border = t.Accent
				width = 2
			}
			card.SetStyleSheet(fmt.Sprintf(`
				QPushButton {
					background: qlineargradient(x1:0,y1:0,x2:1,y2:1,stop:0 %s,stop:1 %s);
					color: %s;
					border: %dpx solid %s;
					border-radius: 12px;
					padding: 12px;
					text-align: left;
					font-weight: 600;
				}
				QPushButton:hover { border-color: %s; }
			`, t.Panel, t.Window, t.Text, width, border, t.Accent))
			card.SetText(t.Name)
		}
	}

	for i, t := range theme.All() {
		card := qt.NewQPushButton3(t.Name)
		card.SetFixedHeight(64)
		card.SetToolTip(t.Name)
		themeID := t.ID
		card.OnClicked(func() {
			activeTheme = themeID
			styleCards()
			if refreshTrayPreviews != nil {
				refreshTrayPreviews()
			}
			if opts.OnTheme != nil {
				opts.OnTheme(themeID)
			}
		})
		cards[themeID] = card
		themeGrid.AddWidget2(card.QWidget, i/themeColumns, i%themeColumns)
	}
	styleCards()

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

	trayCards := map[string]*qt.QToolButton{}
	for i, opt := range icons.TrayOptions() {
		card := qt.NewQToolButton2()
		card.SetText(opt.Name)
		card.SetToolTip(opt.Name)
		card.SetToolButtonStyle(qt.ToolButtonTextUnderIcon)
		card.SetIconSize(qt.NewQSize2(36, 36))
		card.SetMinimumHeight(86)
		card.SetSizePolicy2(qt.QSizePolicy__Expanding, qt.QSizePolicy__Fixed)
		card.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		id := opt.ID
		card.OnClicked(func() {
			activeTray = id
			if opts.OnTrayIcon != nil {
				opts.OnTrayIcon(id)
			}
			refreshTrayPreviews()
		})
		trayCards[id] = card
		trayGrid.AddWidget2(card.QWidget, i/4, i%4)
	}

	trayHint := modal.Hint("O ícone aparece na bandeja do sistema e nas notificações. Também é possível usar uma imagem sua.")
	trayHint.SetWordWrap(true)

	trayPathLabel := modal.Hint("")
	trayPathLabel.SetWordWrap(true)

	customBtn := modal.Secondary("Escolher imagem personalizada…")
	customBtn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))

	styleTrayCard := func(card *qt.QToolButton, active bool, t theme.Theme) {
		background := theme.RGBA(t.PanelAlt, 0.55)
		border := t.Border
		width := 1
		if active {
			background = theme.RGBA(t.Accent, 0.14)
			border = t.Accent
			width = 2
		}
		card.SetStyleSheet(fmt.Sprintf(`
			QToolButton {
				background-color: %s;
				color: %s;
				border: %dpx solid %s;
				border-radius: 12px;
				padding: 8px 4px 6px 4px;
				font-size: 11px;
				font-weight: 600;
			}
			QToolButton:hover {
				background-color: %s;
				border-color: %s;
			}
		`, background, t.Text, width, border, theme.RGBA(t.Accent, 0.10), t.Accent))
	}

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

	refreshTrayPreviews = func() {
		t := theme.ByID(activeTheme)
		for id, card := range trayCards {
			card.SetIcon(icons.TrayIcon(id, t.Accent, t.Accent2))
			styleTrayCard(card, id == activeTray, t)
		}

		if activeTray == "custom" {
			customBtn.SetText("Imagem personalizada em uso")
			customBtn.SetStyleSheet(fmt.Sprintf(`
				QPushButton {
					background-color: %s;
					color: %s;
					border: 2px solid %s;
					border-radius: %dpx;
					padding: 9px 18px;
					font-weight: 600;
				}
				QPushButton:hover { background-color: %s; }
			`, theme.RGBA(t.Accent, 0.16), t.Text, t.Accent, t.Radius, theme.RGBA(t.Accent, 0.24)))
		} else {
			customBtn.SetText("Escolher imagem personalizada…")
			customBtn.SetStyleSheet("")
		}
		updateTrayPathLabel()
	}

	customBtn.OnClicked(func() {
		path := qt.QFileDialog_GetOpenFileName4(
			dialog.QWidget, "Escolher ícone da bandeja", "",
			"Imagens (*.png *.jpg *.jpeg *.webp *.bmp *.svg)",
		)
		if path == "" {
			return
		}
		trayPath = path
		activeTray = "custom"
		if opts.OnTrayCustom != nil {
			opts.OnTrayCustom(path)
		}
		refreshTrayPreviews()
	})
	refreshTrayPreviews()

	wallpaperPath := opts.WallpaperPath
	pathLabel := modal.Hint("")
	pathLabel.SetWordWrap(true)
	if wallpaperPath == "" {
		pathLabel.SetText("Nenhuma imagem selecionada — usando o gradiente do tema.")
	}

	preview := qt.NewQLabel3("")
	preview.SetFixedSize2(220, 124)
	preview.SetAlignment(qt.AlignCenter)
	updatePreview := func() {
		if wallpaperPath == "" {
			preview.Clear()
			preview.SetText("Gradiente do tema")
			preview.SetObjectName(*qt.NewQAnyStringView3("hint"))
			return
		}
		pixmap := qt.NewQPixmap4(wallpaperPath)
		if pixmap.IsNull() {
			preview.Clear()
			preview.SetText("Imagem indisponível")
			return
		}
		scaled := pixmap.Scaled3(220, 124, qt.KeepAspectRatioByExpanding, qt.SmoothTransformation)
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
		updatePreview()
		if opts.OnWallpaper != nil {
			opts.OnWallpaper(path)
		}
	})

	remove := modal.Secondary("Remover")
	remove.OnClicked(func() {
		wallpaperPath = ""
		pathLabel.SetText("Nenhuma imagem selecionada — usando o gradiente do tema.")
		updatePreview()
		if opts.OnWallpaper != nil {
			opts.OnWallpaper("")
		}
	})

	overlayLabel := modal.Field(fmt.Sprintf("Escurecimento: %d%%", opts.Overlay))
	overlay := qt.NewQSlider3(qt.Horizontal)
	overlay.SetRange(0, 80)
	overlay.SetValue(opts.Overlay)
	overlay.OnValueChanged(func(value int) {
		overlayLabel.SetText(fmt.Sprintf("Escurecimento: %d%%", value))
		if opts.OnOverlay != nil {
			opts.OnOverlay(value)
		}
	})

	previewRow := qt.NewQHBoxLayout2()
	previewRow.SetSpacing(14)
	previewRow.AddWidget3(preview.QWidget, 0, qt.AlignTop)
	actions := qt.NewQVBoxLayout2()
	actions.SetSpacing(8)
	actions.AddWidget(choose.QWidget)
	actions.AddWidget(remove.QWidget)
	actions.AddStretch()
	previewRow.AddLayout2(actions.QLayout, 1)

	wallpaperCard := qt.NewQFrame2()
	wallpaperCard.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	wallpaperLayout := qt.NewQVBoxLayout2()
	wallpaperLayout.SetContentsMargins(16, 14, 16, 16)
	wallpaperLayout.SetSpacing(10)
	wallpaperLayout.AddWidget(pathLabel.QWidget)
	wallpaperLayout.AddLayout(previewRow.QLayout)
	wallpaperLayout.AddWidget(overlayLabel.QWidget)
	wallpaperLayout.AddWidget(overlay.QWidget)
	wallpaperCard.SetLayout(wallpaperLayout.QLayout)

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

	deviceHint := modal.Hint("Aparece em “Dispositivos conectados” no celular ao vincular. Mudar o nome de um aparelho já vinculado exige parear de novo.")
	deviceHint.SetWordWrap(true)

	content := qt.NewQVBoxLayout2()
	content.SetContentsMargins(0, 0, 4, 0)
	content.SetSpacing(12)
	content.AddWidget(modal.Section("Tema").QWidget)
	content.AddLayout(themeGrid.QLayout)
	content.AddSpacing(4)
	content.AddWidget(modal.Section("Ícone da bandeja").QWidget)
	content.AddLayout(trayGrid.QLayout)
	content.AddWidget(trayHint.QWidget)
	content.AddWidget(customBtn.QWidget)
	content.AddWidget(trayPathLabel.QWidget)
	content.AddSpacing(4)
	content.AddWidget(modal.Section("Papel de parede").QWidget)
	content.AddWidget(wallpaperCard.QWidget)
	content.AddSpacing(4)
	content.AddWidget(modal.Section("Dispositivo").QWidget)
	content.AddWidget(modal.Field("Nome do dispositivo").QWidget)
	content.AddWidget(deviceInput.QWidget)
	content.AddWidget(deviceHint.QWidget)
	content.AddStretch()

	scrollBody := qt.NewQWidget2()
	scrollBody.SetLayout(content.QLayout)
	scroll := qt.NewQScrollArea2()
	scroll.SetWidgetResizable(true)
	scroll.SetFrameShape(qt.QFrame__NoFrame)
	scroll.SetHorizontalScrollBarPolicy(qt.ScrollBarAlwaysOff)
	scroll.SetWidget(scrollBody)
	scroll.SetStyleSheet("QScrollArea{background:transparent;border:none;}")

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { dialog.Accept() })

	bottom := qt.NewQHBoxLayout2()
	bottom.AddStretch()
	bottom.AddWidget(closeBtn.QWidget)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(22, 20, 22, 18)
	layout.SetSpacing(12)
	layout.AddWidget(title.QWidget)
	layout.AddWidget(subtitle.QWidget)
	layout.AddWidget2(scroll.QWidget, 1)
	layout.AddWidget(modal.Divider().QWidget)
	layout.AddLayout(bottom.QLayout)
	dialog.SetLayout(layout.QLayout)

	if _, err := os.Stat(wallpaperPath); wallpaperPath != "" && err != nil {
		pathLabel.SetText("Imagem atual indisponível")
	}

	dialog.Exec()
}
