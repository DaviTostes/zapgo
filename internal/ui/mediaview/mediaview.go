// Package mediaview abre imagens, vídeos e documentos em janelas próprias.
package mediaview

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/modal"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/multimedia"
)

func maxViewerBounds() (int, int) {
	maxW, maxH := 1100, 760
	if screen := qt.QGuiApplication_PrimaryScreen(); screen != nil {
		avail := screen.AvailableGeometry()
		w, h := avail.Width(), avail.Height()
		if w > 0 && h > 0 {
			maxW = min(maxW, max(480, w-140))
			maxH = min(maxH, max(360, h-180))
		}
	}
	return maxW, maxH
}

// CopyImage copia uma imagem em resolução completa (respeitando orientação EXIF)
// para a área de transferência do sistema.
func CopyImage(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("arquivo de imagem indisponível")
	}
	clipboard := qt.QGuiApplication_Clipboard()
	if clipboard == nil {
		return errors.New("área de transferência indisponível")
	}

	reader := qt.NewQImageReader3(path)
	defer reader.Delete()
	reader.SetAutoTransform(true)
	img := reader.Read()
	if img == nil || img.IsNull() {
		return errors.New("não foi possível carregar a imagem")
	}
	clipboard.SetImage(img)
	return nil
}

// DefaultSaveDir retorna a pasta padrão de salvamento (~/Downloads ou ~).
func DefaultSaveDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	downloads := filepath.Join(home, "Downloads")
	if info, err := os.Stat(downloads); err == nil && info.IsDir() {
		return downloads
	}
	return home
}

// SaveAs abre um diálogo para o usuário escolher onde salvar uma mídia local.
// Retorna (true, nil) se o arquivo foi salvo, (false, nil) se o usuário cancelou.
func SaveAs(parent *qt.QWidget, srcPath, suggestedName string) (bool, error) {
	if strings.TrimSpace(srcPath) == "" {
		return false, errors.New("arquivo indisponível")
	}
	name := sanitizeFilename(suggestedName)
	if name == "" {
		name = filepath.Base(srcPath)
	}
	if filepath.Ext(name) == "" {
		if ext := filepath.Ext(srcPath); ext != "" {
			name += ext
		}
	}

	defaultPath := name
	if dir := DefaultSaveDir(); dir != "" {
		defaultPath = filepath.Join(dir, name)
	}

	dest := qt.QFileDialog_GetSaveFileName4(parent, "Salvar como", defaultPath, "Todos os arquivos (*)")
	if strings.TrimSpace(dest) == "" {
		return false, nil
	}

	if err := copyFile(srcPath, dest); err != nil {
		return false, err
	}
	return true, nil
}

func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = filepath.Base(name)
	if name == "." || name == "/" || name == ".." {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if r == 0 || r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, name)
}

func copyFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("abrir origem: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		return fmt.Errorf("criar arquivo: %w", err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(dstPath)
		return fmt.Errorf("salvar arquivo: %w", err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(dstPath)
		return fmt.Errorf("finalizar arquivo: %w", err)
	}
	return nil
}

// ShowImage abre uma imagem (estática ou animada) em um diálogo modal.
func ShowImage(parent *qt.QWidget, path, title string) {
	maxW, maxH := maxViewerBounds()

	dialog := qt.NewQDialog(parent)
	defer dialog.DeleteLater()
	dialog.SetWindowTitle(title)

	imageLabel := qt.NewQLabel3("")
	imageLabel.SetAlignment(qt.AlignCenter)

	movie := qt.NewQMovie8(path, nil, dialog.QObject)
	isAnimated := movie.IsValid() && movie.FrameCount() > 1

	var dispW, dispH int
	if isAnimated {
		w, h := avatars.Size(path)
		if w <= 0 || h <= 0 {
			w, h = 480, 480
		}
		scale := math.Min(1.0, math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h)))
		dispW = max(1, int(math.Round(float64(w)*scale)))
		dispH = max(1, int(math.Round(float64(h)*scale)))

		movie.SetCacheMode(qt.QMovie__CacheNone)
		qsz := qt.NewQSize2(dispW, dispH)
		movie.SetScaledSize(qsz)
		qsz.Delete()
		imageLabel.SetMovie(movie)
		movie.Start()
		defer movie.Stop()
	} else {
		scaled := avatars.LoadCapped(path, maxW, maxH)
		if scaled == nil || scaled.IsNull() {
			return
		}
		dispW, dispH = scaled.Width(), scaled.Height()
		imageLabel.SetPixmap(scaled)
	}

	dialog.Resize(max(520, dispW+64), max(360, dispH+128))

	stage := qt.NewQFrame2()
	stage.SetObjectName(*qt.NewQAnyStringView3("mediaStage"))
	stageLayout := qt.NewQVBoxLayout2()
	stageLayout.SetContentsMargins(12, 12, 12, 12)
	stageLayout.AddWidget(imageLabel.QWidget)
	stage.SetLayout(stageLayout.QLayout)

	const defaultHint = "Ctrl+C copia · Ctrl+S salva · Esc fecha"
	hint := modal.Hint(defaultHint)
	hintReset := qt.NewQTimer2(dialog.QObject)
	hintReset.SetSingleShot(true)
	hintReset.OnTimeout(func() { hint.SetText(defaultHint) })

	flashHint := func(msg string) {
		hint.SetText(msg)
		hintReset.Start(2200)
	}

	doCopy := func() {
		if err := CopyImage(path); err != nil {
			flashHint("Falha ao copiar: " + err.Error())
			return
		}
		flashHint("Imagem copiada para a área de transferência!")
	}
	doSave := func() {
		saved, err := SaveAs(dialog.QWidget, path, filepath.Base(path))
		if err != nil {
			flashHint("Falha ao salvar: " + err.Error())
			return
		}
		if saved {
			flashHint("Imagem salva!")
		}
	}

	imageLabel.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		menu := qt.NewQMenu(dialog.QWidget)
		defer menu.DeleteLater()
		menu.AddActionWithText("Copiar imagem").OnTriggered(doCopy)
		menu.AddActionWithText("Salvar como…").OnTriggered(doSave)
		menu.AddSeparator()
		menu.AddActionWithText("Abrir no visualizador do sistema").OnTriggered(func() {
			if err := OpenDocument(path); err != nil {
				flashHint(err.Error())
			}
		})
		menu.ExecWithPos(qt.QCursor_Pos())
	})

	copySeq := qt.NewQKeySequence2("Ctrl+C")
	copyShortcut := qt.NewQShortcut2(copySeq, dialog.QObject)
	copySeq.Delete()
	copyShortcut.OnActivated(doCopy)

	saveSeq := qt.NewQKeySequence2("Ctrl+S")
	saveShortcut := qt.NewQShortcut2(saveSeq, dialog.QObject)
	saveSeq.Delete()
	saveShortcut.OnActivated(doSave)

	copyBtn := modal.Secondary("Copiar imagem")
	copyBtn.OnClicked(doCopy)
	saveBtn := modal.Secondary("Salvar como…")
	saveBtn.OnClicked(doSave)
	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { dialog.Accept() })

	footer := qt.NewQHBoxLayout2()
	footer.SetSpacing(8)
	footer.AddWidget(hint.QWidget)
	footer.AddStretch()
	footer.AddWidget(copyBtn.QWidget)
	footer.AddWidget(saveBtn.QWidget)
	footer.AddWidget(closeBtn.QWidget)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(16, 16, 16, 16)
	layout.SetSpacing(10)
	layout.AddWidget2(stage.QWidget, 1)
	layout.AddLayout(footer.QLayout)
	dialog.SetLayout(layout.QLayout)

	anim.FadeIn(imageLabel.QWidget, 0, 220)
	dialog.Exec()
}

// ShowVideo abre um player de vídeo modal.
func ShowVideo(parent *qt.QWidget, path, title string) {
	maxW, maxH := maxViewerBounds()

	dialog := qt.NewQDialog(parent)
	defer dialog.DeleteLater()
	dialog.SetWindowTitle(title)
	dialog.Resize(min(960, maxW+40), min(640, maxH+100))

	video := multimedia.NewQVideoWidget2()
	video.SetAspectRatioMode(qt.KeepAspectRatio)

	stage := qt.NewQFrame2()
	stage.SetObjectName(*qt.NewQAnyStringView3("mediaStage"))
	stageLayout := qt.NewQVBoxLayout2()
	stageLayout.SetContentsMargins(0, 0, 0, 0)
	stageLayout.AddWidget(video.QWidget)
	stage.SetLayout(stageLayout.QLayout)

	player := multimedia.NewQMediaPlayer2(dialog.QObject)
	audio := multimedia.NewQAudioOutput3(dialog.QObject)
	player.SetAudioOutput(audio)
	player.SetVideoOutput(video.QObject)
	player.SetSource(qt.QUrl_FromLocalFile(path))

	togglePlay := func() {
		if player.PlaybackState() == multimedia.QMediaPlayer__PlayingState {
			player.Pause()
		} else {
			player.Play()
		}
	}

	playBtn := modal.Primary("Pausar")
	playBtn.SetFixedWidth(116)
	playBtn.OnClicked(togglePlay)

	slider := qt.NewQSlider3(qt.Horizontal)
	slider.SetRange(0, 1000)
	slider.OnSliderMoved(func(position int) {
		player.SetPosition(int64(position))
	})
	slider.OnSliderReleased(func() {
		player.SetPosition(int64(slider.Value()))
	})

	timeLabel := modal.Hint("0:00 / 0:00")
	timeLabel.SetMinimumWidth(104)
	timeLabel.SetAlignment(qt.AlignRight | qt.AlignVCenter)

	const defaultHint = "Espaço pausa · Ctrl+S salva · Esc fecha"
	statusLabel := modal.Hint(defaultHint)
	statusReset := qt.NewQTimer2(dialog.QObject)
	statusReset.SetSingleShot(true)
	statusReset.OnTimeout(func() { statusLabel.SetText(defaultHint) })

	doSave := func() {
		saved, err := SaveAs(dialog.QWidget, path, filepath.Base(path))
		if err != nil {
			statusLabel.SetText("Falha ao salvar: " + err.Error())
			statusReset.Start(2500)
			return
		}
		if saved {
			statusLabel.SetText("Vídeo salvo!")
			statusReset.Start(2200)
		}
	}

	spaceSeq := qt.NewQKeySequence2("Space")
	spaceShortcut := qt.NewQShortcut2(spaceSeq, dialog.QObject)
	spaceSeq.Delete()
	spaceShortcut.OnActivated(togglePlay)

	saveSeq := qt.NewQKeySequence2("Ctrl+S")
	saveShortcut := qt.NewQShortcut2(saveSeq, dialog.QObject)
	saveSeq.Delete()
	saveShortcut.OnActivated(doSave)

	saveBtn := modal.Secondary("Salvar como…")
	saveBtn.OnClicked(doSave)
	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { dialog.Accept() })

	player.OnErrorOccurred(func(_ multimedia.QMediaPlayer__Error, errStr string) {
		if errStr == "" {
			errStr = "não foi possível reproduzir o vídeo"
		}
		statusLabel.SetObjectName(*qt.NewQAnyStringView3("error"))
		statusLabel.SetText("Erro ao reproduzir: " + errStr)
	})

	timer := qt.NewQTimer2(dialog.QObject)
	timer.SetInterval(250)
	timer.OnTimeout(func() {
		duration := player.Duration()
		if duration <= 0 {
			duration = 1
		}
		if !slider.IsSliderDown() {
			slider.SetRange(0, int(duration))
			slider.SetValue(int(player.Position()))
		}
		timeLabel.SetText(formatPosition(player.Position(), duration))
	})
	timer.Start(250)

	player.OnPlaybackStateChanged(func(state multimedia.QMediaPlayer__PlaybackState) {
		if state == multimedia.QMediaPlayer__PlayingState {
			playBtn.SetText("Pausar")
		} else {
			playBtn.SetText("Reproduzir")
		}
	})

	controls := qt.NewQHBoxLayout2()
	controls.SetSpacing(10)
	controls.AddWidget(playBtn.QWidget)
	controls.AddWidget2(slider.QWidget, 1)
	controls.AddWidget(timeLabel.QWidget)

	footer := qt.NewQHBoxLayout2()
	footer.SetSpacing(8)
	footer.AddWidget(statusLabel.QWidget)
	footer.AddStretch()
	footer.AddWidget(saveBtn.QWidget)
	footer.AddWidget(closeBtn.QWidget)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(16, 16, 16, 16)
	layout.SetSpacing(10)
	layout.AddWidget2(stage.QWidget, 1)
	layout.AddLayout(controls.QLayout)
	layout.AddLayout(footer.QLayout)
	dialog.SetLayout(layout.QLayout)

	anim.FadeIn(playBtn.QWidget, 0.4, anim.Fast)
	player.Play()
	dialog.Exec()

	timer.Stop()
	player.Stop()
}

// OpenDocument entrega o arquivo ao aplicativo padrão do sistema.
func OpenDocument(path string) error {
	if !qt.QDesktopServices_OpenUrl(qt.QUrl_FromLocalFile(path)) {
		return fmt.Errorf("não foi possível abrir %s", path)
	}
	return nil
}

func formatPosition(position, duration int64) string {
	return fmt.Sprintf("%s / %s", clock(position), clock(duration))
}

func clock(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	total := ms / 1000
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}
