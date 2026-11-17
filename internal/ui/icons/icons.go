// Package icons embute os ícones PNG usados pela interface.
package icons

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	qt "github.com/mappu/miqt/qt6"
)

//go:embed assets/*.png
var files embed.FS

var (
	appIconOnce sync.Once
	appIcon     *qt.QIcon
)

// App devolve o ícone do aplicativo com múltiplos tamanhos em memória (IconPixmap).
// Não usa QIcon::fromTheme para garantir que o QSystemTrayIcon envie IconPixmap
// diretamente via D-Bus StatusNotifierItem.
func App() *qt.QIcon {
	appIconOnce.Do(func() {
		data, err := files.ReadFile("assets/zapgo.png")
		if err != nil {
			return
		}
		base := qt.NewQPixmap()
		if !base.LoadFromDataWithData(data) {
			return
		}

		icon := qt.NewQIcon()
		for _, sz := range []int{16, 22, 24, 32, 48, 64, 128} {
			scaled := base.Scaled3(sz, sz, qt.KeepAspectRatio, qt.SmoothTransformation)
			icon.AddPixmap(scaled)
		}
		appIcon = icon
	})
	return appIcon
}

// Asset carrega um ícone embutido pelo nome (sem extensão).
func Asset(name string) *qt.QIcon {
	data, err := files.ReadFile("assets/" + name + ".png")
	if err != nil {
		return nil
	}
	pixmap := qt.NewQPixmap()
	if !pixmap.LoadFromDataWithData(data) {
		return nil
	}
	return qt.NewQIcon2(pixmap)
}

// AssetColored carrega um ícone e o recoloriza para o tema atual.
func AssetColored(name, color string, size int) *qt.QIcon {
	out := ColoredPixmap(name, color, size)
	if out == nil {
		return nil
	}
	return qt.NewQIcon2(out)
}

// ColoredPixmap devolve um QPixmap recolorizado.
func ColoredPixmap(name, color string, size int) *qt.QPixmap {
	data, err := files.ReadFile("assets/" + name + ".png")
	if err != nil || size <= 0 {
		return nil
	}
	source := qt.NewQPixmap()
	if !source.LoadFromDataWithData(data) {
		return nil
	}

	scaled := source.Scaled3(size, size, qt.KeepAspectRatio, qt.SmoothTransformation)
	out := qt.NewQPixmap2(size, size)
	out.FillWithFillColor(qt.NewQColor6("transparent"))

	painter := qt.NewQPainter2(out.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)
	painter.DrawPixmap9(0, 0, scaled)
	painter.SetCompositionMode(qt.QPainter__CompositionMode_SourceIn)
	painter.FillRect6(out.Rect(), qt.NewQColor6(color))
	painter.End()

	return out
}

// WriteQSSIndicators grava os ícones usados em QSS (checkbox, combobox, menu) e devolve seus caminhos.
func WriteQSSIndicators() (checkPath, chevronDownPath, chevronRightPath string) {
	dir := filepath.Join(os.TempDir(), "zapgo-qss")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", ""
	}
	write := func(name string) string {
		data, err := files.ReadFile("assets/" + name + ".png")
		if err != nil {
			return ""
		}
		target := filepath.Join(dir, name+".png")
		if _, err := os.Stat(target); err != nil {
			_ = os.WriteFile(target, data, 0o644)
		}
		return filepath.ToSlash(target)
	}
	return write("check"), write("chevron-down"), write("chevron-right")
}

var (
	tickMu    sync.Mutex
	tickCache = map[string]string{}
)

// TickImage devolve o caminho de um PNG com os tiques (1 ou 2) na cor indicada.
// Usado nas prévias da lista de conversas via <img> em RichText.
func TickImage(doubled, read bool, color string) string {
	key := fmt.Sprintf("%t-%t-%s", doubled, read, color)
	tickMu.Lock()
	if path, ok := tickCache[key]; ok {
		tickMu.Unlock()
		return path
	}
	tickMu.Unlock()

	dir := filepath.Join(os.TempDir(), "zapgo-ticks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	// "#" em URLs marca fragmento: não pode aparecer no nome do arquivo.
	fileName := strings.ReplaceAll(strings.ReplaceAll(key, "#", ""), "/", "-")
	path := filepath.Join(dir, fileName+".png")

	const scale = 2
	width, height := 22, 13
	pixmap := qt.NewQPixmap2(width*scale, height*scale)
	pixmap.FillWithFillColor(qt.NewQColor6("transparent"))

	painter := qt.NewQPainter2(pixmap.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.Scale(scale, scale)
	pen := qt.NewQPen3(qt.NewQColor6(color))
	pen.SetWidthF(1.6)
	pen.SetCapStyle(qt.RoundCap)
	pen.SetJoinStyle(qt.RoundJoin)
	painter.SetPenWithPen(pen)

	check := func(offset float64) {
		painter.DrawLine2(int(offset+1), 6, int(offset+4), 10)
		painter.DrawLine2(int(offset+4), 10, int(offset+11), 2)
	}
	if doubled {
		check(0)
		check(8)
	} else {
		check(4)
	}
	painter.End()

	if !pixmap.Save(path) {
		return ""
	}

	tickMu.Lock()
	tickCache[key] = path
	tickMu.Unlock()
	return path
}
