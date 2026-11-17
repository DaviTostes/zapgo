// Package mediaview abre imagens, vídeos e documentos em janelas próprias.
package mediaview

import (
	"fmt"

	"github.com/davitostes/zapgo/internal/ui/modal"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/multimedia"
)

// ShowImage abre uma imagem (estática ou animada) em um diálogo modal.
func ShowImage(parent *qt.QWidget, path, title string) {
	pixmap := qt.NewQPixmap4(path)
	if pixmap.IsNull() {
		return
	}

	scaled := pixmap
	if pixmap.Width() > 1100 || pixmap.Height() > 800 {
		scaled = pixmap.Scaled3(1100, 800, qt.KeepAspectRatio, qt.SmoothTransformation)
	}

	dialog := qt.NewQDialog(parent)
	dialog.SetWindowTitle(title)
	dialog.Resize(scaled.Width()+64, scaled.Height()+120)

	imageLabel := qt.NewQLabel3("")
	imageLabel.SetAlignment(qt.AlignCenter)
	imageLabel.SetMinimumSize2(scaled.Width(), scaled.Height())

	movie := qt.NewQMovie8(path, nil, dialog.QObject)
	if movie.IsValid() && movie.FrameCount() > 1 {
		movie.SetCacheMode(qt.QMovie__CacheNone)
		movie.SetScaledSize(scaled.Size())
		imageLabel.SetMovie(movie)
		movie.Start()
	} else {
		imageLabel.SetPixmap(scaled)
	}

	stage := qt.NewQFrame2()
	stage.SetObjectName(*qt.NewQAnyStringView3("mediaStage"))
	stageLayout := qt.NewQVBoxLayout2()
	stageLayout.SetContentsMargins(12, 12, 12, 12)
	stageLayout.AddWidget(imageLabel.QWidget)
	stage.SetLayout(stageLayout.QLayout)

	hint := modal.Hint("Pressione Esc para fechar")
	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { dialog.Accept() })

	footer := qt.NewQHBoxLayout2()
	footer.SetSpacing(10)
	footer.AddWidget(hint.QWidget)
	footer.AddStretch()
	footer.AddWidget(closeBtn.QWidget)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(16, 16, 16, 16)
	layout.SetSpacing(10)
	layout.AddWidget2(stage.QWidget, 1)
	layout.AddLayout(footer.QLayout)
	dialog.SetLayout(layout.QLayout)

	dialog.Exec()
}

// ShowVideo abre um player de vídeo modal.
func ShowVideo(parent *qt.QWidget, path, title string) {
	dialog := qt.NewQDialog(parent)
	dialog.SetWindowTitle(title)
	dialog.Resize(960, 640)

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

	playBtn := modal.Primary("Pausar")
	playBtn.SetFixedWidth(110)
	playBtn.OnClicked(func() {
		if player.PlaybackState() == multimedia.QMediaPlayer__PlayingState {
			player.Pause()
		} else {
			player.Play()
		}
	})

	slider := qt.NewQSlider3(qt.Horizontal)
	slider.SetRange(0, 1000)
	slider.OnSliderMoved(func(position int) {
		player.SetPosition(int64(position))
	})

	timeLabel := qt.NewQLabel3("0:00 / 0:00")
	timeLabel.SetMinimumWidth(110)
	timeLabel.SetAlignment(qt.AlignRight | qt.AlignVCenter)

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { dialog.Accept() })

	timer := qt.NewQTimer2(dialog.QObject)
	timer.SetInterval(250)
	timer.OnTimeout(func() {
		duration := player.Duration()
		if duration <= 0 {
			duration = 1
		}
		slider.SetRange(0, int(duration))
		slider.SetValue(int(player.Position()))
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
	controls.AddSpacing(6)
	controls.AddWidget(closeBtn.QWidget)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(12, 12, 12, 12)
	layout.SetSpacing(10)
	layout.AddWidget2(stage.QWidget, 1)
	layout.AddLayout(controls.QLayout)
	dialog.SetLayout(layout.QLayout)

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
