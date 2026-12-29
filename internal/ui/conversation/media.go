package conversation

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/mediaview"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
	"github.com/mappu/miqt/qt6/multimedia"
)

// animatedMedia controla um QMovie de figurinha/GIF para que ele só consuma
// CPU enquanto estiver visível na conversa.
type animatedMedia struct {
	label *qt.QLabel
	movie *qt.QMovie
}

func (s *Screen) buildMedia(b *bubble) *qt.QWidget {
	if b.message.Revoked {
		return nil
	}
	switch b.message.Kind {
	case "image", "sticker", "video", "voice", "audio", "document":
	default:
		return nil
	}

	area := qt.NewQWidget2()
	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetSpacing(4)
	area.SetLayout(layout.QLayout)

	media := b.media
	downloaded := media.Downloaded && media.Path != ""

	if b.message.ViewOnce {
		label := "Abrir mídia de visualização única"
		if media.Downloaded {
			label = "Abrir mídia (visualização única)"
		}
		btn := qt.NewQPushButton3(label)
		btn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
		btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		btn.OnClicked(func() {
			if downloaded {
				s.openMedia(b)
				return
			}
			s.downloadMedia(b, true, false)
		})
		layout.AddWidget(btn.QWidget)
		return area
	}

	switch b.message.Kind {
	case "image", "sticker":
		maxW, maxH := 320, 440
		isSticker := b.message.Kind == "sticker"
		if isSticker {
			maxW, maxH = 170, 170
		}
		showPath := ""
		if downloaded {
			showPath = media.Path
		} else if media.ThumbPath != "" {
			showPath = media.ThumbPath
		}
		if showPath != "" {
			title := "Imagem"
			if isSticker {
				title = "Figurinha"
			}
			if w := s.mediaPreviewWidget(b, showPath, maxW, maxH, isSticker, func() {
				if downloaded {
					mediaview.ShowImage(s.root, media.Path, title)
					return
				}
				s.downloadMedia(b, true, false)
			}, func() {
				s.showMessageMenu(b)
			}, func(label *qt.QLabel, movie *qt.QMovie) {
				b.movies = append(b.movies, &animatedMedia{label: label, movie: movie})
			}); w != nil {
				layout.AddWidget(w)
				if !s.silentLoad {
					anim.FadeIn(w, 0, anim.Base)
				}
			}
		}
		if !downloaded {
			if !b.downloadTried {
				b.downloadTried = true
				s.mgr.EnsureMedia(b.message.ID)
			} else {
				btn := qt.NewQPushButton3(downloadLabel(media, b.message.Kind))
				btn.SetObjectName(*qt.NewQAnyStringView3("secondary"))
				btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
				btn.OnClicked(func() { s.downloadMedia(b, true, false) })
				layout.AddWidget(btn.QWidget)
			}
		}

	case "video":
		if downloaded && media.Path != "" && !strings.HasSuffix(media.ThumbPath, "_hd.jpg") && !b.videoThumbTried {
			b.videoThumbTried = true
			s.mgr.EnsureVideoThumb(b.message.ID)
		}
		card, cardW := s.buildVideoCard(b, media, downloaded)
		b.videoCardW = cardW
		layout.AddWidget(card)
		if !s.silentLoad {
			anim.FadeIn(card, 0, anim.Base)
		}

	case "voice", "audio":
		t := theme.Current()
		playedHex := t.Accent
		restHex := t.Muted
		if b.message.FromMe {
			playedHex = t.BubbleOutText
			restHex = t.BubbleOutText
		}

		row := qt.NewQWidget2()
		rowLayout := qt.NewQHBoxLayout2()
		rowLayout.SetContentsMargins(0, 0, 0, 0)
		rowLayout.SetSpacing(8)

		play := qt.NewQToolButton2()
		play.SetObjectName(*qt.NewQAnyStringView3("audioBtn"))
		play.SetIconSize(qt.NewQSize2(18, 18))
		play.SetFixedSize2(36, 36)
		play.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		audioColor := t.BubbleInText
		if b.message.FromMe {
			audioColor = t.BubbleOutText
		}
		if downloaded && s.activeAudio == b && s.player != nil && s.player.PlaybackState() == multimedia.QMediaPlayer__PlayingState {
			play.SetIcon(icons.AssetColored("pause", audioColor, 18))
			play.SetToolTip("Pausar")
		} else {
			play.SetIcon(icons.AssetColored("play", audioColor, 18))
			play.SetToolTip("Reproduzir")
		}
		play.OnClicked(func() {
			if downloaded {
				s.playAudio(b)
				return
			}
			s.downloadMedia(b, false, true)
		})
		b.playBtn = play

		bars := waveformBars(media.Waveform)
		b.audioDur = media.DurationMs
		if b.audioRate <= 0 {
			b.audioRate = 1
		}

		seek := newWaveSeek(bars, playedHex, restHex, 0.45, func(fraction float64) {
			if b.message.ID == "" || !downloaded {
				return
			}
			if s.activeAudio != b {
				s.pendingSeekFrac = fraction
				s.playAudio(b)
				return
			}
			if s.player == nil {
				return
			}
			duration := b.audioDur
			if duration <= 0 {
				duration = s.player.Duration()
			}
			if duration > 0 {
				s.player.SetPosition(int64(fraction * float64(duration)))
			} else {
				s.pendingSeekFrac = fraction
			}
		})
		b.audioSeek = seek

		timeLabel := qt.NewQLabel3(formatDuration(media.DurationMs))
		timeLabel.SetObjectName(*qt.NewQAnyStringView3("audioTime"))
		timeLabel.SetAlignment(qt.AlignCenter)
		timeLabel.SetMinimumWidth(44)
		b.audioTime = timeLabel

		speed := qt.NewQToolButton2()
		speed.SetText(fmt.Sprintf("%gx", b.audioRate))
		speed.SetObjectName(*qt.NewQAnyStringView3("audioSpeed"))
		speed.SetFixedSize2(34, 22)
		speed.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		speed.SetToolTip("Velocidade de reprodução")
		speed.OnClicked(func() {
			switch b.audioRate {
			case 1:
				b.audioRate = 1.5
			case 1.5:
				b.audioRate = 2
			default:
				b.audioRate = 1
			}
			speed.SetText(fmt.Sprintf("%gx", b.audioRate))
			if s.player != nil && s.activeAudio == b {
				s.player.SetPlaybackRate(b.audioRate)
			}
		})
		b.audioSpeed = speed

		rowLayout.AddWidget(play.QWidget)
		rowLayout.AddWidget2(seek.Widget(), 1)
		rowLayout.AddWidget(timeLabel.QWidget)
		rowLayout.AddWidget(speed.QWidget)
		row.SetLayout(rowLayout.QLayout)
		layout.AddWidget(row)

	case "document":
		card := s.buildDocumentCard(b, media, downloaded)
		b.docCard = card
		layout.AddWidget(card.QWidget)
	}

	return area
}

func (s *Screen) buildDocumentCard(b *bubble, media store.Media, downloaded bool) *qt.QFrame {
	t := theme.Current()
	name := strings.TrimSpace(media.FileName)
	if name == "" {
		name = "Documento"
	}
	ext := documentExt(name, media.Mime)
	isPDF := mediaview.IsPDF(media.Path, media.Mime, name)

	frame := qt.NewQFrame2()
	frame.SetObjectName(*qt.NewQAnyStringView3("docCard"))
	frame.SetAttribute(qt.WA_StyledBackground)
	cursor := qt.NewQCursor2(qt.PointingHandCursor)
	frame.SetCursor(cursor)
	cursor.Delete()

	openAction := func() {
		if downloaded {
			if err := mediaview.OpenDocumentOrPDF(s.root, media.Path, name, media.Mime); err != nil {
				s.setNotice(err.Error())
			}
			return
		}
		s.downloadMedia(b, true, false)
	}

	s.bindBubbleClickWidget(frame, b, openAction)
	frame.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		s.showMessageMenu(b)
	})

	outer := qt.NewQVBoxLayout2()
	outer.SetContentsMargins(0, 0, 0, 0)
	outer.SetSpacing(0)

	pageCount := 0
	if downloaded && isPDF && media.Path != "" {
		if cover, pages := mediaview.PDFPreview(media.Path, 296, 148); cover != nil && !cover.IsNull() {
			pageCount = pages
			coverLbl := qt.NewQLabel3("")
			coverLbl.SetAlignment(qt.AlignCenter)
			coverLbl.SetPixmap(cover)
			coverLbl.SetFixedHeight(cover.Height())
			coverLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
			coverLbl.SetStyleSheet("background:transparent;border:none;")
			outer.AddWidget(coverLbl.QWidget)
		} else if pages > 0 {
			pageCount = pages
		}
	}

	body := qt.NewQWidget2()
	body.SetStyleSheet("background:transparent;")
	row := qt.NewQHBoxLayout2()
	row.SetContentsMargins(10, 10, 10, 10)
	row.SetSpacing(10)

	badgeColor := documentBadgeColor(ext, t.Accent)
	badgeLabel := ext
	if len([]rune(badgeLabel)) > 4 {
		badgeLabel = string([]rune(badgeLabel)[:4])
	}
	if badgeLabel == "" {
		badgeLabel = "DOC"
	}

	badge := qt.NewQLabel3(badgeLabel)
	badge.SetFixedSize2(42, 42)
	badge.SetAlignment(qt.AlignCenter)
	badge.SetAttribute(qt.WA_TransparentForMouseEvents)
	fontSize := 11
	if len(badgeLabel) >= 4 {
		fontSize = 10
	}
	badge.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;color:#ffffff;border-radius:10px;font-size:%dpx;font-weight:800;letter-spacing:0.3px;",
		badgeColor, fontSize,
	))

	titleText := elideDocName(s, name, 162)
	title := qt.NewQLabel3(titleText)
	title.SetObjectName(*qt.NewQAnyStringView3("docTitle"))
	title.SetWordWrap(false)
	title.SetAttribute(qt.WA_TransparentForMouseEvents)

	var metaParts []string
	if ext != "" {
		metaParts = append(metaParts, ext)
	}
	if pageCount == 1 {
		metaParts = append(metaParts, "1 página")
	} else if pageCount > 1 {
		metaParts = append(metaParts, fmt.Sprintf("%d páginas", pageCount))
	}
	if media.Size > 0 {
		metaParts = append(metaParts, formatSize(media.Size))
	}
	if !downloaded {
		metaParts = append(metaParts, "Baixar")
	} else if isPDF {
		metaParts = append(metaParts, "Ler PDF")
	}
	metaLbl := qt.NewQLabel3(strings.Join(metaParts, " · "))
	metaLbl.SetObjectName(*qt.NewQAnyStringView3("docMeta"))
	metaLbl.SetAttribute(qt.WA_TransparentForMouseEvents)

	textCol := qt.NewQVBoxLayout2()
	textCol.SetContentsMargins(0, 0, 0, 0)
	textCol.SetSpacing(2)
	textCol.AddStretch()
	textCol.AddWidget(title.QWidget)
	textCol.AddWidget(metaLbl.QWidget)
	textCol.AddStretch()

	actionBtn := qt.NewQToolButton2()
	actionBtn.SetObjectName(*qt.NewQAnyStringView3("docActionBtn"))
	actionBtn.SetFixedSize2(34, 34)
	icSz := qt.NewQSize2(16, 16)
	actionBtn.SetIconSize(icSz)
	icSz.Delete()
	btnCursor := qt.NewQCursor2(qt.PointingHandCursor)
	actionBtn.SetCursor(btnCursor)
	btnCursor.Delete()
	iconColor := t.BubbleInText
	if b.message.FromMe {
		iconColor = t.BubbleOutText
	}
	actionBtn.SetIcon(icons.AssetColored("download", iconColor, 16))
	if downloaded {
		actionBtn.SetToolTip("Salvar como…")
		s.bindBubbleToolButton(actionBtn, b, func() {
			saved, err := mediaview.SaveAs(s.root, media.Path, name)
			if err != nil {
				s.setNotice("Falha ao salvar: " + err.Error())
				return
			}
			if saved {
				s.showToast("Arquivo salvo")
			}
		})
	} else {
		actionBtn.SetToolTip("Baixar documento")
		s.bindBubbleToolButton(actionBtn, b, func() { s.downloadMedia(b, true, false) })
	}
	b.docActionBtn = actionBtn

	row.AddWidget3(badge.QWidget, 0, qt.AlignVCenter)
	row.AddLayout2(textCol.QLayout, 1)
	row.AddWidget3(actionBtn.QWidget, 0, qt.AlignVCenter)
	body.SetLayout(row.QLayout)
	outer.AddWidget(body)

	frame.SetLayout(outer.QLayout)
	if isPDF && downloaded {
		frame.SetToolTip("Clique para ler o PDF no ZapGo")
	} else if downloaded {
		frame.SetToolTip("Clique para abrir o documento")
	} else {
		frame.SetToolTip("Clique para baixar o documento")
	}
	return frame
}

func elideDocName(s *Screen, name string, maxPx int) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Documento"
	}
	f := qt.NewQFont()
	f.SetPixelSize(13)
	f.SetWeight(qt.QFont__DemiBold)
	fm := qt.NewQFontMetrics(f)
	elided := fm.ElidedText(name, qt.ElideMiddle, maxPx)
	fm.Delete()
	f.Delete()
	if elided != "" {
		return elided
	}
	return elideText(name, 26)
}

func documentExt(fileName, mimeType string) string {
	ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(fileName)), ".")
	if ext != "" {
		return ext
	}
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "application/pdf":
		return "PDF"
	case "application/zip":
		return "ZIP"
	case "text/plain":
		return "TXT"
	case "text/csv":
		return "CSV"
	}
	return "DOC"
}

func documentBadgeColor(ext, fallback string) string {
	switch strings.ToUpper(ext) {
	case "PDF":
		return "#e5484d"
	case "DOC", "DOCX", "ODT", "RTF":
		return "#3b82f6"
	case "XLS", "XLSX", "CSV", "ODS":
		return "#22c55e"
	case "PPT", "PPTX", "ODP":
		return "#f97316"
	case "ZIP", "RAR", "7Z", "TAR", "GZ", "BZ2", "XZ":
		return "#a855f7"
	case "TXT", "MD", "JSON", "XML", "YAML", "YML", "GO", "PY", "JS", "TS", "HTML", "CSS":
		return "#06b6d4"
	default:
		if fallback != "" {
			return fallback
		}
		return "#6366f1"
	}
}

func (s *Screen) downloadMedia(b *bubble, openAfter, playAfter bool) {
	if b == nil || b.message.ID == "" {
		return
	}
	messageID := b.message.ID
	chatJID := s.chat.JID
	b.pendingOpen = openAfter
	b.pendingPlay = playAfter
	s.setNotice("Baixando mídia…")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, err := s.mgr.DownloadMedia(ctx, messageID)
		if err != nil {
			mainthread.Start(func() {
				if s.chat.JID == chatJID {
					s.setNotice("Falha ao baixar: " + err.Error())
				}
			})
		}
	}()
}

func (s *Screen) openMedia(b *bubble) {
	media := b.media
	switch b.message.Kind {
	case "image", "sticker":
		if media.Path != "" {
			mediaview.ShowImage(s.root, media.Path, "Imagem")
		}
	case "video":
		if media.Path != "" {
			mediaview.ShowVideo(s.root, media.Path, "Vídeo")
		}
	case "document":
		if media.Path != "" {
			if err := mediaview.OpenDocumentOrPDF(s.root, media.Path, media.FileName, media.Mime); err != nil {
				s.setNotice(err.Error())
			}
		}
	}
}

func (s *Screen) ensurePlayer() {
	if s.player != nil {
		return
	}
	s.audioOut = multimedia.NewQAudioOutput3(s.root.QObject)
	s.player = multimedia.NewQMediaPlayer2(s.root.QObject)
	s.player.SetAudioOutput(s.audioOut)
	s.player.OnPlaybackStateChanged(func(state multimedia.QMediaPlayer__PlaybackState) {
		if s.activeAudio == nil || s.activeAudio.playBtn == nil {
			return
		}
		color := theme.Current().BubbleInText
		if s.activeAudio.message.FromMe {
			color = theme.Current().BubbleOutText
		}
		if state == multimedia.QMediaPlayer__PlayingState {
			s.activeAudio.playBtn.SetIcon(icons.AssetColored("pause", color, 18))
			s.activeAudio.playBtn.SetToolTip("Pausar")
		} else {
			s.activeAudio.playBtn.SetIcon(icons.AssetColored("play", color, 18))
			s.activeAudio.playBtn.SetToolTip("Reproduzir")
		}
	})
	s.player.OnPositionChanged(func(position int64) {
		b := s.activeAudio
		if b == nil || b.audioSeek == nil || b.audioSeek.dragging {
			return
		}
		duration := b.audioDur
		if duration <= 0 {
			duration = s.player.Duration()
		}
		fraction := 0.0
		if duration > 0 {
			fraction = float64(position) / float64(duration)
		}
		b.audioSeek.SetProgress(fraction)
		if b.audioTime != nil {
			b.audioTime.SetText(fmt.Sprintf("%s / %s", formatDuration(position), formatDuration(duration)))
		}
	})
	s.player.OnDurationChanged(func(duration int64) {
		b := s.activeAudio
		if b == nil {
			return
		}
		if duration > 0 {
			b.audioDur = duration
			if s.pendingSeekFrac > 0 {
				frac := s.pendingSeekFrac
				s.pendingSeekFrac = 0
				s.player.SetPosition(int64(frac * float64(duration)))
			}
		}
		if b.audioTime != nil {
			b.audioTime.SetText(fmt.Sprintf("%s / %s", formatDuration(s.player.Position()), formatDuration(duration)))
		}
	})
	s.player.OnMediaStatusChanged(func(status multimedia.QMediaPlayer__MediaStatus) {
		if status != multimedia.QMediaPlayer__EndOfMedia {
			return
		}
		if b := s.activeAudio; b != nil {
			s.resetAudioBubbleUI(b)
			s.activeAudio = nil
		}
		s.pendingSeekFrac = 0
	})
	s.player.OnErrorOccurred(func(err multimedia.QMediaPlayer__Error, errStr string) {
		if b := s.activeAudio; b != nil {
			s.resetAudioBubbleUI(b)
			s.activeAudio = nil
		}
		s.pendingSeekFrac = 0
		if strings.TrimSpace(errStr) != "" {
			s.setNotice("Falha ao reproduzir áudio: " + errStr)
		}
	})
}

func (s *Screen) resetAudioBubbleUI(b *bubble) {
	if b == nil {
		return
	}
	color := theme.Current().BubbleInText
	if b.message.FromMe {
		color = theme.Current().BubbleOutText
	}
	if b.playBtn != nil {
		b.playBtn.SetIcon(icons.AssetColored("play", color, 18))
		b.playBtn.SetToolTip("Reproduzir")
	}
	if b.audioSeek != nil {
		b.audioSeek.SetProgress(0)
	}
	if b.audioTime != nil {
		b.audioTime.SetText(formatDuration(b.audioDur))
	}
}

func (s *Screen) playAudio(b *bubble) {
	if b.media.Path == "" {
		s.downloadMedia(b, false, true)
		return
	}
	s.ensurePlayer()

	playing := s.player.PlaybackState() == multimedia.QMediaPlayer__PlayingState
	if s.activeAudio == b {
		if playing {
			s.player.Pause()
		} else {
			s.player.Play()
		}
		return
	}

	if prev := s.activeAudio; prev != nil && prev != b {
		s.resetAudioBubbleUI(prev)
	}
	s.player.Stop()
	s.activeAudio = b
	if b.audioDur <= 0 {
		b.audioDur = b.media.DurationMs
	}
	if b.audioRate <= 0 {
		b.audioRate = 1
	}
	s.player.SetSource(qt.QUrl_FromLocalFile(b.media.Path))
	s.player.SetPlaybackRate(b.audioRate)
	if b.audioSeek != nil {
		b.audioSeek.SetProgress(s.pendingSeekFrac)
	}
	if b.audioTime != nil {
		b.audioTime.SetText("0:00 / " + formatDuration(b.audioDur))
	}
	anim.Pulse(b.inner.QWidget, 180)
	s.player.Play()
}

func (s *Screen) stopAudio() {
	s.pendingSeekFrac = 0
	if s.player == nil {
		s.activeAudio = nil
		return
	}
	s.player.Stop()
	if s.activeAudio != nil {
		s.resetAudioBubbleUI(s.activeAudio)
	}
	s.activeAudio = nil
}

// waveformBars converte a waveform do WhatsApp em barras de 0..1.
func waveformBars(waveform []byte) []float64 {
	const count = 28
	bars := make([]float64, count)
	if len(waveform) == 0 {
		pattern := []float64{0.25, 0.45, 0.7, 0.4, 0.85, 0.55, 0.3, 0.65, 0.9, 0.5, 0.35, 0.75, 0.6, 0.4}
		for i := 0; i < count; i++ {
			bars[i] = pattern[i%len(pattern)]
		}
		return bars
	}
	step := len(waveform) / count
	if step < 1 {
		step = 1
	}
	for i := 0; i < count; i++ {
		index := i * step
		if index >= len(waveform) {
			break
		}
		value := float64(waveform[index])
		if value > 100 {
			value = 100
		}
		bars[i] = 0.15 + value/100*0.85
	}
	return bars
}

// waveSeek desenha a waveform com progresso e permite buscar clicando/arrastando.
type waveSeek struct {
	widget    *qt.QWidget
	bars      []float64
	progress  float64
	playedHex string
	restHex   string
	restAlpha float32
	dragging  bool
	onSeek    func(float64)
}

func newWaveSeek(bars []float64, playedHex, restHex string, restAlpha float32, onSeek func(float64)) *waveSeek {
	widget := qt.NewQWidget2()
	widget.SetFixedHeight(30)
	widget.SetMinimumWidth(90)
	widget.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	widget.SetStyleSheet("background:transparent;")

	seek := &waveSeek{
		widget:    widget,
		bars:      bars,
		playedHex: playedHex,
		restHex:   restHex,
		restAlpha: restAlpha,
		onSeek:    onSeek,
	}
	widget.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		seek.paint()
	})
	clamp := func(x int) float64 {
		width := widget.Width()
		if width <= 0 {
			return 0
		}
		f := float64(x) / float64(width)
		if f < 0 {
			return 0
		}
		if f > 1 {
			return 1
		}
		return f
	}
	widget.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton {
			seek.dragging = true
			seek.progress = clamp(event.Pos().X())
			widget.Update()
			return
		}
		super(event)
	})
	widget.OnMouseMoveEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if seek.dragging && event.Buttons()&qt.LeftButton != 0 {
			seek.progress = clamp(event.Pos().X())
			widget.Update()
			return
		}
		super(event)
	})
	widget.OnMouseReleaseEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if seek.dragging && event.Button() == qt.LeftButton {
			seek.dragging = false
			seek.progress = clamp(event.Pos().X())
			widget.Update()
			if seek.onSeek != nil {
				seek.onSeek(seek.progress)
			}
			return
		}
		super(event)
	})
	return seek
}

func (w *waveSeek) Widget() *qt.QWidget { return w.widget }

func (w *waveSeek) SetColors(playedHex, restHex string, restAlpha float32) {
	w.playedHex = playedHex
	w.restHex = restHex
	w.restAlpha = restAlpha
	w.widget.Update()
}

func (w *waveSeek) SetProgress(fraction float64) {
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}
	w.progress = fraction
	w.widget.Update()
}

func (w *waveSeek) paint() {
	width, height := w.widget.Width(), w.widget.Height()
	if width <= 0 || height <= 0 || len(w.bars) == 0 {
		return
	}
	playedColor := qt.NewQColor6(w.playedHex)
	restColor := qt.NewQColor6(w.restHex)
	restColor.SetAlphaF(w.restAlpha)
	played := qt.NewQBrush3(playedColor)
	rest := qt.NewQBrush3(restColor)

	painter := qt.NewQPainter2(w.widget.QPaintDevice)
	defer func() {
		painter.End()
		painter.Delete()
		played.Delete()
		rest.Delete()
		playedColor.Delete()
		restColor.Delete()
	}()
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetPenWithStyle(qt.NoPen)

	slot := float64(width) / float64(len(w.bars))
	barWidth := slot * 0.55
	if barWidth < 2 {
		barWidth = 2
	}
	cut := w.progress * float64(width)

	for i, bar := range w.bars {
		barHeight := 4 + bar*float64(height-8)
		x := float64(i) * slot
		y := (float64(height) - barHeight) / 2
		brush := rest
		if x < cut {
			brush = played
		}
		painter.SetBrush(brush)
		rect := qt.NewQRectF4(x, y, barWidth, barHeight)
		painter.DrawRoundedRect(rect, barWidth/2, barWidth/2)
		rect.Delete()
	}
}

func (s *Screen) updateAnimatedVisibility() {
	if s.scroll == nil || !s.animsActive {
		return
	}
	viewport := s.scroll.Viewport()
	if viewport == nil {
		return
	}
	origin := qt.NewQPoint2(0, 0)
	defer origin.Delete()
	height := viewport.Height()
	for _, b := range s.bubbles {
		for _, entry := range b.movies {
			if entry == nil || entry.label == nil || entry.movie == nil || !entry.movie.IsValid() {
				continue
			}
			pos := entry.label.MapTo2(viewport, origin)
			visible := pos.Y()+entry.label.Height() >= -80 && pos.Y() <= height+80
			running := entry.movie.State() == qt.QMovie__Running
			if visible && !running {
				entry.movie.Start()
			} else if !visible && running {
				entry.movie.Stop()
			}
		}
	}
}

// videoCardSize calcula largura e altura proporcionais do cartão de vídeo na bolha.
func videoCardSize(mediaW, mediaH, thumbW, thumbH int) (int, int) {
	srcW, srcH := mediaW, mediaH
	if srcW <= 0 || srcH <= 0 {
		srcW, srcH = thumbW, thumbH
	}
	if srcW <= 0 || srcH <= 0 {
		return 296, 174
	}
	ratio := float64(srcW) / float64(srcH)
	if ratio >= 0.95 {
		w := 296
		h := int(math.Round(float64(w) / ratio))
		if h < 156 {
			h = 156
		}
		if h > 296 {
			h = 296
		}
		return w, h
	}
	// Vídeo vertical (Reels/Stories/celular): largura compacta e altura proporcional.
	w := 236
	if ratio >= 0.72 {
		w = 260
	}
	h := int(math.Round(float64(w) / ratio))
	if h < 220 {
		h = 220
	}
	if h > 340 {
		h = 340
	}
	return w, h
}

func (s *Screen) buildVideoCard(b *bubble, media store.Media, downloaded bool) (*qt.QWidget, int) {
	thumbW, thumbH := 0, 0
	if media.ThumbPath != "" {
		thumbW, thumbH = avatars.Size(media.ThumbPath)
	}
	cardW, cardH := videoCardSize(media.Width, media.Height, thumbW, thumbH)
	cover := coverPixmapFill(media.ThumbPath, cardW, cardH)

	iconName := "play"
	iconOffsetX := 2 // compensação óptica do triângulo de play
	if !downloaded {
		iconName = "download"
		iconOffsetX = 0
	}
	centerIcon := icons.ColoredPixmap(iconName, "#ffffff", 22)

	var pillParts []string
	if media.DurationMs > 0 {
		pillParts = append(pillParts, formatDuration(media.DurationMs))
	} else {
		pillParts = append(pillParts, "Vídeo")
	}
	if !downloaded && media.Size > 0 {
		pillParts = append(pillParts, formatSize(media.Size))
	}
	pillText := strings.Join(pillParts, " · ")

	card := qt.NewQWidget2()
	card.SetFixedSize2(cardW, cardH)
	cur := qt.NewQCursor2(qt.PointingHandCursor)
	card.SetCursor(cur)
	cur.Delete()
	if downloaded {
		card.SetToolTip("Reproduzir vídeo")
	} else {
		card.SetToolTip("Baixar e reproduzir vídeo")
	}

	hovered := false
	card.OnEnterEvent(func(super func(event *qt.QEnterEvent), event *qt.QEnterEvent) {
		hovered = true
		card.Update()
		super(event)
	})
	card.OnLeaveEvent(func(super func(event *qt.QEvent), event *qt.QEvent) {
		hovered = false
		card.Update()
		super(event)
	})

	openAction := func() {
		if downloaded {
			mediaview.ShowVideo(s.root, media.Path, "Vídeo")
			return
		}
		s.downloadMedia(b, true, false)
	}
	s.bindBubbleClickWidget(card, b, openAction)
	card.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		s.showMessageMenu(b)
	})

	card.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		painter := qt.NewQPainter2(card.QPaintDevice)
		defer func() {
			painter.End()
			painter.Delete()
		}()
		painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
		painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)

		clip := qt.NewQPainterPath()
		clip.AddRoundedRect2(0, 0, float64(cardW), float64(cardH), 12, 12)
		painter.SetClipPath(clip)
		clip.Delete()

		rect := card.Rect()
		if cover != nil && !cover.IsNull() {
			painter.DrawPixmap9(0, 0, cover)
			if !downloaded {
				veil := qt.NewQColor6("#080a10")
				veil.SetAlphaF(0.28)
				painter.FillRect6(rect, veil)
				veil.Delete()
			}
		} else {
			grad := qt.NewQLinearGradient3(0, 0, 0, float64(cardH))
			cTop := qt.NewQColor6("#1d2333")
			cBot := qt.NewQColor6("#10141f")
			grad.SetColorAt(0, cTop)
			grad.SetColorAt(1, cBot)
			bgBrush := qt.NewQBrush10(grad.QGradient)
			painter.FillRect3(rect, bgBrush)
			bgBrush.Delete()
			cTop.Delete()
			cBot.Delete()
			grad.Delete()
		}

		// Vinheta inferior suave para garantir leitura da duração mesmo sobre frames claros.
		vigTop := float64(cardH - 58)
		if vigTop < 0 {
			vigTop = 0
		}
		vigGrad := qt.NewQLinearGradient3(0, vigTop, 0, float64(cardH))
		v0 := qt.NewQColor6("#000000")
		v0.SetAlphaF(0)
		v1 := qt.NewQColor6("#000000")
		v1.SetAlphaF(0.60)
		vigGrad.SetColorAt(0, v0)
		vigGrad.SetColorAt(1, v1)
		vigBrush := qt.NewQBrush10(vigGrad.QGradient)
		vigRect := qt.NewQRect4(0, int(vigTop), cardW, cardH-int(vigTop))
		painter.FillRect3(vigRect, vigBrush)
		vigRect.Delete()
		vigBrush.Delete()
		v0.Delete()
		v1.Delete()
		vigGrad.Delete()

		// Botão circular central translúcido (Play / Download).
		const btnSize = 54
		bx := (cardW - btnSize) / 2
		by := (cardH - btnSize) / 2
		btnFill := qt.NewQColor6("#0b0e16")
		if hovered {
			btnFill.SetAlphaF(0.80)
		} else {
			btnFill.SetAlphaF(0.62)
		}
		btnBorder := qt.NewQColor6("#ffffff")
		if hovered {
			btnBorder.SetAlphaF(0.45)
		} else {
			btnBorder.SetAlphaF(0.26)
		}
		btnPen := qt.NewQPen3(btnBorder)
		btnPen.SetWidthF(1.2)
		btnBrush := qt.NewQBrush3(btnFill)
		painter.SetPenWithPen(btnPen)
		painter.SetBrush(btnBrush)
		painter.DrawEllipse2(bx, by, btnSize, btnSize)
		btnBrush.Delete()
		btnPen.Delete()
		btnBorder.Delete()
		btnFill.Delete()

		if centerIcon != nil && !centerIcon.IsNull() {
			ix := bx + (btnSize-centerIcon.Width())/2 + iconOffsetX
			iy := by + (btnSize-centerIcon.Height())/2
			painter.DrawPixmap9(ix, iy, centerIcon)
		}

		// Pílula de duração (e tamanho quando ainda não baixado) no canto inferior esquerdo.
		if pillText != "" {
			font := qt.NewQFont()
			font.SetPixelSize(11)
			font.SetWeight(qt.QFont__DemiBold)
			painter.SetFont(font)
			fm := qt.NewQFontMetrics(font)
			textW := fm.HorizontalAdvance(pillText)
			fm.Delete()

			pillW := textW + 16
			const pillH = 22
			px := 10
			py := cardH - pillH - 10

			pillBG := qt.NewQColor6("#090c12")
			pillBG.SetAlphaF(0.72)
			pillBrush := qt.NewQBrush3(pillBG)
			painter.SetPenWithStyle(qt.NoPen)
			painter.SetBrush(pillBrush)
			painter.DrawRoundedRect2(px, py, pillW, pillH, 9, 9)
			pillBrush.Delete()
			pillBG.Delete()

			pillFG := qt.NewQColor6("#ffffff")
			painter.SetPen(pillFG)
			textRect := qt.NewQRect4(px, py, pillW, pillH)
			painter.DrawText6(textRect, int(qt.AlignCenter), pillText)
			textRect.Delete()
			pillFG.Delete()
			font.Delete()
		}

		// Borda interna sutil para separar quadros claros do fundo da bolha.
		frameColor := qt.NewQColor6("#ffffff")
		if theme.Current().Light {
			frameColor.Delete()
			frameColor = qt.NewQColor6("#0f172a")
		}
		frameColor.SetAlphaF(0.12)
		framePen := qt.NewQPen3(frameColor)
		framePen.SetWidthF(1.0)
		painter.SetPenWithPen(framePen)
		painter.SetBrushWithStyle(qt.NoBrush)
		painter.DrawRoundedRect2(0, 0, cardW-1, cardH-1, 12, 12)
		framePen.Delete()
		frameColor.Delete()
	})

	return card, cardW
}

// coverPixmapFill preenche exatamente width×height com recorte centralizado,
// inclusive ampliando suavemente miniaturas pequenas (como as prévias 72×72 do WhatsApp).
func coverPixmapFill(path string, width, height int) *qt.QPixmap {
	if path == "" || width <= 0 || height <= 0 {
		return nil
	}
	source := avatars.Scaled(path, width*2, height*2)
	if source == nil || source.IsNull() {
		return nil
	}
	scaled := source.Scaled3(width, height, qt.KeepAspectRatioByExpanding, qt.SmoothTransformation)
	if scaled == nil || scaled.IsNull() {
		return nil
	}
	if scaled.Width() <= width && scaled.Height() <= height {
		return scaled
	}
	x := max(0, (scaled.Width()-width)/2)
	y := max(0, (scaled.Height()-height)/2)
	w := min(width, scaled.Width()-x)
	h := min(height, scaled.Height()-y)
	return scaled.Copy(x, y, w, h)
}

func (s *Screen) mediaPreviewWidget(b *bubble, path string, maxWidth, maxHeight int, isSticker bool, onClick, onMenu func(), onMovie func(label *qt.QLabel, movie *qt.QMovie)) *qt.QWidget {
	if imageWidth, imageHeight := avatars.Size(path); imageWidth > 0 && imageHeight > 0 {
		scale := math.Min(float64(maxWidth)/float64(imageWidth), float64(maxHeight)/float64(imageHeight))
		if scale > 1 {
			scale = 1
		}
		previewW := int(float64(imageWidth) * scale)
		previewH := int(float64(imageHeight) * scale)
		if previewW < 32 {
			previewW = 32
		}
		if previewH < 32 {
			previewH = 32
		}

		if isAnimatedFile(path) {
			label := qt.NewQLabel3("")
			label.SetFixedSize2(previewW, previewH)
			label.SetAlignment(qt.AlignCenter)
			cursor := qt.NewQCursor2(qt.PointingHandCursor)
			label.SetCursor(cursor)
			cursor.Delete()
			if !isSticker {
				label.SetObjectName(*qt.NewQAnyStringView3("mediaImage"))
			} else {
				label.SetStyleSheet("background:transparent;border:none;")
			}

			movie := qt.NewQMovie8(path, nil, label.QObject)
			if movie.IsValid() {
				movie.SetCacheMode(qt.QMovie__CacheNone)
				qsz := qt.NewQSize2(previewW, previewH)
				movie.SetScaledSize(qsz)
				qsz.Delete()
				label.SetMovie(movie)
				if onMovie != nil {
					onMovie(label, movie)
				}
				s.bindBubbleClickWidget(label, b, onClick)
				if onMenu != nil {
					label.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
						onMenu()
					})
				}
				return label.QWidget
			}
			label.DeleteLater()
		}
	}

	scaled := avatars.Scaled(path, maxWidth, maxHeight)
	if scaled == nil {
		return nil
	}

	btn := qt.NewQToolButton2()
	ic := qt.NewQIcon2(scaled)
	btn.SetIcon(ic)
	ic.Delete()
	btn.SetIconSize(scaled.Size())
	btn.SetFixedSize2(scaled.Width(), scaled.Height())
	btn.SetAutoRaise(true)
	cursor := qt.NewQCursor2(qt.PointingHandCursor)
	btn.SetCursor(cursor)
	cursor.Delete()
	if isSticker {
		btn.SetStyleSheet("QToolButton { background:transparent; border:none; }")
	} else {
		btn.SetObjectName(*qt.NewQAnyStringView3("mediaImage"))
	}
	s.bindBubbleToolButton(btn, b, onClick)
	if onMenu != nil {
		btn.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
			onMenu()
		})
	}
	return btn.QWidget
}

// isAnimatedFile verifica se o arquivo é GIF ou WebP animado (lendo até 4 KB
// para localizar o chunk ANIM mesmo após metadados ICCP/EXIF).
func isAnimatedFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	var header [4096]byte
	n, _ := f.Read(header[:])
	data := header[:n]
	if bytes.HasPrefix(data, []byte("GIF8")) {
		return true
	}
	if len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		return bytes.Contains(data[12:], []byte("ANIM"))
	}
	return false
}

// coverPixmap recorta a imagem para preencher exatamente width×height.
func coverPixmap(path string, width, height int) *qt.QPixmap {
	if path == "" || width <= 0 || height <= 0 {
		return nil
	}
	source := avatars.Scaled(path, width*2, height*2)
	if source == nil || source.IsNull() {
		return nil
	}
	scaled := source.Scaled3(width, height, qt.KeepAspectRatioByExpanding, qt.SmoothTransformation)
	if scaled.Width() < width || scaled.Height() < height {
		return scaled
	}
	cropped := scaled.Copy((scaled.Width()-width)/2, (scaled.Height()-height)/2, width, height)
	return cropped
}

func downloadLabel(media store.Media, kind string) string {
	label := "Baixar mídia"
	switch kind {
	case "image":
		label = "Baixar imagem"
	case "sticker":
		label = "Baixar figurinha"
	case "video":
		label = "Baixar vídeo"
	case "voice", "audio":
		label = "Baixar áudio"
	case "document":
		label = "Baixar documento"
	}
	if media.Size > 0 {
		label += " · " + formatSize(media.Size)
	}
	return label
}

func formatSize(bytes int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
	)
	switch {
	case bytes >= mb:
		return fmt.Sprintf("%.1f MB", float64(bytes)/mb)
	case bytes >= kb:
		return fmt.Sprintf("%.0f KB", float64(bytes)/kb)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func formatDuration(ms int64) string {
	total := ms / 1000
	if total < 0 {
		total = 0
	}
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}
